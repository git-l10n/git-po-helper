package util

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// ReviewChecks records deterministic findings for a translation review.
type ReviewChecks struct {
	Warning   string       `json:"warning,omitempty"`
	Risks     []ReviewRisk `json:"risks,omitempty"`
	POTStatus string       `json:"pot_status,omitempty"`
}

const (
	ReviewRiskNonAuthoritative = "non_authoritative"
	ReviewRiskObsolete         = "obsolete"
	reviewPOTMissing           = "missing"
	reviewPOTChecked           = "checked"
	skippedPOTCheck            = "skipped checking new or changed entries against the authoritative list"
)

// ReviewRisk preserves the source text and every submitted translation form.
type ReviewRisk struct {
	Reason      string   `json:"reason"`
	MsgID       string   `json:"msgid"`
	MsgCtxt     *string  `json:"msgctxt,omitempty"`
	MsgIDPlural string   `json:"msgid_plural,omitempty"`
	MsgStr      []string `json:"msgstr"`
}

// CheckReviewEntries checks the exact comparison target against a worktree POT.
func CheckReviewEntries(target *CompareTarget, potPath string) (*ReviewChecks, error) {
	oldJ, newJ, err := LoadCompareCatalogs(target)
	if err != nil {
		return nil, err
	}
	return checkReviewCatalogs(oldJ, newJ, potPath), nil
}

func checkReviewCatalogs(oldJ, newJ *GettextJSON, potPath string) *ReviewChecks {
	checks := &ReviewChecks{}
	keys, err := reviewPOTKeys(potPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		checks.POTStatus = reviewPOTMissing
		checks.Warning = fmt.Sprintf("missing %s; %s", potPath, skippedPOTCheck)
	case err != nil:
		checks.Warning = fmt.Sprintf("%v; %s", err, skippedPOTCheck)
	default:
		checks.POTStatus = reviewPOTChecked
		_, changed := CompareGettextEntries(oldJ, newJ, false)
		checks.addNonAuthoritativeRisks(changed, keys)
	}
	oldObsolete := make(map[string]bool)
	for _, entry := range oldJ.Entries {
		if entry.IsObsolete() {
			oldObsolete[entryKey(entry)] = true
		}
	}
	for _, entry := range newJ.Entries {
		if entry.IsObsolete() && !oldObsolete[entryKey(entry)] {
			checks.addRisk(ReviewRiskObsolete, entry)
		}
	}
	return checks
}

func (checks *ReviewChecks) addNonAuthoritativeRisks(entries []GettextEntry, keys map[string]bool) {
	for _, entry := range entries {
		if !entry.IsObsolete() && !keys[entryKey(entry)] {
			checks.addRisk(ReviewRiskNonAuthoritative, entry)
		}
	}
}

func (checks *ReviewChecks) addRisk(reason string, entry GettextEntry) {
	checks.Risks = append(checks.Risks, ReviewRisk{
		Reason: reason, MsgID: entry.MsgID, MsgCtxt: entry.MsgCtxt,
		MsgIDPlural: entry.MsgIDPlural, MsgStr: entry.MsgStr,
	})
}

func reviewPOTKeys(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	po, err := parsePoEntries(data, true)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(po.Entries) == 0 && !startsWithPoHeader(strings.Split(string(data), "\n")) {
		return nil, fmt.Errorf("%s is empty or contains only comments", path)
	}
	keys := make(map[string]bool)
	type messageKey struct {
		context, id string
		hasContext  bool
	}
	seen := make(map[messageKey]bool)
	for _, entry := range po.Entries {
		if entry.IsObsolete() {
			continue
		}
		message := messageKey{id: entry.MsgID}
		if entry.MsgCtxt != nil {
			message.context, message.hasContext = *entry.MsgCtxt, true
		}
		// gettext identifies messages by context and singular msgid,
		// even if duplicate definitions specify different plural msgids.
		if seen[message] {
			return nil, fmt.Errorf("%s: duplicate active POT entry %q", path, entry.MsgID)
		}
		seen[message] = true
		keys[entryKey(entry)] = true
	}
	return keys, nil
}
