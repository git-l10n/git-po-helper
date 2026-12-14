package util

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

func newReviewInputDocument(catalog *GettextJSON, context *ReviewContext) (*reviewInputDocument, error) {
	digest, err := reviewCatalogDigest(catalog)
	if err != nil {
		return nil, err
	}
	bound := *context
	bound.InputDigest = digest
	if err := bound.validate(); err != nil {
		return nil, err
	}
	return &reviewInputDocument{GettextJSON: *catalog, SchemaVersion: reviewInputSchemaVersion, Context: &bound}, nil
}

func (document *reviewInputDocument) encode(w io.Writer) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(document)
}

// WriteCompareJSONWithContext writes comparison output to a file or stdout.
// An implicit JSON comparison retains the usual empty output on no changes.
func WriteCompareJSONWithContext(target *CompareTarget, output string, includeEmpty bool) error {
	fixed, context, err := prepareReviewSourceContext(target)
	if err != nil {
		return err
	}
	prep := reviewPreparation{target: fixed, context: context}
	catalog, err := prep.extractCatalog()
	if err != nil {
		return err
	}
	if !includeEmpty && len(catalog.Entries) == 0 {
		return WriteFile(output, nil)
	}
	document, err := newReviewInputDocument(catalog, context)
	if err != nil {
		return err
	}
	var data bytes.Buffer
	if err := document.encode(&data); err != nil {
		return err
	}
	return WriteFile(output, data.Bytes())
}

func writeReviewInputDocument(path string, catalog *GettextJSON, context *ReviewContext) error {
	document, err := newReviewInputDocument(catalog, context)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	writeErr := document.encode(tmp)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	// Publish atomically without replacing an input created by another run.
	if err := os.Link(tmp.Name(), path); err != nil {
		return err
	}
	*context = *document.Context
	return nil
}
