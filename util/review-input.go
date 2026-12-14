package util

import (
	"encoding/json"
	"os"
	"path/filepath"
)

func writeReviewInputDocument(path string, catalog *GettextJSON, context *ReviewContext) error {
	digest, err := reviewCatalogDigest(catalog)
	if err != nil {
		return err
	}
	bound := *context
	bound.InputDigest = digest
	if err := bound.validate(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	encoder := json.NewEncoder(tmp)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	writeErr := encoder.Encode(reviewInputDocument{*catalog, reviewInputSchemaVersion, &bound})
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
	*context = bound
	return nil
}
