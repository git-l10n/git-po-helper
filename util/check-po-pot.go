package util

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

var (
	PotFileURL = "https://github.com/git-l10n/pot-changes/raw/pot/master/po/git.pot"
)

func templateFix(cfg *ProjectPotConfig) string {
	switch cfg.GetEffectiveAction() {
	case DefaultPotActionBuild:
		return "Check the template build command and the POT file it generates."
	case DefaultPotActionDownload:
		return "Check the template URL, network access and downloaded POT content."
	default:
		return "Check the POT path, read permissions and template syntax."
	}
}

func reportComparison(prompt string, level log.Level, message, fix string) {
	reportDiagnostics("Translation comparison", level, reportFiltered, prompt,
		[]diagnostic{{Message: message}}, diagnosticDetail{"Fix", []string{fix}})
}

func reportComparisonFailure(commit, poFile, message, fix string) CheckResult {
	reportSkippedComparison(commit, poFile, log.ErrorLevel, message, fix)
	return CheckError
}

func reportSkippedComparison(commit, poFile string, level log.Level, message, fix string) {
	if commit != "" && commit != "HEAD" {
		poFile += "@" + AbbrevCommit(commit)
	}
	prompt := diagnosticLine("[" + poFile + "]")
	reportComparison(prompt, level, message, fix)
	ReportDiagnostic("", log.InfoLevel, prompt, "Skipping translation completeness and entry order checks.")
}

// CheckWithPotFile checks a single po file for incomplete translations and
// entry order consistency against the POT template.
// When commit is "HEAD" or empty, uses the file from disk; otherwise checkouts
// the file from the given commit. projectName is from Project-Id-Version meta.
func CheckWithPotFile(commit, projectName, poFile string) CheckResult {
	return templateLoader(loadTemplate).checkWithPotFile(commit, projectName, poFile)
}

// A nil template without an error means an optional template is absent.
type templateLoader func(*ProjectPotConfig, string, string) (*GettextJSON, error)

type templateKey struct {
	action                           DefaultPotAction
	project, dir, command, pathOrURL string
	explicit                         bool
}

// Each PO supplies a fresh config. Resolve the key before acquisition
// writes the actual path (possibly a short-lived download) into it.
func (c *ProjectPotConfig) templateKey() (templateKey, error) {
	key := templateKey{action: c.GetEffectiveAction()}
	switch key.action {
	case DefaultPotActionBuild:
		key.project, key.dir, key.pathOrURL = c.ProjectName, c.buildDir, c.potFilename
		key.command = strings.Join(c.BuildCmd, "\x00")
	case DefaultPotActionDownload:
		key.pathOrURL = c.DownloadURL
	case DefaultPotActionUseIfExist:
		key.pathOrURL = c.potFilename
		if path := c.GetActualPotFile(); path != "" {
			abs, err := filepath.Abs(path)
			if err != nil {
				return key, err
			}
			key.explicit, key.pathOrURL = true, abs
		}
	}
	return key, nil
}

// Cache validated catalogs for one sequential batch. Comparison treats
// them as read-only, so a PO failure does not invalidate its template.
func (load templateLoader) cached() templateLoader {
	catalogs := make(map[templateKey]*GettextJSON)
	return func(cfg *ProjectPotConfig, project, file string) (*GettextJSON, error) {
		key, err := cfg.templateKey()
		if err != nil {
			return nil, err
		}
		if pot := catalogs[key]; pot != nil {
			return pot, nil
		}
		pot, err := load(cfg, project, file)
		if err == nil && pot != nil {
			catalogs[key] = pot
		}
		return pot, err
	}
}

func (load templateLoader) checkWithPotFile(commit, projectName, poFile string) CheckResult {
	cfg := GetProjectPotConfig(projectName, poFile)
	if cfg.GetEffectiveAction() == DefaultPotActionNo {
		return CheckPassed
	}
	potJ, err := load(cfg, projectName, poFile)
	if err != nil {
		return reportComparisonFailure(commit, poFile, err.Error(), templateFix(cfg))
	}
	if potJ == nil {
		reportSkippedComparison(commit, poFile, log.WarnLevel,
			fmt.Sprintf("No POT file found for project %s.", projectName),
			"Provide a matching template with --pot-file=<path>.")
		return CheckPassed
	}

	prompt := ""
	fileToCheck := poFile
	locale := strings.TrimSuffix(filepath.Base(poFile), ".po")

	if commit != "" && commit != "HEAD" {
		tmpFile := FileRevision{
			Revision: commit,
			File:     poFile,
		}
		defer tmpFile.Cleanup()
		path, err := tmpFile.GetFile()
		const fix = "Check the revision and verify that it contains the PO file."
		if err != nil {
			return reportComparisonFailure(commit, poFile, fmt.Sprintf("failed to check out PO file: %v", err), fix)
		}
		if path == "" {
			return reportComparisonFailure(commit, poFile, "failed to check out PO file: empty path", fix)
		}
		fileToCheck = path
		prompt = fmt.Sprintf("[%s@%s]", locale+".po", AbbrevCommit(commit))
	} else {
		prompt = fmt.Sprintf("[%s]", filepath.Base(poFile))
	}

	poData, err := os.ReadFile(fileToCheck)
	if err != nil {
		return reportComparisonFailure(commit, poFile, fmt.Sprintf("failed to read PO file: %v", err),
			"Check the PO path and read permissions.")
	}
	poJ, err := LoadFileToGettextJSON(poData, fileToCheck)
	if err != nil {
		return reportComparisonFailure(commit, poFile, fmt.Sprintf("failed to parse PO file: %v", err),
			"Correct the PO syntax and retry the comparison.")
	}

	msgs, unfinishedOK := checkUnfinishedPoFile(potJ, poJ, projectName, poFile)
	ReportSection("Incomplete translations found", unfinishedOK, log.WarnLevel, prompt, msgs...)

	orderMsgs, orderOK := checkPoEntryOrder(potJ, poJ)
	ReportSection("Entry order mismatch", orderOK, log.WarnLevel, prompt, orderMsgs...)
	if !unfinishedOK || !orderOK {
		return CheckFailed
	}
	return CheckPassed
}

// CheckUnfinishedPoFiles resolves the template independently for each project.
func CheckUnfinishedPoFiles(commit string, poFiles []string) CheckResult {
	switch strings.ToLower(flag.GetPotFileRaw()) {
	case "no", "false":
		return CheckPassed
	}
	result := CheckPassed
	load := templateLoader(loadTemplate).cached()
	for _, poFile := range poFiles {
		projectName, err := getProjectNameFromPoFile(poFile, commit)
		if err != nil {
			result = reportComparisonFailure(commit, poFile, fmt.Sprintf("cannot read project: %v", err),
				"Check that the PO file is accessible and its project header is readable.")
			continue
		}
		result = result.Merge(load.checkWithPotFile(commit, projectName, poFile))
	}
	return result
}

// getProjectNameFromPoFile reads Project-Id-Version from a PO file.
func getProjectNameFromPoFile(poFile, commit string) (string, error) {
	fileToRead := poFile
	if commit != "" && commit != "HEAD" {
		tmpFile := FileRevision{Revision: commit, File: poFile}
		defer tmpFile.Cleanup()
		path, err := tmpFile.GetFile()
		if err != nil {
			return "", err
		}
		fileToRead = path
	}
	data, err := os.ReadFile(fileToRead)
	if err != nil {
		return "", err
	}
	po, err := ParsePoEntries(data)
	if err != nil {
		return "", err
	}
	return po.GetProject(), nil
}

const maxMsgidSampleLen = 30
const maxSamples = 3

func truncateMsgid(msgid string, maxLen int) string {
	// Sanitize: replace newlines and tabs so output is one line
	s := strings.ReplaceAll(msgid, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// A partial parse would make translations look obsolete or hide missing entries.
func loadRequiredTemplate(data []byte, path string) (*GettextJSON, error) {
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return ParseGettextJSONBytesForCompare(data, path)
	}
	po, err := parsePotEntries(data)
	if err != nil {
		return nil, fmt.Errorf("parse POT %s: %w", path, err)
	}
	return GettextJSONFromGettextPO(po), nil
}

func parsePotEntries(data []byte) (*GettextPO, error) {
	return parsePoEntries(data, true)
}

// loadTemplate owns the download. Only the validated, read-only catalog
// is needed after parsing, even when checking multiple translations.
func loadTemplate(cfg *ProjectPotConfig, projectName, poFile string) (*GettextJSON, error) {
	path, err := cfg.AcquirePotFile(projectName, poFile)
	if err != nil || path == "" {
		return nil, err
	}
	if cfg.GetEffectiveAction() == DefaultPotActionDownload {
		defer os.Remove(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read POT file: %w", err)
	}
	pot, err := loadRequiredTemplate(data, path)
	if err != nil {
		return nil, fmt.Errorf("failed to parse POT file %s: %w", path, err)
	}
	if len(pot.Entries) == 0 && pot.HeaderMeta == "" {
		return nil, fmt.Errorf("no catalog data in POT file: %s", path)
	}
	return pot, nil
}

func checkUnfinishedPoFile(potJ, poJ *GettextJSON, projectName, poFilePath string) ([]string, bool) {
	var errs []string
	ok := true

	// POT=old, PO=new: Deleted=Missing (in POT not in PO), Added=Unused (in PO not in POT)
	_, unusedEntries, missingEntries := CompareGettextEntriesWithDeleted(potJ, poJ, true)

	potKeys := make(map[string]bool)
	for _, e := range filterObsolete(potJ.Entries) {
		potKeys[entryKey(e)] = true
	}

	fuzzyEntries, untranslatedEntries, _ := GetEntriesByState(poJ, potKeys)
	// Obsolete (#~) entries are checked by checkPoNoObsoleteEntries in check-po.go.

	appendSamples := func(entries []GettextEntry, prefix string, addErr func(string)) {
		for i, e := range entries {
			if i >= maxSamples {
				addErr("  > ...")
				break
			}
			sample := truncateMsgid(e.MsgID, maxMsgidSampleLen)
			addErr("  > " + prefix + sample)
		}
	}

	addErr := func(s string) { errs = append(errs, s) }

	if len(missingEntries) > 0 {
		ok = false
		errs = append(errs, fmt.Sprintf("%d new string(s) in POT file, but not in your PO file", len(missingEntries)))
		errs = append(errs, "")
		appendSamples(missingEntries, "POT file:", addErr)
		errs = append(errs, "")
	}
	if len(fuzzyEntries) > 0 {
		errs = append(errs, fmt.Sprintf("%d fuzzy string(s) in your PO file", len(fuzzyEntries)))
		errs = append(errs, "")
		appendSamples(fuzzyEntries, "PO file:", addErr)
		errs = append(errs, "")
	}
	if len(untranslatedEntries) > 0 {
		errs = append(errs, fmt.Sprintf("%d untranslated string(s) in your PO file", len(untranslatedEntries)))
		errs = append(errs, "")
		appendSamples(untranslatedEntries, "PO file:", addErr)
		errs = append(errs, "")
	}
	// unusedEntries: non-obsolete entries in PO that are not in POT (custom/unused).
	// #~ obsolete entries are checked by checkPoNoObsoleteEntries.
	if len(unusedEntries) > 0 {
		ok = false
		errs = append(errs, fmt.Sprintf("%d obsolete string(s) in your PO file, which must be removed", len(unusedEntries)))
		errs = append(errs, "")
		appendSamples(unusedEntries, "PO file:", addErr)
		errs = append(errs, "")
	}

	if len(missingEntries) > 0 {
		cfg := GetProjectPotConfig(projectName, poFilePath)
		action := cfg.GetEffectiveAction()
		downloadURL := PotFileURL
		if cfg.DownloadURL != "" {
			downloadURL = cfg.DownloadURL
		}
		switch action {
		case DefaultPotActionUseIfExist:
			fallthrough
		case DefaultPotActionBuild:
			errs = append(errs,
				"Please run \"git-po-helper update PO-FILE\" to update your po file,",
				"and translate the new strings in it.",
				"")

		case DefaultPotActionDownload:
			fallthrough
		default:
			errs = append(errs,
				fmt.Sprintf(
					"You can download the latest POT file from:\n\n\t%s\n",
					diagnosticLine(downloadURL)),
				"Please rebase your branch to the latest upstream branch,",
				"run \"git-po-helper update PO-FILE\" to update your po file,",
				"and translate the new strings in it.",
				"")
		}
	}

	return errs, ok
}

// checkPoEntryOrder checks that entries present in both POT and PO appear in the
// same relative order. Entries only in POT or only in PO are ignored. Obsolete
// (#~) entries are skipped.
func checkPoEntryOrder(potJ, poJ *GettextJSON) ([]string, bool) {
	potEntries := filterObsolete(potJ.Entries)
	poEntries := filterObsolete(poJ.Entries)

	poKeys := make(map[string]bool, len(poEntries))
	for _, e := range poEntries {
		poKeys[entryKey(e)] = true
	}

	potIndex := make(map[string]int)
	for _, e := range potEntries {
		k := entryKey(e)
		if poKeys[k] {
			// First occurrence wins if duplicates exist.
			if _, exists := potIndex[k]; !exists {
				potIndex[k] = len(potIndex)
			}
		}
	}
	if len(potIndex) == 0 {
		return nil, true
	}

	var outOfOrder []GettextEntry
	prev := -1
	for _, e := range poEntries {
		k := entryKey(e)
		idx, ok := potIndex[k]
		if !ok {
			continue
		}
		if idx < prev {
			outOfOrder = append(outOfOrder, e)
			continue
		}
		prev = idx
	}

	if len(outOfOrder) == 0 {
		return nil, true
	}

	var errs []string
	errs = append(errs, fmt.Sprintf("%d entr(ies) out of order compared to the POT file", len(outOfOrder)))
	errs = append(errs, "")
	for i, e := range outOfOrder {
		if i >= maxSamples {
			errs = append(errs, "  > ...")
			break
		}
		errs = append(errs, "  > PO file:"+truncateMsgid(e.MsgID, maxMsgidSampleLen))
	}
	errs = append(errs, "")
	errs = append(errs,
		"Please run \"make po-update PO_FILE=po/XX.po\" in the Git",
		"project to reorder entries to match the POT file.",
		"")
	return errs, false
}
