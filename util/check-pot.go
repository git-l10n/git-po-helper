package util

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

const (
	EightSpaces = "        "
)

var (
	gitConfigManpagePattern   = regexp.MustCompile(`^[a-z].*::$`)
	gitConfigCamelCasePattern = regexp.MustCompile(`[a-z][A-Z][a-z]`)
)

func getConfigsFromManpage(configsDir string, onlyCamelCase bool) ([]string, error) {
	var (
		err     error
		configs []string
	)

	// Scan *.txt files from Documentation/config/.
	if !IsDir(configsDir) {
		return nil, fmt.Errorf("cannot find dir %s", configsDir)
	}

	files, err := os.ReadDir(configsDir)
	if err != nil {
		return nil, err
	}

	var foundSuitable bool
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		if path.Ext(f.Name()) != ".txt" && path.Ext(f.Name()) != ".adoc" {
			continue
		}
		foundSuitable = true
		items, err := getConfigsFromOneManpage(filepath.Join(configsDir, f.Name()), onlyCamelCase)
		if err != nil {
			return nil, err
		}
		configs = append(configs, items...)
	}

	if !foundSuitable {
		return nil, fmt.Errorf("no .txt or .adoc files found in %s", configsDir)
	}
	return configs, err
}

func getConfigsFromOneManpage(filename string, onlyCamelCase bool) ([]string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseConfigManpage(filename, f, onlyCamelCase)
}

func parseConfigManpage(filename string, f io.Reader, onlyCamelCase bool) ([]string, error) {
	var configs []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if !gitConfigManpagePattern.MatchString(line) {
			continue
		}
		line = strings.TrimSuffix(line, "::")
		for _, word := range strings.Split(line, ",") {
			word = strings.TrimSpace(word)
			// Trim suffix such as " (deprecated)"
			word = strings.Replace(word, " (deprecated)", "", -1)
			// Ignore config variable such as: advice.*
			if word == "" || strings.Contains(word, "*") {
				continue
			}
			if onlyCamelCase && !gitConfigCamelCasePattern.MatchString(word) {
				continue
			}
			configs = append(configs, word)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", filename, err)
	}
	return configs, nil
}

// CheckGitPotFile reads the POT file, verifies it is a Git project, and runs the CamelCase config variable check.
// Only confirmed config spelling violations are CheckFailed.
func CheckGitPotFile(potFile string) (CheckResult, error) {
	poData, err := os.ReadFile(potFile)
	if err != nil {
		return CheckError, fmt.Errorf("fail to read %q: %w", potFile, err)
	}
	po, err := parsePotEntries(poData)
	if err != nil {
		return CheckError, fmt.Errorf("fail to parse %q: %w", potFile, err)
	}
	projectName := po.GetProject()
	if !strings.EqualFold(projectName, "Git") {
		if projectName == "" {
			return CheckError, fmt.Errorf("do not know how to check .pot for project without Project-Id-Version: %q", potFile)
		}
		return CheckError, fmt.Errorf("do not know how to check .pot for non-Git project %q: %q", projectName, potFile)
	}
	return checkMissMatchedConfigVariableInPotFile(po, potFile)
}

const configMismatchExcerptLen = 80

// Git config names use ASCII case. Keep byte offsets into the original
// excerpt even when Unicode case conversion would change its length.
func lowerConfigText(text string) string {
	b := []byte(text)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

// collectConfigMismatchErrs finds config variables in text that appear with wrong casing and returns error messages.
// entryLine is the 1-based line number of the entry; fieldName is "msgid" or "msgid_plural".
// Each error includes entry line, the full config variable name to use, and a short excerpt of the string.
func collectConfigMismatchErrs(text string, configs []string, entryLine int, fieldName string) []string {
	return configMismatches(text, configs, entryLine, fieldName, false)
}

func configMismatches(text string, configs []string, entryLine int, fieldName string, standalone bool) []string {
	var errs []string
	fold := strings.ToLower
	if standalone {
		fold = lowerConfigText
	}
	lower := fold(text)
	for _, item := range configs {
		if item == "" {
			continue
		}
		name := fold(item)
		rest, folded := text, lower
		for len(rest) > 0 {
			idx := strings.Index(folded, name)
			if idx == -1 {
				break
			}
			if idx+len(item) > len(rest) {
				break
			}
			if strings.HasPrefix(rest[idx:], item) {
				log.Debugf("'%s' is found in: %s", item, rest)
			} else {
				start := idx
				if start > 25 {
					start = idx - 25
				}
				end := idx + len(item) + 35
				if end > len(rest) {
					end = len(rest)
				}
				excerpt := rest[start:end]
				excerpt = strings.ReplaceAll(excerpt, "\n", " ")
				if len(excerpt) > configMismatchExcerptLen {
					excerpt = excerpt[:configMismatchExcerptLen-3] + "..."
				}
				lineInfo := ""
				if entryLine > 0 {
					lineInfo = fmt.Sprintf("entry at L%d ", entryLine)
				}
				errs = append(errs, fmt.Sprintf("%s(%s): should use %q in msgid: %q",
					lineInfo, fieldName, item, excerpt))
			}
			rest = rest[idx+len(item):]
			folded = fold(rest)
		}
		if !standalone {
			// Legacy POT checks resume the next search after the last match.
			text, lower = rest, folded
		}
	}
	return errs
}

type potAssessment struct {
	project    []headerIssue
	mismatches []string
	err        error
}

func (a potAssessment) status() CheckResult {
	if a.err != nil {
		return CheckError
	}
	if len(a.project)+len(a.mismatches) > 0 {
		return CheckFailed
	}
	return CheckPassed
}

// Standalone Git templates need only a project declaration. The caller
// supplies documentation from the same checkout or immutable Git tree.
func assessGitPot(path, revision string, data []byte, configs []string, docErr error) potAssessment {
	extracted, err := extractPoEvidence(path, revision, data, true)
	_, project := checkGitDeclarations(extracted.Original, true)
	if len(configs) == 0 && docErr == nil {
		docErr = errors.New("no Git config variables were scanned for checking POT msgid")
	}
	a := potAssessment{project: project, err: errors.Join(err, docErr)}
	if err != nil {
		currentPOFile().executionError("extraction")
	}
	if docErr != nil {
		currentPOFile().executionError("Documentation/config")
		return a
	}
	for _, e := range extracted.Original {
		if e.Obsolete || e.DecodeErr != nil || e.Header != nil {
			continue
		}
		for _, f := range e.Fields {
			var name string
			switch f.Kind {
			case poLineMsgid:
				name = "msgid"
			case poLineMsgidPlural:
				name = "msgid_plural"
			default:
				continue
			}
			a.mismatches = append(a.mismatches, configMismatches(f.Value, configs, f.FirstLine, name, true)...)
		}
	}
	return a
}

func checkStandalonePot(path string) CheckResult {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Error(diagnosticLine(err.Error()))
		return currentPOFile().executionError("input")
	}
	configs, err := getConfigsFromManpage(filepath.Join(filepath.Dir(path), "..", "Documentation", "config"), false)
	return assessGitPot(path, "", data, configs, err).report("[" + path + "]")
}

func (a potAssessment) report(prompt string) CheckResult {
	var headers FormatFindings
	for _, issue := range a.project {
		headers.Add(FormatFinding{FormatFindingKey: FormatFindingKey{
			Rule: issue.rule, Reason: issue.message, FirstLine: issue.first,
		}, Level: issue.level, Sources: []string{"Git"}})
	}
	currentPOFile().countFindings("header", headers)
	currentPOFile().count("config", "camel-case", log.ErrorLevel, len(a.mismatches))
	poAssessment{findings: headers}.reportFindings(prompt, "PO header")
	prompt = diagnosticLine(prompt)
	if a.err != nil {
		executionLog().Errorf("%s %s", prompt, diagnosticLine(a.err.Error()))
	}
	if a.err == nil || len(a.mismatches) > 0 {
		ReportSection("CamelCase config variables", len(a.mismatches) == 0, log.InfoLevel, prompt, a.mismatches...)
	}
	return a.status()
}

// checkMissMatchedConfigVariableInPotFile checks CamelCase config variables using the parsed POT (po).
func checkMissMatchedConfigVariableInPotFile(po *GettextPO, potFile string) (CheckResult, error) {
	prompt := diagnosticLine(catalogPrompt(potFile, ""))
	if !filepath.IsAbs(potFile) {
		absPotFile, err := filepath.Abs(potFile)
		if err != nil {
			return CheckError, fmt.Errorf("fail to get absolute path of %q: %w", potFile, err)
		}
		potFile = absPotFile
	}
	configsDir := filepath.Join(filepath.Dir(filepath.Dir(potFile)), "Documentation", "config")
	configs, err := getConfigsFromManpage(configsDir, false)
	if err != nil {
		return CheckError, err
	}
	if len(configs) == 0 {
		return CheckError, fmt.Errorf("no Git config variables were scanned for checking POT msgid")
	}

	var errs []string
	for _, e := range po.Entries {
		errs = append(errs, collectConfigMismatchErrs(e.MsgID, configs, e.EntryLocation, "msgid")...)
		if e.MsgIDPlural != "" {
			errs = append(errs, collectConfigMismatchErrs(e.MsgIDPlural, configs, e.EntryLocation, "msgid_plural")...)
		}
	}

	if len(errs) > 0 {
		currentPOFile().count("config", "camel-case", log.ErrorLevel, len(errs))
		ReportSection("CamelCase config variables", false, log.InfoLevel, prompt, errs...)
		return CheckFailed, fmt.Errorf("%d entries checked, %d config variables, %d mismatched",
			len(po.Entries), len(configs), len(errs))
	}
	msg := fmt.Sprintf("checked %d entries against %d config variables", len(po.Entries), len(configs))
	ReportSection("CamelCase config variables", true, log.InfoLevel, prompt, msg)
	return CheckPassed, nil
}
