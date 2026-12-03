package util

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReviewContextValidateInput(t *testing.T) {
	const digest = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	dir := t.TempDir()
	po := filepath.Join(dir, "review-input.po")
	jsonPath := filepath.Join(dir, "review-input.json")
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	context := ReviewContext{
		State: ReviewContextBound, OldFile: "old.po", NewFile: "new.po",
		OldSourceDigest: ReviewSourceMissing, NewSourceDigest: reviewDigest([]byte("source")),
		InputFile: filepath.Base(po), InputFormat: "po", InputDigest: digest,
	}
	check := func(context ReviewContext, path, want string) {
		t.Helper()
		err := context.ValidateInput(path)
		if want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ValidateInput(%q) = %v, want %q", path, err, want)
		}
	}

	check(context, po, "access review input")
	if err := os.Mkdir(po, 0700); err != nil {
		t.Fatal(err)
	}
	check(context, po, "not a regular file")
	if err := os.Remove(po); err != nil {
		t.Fatal(err)
	}
	write(po, "abc")
	check(context, GetReviewPathSet(dir).InputPO, "")
	write(po, "abc\n")
	check(context, po, "digest does not match")

	write(jsonPath, "abc")
	check(context, GetReviewPathSet(dir).InputPO, "does not match bound input")
	context.InputFile, context.InputFormat = filepath.Base(jsonPath), "json"
	check(context, GetReviewPathSet(dir).InputPO, "")
	context.InputFormat = "po"
	check(context, jsonPath, "invalid review input_file")
	context.InputFormat, context.InputDigest = "json", "sha256:INVALID"
	check(context, jsonPath, "invalid review input_digest")
	context.State = ReviewContextPreparing
	context.InputFile, context.InputFormat, context.InputDigest = "", "", ""
	check(context, jsonPath, "has no input binding")
}

func TestReviewContextRoundTrip(t *testing.T) {
	dir := t.TempDir()
	paths := GetReviewPathSet(filepath.Join(dir, "zh_CN.po"))
	if want := filepath.Join(dir, "review-context.json"); paths.ContextJSON != want {
		t.Fatalf("ContextJSON = %q, want %q", paths.ContextJSON, want)
	}
	changed := false
	digest := "sha256:" + strings.Repeat("a", 64)
	worktree := ReviewContext{
		State: ReviewContextBound, OldFile: "po/zh_CN.po", NewFile: "po/zh_CN.po",
		OldRevision: "v2.52.0", BaseCommit: strings.Repeat("b", 40),
		HeadCommit: strings.Repeat("c", 40), UncommittedChanges: &changed,
		Commits:         []ReviewCommit{{Hash: strings.Repeat("c", 40), Subject: "l10n: update\t中文"}},
		NewSourceDigest: ReviewSourceMissing,
		InputFile:       "review-input.po", InputFormat: "po", InputDigest: digest,
	}
	twoFiles := ReviewContext{
		State: ReviewContextPreparing, OldFile: "old path.po", NewFile: "new path.po",
		OldSourceDigest: digest, NewSourceDigest: ReviewSourceMissing,
		Commits: []ReviewCommit{},
	}
	for _, context := range []ReviewContext{worktree, twoFiles} {
		if err := SaveReviewContext(paths.ContextJSON, &context); err != nil {
			t.Fatal(err)
		}
		got, err := LoadReviewContext(paths.ContextJSON)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(*got, context) {
			t.Fatalf("loaded context = %+v, want %+v", *got, context)
		}
	}
}

func TestReviewContextValidation(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	context := ReviewContext{
		State: ReviewContextBound, OldFile: "old.po", NewFile: "new.po",
		OldSourceDigest: digest, NewSourceDigest: ReviewSourceMissing,
		InputFile: "review-input.json", InputFormat: "json",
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
		{"invalid state", func(c *ReviewContext) { c.State = "" }},
		{"preparing with binding", func(c *ReviewContext) { c.State = ReviewContextPreparing }},
		{"missing input digest", func(c *ReviewContext) { c.InputDigest = "" }},
		{"invalid input digest", func(c *ReviewContext) { c.InputDigest = strings.ToUpper(digest) }},
		{"invalid source digest", func(c *ReviewContext) { c.NewSourceDigest = "sha256:0" }},
		{"missing source digest", func(c *ReviewContext) { c.NewSourceDigest = "" }},
		{"mismatched format", func(c *ReviewContext) { c.InputFormat = "po" }},
		{"unsafe input file", func(c *ReviewContext) { c.InputFile = "../review-input.json" }},
		{"unsupported input format", func(c *ReviewContext) { c.InputFormat = "xml" }},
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

func TestReviewContextIOErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "review-context.json")
	if _, err := LoadReviewContext(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing context error = %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "missing.json"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadReviewContext(path); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dangling context symlink error = %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, contents := range []string{`{"state":`, `{"state":"preparing"}`} {
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadReviewContext(path); err == nil || errors.Is(err, os.ErrNotExist) {
			t.Fatalf("invalid context %q error = %v", contents, err)
		}
	}
	failed := filepath.Join(dir, "blocked")
	if err := os.Mkdir(failed, 0700); err != nil {
		t.Fatal(err)
	}
	context := &ReviewContext{
		State: ReviewContextPreparing, OldFile: "old.po", NewFile: "new.po",
		OldSourceDigest: ReviewSourceMissing, NewSourceDigest: ReviewSourceMissing,
	}
	if err := SaveReviewContext(failed, context); err == nil {
		t.Fatal("replacing a directory succeeded")
	}
	info, err := os.Stat(failed)
	if err != nil || !info.IsDir() {
		t.Fatalf("write failure changed target: %v, %v", info, err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Fatalf("write failure left a temporary file: %v, %v", files, err)
	}
}

func TestReviewContextRejectsNamedPipe(t *testing.T) {
	mkfifo, err := exec.LookPath("mkfifo")
	if err != nil {
		t.Skip("mkfifo unavailable")
	}
	path := filepath.Join(t.TempDir(), "review-context.json")
	if out, err := exec.Command(mkfifo, path).CombinedOutput(); err != nil {
		t.Fatalf("create named pipe: %v: %s", err, out)
	}
	if _, err := LoadReviewContext(path); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("named pipe context error = %v", err)
	}
}

func TestReviewContextExcludedFromResultJSON(t *testing.T) {
	result := &ReviewResult{TotalEntries: 1, Context: &ReviewContext{State: ReviewContextPreparing}}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"total_entries":1,"issues":null}`; string(data) != want {
		t.Fatalf("serialized result = %s, want %s", data, want)
	}
}
