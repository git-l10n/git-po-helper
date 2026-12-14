package util

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestReviewInputRejectsTruncationBeforeContext(t *testing.T) {
	target, paths := lifecycleFixture(t)
	if err := PrepareReviewInputWithContext(target, paths.InputPO); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(paths.InputPO)
	if err != nil {
		t.Fatal(err)
	}
	marker := strings.Index(string(data), `"schema_version"`)
	if marker < 0 {
		t.Fatal("missing schema version")
	}
	truncated := data[:marker]
	writeLifecycleFile(t, paths.InputPO, string(truncated))
	result := `{"total_entries":1,"issues":[]}`
	writeLifecycleFile(t, paths.ResultJSON, result)
	writeLifecycleFile(t, paths.ReviewResultJSONPath(1),
		`{"issues":[{"msgid":"File","score":1,"suggest_msgstr":"Reviewed"}]}`)

	if _, err := prepareReview(target, paths); !errors.Is(err, errInvalidReviewInputJSON) {
		t.Fatalf("resume error = %v, want invalid JSON", err)
	}
	if _, err := GetReviewReport(paths.BaseDir); !errors.Is(err, errInvalidReviewInputJSON) {
		t.Fatalf("report error = %v, want invalid JSON", err)
	}
	if actual, err := os.ReadFile(paths.ResultJSON); err != nil || string(actual) != result || Exist(paths.OutputPO) {
		t.Fatalf("report changed artifacts: result=%q, error=%v", actual, err)
	}

	catalog, err := ParseGettextJSONBytes(truncated)
	if err != nil || len(catalog.Entries) != 1 || catalog.Entries[0].MsgID != "File" {
		t.Fatalf("generic gettext parser rejected recoverable input: %+v, %v", catalog, err)
	}
}

func TestReviewInputJSONCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    string
		invalid bool
	}{
		{"historical empty", "", false},
		{"whitespace only", " \n\t", false},
		{"ordinary JSON", `{"header_comment":"","header_meta":"","entries":[{"msgid":"File","msgstr":["New"]}]}`, false},
		{"trailing garbage", `{"entries":[]} corrupt`, true},
		{"invalid entries", `{"entries":{}}`, true},
		{"null document", `null`, true},
		{"invalid UTF-8", "{\"entries\":[],\"header_comment\":\"\xff\"}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			context, err := embeddedReviewContext([]byte(tc.data), "review-input.json")
			if context != nil || (err != nil) != tc.invalid || tc.invalid && !errors.Is(err, errInvalidReviewInputJSON) {
				t.Fatalf("unexpected context or error: %+v, %v", context, err)
			}
		})
	}
}

func TestEmbeddedReviewInputRejectsInvalidSchema(t *testing.T) {
	target, paths := lifecycleFixture(t)
	if err := PrepareReviewInputWithContext(target, paths.InputPO); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(paths.InputPO)
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []string{
		strings.Replace(string(data), `"schema_version": 1`, `"schema_version": 2`, 1),
		`{"header_comment":"","header_meta":"","entries":[],"schema_version":1,"context":null}`,
		`{"entries":[],"SCHEMA_VERSION":null,"CONTEXT":null}`,
	} {
		if _, err := embeddedReviewContext([]byte(variant), paths.InputPO); !errors.Is(err, errInvalidReviewInputJSON) {
			t.Fatalf("accepted invalid input: %s", variant)
		}
	}
}
