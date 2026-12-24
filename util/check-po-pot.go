package util

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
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

func (out diagnosticOutput) reportComparison(prompt string, level log.Level, message, fix string) {
	out.reportDiagnostics("Translation comparison", level, reportFiltered, prompt,
		[]diagnostic{{Message: message}}, diagnosticDetail{"Fix", []string{fix}})
}

func reportComparisonFailure(commit, poFile, message, fix string) CheckResult {
	reportSkippedComparison(commit, poFile, log.ErrorLevel, message, fix)
	return CheckError
}

func reportSkippedComparison(commit, poFile string, level log.Level, message, fix string) {
	if level == log.WarnLevel {
		currentPOFile().count("translation", "template", level, 1)
	}
	if commit != "" && commit != "HEAD" {
		poFile += "@" + AbbrevCommit(commit)
	}
	prompt := diagnosticLine("[" + poFile + "]")
	out := reportOutput()
	if level == log.ErrorLevel {
		out = outputFor(CheckError)
	}
	out.reportComparison(prompt, level, message, fix)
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
	return (&checkSession{load: load}).checkWithPotBlob(commit, projectName, poFile, "")
}

func (s *checkSession) checkWithPotBlob(commit, projectName, poFile, oid string) CheckResult {
	projectName = s.policy.effectiveProject(projectName)
	cfg := s.project(projectName, poFile)
	if cfg.GetEffectiveAction() == DefaultPotActionNo {
		if f := currentPOFile(); f != nil {
			f.comparison = nil
		}
		return CheckPassed
	}
	potJ, err := s.load(cfg, projectName, poFile)
	if err != nil {
		currentPOFile().executionError("template")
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
			blobOID:  oid,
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
		prompt = diagnosticLine(catalogPrompt(poFile, ""))
	}

	poData, err := os.ReadFile(fileToCheck)
	if err != nil {
		currentPOFile().executionError("input")
		return reportComparisonFailure(commit, poFile, fmt.Sprintf("failed to read PO file: %v", err),
			"Check the PO path and read permissions.")
	}
	poJ, err := LoadFileToGettextJSON(poData, fileToCheck)
	if err != nil {
		currentPOFile().executionError("parser")
		return reportComparisonFailure(commit, poFile, fmt.Sprintf("failed to parse PO file: %v", err),
			"Correct the PO syntax and retry the comparison.")
	}

	result := compareLocalEntries(commit, projectName, poFile, prompt, cfg, potJ, poJ)
	key := catalogRevision{commit, poFile}
	if commit == "HEAD" {
		key.revision = ""
	}
	if len(s.unicodePending[key]) != 0 {
		// A local template may lack a unique identity. In that case the
		// normal drain reports the static findings without a source match.
		if idx, err := indexMessages(potJ.Entries); err == nil {
			result = result.Merge(s.finishUnicode(key, &templateSnapshot{messages: idx}, nil, nil))
		}
	}
	return result
}

func compareLocalEntries(commit, projectName, poFile, prompt string, cfg *ProjectPotConfig, potJ, poJ *GettextJSON) CheckResult {
	msgs, unfinishedOK := checkUnfinishedPoFile(potJ, poJ, cfg, poFile, prompt)
	level := log.WarnLevel
	if !unfinishedOK {
		level = log.ErrorLevel
	}
	currentPOFile().count("translation", "completeness", level, len(msgs))
	reportDiagnostics("Incomplete translations found", level, reportAlways, prompt, msgs)

	// A working-copy argument is relative to the caller's current directory.
	// A historical path already names the file relative to the repository.
	orderPath := poFile
	if commit == "" || commit == "HEAD" {
		if abs, err := filepath.Abs(poFile); err == nil {
			if rel, err := GetRepoRelPath(abs); err == nil {
				orderPath = rel
			}
		}
	}
	orderMsgs, orderOK := checkPoEntryOrder(potJ, poJ, projectName, orderPath, prompt)
	currentPOFile().count("translation", "order", log.ErrorLevel, len(orderMsgs))
	reportDiagnostics("Entry order mismatch", log.ErrorLevel, reportAlways, prompt, orderMsgs)
	if !unfinishedOK || !orderOK {
		return CheckFailed
	}
	return CheckPassed
}

// CheckUnfinishedPoFiles resolves the template independently for each project.
func CheckUnfinishedPoFiles(commit string, poFiles []string) CheckResult {
	return (&checkSession{}).checkUnfinishedBlobs(commit, poFiles, nil)
}

func (s *checkSession) checkUnfinishedBlobs(commit string, poFiles []string, blobs map[string]string) CheckResult {
	option := strings.ToLower(flag.GetPotFileRaw())
	disabled := option == "no" || option == "false"
	var local *localRangeTemplate
	if s.git != nil {
		disabled = s.git.GetEffectiveAction() == DefaultPotActionNo
		if disabled && len(poFiles) > 0 {
			log.Info("POT comparison and dependent checks disabled by --pot-file=no")
		}
	} else if !disabled && len(s.regressions) != 0 && len(poFiles) != 0 {
		// All final Git catalogs are siblings under po/. Share the exact
		// same local build or download for static and historical checks.
		local = s.loadLocalRangeTemplate(poFiles[0])
	} else if !disabled {
		s.load = templateLoader(loadTemplate).cached()
	}
	result := CheckPassed
	for _, file := range poFiles {
		status, checked := s.checked[catalogRevision{commit, file}]
		result = result.Merge(status.result)
		header := !checked && s.checkInheritedHeader(commit, file)
		independent := s.formatsEnabled() || header
		if disabled && (checked || (s.git == nil && !independent)) {
			continue
		}
		data, err := readCatalogBlob(file, commit, blobs[file])
		if s.git != nil {
			if err != nil {
				result = reportComparisonFailure(commit, file, err.Error(), "Check the PO revision.")
				continue
			}
			result = result.Merge(s.compareGitCatalog(commit, file, data))
			continue
		}
		if err == nil && !checked && independent {
			status = s.checkInherited(commit, file, data, header)
			result = result.Merge(status.result)
			if disabled {
				continue
			}
		}
		if local != nil && err == nil {
			result = result.Merge(local.check(s, commit, file, data, status.syntax))
			continue
		}
		var po *GettextPO
		if err == nil {
			po, err = ParsePoEntries(data)
			if err != nil && s.formatsEnabled() && status.syntax == CheckFailed {
				continue
			}
		}
		if err != nil {
			result = reportComparisonFailure(commit, file, fmt.Sprintf("cannot read project: %v", err),
				"Check that the PO file is accessible and its project header is readable.")
			continue
		}
		project := s.policy.effectiveProject(po.GetProject())
		result = result.Merge(s.checkWithPotBlob(commit, project, file, blobs[file]))
	}
	return result
}

type localRangeTemplate struct {
	cfg      *ProjectPotConfig
	pot      *GettextJSON
	snapshot *templateSnapshot
	err      error
}

func (s *checkSession) loadLocalRangeTemplate(file string) *localRangeTemplate {
	t := &localRangeTemplate{cfg: s.project("Git", file)}
	data, path, err := readTemplate(t.cfg, "Git", file)
	if err != nil || path == "" {
		t.err = err
		return t
	}
	t.pot, t.err = parseLocalTemplate(data, path)
	if t.err != nil {
		return t
	}
	idx, err := indexMessages(t.pot.Entries)
	if err != nil {
		t.err = fmt.Errorf("invalid POT %s: %w", path, err)
		return t
	}
	var entries []decodedPoEntry
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		entries, _ = decodePoCatalog(path, "", data)
	}
	t.snapshot = newTemplateSnapshot(idx, entries, data, path)
	return t
}

func (t *localRangeTemplate) check(s *checkSession, commit, file string, data []byte, syntax CheckResult) CheckResult {
	if t.err != nil {
		return reportComparisonFailure(commit, file, t.err.Error(), templateFix(t.cfg))
	}
	if t.pot == nil {
		reportSkippedComparison(commit, file, log.WarnLevel, "No POT file found for project Git.",
			"Provide a matching template with --pot-file=<path>.")
		return CheckPassed
	}
	po, _, err := extractGitCatalog(data, syntax)
	if err != nil {
		if syntax != CheckPassed {
			return syntax
		}
		return reportComparisonFailure(commit, file, err.Error(), "Check gettext and git-po-helper compatibility.")
	}
	prompt := diagnosticLine(fmt.Sprintf("[%s@%s]", filepath.Base(file), AbbrevCommit(commit)))
	result := compareLocalEntries(commit, "Git", file, prompt, t.cfg, t.pot, GettextJSONFromGettextPO(po))
	task := s.regressions[file]
	if task == nil {
		return result.Merge(s.finishUnicode(catalogRevision{commit, file}, t.snapshot, nil, nil))
	}
	idx, err := indexMessages(po.Entries)
	if err != nil {
		reportOutput().reportComparison(prompt, log.ErrorLevel, err.Error(), "Remove duplicate messages.")
		return result.Merge(CheckFailed)
	}
	entries, err := extractPoForChecks(file, commit, data)
	if err != nil && !(syntax == CheckFailed && errors.Is(err, errPoContent)) {
		(poAssessment{extractionErr: err}).reportCompatibility(prompt)
		result = CheckError
	}
	log.Debugf("%s POT %s SHA-256 %x", prompt, diagnosticLine(t.snapshot.source), t.snapshot.digest)
	result = result.Merge(task.compareWithSession(t.snapshot, idx, entries.Original, s))
	return result
}

func (s *checkSession) formatsEnabled() bool {
	return s.invocation != nil && !s.invocation.NoGoFormatCheck
}

func (s *checkSession) checkInheritedHeader(commit, file string) bool {
	if s.policy == genericProject || !catalogPath(file) {
		return false
	}
	// A merge may inherit a different blob without a recorded change.
	if oid := s.modeOnly[file]; oid != "" {
		tip, err := exec.Command("git", "rev-parse", "--verify", commit+":"+file).Output()
		return err != nil || strings.TrimSpace(string(tip)) != oid
	}
	return true
}

func (s *checkSession) checkInherited(commit, file string, data []byte, header bool) catalogStatus {
	cmd := poCheckCommand("msgfmt", "-")
	cmd.Stdin = bytes.NewReader(data)
	native := collectMsgfmt(cmd)
	a := poAssessment{native: native, status: native.status}
	if s.formatsEnabled() {
		locale := strings.TrimSuffix(filepath.Base(file), ".po")
		a = s.assessFormats(native, &FileRevision{File: file, Revision: commit}, locale, data)
	}
	if header {
		a.checkGitHeader(file, commit, data, s.now)
		a.status = a.status.Merge(s.checkUnicode(catalogRevision{commit, file}, data, a.entries))
	}
	key := catalogRevision{commit, file}
	s.reportFormats(key, diagnosticLine(fmt.Sprintf("[%s@%s]", file, AbbrevCommit(commit))), a)
	if s.checked == nil {
		s.checked = make(map[catalogRevision]catalogStatus)
	}
	status := catalogStatus{syntax: native.status, result: a.status}
	if header {
		status.pendingDate = creationDate(a.entries)
	}
	s.checked[key] = status
	return s.checked[key]
}

func readCatalogBlob(poFile, commit, oid string) ([]byte, error) {
	fileToRead := poFile
	if commit != "" && commit != "HEAD" {
		tmpFile := FileRevision{Revision: commit, File: poFile, blobOID: oid}
		defer tmpFile.Cleanup()
		path, err := tmpFile.GetFile()
		if err != nil {
			return nil, err
		}
		fileToRead = path
	}
	return os.ReadFile(fileToRead)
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
	data, path, err := readTemplate(cfg, projectName, poFile)
	if err != nil || path == "" {
		return nil, err
	}
	return parseLocalTemplate(data, path)
}

func parseLocalTemplate(data []byte, path string) (*GettextJSON, error) {
	pot, err := loadRequiredTemplate(data, path)
	if err != nil {
		return nil, fmt.Errorf("failed to parse POT file %s: %w", path, err)
	}
	if len(pot.Entries) == 0 && pot.HeaderMeta == "" {
		return nil, fmt.Errorf("no catalog data in POT file: %s", path)
	}
	return pot, nil
}

func readTemplate(cfg *ProjectPotConfig, projectName, poFile string) ([]byte, string, error) {
	path, err := cfg.AcquirePotFile(projectName, poFile)
	if err != nil || path == "" {
		return nil, "", err
	}
	if cfg.GetEffectiveAction() == DefaultPotActionDownload {
		defer os.Remove(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read POT file: %w", err)
	}
	return data, path, nil
}

func translationExamples(entries []GettextEntry, prompt string) diagnosticDetail {
	lines := []string{""}
	for i, e := range entries {
		if i >= maxSamples && !log.IsLevelEnabled(log.DebugLevel) {
			lines = append(lines, "> ...")
			break
		}
		prefix := ""
		if prompt != "" {
			prefix = promptAtLine(prompt, e.EntryLocation) + " "
		}
		// Truncating first can hide the @ that identifies URL credentials.
		lines = append(lines, "> "+prefix+truncateMsgid(diagnosticLine(e.MsgID), maxMsgidSampleLen))
	}
	return diagnosticDetail{"Examples", lines}
}

func missingTranslationAdvice(cfg *ProjectPotConfig, path string) []diagnosticDetail {
	var advice []diagnosticDetail
	if cfg.GetEffectiveAction() == DefaultPotActionDownload {
		url := cfg.DownloadURL
		if url == "" {
			url = PotFileURL
		}
		advice = append(advice, diagnosticDetail{"Template", []string{url}},
			diagnosticDetail{"Note", []string{"Sync your branch with upstream before updating."}})
	}
	args := shellPath(path)
	check := "git-po-helper check-po "
	if cfg.trustedDownload && cfg.GetEffectiveAction() == DefaultPotActionUseIfExist && cfg.GetActualPotFile() != "" {
		check += "--policy=git-l10n "
		args = "--pot-file=" + shellPath(cfg.GetActualPotFile()) + " " + args
	} else if option := flag.GetPotFileRaw(); flag.IsPotFileSet() && option != "" {
		args = "--pot-file=" + shellPath(option) + " " + args
	}
	if strings.Contains(args, "<path>") {
		return append(advice, diagnosticDetail{"Fix", []string{
			"Update the PO file against this template, translate the new entries and check again.",
		}})
	}
	return append(advice, diagnosticDetail{"Fix", []string{
		"Update the working copy, translate the new entries and check again.",
		"git-po-helper update " + args,
		check + args,
	}})
}

func checkUnfinishedPoFile(potJ, poJ *GettextJSON, cfg *ProjectPotConfig, path, prompt string) ([]diagnostic, bool) {
	_, unused, missing := CompareGettextEntriesWithDeleted(potJ, poJ, true)
	potKeys := make(map[string]bool)
	for _, e := range filterObsolete(potJ.Entries) {
		potKeys[entryKey(e)] = true
	}
	fuzzy, untranslated, _ := GetEntriesByState(poJ, potKeys)
	return translationFindings(missing, unused, fuzzy, untranslated, cfg, path, prompt)
}

func translationFindings(missing, unused, fuzzy, untranslated []GettextEntry, cfg *ProjectPotConfig, path, prompt string) ([]diagnostic, bool) {
	if f := currentPOFile(); f != nil {
		f.comparison = &poComparison{len(missing), len(unused)}
	}
	var findings []diagnostic
	add := func(entries []GettextEntry, message, location string, advice ...diagnosticDetail) {
		if len(entries) > 0 {
			findings = append(findings, diagnostic{
				Message: fmt.Sprintf("%d %s", len(entries), message),
				Details: append([]diagnosticDetail{translationExamples(entries, location)}, advice...),
			})
		}
	}
	if len(missing) > 0 {
		template := "[POT]"
		if cfg.GetEffectiveAction() == DefaultPotActionUseIfExist && cfg.GetActualPotFile() != "" {
			path := cfg.GetActualPotFile()
			if cwd, err := os.Getwd(); err == nil && filepath.IsAbs(path) {
				if rel, err := filepath.Rel(cwd, path); err == nil && filepath.IsLocal(rel) {
					path = rel
				}
			}
			template = catalogPrompt(path, "")
		}
		add(missing, "new string(s) in POT file, but not in your PO file", template, missingTranslationAdvice(cfg, path)...)
	}
	add(fuzzy, "fuzzy string(s) in your PO file", prompt,
		diagnosticDetail{"Fix", []string{"Review each translation before removing its fuzzy flag."}})
	add(untranslated, "untranslated string(s) in your PO file", prompt,
		diagnosticDetail{"Fix", []string{"Translate the empty entries."}})
	// Active entries absent from the template are distinct from #~ entries.
	add(unused, "obsolete string(s) in your PO file, which must be removed", prompt,
		diagnosticDetail{"Fix", []string{"Confirm these entries are absent from the template before removing them."}})
	return findings, len(missing) == 0 && len(unused) == 0
}

// Make expands PO_FILE again after shell quoting. Only interpolate plain paths.
var gitPOPath = regexp.MustCompile(`^po/[a-zA-Z0-9_][a-zA-Z0-9_.@-]*\.po$`)

func entryOrderFix(project, path string) diagnosticDetail {
	if !strings.EqualFold(project, "Git") {
		return diagnosticDetail{"Fix", []string{"Reorder the PO entries to match your project's POT template."}}
	}
	path = filepath.ToSlash(filepath.Clean(path))
	steps := []string{"From the Git project root, run:"}
	if !gitPOPath.MatchString(path) {
		steps[0] = "From the Git project root, replace XX with the locale in this example:"
		path = "po/XX.po"
	}
	return diagnosticDetail{"Fix", append(steps, "make po-update PO_FILE="+path)}
}

// checkPoEntryOrder checks that entries present in both POT and PO appear in the
// same relative order. Entries only in POT or only in PO are ignored. Obsolete
// (#~) entries are skipped.
func checkPoEntryOrder(potJ, poJ *GettextJSON, project, path, prompt string) ([]diagnostic, bool) {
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

	var matches []orderMatch
	for i, e := range poEntries {
		if pos, ok := potIndex[entryKey(e)]; ok {
			matches = append(matches, orderMatch{po: i, pot: pos})
		}
	}

	return orderFindings(orderMoves(poEntries, matches), project, path, prompt)
}

type orderMatch struct {
	po, pot int
}

// Entries left in place must form a nondecreasing sequence of POT positions.
// Keep a longest such subsequence and report its complement in PO order.
// Equal positions preserve the generic check's treatment of duplicate keys.
func orderMoves(entries []GettextEntry, matches []orderMatch) []GettextEntry {
	if sort.SliceIsSorted(matches, func(i, j int) bool { return matches[i].pot < matches[j].pot }) {
		return nil
	}
	// tails[k] ends a subsequence of length k+1 at the smallest POT position
	// seen so far. Preserve predecessors when replacing a tail.
	var tails []int
	prev := make([]int, len(matches))
	for i, m := range matches {
		k := sort.Search(len(tails), func(j int) bool { return matches[tails[j]].pot > m.pot })
		prev[i] = -1
		if k > 0 {
			prev[i] = tails[k-1]
		}
		if k == len(tails) {
			tails = append(tails, i)
		} else {
			tails[k] = i
		}
	}
	moves := make([]GettextEntry, 0, len(matches)-len(tails))
	keep := tails[len(tails)-1]
	for i := len(matches) - 1; i >= 0; i-- {
		if i == keep {
			keep = prev[i]
		} else {
			moves = append(moves, entries[matches[i].po])
		}
	}
	slices.Reverse(moves)
	return moves
}

func orderFindings(outOfOrder []GettextEntry, project, path, prompt string) ([]diagnostic, bool) {
	if len(outOfOrder) == 0 {
		return nil, true
	}

	noun := "entries"
	if len(outOfOrder) == 1 {
		noun = "entry"
	}
	return []diagnostic{{
		Message: fmt.Sprintf("%d %s out of order compared to the POT file", len(outOfOrder), noun),
		Details: []diagnosticDetail{
			translationExamples(outOfOrder, prompt),
			{"Count", []string{"Minimum number of shared entries to move to match the POT order."}},
			{"Reason", []string{"Matching the template order reduces unrelated changes in translation diffs."}},
			entryOrderFix(project, path),
			{"Note", []string{"Review the changes before committing."}},
		},
	}}, false
}
