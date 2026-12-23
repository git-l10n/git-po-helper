package util

import (
	"slices"
	"strings"
	"testing"
)

func TestFormatCoverage(t *testing.T) {
	const old = "0.14.4 0.15 0.16 0.17 0.18 0.19 0.21 0.22 0.23"
	const modern = "0.26 1.0"
	for _, tc := range []struct {
		minimum, groups string
		gap             bool
	}{
		{"0.14", old + "|" + modern, false},
		{"0.14.4", old + "|" + modern, false},
		{"0.20", "0.21 0.22 0.23|" + modern, true},
		{"0.23.0", "0.23|" + modern, false},
		{"0.24", modern, true},
		{"0.25", modern, true},
		{"1.0", "1.0", false},
		{"1.1", "", true},
	} {
		for range 2 {
			coverage, err := NewFormatCoverage(tc.minimum)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for i, group := range coverage.Groups("c-format") {
				got = append(got, strings.Join(group.Versions, " "))
				modernGroup := strings.HasSuffix(got[i], "1.0")
				fuzzy := coverage.Groups("fuzzy")[i]
				if len(fuzzy.Evidence) != 1 || fuzzy.Evidence[0] != (FormatEvidence{"fuzzy", "mixed", !modernGroup}) {
					t.Fatalf("unexpected fuzzy result: %v", fuzzy)
				}
				want := []FormatEvidence{{"c-format", "valid", false}, {"c-format", "invalid", true},
					{"c-format", "legacy", modernGroup}}
				if !slices.Equal(group.Evidence, want) {
					t.Fatalf("unexpected evidence: %v", group)
				}
			}
			if strings.Join(got, "|") != tc.groups || coverage.GenericOnly() != (tc.groups == "") || len(coverage.Groups("unknown")) != 0 {
				t.Errorf("%s: unexpected groups %v", tc.minimum, got)
			}
			warning := coverage.TakeWarning()
			if (warning != "") != tc.gap || coverage.TakeWarning() != "" {
				t.Errorf("%s: unexpected warning behavior %q", tc.minimum, warning)
			}
			if tc.gap {
				for _, point := range []string{tc.minimum, "0.14.4", "1.0"} {
					if !strings.Contains(warning, point) {
						t.Errorf("missing %s in %q", point, warning)
					}
				}
			}
		}
	}
	var disabled *FormatCoverage
	if disabled.GenericOnly() || disabled.TakeWarning() != "" || disabled.Groups("c-format") != nil {
		t.Fatal("disabled checks produced coverage")
	}
}
