package util

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReviewContextValidation(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	context := ReviewContext{
		OldFile: "old.po", NewFile: "new.po",
		OldSourceDigest: digest, NewSourceDigest: ReviewSourceMissing,
		InputDigest: "sha256:" + strings.Repeat("b", 64),
	}
	if err := context.validate(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*ReviewContext)
	}{
		{"missing path", func(c *ReviewContext) { c.NewFile = "" }},
		{"missing input digest", func(c *ReviewContext) { c.InputDigest = "" }},
		{"invalid input digest", func(c *ReviewContext) { c.InputDigest = strings.ToUpper(digest) }},
		{"invalid source digest", func(c *ReviewContext) { c.NewSourceDigest = "sha256:0" }},
		{"missing source digest", func(c *ReviewContext) { c.NewSourceDigest = "" }},
		{"incomplete Git endpoints", func(c *ReviewContext) { c.BaseCommit = strings.Repeat("c", 40) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := context
			tc.edit(&invalid)
			if err := invalid.validate(); err == nil {
				t.Fatal("accepted invalid context")
			}
		})
	}
}

func TestReviewContextExcludedFromResultJSON(t *testing.T) {
	result := &ReviewResult{TotalEntries: 1, Context: &ReviewContext{}}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"total_entries":1,"issues":null}`; string(data) != want {
		t.Fatalf("serialized result = %s, want %s", data, want)
	}
}
