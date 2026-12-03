package util

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// ReviewChecks records deterministic findings for a translation review.
type ReviewChecks struct {
	Warning string       `json:"warning,omitempty"`
	Risks   []ReviewRisk `json:"risks,omitempty"`
}

const (
	ReviewRiskNonAuthoritative = "non_authoritative"
	ReviewRiskObsolete         = "obsolete"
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
	oldJ, err := loadReviewCatalog(target.OldCommit, target.OldFile)
	if err != nil {
		return nil, fmt.Errorf("load original review catalog: %w", err)
	}
	newJ, err := loadReviewCatalog(target.NewCommit, target.NewFile)
	if err != nil {
		return nil, fmt.Errorf("load new review catalog: %w", err)
	}

	checks := &ReviewChecks{}
	keys, err := reviewPOTKeys(potPath)
	if err != nil {
		checks.Warning = fmt.Sprintf("%v; skipped checking new or changed entries against the authoritative list", err)
	} else {
		_, changed := CompareGettextEntries(oldJ, newJ, false)
		for _, entry := range changed {
			if !keys[entryKey(entry)] {
				checks.addRisk(ReviewRiskNonAuthoritative, entry)
			}
		}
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
	return checks, nil
}

func (checks *ReviewChecks) addRisk(reason string, entry GettextEntry) {
	checks.Risks = append(checks.Risks, ReviewRisk{
		Reason: reason, MsgID: entry.MsgID, MsgCtxt: entry.MsgCtxt,
		MsgIDPlural: entry.MsgIDPlural, MsgStr: entry.MsgStr,
	})
}

func reviewPOTKeys(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("missing %s", path)
	}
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
	for _, entry := range po.Entries {
		if !entry.IsObsolete() {
			keys[entryKey(entry)] = true
		}
	}
	return keys, nil
}
