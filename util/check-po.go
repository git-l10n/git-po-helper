package util

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/git-l10n/git-po-helper/flag"
	log "github.com/sirupsen/logrus"
)

// checkPoMetaEscapeChars reads meta line by line and reports abnormal newline sequences.
// Abnormal: literal "\\n" (backslash+n) in decoded meta, which may indicate double-escape or corruption.
func checkPoMetaEscapeChars(po *GettextPO, entries []decodedPoEntry) []diagnostic {
	var errs []diagnostic
	meta := po.Meta()
	offset := 0
	var offsets []int
	for _, line := range meta {
		if i := strings.Index(line, `\n`); i >= 0 {
			offsets = append(offsets, offset+i)
			errs = append(errs, diagnostic{Message: fmt.Sprintf("header contains literal \\\\n (abnormal; use real newline or proper PO escape): %q", line)})
		}
		offset += len(line) + 1
	}
	if len(errs) == 0 || len(projectHeaders(entries)) != 1 {
		return errs
	}
	// One logical line may span several literals, even inside the escape.
	for _, e := range entries {
		if e.Header == nil || !slices.Equal(e.Header, meta) {
			continue
		}
		e.eachTranslation(func(_ decodedPoField, group []rawPoLine) {
			i := 0
			traceTranslation(group, func(n int, first, _ poPosition, c byte) {
				if i < len(offsets) && n == offsets[i] && c == '\\' {
					errs[i].Line = first.line
					i++
				}
			})
		})
	}
	return errs
}

// GNU gettext encloses filenames containing whitespace in Unicode isolates.
var locationReferencePattern = regexp.MustCompile("\u2068[^\u2069]*\u2069\\S*|\\S+")
var locationLineNumPattern = regexp.MustCompile(`:\d+(?:,\d+)?$`)

// classifyPoLocations returns the filter required by a uniform PO or a
// diagnostic describing the first example of each conflicting format.
func classifyPoLocations(po *GettextPO, prompt string) (string, string) {
	var absent, fileOnly, numbered, empty string
	for i, entry := range po.Entries {
		if entry.Obsolete {
			continue
		}
		msgid := diagnosticLine(entry.MsgID)
		if len(msgid) > 30 {
			msgid = msgid[:27] + "..."
		}
		describe := func(line int) string {
			return fmt.Sprintf("%s entry %d (msgid %q)", promptAtLine(prompt, line), i+1, msgid)
		}
		hasLocation := false
		for j, comment := range entry.Comments {
			comment = strings.TrimSpace(comment)
			if !strings.HasPrefix(comment, "#:") {
				continue
			}
			hasLocation = true
			line := entry.EntryLocation
			if j < len(entry.commentLines) && entry.commentLines[j] > 0 {
				line = entry.commentLines[j]
			}
			description := describe(line)
			refs := locationReferencePattern.FindAllString(comment[2:], -1)
			if len(refs) == 0 && empty == "" {
				empty = description
			}
			for _, ref := range refs {
				if locationLineNumPattern.MatchString(ref) {
					if numbered == "" {
						numbered = fmt.Sprintf("%s: %q", description, ref)
					}
				} else if fileOnly == "" {
					fileOnly = fmt.Sprintf("%s: %q", description, ref)
				}
			}
		}
		if !hasLocation && absent == "" {
			absent = describe(entry.EntryLocation)
		}
	}

	if empty != "" {
		return "", "empty location comment at " + empty
	}
	var formats []string
	if absent != "" {
		formats = append(formats, "no location comment at "+absent)
	}
	if fileOnly != "" {
		formats = append(formats, "file-only location at "+fileOnly)
	}
	if numbered != "" {
		formats = append(formats, "location with line number at "+numbered)
	}
	if len(formats) > 1 {
		return "", "mixed location formats: " + strings.Join(formats, "; ")
	}
	if numbered != "" {
		return "", "location comment contains line number: " + numbered
	}
	if fileOnly != "" {
		return "gettext-no-line-number", ""
	}
	return "gettext-no-location", ""
}

// gettextVersionAtLeast returns true if minVersion >= required (e.g. "0.15" >= "0.15").
// Invalid or empty minVersion is treated as "0" and thus not at least any required.
func gettextVersionAtLeast(minVersion, required string) bool {
	maj, min := parseGettextVersion(minVersion)
	rMaj, rMin := parseGettextVersion(required)
	if maj < rMaj {
		return false
	}
	if maj > rMaj {
		return true
	}
	return min >= rMin
}

func parseGettextVersion(s string) (major, minor int) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0
	}
	parts := strings.SplitN(s, ".", 2)
	major, _ = strconv.Atoi(parts[0])
	if len(parts) > 1 {
		minor, _ = strconv.Atoi(parts[1])
	}
	return major, minor
}

// checkPoCompatibility reports gettext version compatibility issues based on minGettextVersion:
// - 0.15+: msgctxt, previous-msgctxt (#| msgctxt / #| msgid), obsolete msgctxt (#~ msgctxt)
// - 0.16+: obsolete-previous-msgid (#~| msgid), obsolete-previous-msgctxt (#~| msgctxt), obsolete-previous-plural (#~| msgid_plural)
// If minGettextVersion is empty, returns no errors (caller skips the check).
func checkPoCompatibility(po *GettextPO, minGettextVersion string) ([]diagnostic, bool) {
	if minGettextVersion == "" {
		return nil, true
	}
	return checkPoFeatures(po, gettextVersionAtLeast(minGettextVersion, "0.15"),
		gettextVersionAtLeast(minGettextVersion, "0.16"))
}

func checkPoFeatures(po *GettextPO, need015, need016 bool) ([]diagnostic, bool) {
	var errs []diagnostic
	for i, e := range po.Entries {
		msgid := e.MsgID
		if len(msgid) > 30 {
			msgid = msgid[:27] + "..."
		}
		report := func(message string) {
			errs = append(errs, diagnostic{Line: e.EntryLocation, Message: fmt.Sprintf("entry %d (msgid %q): %s", i+1, msgid, message)})
		}

		if !need015 {
			if e.MsgCtxt != nil {
				if e.Obsolete {
					report("#~ msgctxt (obsolete with context) not supported by gettext below 0.15")
				} else {
					report("msgctxt not supported by gettext below 0.15")
				}
				continue
			}
			if !e.IsObsolete() && e.HasPreviousMsgctxt() {
				report("previous msgctxt (#|) not supported by gettext below 0.15")
				continue
			}
		}

		if !need016 {
			if e.IsObsolete() && e.HasPreviousMsgid() {
				report("#~| msgid (obsolete previous) not supported by gettext below 0.16")
				continue
			}
			if e.IsObsolete() && e.HasPreviousMsgctxt() {
				report("#~| msgctxt (obsolete previous) not supported by gettext below 0.16")
				continue
			}
			if e.IsObsolete() && e.HasPreviousMsgidPlural() {
				report("#~| msgid_plural (obsolete previous) not supported by gettext below 0.16")
				continue
			}
		}
	}
	if len(errs) > 0 {
		return errs, false
	}
	return nil, true
}

func obsoleteEntries(po *GettextPO) []GettextEntry {
	var entries []GettextEntry
	for _, e := range po.Entries {
		if e.Obsolete {
			entries = append(entries, e)
		}
	}
	return entries
}

// CheckPoFile checks syntax of "po/xx.po".
// When compareWithPot is true, also checks incomplete translations against the POT template.
func CheckPoFile(locale, poFile string, compareWithPot bool) CheckResult {
	fr := &FileRevision{File: poFile}
	return CheckPoFileWithPrompt(locale, compareWithPot, "", fr)
}

// CheckPoFileWithPrompt checks syntax of "po/xx.po", and use specific prompt.
// When compareWithPot is true, also checks incomplete translations against the POT template
// (subject to --pot-file; use "no" to skip acquisition inside CheckWithPoFile).
// fileRev identifies the PO content and filter policy context (see FileRevision). Call GetFile
// before this function when using a non-empty Revision so git show materializes once; passing
// the same *FileRevision avoids a second git show. When Revision is empty, File is the worktree
// path to the .po file. When Revision is non-empty, File must be repo-relative (e.g. "po/zh_CN.po")
// for git check-attr; attributes use git check-attr --source=Revision.
// The receiver is cleaned up on return (Cleanup).
func CheckPoFileWithPrompt(locale string, compareWithPot bool, prompt string, fileRev *FileRevision) CheckResult {
	return templateLoader(loadTemplate).checkPoFileWithPrompt(locale, compareWithPot, prompt, fileRev)
}

func (load templateLoader) checkPoFileWithPrompt(locale string, compareWithPot bool, prompt string, fileRev *FileRevision) CheckResult {
	return (&checkSession{invocation: new(CheckInvocation), load: load}).checkPoFileWithPrompt(locale, compareWithPot, prompt, fileRev)
}

func (s *checkSession) checkPoFileWithPrompt(locale string, compareWithPot bool, prompt string, fileRev *FileRevision) CheckResult {
	load := s.load
	if fileRev == nil {
		executionLog().Errorf("CheckPoFileWithPrompt: fileRev is nil")
		return CheckError
	}
	defer fileRev.Cleanup()

	if prompt == "" {
		prompt = fmt.Sprintf("[%s]", locale+".po")
		if fileRev.Revision == "" || s.git != nil {
			prompt = diagnosticLine("[" + fileRev.File + "]")
		}
	}

	poFile, err := fileRev.GetFile()
	if err != nil {
		executionLog().Errorf(`%s\tfail to materialize PO file: %s`, prompt, diagnosticLine(err.Error()))
		return currentPOFile().executionError("input")
	}

	if !Exist(poFile) {
		executionLog().Errorf(`%s\tfail to check "%s", does not exist`, prompt, poFile)
		return currentPOFile().executionError("input")
	}

	native := collectPoSyntax(poFile)
	if fileRev.Revision != "" && s.policy != genericProject && native.input != "" {
		for i, line := range native.lines {
			native.lines[i].text = strings.ReplaceAll(line.text, native.input, fileRev.File)
		}
		native.input = fileRev.File
	}
	poData, err := os.ReadFile(poFile)
	syntax := native.status
	assessment := poAssessment{native: native, status: syntax}
	if err == nil && s.formatsEnabled() {
		var snap *templateSnapshot
		if compareWithPot && fileRev.Revision == "" && s.git != nil && s.git.GetEffectiveAction() != DefaultPotActionNo {
			// compareGitEntries reports cached load errors even if PO extraction fails.
			snap, _ = s.snapshot()
		}
		assessment = s.assessWithSnapshot(native, fileRev, locale, poData, snap, false)
	}
	checkHeader := err == nil && s.policy != genericProject && !fileRev.modeOnly && (fileRev.Revision == "" || catalogPath(fileRev.File))
	if checkHeader {
		assessment.checkGitHeader(fileRev.File, fileRev.Revision, poData, s.now)
		assessment.status = assessment.status.Merge(s.checkUnicode(catalogRevision{fileRev.Revision, fileRev.File}, poData, assessment.entries))
	}
	// Collect legacy metadata checks before emitting the single header section.
	var po *GettextPO
	var extractErr, parseErr error
	var parseWarnings []diagnostic
	var projectName string
	if err == nil {
		if s.git != nil {
			po, _, extractErr = extractGitCatalog(poData, syntax)
		} else if syntax == CheckFailed {
			_, extractErr = parsePotEntries(poData)
		}
		if po == nil && extractErr == nil {
			// Keep parser warnings after syntax diagnostics as before.
			po, parseErr = parseCatalogWithWarnings(poData, false, false, func(line int, message string) {
				parseWarnings = append(parseWarnings, diagnostic{Line: line, Message: "unrecognized PO line: " + message})
			})
		}
		if extractErr == nil && parseErr == nil {
			if file := currentPOFile(); file != nil {
				file.stats = poEntryStats(po.Entries)
				if file.core != nil {
					s.invocation.poReport.coreSource = po
				}
			}
			projectName = s.policy.effectiveProject(po.GetProject())
			if assessment.entries == nil && (projectName == "" || strings.Contains(po.HeaderEntry.MsgStrSingle(), `\\n`)) {
				assessment.entries, _ = decodePoCatalog(fileRev.File, fileRev.Revision, poData)
			}
			assessment.checkMetadata(po, projectName)
		}
	}
	// Offline assessments already include the template evidence.
	s.reportFormats(catalogRevision{fileRev.Revision, fileRev.File}, prompt, assessment)
	result := assessment.status
	reportCheck := func(title, rule string, ok bool, msgs ...diagnostic) {
		if !ok {
			currentPOFile().count("format", rule, log.ErrorLevel, len(msgs))
			result = result.Merge(CheckFailed)
		}
		reportDiagnostics(title, log.ErrorLevel, reportAlways, prompt, msgs)
	}

	// Callers already removed one .po suffix. Validate the entire remainder.
	localeErrs := ValidateLocale(locale)
	if len(localeErrs) > 0 && !checkHeader {
		msgs := make([]diagnostic, 0, len(localeErrs))
		for _, e := range localeErrs {
			msgs = append(msgs, diagnostic{Message: e.Error()})
		}
		reportCheck("Locale name", "locale", false, msgs...)
	}

	if err != nil {
		executionLog().Errorf(`%s\tfail to read %q: %s`, prompt, poFile, diagnosticLine(err.Error()))
		return currentPOFile().executionError("input")
	}
	var date *potCreationDate
	if checkHeader && s.git != nil {
		date = creationDate(assessment.entries)
	}
	if fileRev.Revision != "" {
		if s.checked == nil {
			s.checked = make(map[catalogRevision]catalogStatus)
		}
		s.checked[catalogRevision{fileRev.Revision, fileRev.File}] = catalogStatus{syntax, assessment.status, date}
	}
	err = extractErr
	if s.git != nil {
		if compareWithPot {
			result = result.Merge(s.compareGitEntries("", fileRev.File, po, err, syntax, nil, date))
		} else if err != nil && syntax == CheckPassed {
			executionLog().Errorf("%s %s", prompt, diagnosticLine(err.Error()))
			result = CheckError
		}
	}
	if err != nil {
		if syntax == CheckFailed {
			reportResultMessages("", log.InfoLevel, prompt, []string{
				"Skipping checks that require a valid PO file. Fix the syntax errors and run the check again.",
			}, false)
		}
		// A different stage-0 blob can still be checked independently.
		if fileRev.Revision == "" && !flag.NoCheckFilter() {
			msgs, filter := checkPoFilterSnapshot(fileRev, nil, poData)
			result = result.Merge(reportPoFilter(fileRev, prompt, msgs, filter))
		}
		// Explicit templates can be validated without a project name.
		if s.git == nil && compareWithPot && flag.IsPotFileSet() {
			cfg := s.project("", poFile)
			if cfg.GetActualPotFile() != "" {
				if _, err := load(cfg, s.policy.effectiveProject(""), poFile); err != nil {
					outputFor(CheckError).reportComparison(prompt, log.ErrorLevel, err.Error(), templateFix(cfg))
					result = result.Merge(currentPOFile().executionError("template"))
				}
			}
		}
		return result
	}
	currentPOFile().count("syntax", "parser", log.WarnLevel, len(parseWarnings))
	reportDiagnostics("", log.WarnLevel, reportFiltered, prompt, parseWarnings)
	if parseErr != nil {
		executionLog().Errorf(`%s\tfail to parse %q: %v`, prompt, poFile, parseErr)
		return currentPOFile().executionError("parser")
	}

	// Use the legacy two-component comparison only when format checks are disabled.
	cfg := s.project(projectName, poFile)
	if s.formatsEnabled() {
		target, err := ParseGettextTargetVersion(cfg.MinGettextVersion)
		if err == nil {
			errs, ok := checkPoFeatures(po, target.Compare(measuredVersion("0.15")) >= 0,
				target.Compare(measuredVersion("0.16")) >= 0)
			reportCheck("gettext compatibility", "gettext", ok, errs...)
		} else if assessment.configErr == nil {
			outputFor(CheckError).reportResultMessages("gettext compatibility", log.ErrorLevel, prompt, []string{err.Error()}, true)
			result = currentPOFile().executionError("configuration")
		}
	} else if cfg.MinGettextVersion != "" {
		errs, ok := checkPoCompatibility(po, cfg.MinGettextVersion)
		reportCheck("gettext compatibility", "gettext", ok, errs...)
	}

	// No obsolete entries allowed unless configured.
	if !flag.AllowObsoleteEntries() {
		if entries := obsoleteEntries(po); len(entries) > 0 {
			currentPOFile().count("translation", "obsolete", log.ErrorLevel, 1)
			reportDiagnostics("Obsolete #~ entries", log.ErrorLevel, reportAlways, prompt,
				[]diagnostic{{Message: fmt.Sprintf("you have %d obsolete entries, please remove them", len(entries)),
					Details: []diagnosticDetail{translationExamples(entries, prompt)}}},
				diagnosticDetail{"Fix", []string{"Review and remove the entries marked with #~."}})
			result = result.Merge(CheckFailed)
		}
	}

	if !flag.NoCheckFilter() {
		msgs, filter := checkPoFilterFormat(fileRev, po)
		result = result.Merge(reportPoFilter(fileRev, prompt, msgs, filter))
	}

	// Check possible typos in a .po file (Git project only).
	if strings.EqualFold(projectName, "Git") {
		result = result.Merge(s.reportTypos(locale, prompt, po, fileRev))
	}

	// Check incomplete translations against POT (can be disabled with "--pot-file=no" inside CheckWithPoFile).
	if compareWithPot && s.git == nil {
		result = result.Merge(s.checkWithPotBlob("HEAD", projectName, poFile, ""))
	}

	return result
}

func reportPoSyntax(poFile, prompt string) CheckResult {
	native := collectPoSyntax(poFile)
	poAssessment{native: native}.report(prompt)
	return native.status
}

func reportPoFilter(fileRev *FileRevision, prompt string, errs []diagnostic, filterResult CheckResult) CheckResult {
	title := "PO filter (.gitattributes, index)"
	if fileRev.Revision != "" {
		title = "PO filter (.gitattributes, commit)"
	}
	level := log.InfoLevel
	if filterResult == CheckFailed {
		switch flag.ReportFileLocations() {
		case flag.ReportIssueNone:
			filterResult = CheckPassed
		case flag.ReportIssueWarn:
			level = log.WarnLevel
			filterResult = CheckPassed
		}
	}
	if filterResult != CheckPassed {
		level = log.ErrorLevel
	}
	if filterResult != CheckError {
		currentPOFile().count("filter", "locations", level, len(errs))
	}
	outputFor(filterResult).reportDiagnostics(title, level, reportAlways, prompt, errs)
	return filterResult
}

// CmdCheckPo implements check-po sub command.
// Args must be non-empty. Each arg is either a directory (scan for *.po in it, no recursion)
// or a file (.po or .pot). All found/listed .po files are checked; .pot files are checked
// for Git project declarations and CamelCase config variables.
func CmdCheckPo(args ...string) CheckResult {
	return CmdCheckPoWithPolicy("auto", "", args...)
}

// CmdCheckPoWithPolicy selects a single project policy for all PO inputs.
func CmdCheckPoWithPolicy(policy, option string, args ...string) CheckResult {
	return new(CheckInvocation).CheckPo(policy, option, args...)
}

func (inv *CheckInvocation) CheckPo(policy, option string, args ...string) CheckResult {
	defer inv.beginCheck()()
	if inv.ReportFormat != "" {
		inv.startReport()
		defer inv.stopReport()
	}
	result := inv.checkPo(policy, option, args...)
	if inv.poReport != nil && inv.ReportFormat != "" && log.IsLevelEnabled(log.InfoLevel) {
		inv.finishPOReport(result)
	} else if inv.stdout != nil && result == CheckFailed {
		log.Error("check-po command failed")
	}
	if inv.stdout != nil && inv.stdout.err != nil {
		executionLog().Errorf("cannot write report to stdout: %v", inv.stdout.err)
		return CheckError
	}
	return result
}

func (inv *CheckInvocation) checkPo(policy, option string, args ...string) CheckResult {
	format := plainText
	if inv.ReportFormat == "markdown" {
		format = markdown
	}
	var s *checkSession
	switch policy {
	case "auto", "generic":
		s = &checkSession{invocation: inv, load: templateLoader(loadTemplate).cached()}
		if policy == "auto" {
			s.policy = localGitProject
		}
	case "git-l10n":
		if flag.Core() {
			executionLog().Error("--core conflicts with --policy=git-l10n")
			return CheckError
		}
		var err error
		s, err = inv.gitSession(option, true)
		if err != nil {
			executionLog().Error(diagnosticLine(err.Error()))
			if _, path, _ := ParsePotOption(option); path != "" && len(args) > 0 {
				inv.poReport = &poReport{format: format}
				return inv.poReport.callError(path, "template setup")
			}
			return CheckError
		}
	default:
		executionLog().Errorf("unknown check-po policy %q", policy)
		return CheckError
	}
	result := CheckPassed

	if len(args) == 0 {
		executionLog().Errorf("no arguments given; specify .po/.pot files or directories containing them")
		return CheckError
	}

	inv.poReport = &poReport{format: format}
	type checkItem struct {
		path  string
		order int
	}
	var toCheck, potFilesToCheck []checkItem
	item := func(path string) checkItem { return checkItem{path, len(toCheck) + len(potFilesToCheck)} }
	seen := make(map[string]bool)
	addPO := func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		toCheck = append(toCheck, item(path))
	}

	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			executionLog().Errorf("cannot access %q: %s", arg, diagnosticLine(err.Error()))
			result = inv.poReport.callError(arg, "input")
			continue
		}
		if info.IsDir() {
			entries, err := os.ReadDir(arg)
			if err != nil {
				executionLog().Errorf("cannot read directory %q: %s", arg, diagnosticLine(err.Error()))
				result = inv.poReport.callError(arg, "directory")
				continue
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if filepath.Ext(e.Name()) != ".po" {
					continue
				}
				addPO(filepath.Join(arg, e.Name()))
			}
			continue
		}
		// file
		ext := filepath.Ext(arg)
		if ext == ".pot" {
			if s.git != nil {
				executionLog().Error("--policy=git-l10n accepts POT files only via --pot-file=<path>")
				inv.poReport = nil
				return CheckError
			}
			potFilesToCheck = append(potFilesToCheck, item(arg))
			continue
		}
		if ext != ".po" {
			executionLog().Errorf("not a .po or .pot file: %q", arg)
			result = inv.poReport.callError(arg, "input")
			continue
		}
		addPO(arg)
	}

	if len(toCheck) == 0 && len(potFilesToCheck) == 0 {
		executionLog().Errorf("no .po or .pot files to check (specify .po/.pot files or directories containing them)")
		if len(inv.poReport.callErrors) == 0 {
			return inv.poReport.callError("", "no catalogs")
		}
		return CheckError
	}

	// A fixed POT gives the default Git check the same evidence as an
	// explicit offline invocation. Keep local acquisition for actions
	// such as build and use_if_exist, and check standalone POTs separately.
	if s.policy == localGitProject && len(toCheck) > 0 {
		if _, path, _ := ParsePotOption(option); path != "" {
			var err error
			s, err = inv.gitSession(option, true)
			if err != nil {
				executionLog().Error(diagnosticLine(err.Error()))
				return inv.poReport.callError(path, "template setup")
			}
		}
	}

	if inv.ReportFormat != "" && log.IsLevelEnabled(log.InfoLevel) {
		defer inv.startPOFiles(len(toCheck)+len(potFilesToCheck) > 1)()
	}
	action, _, _ := ParsePotOption(option)
	start := func(input checkItem, pot bool) {
		inv.poReport.current = &poFileResult{path: input.path, order: input.order, pot: pot}
		if !pot && action != DefaultPotActionNo {
			inv.poReport.current.comparison = &poComparison{unknownStat, unknownStat}
		}
		if !pot && flag.Core() {
			inv.poReport.current.core = &coreCoverage{total: unknownStat, missing: unknownStat}
		}
	}
	record := func(status CheckResult) {
		file := inv.poReport.current
		file.result = status
		inv.poReport.files = append(inv.poReport.files, *file)
		inv.poReport.current = nil
		result = result.Merge(status)
	}
	for _, input := range toCheck {
		start(input, false)
		locale := strings.TrimSuffix(filepath.Base(input.path), ".po")
		record(s.checkDirectPO(locale, input.path))
	}

	for _, input := range potFilesToCheck {
		start(input, true)
		potFile := input.path
		if s.policy != genericProject {
			record(checkStandalonePot(potFile))
			continue
		}
		potResult, err := CheckGitPotFile(potFile)
		if potResult == CheckError {
			currentPOFile().executionError("POT")
		}
		if err != nil {
			executionLog().Error(diagnosticLine(err.Error()))
		}
		record(potResult)
	}
	return result
}
