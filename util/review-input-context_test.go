package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareReviewInputWithContext(t *testing.T) {
	for _, format := range []string{"po", "json"} {
		t.Run(format, func(t *testing.T) {
			target, paths := lifecycleFixture(t)
			writeLifecycleFile(t, target.NewFile, reviewNewTranslation+"\n#~ msgid \"Obsolete\"\n#~ msgstr \"Old\"\n")
			input := filepath.Join(paths.BaseDir, "changes")
			contextPath := filepath.Join(paths.BaseDir, "metadata")
			prepare := func() error {
				return PrepareReviewInputWithContext(target, input, contextPath, format == "json")
			}
			if err := prepare(); err != nil {
				t.Fatal(err)
			}
			saved, err := LoadReviewContext(contextPath)
			if err != nil {
				t.Fatal(err)
			}
			if saved.InputFormat != format || saved.ValidateInput(input) != nil {
				t.Fatalf("unexpected input binding: %+v", saved)
			}
			data, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			entries, err := parseReviewInputEntries(data, input, format == "json")
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Fatalf("expected one active review entry alongside the obsolete risk, got %d", len(entries))
			}
			if err := prepare(); err != nil {
				t.Fatal(err)
			}

			_, preparing, err := prepareReviewSourceContext(target)
			if err != nil {
				t.Fatal(err)
			}
			if err := SaveReviewContext(contextPath, preparing); err != nil {
				t.Fatal(err)
			}
			writeLifecycleFile(t, input, "")
			if err := prepare(); err == nil || !strings.Contains(err.Error(), "differs from expected") {
				t.Fatalf("expected recovery to reject altered input, got %v", err)
			}
		})
	}
}
