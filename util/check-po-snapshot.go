package util

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

// Plurals are checked after lookup so a changed plural has one diagnostic.
type messageKey struct {
	hasContext  bool
	context, id string
}

func identity(e GettextEntry) messageKey {
	key := messageKey{id: e.MsgID}
	if e.MsgCtxt != nil {
		key.hasContext = true
		key.context = *e.MsgCtxt
	}
	return key
}

type messageIndex struct {
	entries   []GettextEntry
	positions map[messageKey]int
	// Preserve literal backslashes that share an escaped spelling with
	// control characters in the legacy PO representation.
	literals map[messageKey]literalSource
}

func indexMessages(entries []GettextEntry) (messageIndex, error) {
	idx := messageIndex{positions: make(map[messageKey]int, len(entries))}
	for _, e := range entries {
		if e.Obsolete || (e.MsgID == "" && e.MsgCtxt == nil) {
			continue
		}
		k := identity(e)
		if prev, ok := idx.positions[k]; ok {
			if idx.entries[prev].EntryLocation == 0 || e.EntryLocation == 0 {
				return messageIndex{}, fmt.Errorf("duplicate message")
			}
			return messageIndex{}, fmt.Errorf("duplicate message at lines %d and %d", idx.entries[prev].EntryLocation, e.EntryLocation)
		}
		idx.positions[k] = len(idx.entries)
		idx.entries = append(idx.entries, e)
	}
	return idx, nil
}

// lookup preserves the original comments, location and plural spelling.
// Consumers share entries in template order and must not mutate their slices.
func (idx messageIndex) lookup(key messageKey) (GettextEntry, int, bool) {
	pos, ok := idx.positions[key]
	if !ok {
		return GettextEntry{}, 0, false
	}
	return idx.entries[pos], pos, true
}

type templateSnapshot struct {
	created  *potCreationDate
	messages messageIndex
	source   string
	digest   [sha256.Size]byte
}

func checkTemplateFlags(e GettextEntry) error {
	seen := map[string]string{}
	for _, line := range e.Comments {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#,") && !strings.HasPrefix(line, "#=") {
			continue
		}
		for _, flag := range strings.Fields(strings.ReplaceAll(line[2:], ",", " ")) {
			if !strings.HasSuffix(flag, "-format") {
				continue
			}
			family := strings.TrimPrefix(strings.TrimPrefix(flag, "no-"), "possible-")
			if prev := seen[family]; prev != "" && prev != flag {
				if e.EntryLocation == 0 {
					return fmt.Errorf("conflicting format flags %s and %s", prev, flag)
				}
				return fmt.Errorf("conflicting format flags %s and %s at line %d", prev, flag, e.EntryLocation)
			}
			seen[family] = flag
		}
	}
	return nil
}

func loadGitSnapshot(cfg *ProjectPotConfig) (*templateSnapshot, error) {
	data, path, err := readTemplate(cfg, "Git", "")
	if err != nil {
		return nil, err
	}
	if cfg.trustedDownload && cfg.GetEffectiveAction() == DefaultPotActionDownload {
		path = cfg.resolvedURL
	}
	snap, err := parseSnapshot(data, path)
	if err != nil {
		return nil, fmt.Errorf("invalid POT %s: %w", diagnosticLine(path), err)
	}
	return snap, nil
}

// Keep original locations where possible. For accepted syntax outside the
// Go reader's subset, let gettext rewrite the catalog for extraction only.
func extractGitCatalog(data []byte, syntax CheckResult) (*GettextPO, []byte, error) {
	po, err := parseCatalog(data, true, true)
	if err == nil || syntax != CheckPassed {
		return po, data, err
	}
	normalized, normalizeErr := normalizePoCatalog(data)
	if normalizeErr != nil {
		return nil, data, fmt.Errorf("cannot extract catalog after msgfmt succeeded: %v (msgcat: %w)", err, normalizeErr)
	}
	po, err = parseCatalog(normalized, true, true)
	if err != nil {
		return nil, data, fmt.Errorf("cannot extract catalog after msgcat normalization: %w", err)
	}
	// msgcat can rewrap or reorder entries. Copy offsets are not source locations.
	for i := range po.Entries {
		po.Entries[i].EntryLocation = 0
		po.Entries[i].commentLines = nil
	}
	return po, normalized, nil
}

func parseSnapshot(data []byte, source string) (*templateSnapshot, error) {
	// POT headers contain placeholders such as nplurals=INTEGER. Compile the
	// exact snapshot without the translation checks implied by --check.
	cmd := exec.Command("msgfmt", "-o", os.DevNull, "-")
	cmd.Stdin = bytes.NewReader(data)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("msgfmt: %w: %s", err, bytes.TrimSpace(output))
	}
	po, catalog, err := extractGitCatalog(data, CheckPassed)
	if err != nil {
		return nil, err
	}
	entries, _ := decodePoCatalog(source, "", catalog)
	if len(projectHeaders(entries)) > 1 {
		return nil, fmt.Errorf("duplicate POT header")
	}
	idx, err := indexMessages(po.Entries)
	if err != nil {
		return nil, err
	}
	if len(idx.entries) == 0 {
		return nil, fmt.Errorf("no active messages")
	}
	for _, e := range idx.entries {
		if err := checkTemplateFlags(e); err != nil {
			return nil, err
		}
	}
	if !bytes.Equal(data, catalog) {
		// Normalization may change declarations. Only trust the original.
		entries, _ = decodePoCatalog(source, "", data)
	}
	return newTemplateSnapshot(idx, entries, data, source), nil
}

func newTemplateSnapshot(idx messageIndex, entries []decodedPoEntry, data []byte, source string) *templateSnapshot {
	for _, entry := range entries {
		if entry.HasID && !entry.Obsolete && entry.DecodeErr == nil {
			idx.recordLiteral(entry)
		}
	}
	return &templateSnapshot{messages: idx, source: source, digest: sha256.Sum256(data), created: creationDate(entries)}
}

type catalogDifference struct {
	missing, extra, order, fuzzy, untranslated []GettextEntry
	plural                                     []pluralMismatch
}

type pluralMismatch struct {
	entry    GettextEntry
	expected string
}

func pluralDeclaration(value string) string {
	if value == "" {
		return "no msgid_plural"
	}
	// The parser already stores PO escapes, including literal \n.
	return `msgid_plural "` + value + `"`
}

func pluralDiagnostic(prompt string, mismatches []pluralMismatch) diagnostic {
	lines := []string{""}
	for i, m := range mismatches {
		if i > 0 {
			lines = append(lines, "")
		}
		kind := "changed"
		switch {
		case m.entry.MsgIDPlural == "":
			kind = "missing"
		case m.expected == "":
			kind = "unexpected"
		}
		lines = append(lines, promptAtLine(prompt, m.entry.EntryLocation)+" "+kind+" msgid_plural")
		if m.entry.MsgCtxt != nil {
			lines = append(lines, `  msgctxt:  "`+*m.entry.MsgCtxt+`"`)
		}
		lines = append(lines,
			`  msgid:    "`+m.entry.MsgID+`"`,
			"  Expected: "+pluralDeclaration(m.expected),
			"  Found:    "+pluralDeclaration(m.entry.MsgIDPlural))
	}
	return diagnostic{
		Message: reportCount(len(mismatches), "inconsistent msgid_plural declaration"),
		Details: []diagnosticDetail{
			{Label: "Entries", Lines: lines},
			{Label: "Fix", Lines: []string{"Update the PO file against the current POT and review the plural forms."}},
		},
	}
}

func (idx messageIndex) compare(po messageIndex) catalogDifference {
	var d catalogDifference
	for _, e := range idx.entries {
		if _, _, ok := po.lookup(identity(e)); !ok {
			d.missing = append(d.missing, e)
		}
	}
	var matches []orderMatch
	for i, e := range po.entries {
		original, pos, ok := idx.lookup(identity(e))
		if !ok {
			d.extra = append(d.extra, e)
			continue
		}
		if e.MsgIDPlural != original.MsgIDPlural {
			d.plural = append(d.plural, pluralMismatch{entry: e, expected: original.MsgIDPlural})
		}
		matches = append(matches, orderMatch{po: i, pot: pos})
		if e.Fuzzy {
			d.fuzzy = append(d.fuzzy, e)
		} else if isUntranslatedGettextEntry(e) {
			d.untranslated = append(d.untranslated, e)
		}
	}
	d.order = orderMoves(po.entries, matches)
	return d
}

func (s *checkSession) compareGitCatalog(commit, file string, data []byte) CheckResult {
	status, checked := s.checked[catalogRevision{commit, file}]
	if !checked {
		status = s.checkInherited(commit, file, data, s.checkInheritedHeader(commit, file))
	}
	syntax, result := status.syntax, status.result
	po, _, err := extractGitCatalog(data, syntax)
	date := status.pendingDate
	if date != nil {
		status.pendingDate = nil
		s.checked[catalogRevision{commit, file}] = status
	}
	return result.Merge(s.compareGitEntries(commit, file, po, err, syntax, data, date))
}

// Both entry points pass the same parsed catalog and snapshot to the
// comparison. Additional checks can use these indexes without another read.
func (s *checkSession) compareGitEntries(commit, file string, po *GettextPO, parseErr error, syntax CheckResult, finalBlob []byte, date *potCreationDate) CheckResult {
	name := file
	if commit != "" {
		name += "@" + AbbrevCommit(commit)
	}
	prompt := diagnosticLine("[" + name + "]")
	var idx messageIndex
	if parseErr == nil {
		idx, parseErr = indexMessages(po.Entries)
	}
	if parseErr != nil && syntax == CheckPassed {
		syntax = currentPOFile().executionError("parser")
		outputFor(CheckError).reportComparison(prompt, log.ErrorLevel, parseErr.Error(), "Check gettext and git-po-helper compatibility.")
	}
	if s.git.GetEffectiveAction() == DefaultPotActionNo {
		return syntax
	}
	snap, err := s.snapshot()
	if err != nil {
		if f := currentPOFile(); f != nil {
			f.templateBlocked = true
		}
		return reportComparisonFailure(commit, file, err.Error(), templateFix(s.git))
	}
	log.Debugf("%s POT %s SHA-256 %x", prompt, diagnosticLine(snap.source), snap.digest)
	if date != nil && snap.created != nil && !date.date.Equal(snap.created.date) {
		log.Debugf("%s header.pot-creation-date: POT-Creation-Date at line %d is %s, template has %s",
			prompt, date.line, date.date.Format(time.RFC3339), snap.created.date.Format(time.RFC3339))
	}
	if parseErr != nil {
		return syntax
	}
	key := catalogRevision{commit, file}
	result := CheckPassed
	var additions FormatFindings
	task := s.regressions[file]
	var entries poExtraction
	if finalBlob != nil && (s.formatsEnabled() || task != nil) {
		// Restore original locations and declarations from the final blob.
		entries, err = extractPoForChecks(file, commit, finalBlob)
		if err != nil && !(syntax == CheckFailed && errors.Is(err, errPoContent)) {
			result = CheckError
			if s.pending == nil || err.Error() != s.pending.files[key].extractionFailure {
				(poAssessment{extractionErr: err}).reportCompatibility(prompt)
			}
		}
		if task != nil {
			result = result.Merge(task.compareWithSession(snap, idx, entries.Original, s))
		}
	}
	result = result.Merge(s.finishUnicode(key, snap, nil, nil))
	if finalBlob != nil && s.formatsEnabled() {
		coverage, _ := NewFormatCoverage(s.git.MinGettextVersion)
		var prior pendingFile
		if s.pending != nil {
			prior = s.pending.files[key]
		}
		locale := strings.TrimSuffix(filepath.Base(file), ".po")
		additions.coverage = coverage
		snap.checkTrusted(locale, coverage, entries.Original, prior.plurals, &additions)
	}
	result = result.Merge(s.finishFormats(key, prompt, additions))
	diff := snap.messages.compare(idx)
	msgs, ok := translationFindings(diff.missing, diff.extra, diff.fuzzy, diff.untranslated, s.git, file, prompt)
	level := log.WarnLevel
	if !ok {
		level = log.ErrorLevel
	}
	currentPOFile().count("translation", "completeness", level, len(msgs))
	reportDiagnostics("Incomplete translations found", level, reportAlways, prompt, msgs)
	if len(diff.plural) > 0 {
		currentPOFile().count("translation", "plural", log.ErrorLevel, 1)
		reportDiagnostics("Plural mismatch", log.ErrorLevel, reportAlways, prompt,
			[]diagnostic{pluralDiagnostic(prompt, diff.plural)})
	}
	order, ordered := orderFindings(diff.order, "Git", file, prompt)
	currentPOFile().count("translation", "order", log.ErrorLevel, len(order))
	reportDiagnostics("Entry order mismatch", log.ErrorLevel, reportAlways, prompt, order)
	if !ok || !ordered || len(diff.plural) > 0 {
		return result.Merge(CheckFailed)
	}
	return result
}
