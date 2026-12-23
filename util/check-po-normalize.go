package util

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

func normalizePoCatalog(data []byte) ([]byte, error) {
	cmd := exec.Command("msgcat", "--no-wrap", "--force-po", "-")
	cmd.Stdin = bytes.NewReader(data)
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		for line := range strings.Lines(string(exit.Stderr)) {
			summary, found := strings.CutPrefix(line, "msgcat: ")
			if !found {
				summary, found = strings.CutPrefix(line, cmd.Path+": ")
			}
			if found && msgfmtRejection.MatchString(strings.TrimSuffix(summary, "\n")) {
				return nil, fmt.Errorf("%w: %w", errPoContent, err)
			}
		}
	}
	return out, err
}

type decodedPoEntry struct {
	rawPoEntry
	Fields    []decodedPoField
	DecodeErr error
	Header    []string // decoded logical lines, including duplicates and original spacing
}

func (e *decodedPoEntry) decodeHeader() {
	if !e.Obsolete && !e.HasContext && len(e.Fields) == 2 &&
		e.Fields[0].Kind == poLineMsgid && e.Fields[0].Value == "" && e.Fields[1].Kind == poLineMsgstr {
		e.Header = strings.Split(e.Fields[1].Value, "\n")
	}
}

func decodePoCatalog(path, revision string, data []byte) ([]decodedPoEntry, error) {
	raw := scanRawPoEntries(path, revision, data)
	entries := make([]decodedPoEntry, len(raw))
	var firstErr error
	for i, entry := range raw {
		fields, err := entry.decodedFields()
		entries[i] = decodedPoEntry{rawPoEntry: entry, Fields: fields, DecodeErr: err}
		if err == nil {
			entries[i].decodeHeader()
		} else if firstErr == nil {
			firstErr = err
		}
	}
	return entries, firstErr
}

// Keep the copy separate until message identities and declarations have
// been verified. Its comments and line numbers cannot replace the originals.
type poExtraction struct {
	Original, Normalized []decodedPoEntry
}

// extractPoForChecks is independent of msgfmt status. Always return the
// original entries, even when the single catalog-wide fallback fails.
func extractPoForChecks(path, revision string, data []byte) (poExtraction, error) {
	original, err := decodePoCatalog(path, revision, data)
	result := poExtraction{Original: original}
	if err == nil {
		return result, nil
	}
	copyData, err := normalizePoCatalog(data)
	if err != nil {
		return result, fmt.Errorf("msgcat: %w", err)
	}
	normalized, err := decodePoCatalog(path, revision, copyData)
	if err != nil {
		return result, fmt.Errorf("invalid msgcat output: %w", err)
	}
	if len(normalized) == 0 {
		return result, fmt.Errorf("msgcat returned no entries")
	}
	if err := recoverPoEntries(original, normalized); err != nil {
		return result, fmt.Errorf("%w: %w", errPoContent, err)
	}
	result.Normalized = normalized
	return result, nil
}
