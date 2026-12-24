package util

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/git-l10n/git-po-helper/config"
	"github.com/git-l10n/git-po-helper/flag"
	"github.com/git-l10n/git-po-helper/repository"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

type catalogStatus struct {
	syntax, result CheckResult
	pendingDate    *potCreationDate
}

type catalogRevision struct{ revision, path string }

// CheckInvocation shares command-wide settings and reporting state.
// Each session selects its own project configuration.
type CheckInvocation struct {
	poReport        *poReport
	reportTarget    diagnosticOutput
	errorTarget     diagnosticOutput
	executionLog    *log.Logger
	stdout          *reportWriter
	MarkdownPreview *MarkdownPreview
	ReportFormat    string // CLI format. Empty for internal checks.
	PreflightError  error
	NoGoFormatCheck bool
	SummaryShown    bool // The report provided the command's conclusion.
	hasWarnings     atomic.Bool
	OverrideWarning sync.Once
	formatRules     []poFormatRule
}

// A nil git config uses local template acquisition under either policy.
type checkSession struct {
	report         *rangeReport
	regressions    map[string]*regressionTask
	unicodeHead    string
	unicodePending map[catalogRevision][]unicodeField
	now            func() time.Time
	policy         projectPolicy
	invocation     *CheckInvocation
	git            *ProjectPotConfig
	snapshot       func() (*templateSnapshot, error)
	load           templateLoader
	// A merge can inherit a file that was never checked at the tip.
	checked map[catalogRevision]catalogStatus
	pending *pendingFormats
	// Ordinary ranges still compare catalogs touched only by chmod.
	modeOnly map[string]string // path to unchanged blob, empty after content changes
	potTrees treePolicy
	potPaths []string
}

func (inv *CheckInvocation) commitSession(event, option string) (*checkSession, error) {
	if event != "pull_request" && event != "pull_request_target" {
		return &checkSession{invocation: inv, policy: localGitProject}, nil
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
	if !inv.NoGoFormatCheck {
		minimum, source, err := gitMinimum(cfg.MinGettextVersion)
		if err != nil {
			return nil, err
		}
		cfg.MinGettextVersion = minimum
		log.Debugf("Git minimum gettext version %s (%s)", minimum, source)
	}
	cfg.effectiveAction, cfg.actualPotFile = action, path
	cfg.trustedDownload = true
	s := &checkSession{invocation: inv, git: cfg, policy: trustedGitProject}
	s.snapshot = sync.OnceValues(func() (*templateSnapshot, error) {
		snapshot, err := loadGitSnapshot(cfg)
		if err != nil && inv.poReport != nil {
			inv.poReport.callError(path, "template")
		}
		return snapshot, err
	})

	return s, nil
}

func readGitConfig(path, source string) ([]byte, error) {
	if source != "repository" {
		return os.ReadFile(path)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 1 << 20
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, os.ErrInvalid
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// Read only the Git minimum, in descending project overlay priority.
// Never pass checkout-supplied template settings to a trusted session.
func gitMinimum(fallback string) (string, string, error) {
	type input struct{ path, source string }
	var inputs []input
	if path := flag.GetConfigFilePath(); path != "" {
		inputs = append(inputs, input{path, "--config"})
	} else {
		if repository.Opened() {
			inputs = append(inputs, input{filepath.Join(repository.WorkDir(), config.GitPoHelperConfigFileName), "repository"})
		}
		if home, err := os.UserHomeDir(); err == nil {
			inputs = append(inputs, input{filepath.Join(home, config.GitPoHelperConfigFileName), "home"})
		}
	}
	for _, in := range inputs {
		data, err := readGitConfig(in.path, in.source)
		if os.IsNotExist(err) && in.source != "--config" {
			continue
		}
		var section struct{ Projects map[string]yaml.Node }
		if err != nil || yaml.Unmarshal(data, &section) != nil {
			return "", "", fmt.Errorf("cannot read Git minimum gettext version from %s", in.source)
		}
		var git struct {
			Minimum string `yaml:"min_gettext_version"`
		}
		found := false
		for name, project := range section.Projects {
			if !strings.EqualFold(name, "Git") {
				continue
			}
			if found || project.Decode(&git) != nil {
				return "", "", fmt.Errorf("invalid Git project configuration in %s", in.source)
			}
			found = true
		}
		if git.Minimum != "" {
			if _, err := ParseGettextTargetVersion(git.Minimum); err != nil {
				return "", "", fmt.Errorf("invalid Git min_gettext_version in %s", in.source)
			}
			return git.Minimum, in.source, nil
		}
	}
	return fallback, "built-in", nil
}

func (s *checkSession) project(name, path string) *ProjectPotConfig {
	if s.git != nil {
		cfg := *s.git
		return &cfg
	}
	cfg := GetProjectPotConfig(s.policy.effectiveProject(name), path)
	if s.formatsEnabled() && cfg.MinGettextVersion == "" {
		cfg.MinGettextVersion = "0.14"
	}
	return cfg
}

type projectPolicy uint8

const (
	genericProject projectPolicy = iota
	localGitProject
	trustedGitProject
)

// Local and trusted sessions differ in template acquisition only.
func (p projectPolicy) effectiveProject(declared string) string {
	if p == genericProject {
		return declared
	}
	return "Git"
}

func projectHeaders(entries []decodedPoEntry) []*headerEvidence {
	var headers []*headerEvidence
	for _, e := range entries {
		if e.Evidence != nil {
			headers = append(headers, e.Evidence)
		}
	}
	return headers
}

func validateGitProject(data []byte) error {
	entries, _ := decodePoCatalog("", "", data)
	h, issues := checkGitDeclarations(entries, true)
	if len(issues) > 0 {
		return fmt.Errorf("%s", issues[0].message)
	}
	if h == nil {
		return fmt.Errorf("cannot decode Project-Id-Version")
	}
	return nil
}
