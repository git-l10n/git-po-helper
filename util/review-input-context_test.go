package util

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tamperReviewCatalog(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	writeLifecycleFile(t, path, strings.ReplaceAll(string(data), `"New"`, `"changed"`))
}

func TestPrepareReviewInputWithContext(t *testing.T) {
	target, paths := lifecycleFixture(t)
	input := paths.InputPO
	if err := PrepareReviewInputWithContext(target, input); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"schema_version", "context", "entries", "header_comment", "header_meta"} {
		if fields[key] == nil {
			t.Errorf("missing top-level field %s", key)
		}
	}
	if fields["catalog"] != nil {
		t.Fatal("unexpected nested catalog")
	}
	catalog, err := ParseGettextJSONBytes(data)
	if err != nil || len(catalog.Entries) != 1 || catalog.Entries[0].MsgStrSingle() != "New" {
		t.Fatalf("generic gettext JSON reader: %+v, %v", catalog, err)
	}
	if err := PrepareReviewInputWithContext(target, input); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "copied.json")
	writeLifecycleFile(t, copied, string(data))
	context, err := loadReviewInputContext(copied)
	if err != nil || context == nil || context.ValidateInput(copied) != nil {
		t.Fatalf("copied review input: %+v, %v", context, err)
	}
	tamperReviewCatalog(t, input)
	if err := PrepareReviewInputWithContext(target, input); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("expected altered catalog to fail validation, got %v", err)
	}
}
