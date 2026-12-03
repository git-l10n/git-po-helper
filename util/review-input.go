package util

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type reviewInputEntry struct {
	context     string
	hasContext  bool
	id          string
	plural      string
	translation string
	fuzzy       bool
}

type reviewInputEntries map[reviewInputEntry]int

// prepareExpectedReviewInput uses the same extractor as the review command.
// The caller supplies the fixed target and verifies its source digests.
func prepareExpectedReviewInput(target *CompareTarget) (reviewInputEntries, error) {
	dir, err := os.MkdirTemp("", "review-expected-*")
	if err != nil {
		return nil, fmt.Errorf("create expected review input directory: %w", err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "expected.json")
	if err := PrepareReviewData(target.OldCommit, target.OldFile, target.NewCommit, target.NewFile, path, true, true, false); err != nil {
		return nil, fmt.Errorf("prepare expected review input: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read expected review input: %w", err)
	}
	return parseReviewInputEntries(data, path, true)
}

func parseReviewInputEntries(data []byte, path string, useJSON bool) (reviewInputEntries, error) {
	entries := make(reviewInputEntries)
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return entries, nil // The extractor writes an empty file when nothing changed.
	}

	var parsed *GettextJSON
	if useJSON {
		// Use the gettext JSON model and its string normalization without
		// the repair fallback, which can silently discard malformed entries.
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("parse review JSON %q: %w", path, err)
		}
		if parsed == nil {
			return nil, fmt.Errorf("review JSON %q requires a gettext object", path)
		}
		convertGettextJSONToPoFormat(parsed)
	} else {
		po, err := parsePoEntries(data, true)
		if err != nil {
			return nil, fmt.Errorf("parse review PO %q: %w", path, err)
		}
		parsed = GettextJSONFromGettextPO(po)
	}
	for _, entry := range parsed.Entries {
		if entry.IsObsolete() || (entry.MsgID == "" && entry.MsgCtxt == nil && entry.MsgIDPlural == "") {
			continue
		}
		var translation strings.Builder
		for _, form := range entry.MsgStr {
			fmt.Fprintf(&translation, "%d:%s", len(form), form)
		}
		key := reviewInputEntry{
			id: entry.MsgID, plural: entry.MsgIDPlural,
			translation: translation.String(), fuzzy: entry.Fuzzy,
		}
		if entry.MsgCtxt != nil {
			key.context, key.hasContext = *entry.MsgCtxt, true
		}
		entries[key]++
	}
	return entries, nil
}

func (expected reviewInputEntries) validate(data []byte, path string, useJSON bool) error {
	actual, err := parseReviewInputEntries(data, path, useJSON)
	if err != nil {
		return err
	}
	if len(actual) == len(expected) {
		for entry, count := range expected {
			if actual[entry] != count {
				return fmt.Errorf("review input %q differs from expected review entries", path)
			}
		}
		return nil
	}
	return fmt.Errorf("review input %q differs from expected review entries", path)
}
