package util

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const reviewInputSchemaVersion = 1

var errInvalidReviewInputJSON = errors.New("invalid review input JSON")

type reviewInputDocument struct {
	GettextJSON
	SchemaVersion int            `json:"schema_version"`
	Context       *ReviewContext `json:"context"`
}

// embeddedReviewContext returns nil for legacy PO and ordinary gettext JSON.
func embeddedReviewContext(data []byte, path string) (*ReviewContext, error) {
	if !IsReviewJSONPath(path) || len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%w in %q: expected UTF-8", errInvalidReviewInputJSON, path)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("%w in %q: %v", errInvalidReviewInputJSON, path, err)
	}
	if fields == nil {
		return nil, fmt.Errorf("%w in %q: expected an object", errInvalidReviewInputJSON, path)
	}
	var document reviewInputDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("%w in %q: %v", errInvalidReviewInputJSON, path, err)
	}
	hasContext := false
	for field := range fields {
		if strings.EqualFold(field, "schema_version") || strings.EqualFold(field, "context") {
			hasContext = true
			break
		}
	}
	if !hasContext {
		return nil, nil
	}
	if document.SchemaVersion != reviewInputSchemaVersion || document.Entries == nil {
		return nil, fmt.Errorf("%w in %q: invalid review input schema", errInvalidReviewInputJSON, path)
	}
	context := document.Context
	if err := context.validate(); err != nil {
		return nil, fmt.Errorf("%w in %q: %v", errInvalidReviewInputJSON, path, err)
	}
	digest, err := reviewCatalogDigest(&document.GettextJSON)
	if err != nil {
		return nil, err
	}
	if context.InputDigest != digest {
		return context, fmt.Errorf("review input digest does not match %q", path)
	}
	return context, nil
}

// The digest covers the compact Go JSON encoding of the gettext fields only.
func reviewCatalogDigest(catalog *GettextJSON) (string, error) {
	data, err := json.Marshal(catalog)
	if err != nil {
		return "", err
	}
	return reviewDigest(data), nil
}

func loadReviewInputContext(path string) (*ReviewContext, error) {
	data, err := readReviewInput(path)
	if err != nil {
		return nil, err
	}
	return embeddedReviewContext(data, path)
}

// PrepareReviewInputWithContext creates the standard self-contained JSON review input.
func PrepareReviewInputWithContext(target *CompareTarget, output string) error {
	paths := getReviewPathSetInDir(filepath.Dir(output))
	if paths.InputPO != filepath.Clean(output) {
		return reviewArtifactError(paths, fmt.Errorf("expected JSON review input %q, selected %q", output, paths.InputPO))
	}
	prep, err := prepareReview(target, paths)
	if err != nil {
		return err
	}
	if prep.context == nil {
		return reviewArtifactError(paths, fmt.Errorf("%s exists without a review context", filepath.Base(output)))
	}
	return nil
}
