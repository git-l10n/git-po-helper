package util

import (
	"fmt"
	"strings"
	"sync"
)

type catalogStatus struct{ syntax, result CheckResult }

type catalogRevision struct{ revision, path string }

// CheckInvocation shares only command-wide settings and warning state.
// Each session selects its own project configuration.
type CheckInvocation struct {
	NoGoFormatCheck bool
	OverrideWarning sync.Once
	formatRules     []poFormatRule
}

// A session spans both history and final comparisons. A nil Git config
// leaves project selection and template caching to the generic checker.
type checkSession struct {
	invocation *CheckInvocation
	git        *ProjectPotConfig
	snapshot   func() (*templateSnapshot, error)
	load       templateLoader
	// A merge can inherit a file that was never checked at the tip.
	checked map[catalogRevision]catalogStatus
	pending *pendingFormats
}

func (inv *CheckInvocation) commitSession(event, option string) (*checkSession, error) {
	if event != "pull_request" && event != "pull_request_target" {
		return &checkSession{invocation: inv}, nil
	}
	return inv.gitSession(option, false)
}

func (inv *CheckInvocation) gitSession(option string, offline bool) (*checkSession, error) {
	action, path, err := ParsePotOption(option)
	if err != nil {
		return nil, err
	}
	if offline && path == "" {
		return nil, fmt.Errorf("--policy=git-l10n requires an explicit --pot-file=<path>")
	}
	switch action {
	case DefaultPotActionAuto, DefaultPotActionDownload:
		action = DefaultPotActionDownload
	case DefaultPotActionNo:
	case DefaultPotActionUseIfExist:
		if path == "" {
			return nil, fmt.Errorf("specify a POT path instead of use_if_exist under Git policy")
		}
	default:
		return nil, fmt.Errorf("building a POT from the checkout is forbidden under Git policy")
	}
	cfg := cloneProjectPotConfig(findProjectByName(projectPotConfigs, "Git"))
	cfg.effectiveAction, cfg.actualPotFile = action, path
	cfg.trustedDownload = true
	s := &checkSession{invocation: inv, git: cfg}
	s.snapshot = sync.OnceValues(func() (*templateSnapshot, error) {
		return loadGitSnapshot(cfg)
	})

	return s, nil
}

func (s *checkSession) project(name, path string) *ProjectPotConfig {
	if s.git != nil {
		cfg := *s.git
		return &cfg
	}
	cfg := GetProjectPotConfig(name, path)
	if s.formatsEnabled() && cfg.MinGettextVersion == "" {
		cfg.MinGettextVersion = "0.14"
	}
	return cfg
}

type headerField struct {
	name, value string
	line        int
}

// Inspect physical declarations before conversion to a single HeaderEntry
// can discard duplicate headers. Decode each literal before folding lines.
func projectHeaders(data []byte) [][]headerField {
	var headers [][]headerField
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(normalizePoLine(line))
	}
	context := false
	for i, line := range lines {
		if strings.HasPrefix(line, "msgctxt ") {
			context = true
			continue
		}
		if !strings.HasPrefix(line, "msgid ") {
			continue
		}
		hasContext := context
		context = false
		if hasContext || strings.TrimSpace(strings.TrimPrefix(line, "msgid ")) != "\"\"" {
			continue
		}
		j := i + 1
		for j < len(lines) && lines[j] == "\"\"" {
			j++
		}
		if j >= len(lines) || !strings.HasPrefix(lines[j], "msgstr ") {
			continue
		}
		var fields []headerField
		var field strings.Builder
		start := j + 1
		flush := func() {
			if name, value, ok := strings.Cut(field.String(), ":"); ok {
				fields = append(fields, headerField{strings.TrimSpace(name), strings.TrimSpace(value), start})
			}
			field.Reset()
		}
		for ; j < len(lines); j++ {
			literal := lines[j]
			if strings.HasPrefix(literal, "msgstr ") {
				literal = strings.TrimSpace(strings.TrimPrefix(literal, "msgstr "))
			}
			if !strings.HasPrefix(literal, "\"") {
				break
			}
			for part := range strings.SplitAfterSeq(poUnescape(strDeQuote(literal)), "\n") {
				if field.Len() == 0 {
					start = j + 1
				}
				field.WriteString(part)
				if strings.HasSuffix(part, "\n") {
					flush()
				}
			}
		}
		flush()
		headers = append(headers, fields)
	}
	return headers
}

func validateGitProject(data []byte) error {
	headers := projectHeaders(data)
	if len(headers) != 1 {
		return fmt.Errorf("expected one active PO header, found %d", len(headers))
	}
	var project *headerField
	for i, f := range headers[0] {
		if len(f.name) != len("Project-Id-Version") || !strings.EqualFold(f.name, "Project-Id-Version") {
			continue
		}
		if project != nil {
			return fmt.Errorf("duplicate Project-Id-Version at lines %d and %d", project.line, f.line)
		}
		project = &headers[0][i]
	}
	if project == nil {
		return fmt.Errorf("missing Project-Id-Version")
	}
	word := project.value
	if i := strings.IndexAny(word, " \t"); i >= 0 {
		word = word[:i]
	}
	if len(word) != 3 || !strings.EqualFold(word, "Git") {
		return fmt.Errorf("expected Git in Project-Id-Version at line %d, got %q", project.line, project.value)
	}
	return nil
}
