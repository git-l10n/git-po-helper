package util

import (
	"crypto/sha256"
	"fmt"
	"strings"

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
}

func indexMessages(entries []GettextEntry) (messageIndex, error) {
	idx := messageIndex{positions: make(map[messageKey]int, len(entries))}
	for _, e := range entries {
		if e.Obsolete || (e.MsgID == "" && e.MsgCtxt == nil) {
			continue
		}
		k := identity(e)
		if prev, ok := idx.positions[k]; ok {
			return messageIndex{}, fmt.Errorf("duplicate message at lines %d and %d", idx.entries[prev].EntryLocation, e.EntryLocation)
		}
		idx.positions[k] = len(idx.entries)
		idx.entries = append(idx.entries, e)
	}
	return idx, nil
}

type templateSnapshot struct {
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

func parseSnapshot(data []byte, source string) (*templateSnapshot, error) {
	po, err := parseCatalog(data, true, true)
	if err != nil {
		return nil, err
	}
	if len(projectHeaders(data)) > 1 {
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
	return &templateSnapshot{messages: idx, source: source, digest: sha256.Sum256(data)}, nil
}

type catalogDifference struct {
	missing, extra, plural, order, fuzzy, untranslated []GettextEntry
}

func (pot messageIndex) compare(po messageIndex) catalogDifference {
	var d catalogDifference
	for _, e := range pot.entries {
		if _, ok := po.positions[identity(e)]; !ok {
			d.missing = append(d.missing, e)
		}
	}
	prev := -1
	for _, e := range po.entries {
		pos, ok := pot.positions[identity(e)]
		if !ok {
			d.extra = append(d.extra, e)
			continue
		}
		if e.MsgIDPlural != pot.entries[pos].MsgIDPlural {
			d.plural = append(d.plural, e)
		}
		if pos < prev {
			d.order = append(d.order, e)
		} else {
			prev = pos
		}
		if e.Fuzzy {
			d.fuzzy = append(d.fuzzy, e)
		} else if isUntranslatedGettextEntry(e) {
			d.untranslated = append(d.untranslated, e)
		}
	}
	return d
}

func (s *checkSession) compareGitCatalog(commit, file string, data []byte) CheckResult {
	if s.git.GetEffectiveAction() == DefaultPotActionNo {
		return CheckPassed
	}
	snap, err := s.snapshot()
	if err != nil {
		return reportComparisonFailure(commit, file, err.Error(), templateFix(s.git))
	}
	name := file
	if commit != "" {
		name += "@" + AbbrevCommit(commit)
	}
	prompt := diagnosticLine("[" + name + "]")
	log.Infof("%s POT %s SHA-256 %x", prompt, diagnosticLine(snap.source), snap.digest)
	po, err := parseCatalog(data, true, true)
	var idx messageIndex
	if err == nil {
		idx, err = indexMessages(po.Entries)
	}
	if err != nil {
		reportComparison(prompt, log.ErrorLevel, err.Error(), "Correct the PO entries.")
		return CheckFailed
	}
	diff := snap.messages.compare(idx)
	msgs, ok := translationFindings(diff.missing, diff.extra, diff.fuzzy, diff.untranslated, s.git, file)
	level := log.WarnLevel
	if !ok {
		level = log.ErrorLevel
	}
	reportDiagnostics("Incomplete translations found", level, reportAlways, prompt, msgs)
	if len(diff.plural) > 0 {
		reportDiagnostics("Plural mismatch", log.ErrorLevel, reportAlways, prompt, []diagnostic{{Message: fmt.Sprintf("%d changed msgid_plural declaration(s)", len(diff.plural)), Details: []diagnosticDetail{translationExamples(diff.plural, "PO file:")}}})
	}
	order, ordered := orderFindings(diff.order, "Git", file)
	reportDiagnostics("Entry order mismatch", log.ErrorLevel, reportAlways, prompt, order)
	if !ok || !ordered || len(diff.plural) > 0 {
		return CheckFailed
	}
	return CheckPassed
}
