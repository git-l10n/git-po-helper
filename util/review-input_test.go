package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewInputSemantics(t *testing.T) {
	const first = "msgctxt \"menu\"\nmsgid \"File\"\nmsgstr \"Datei\"\n"
	const second = "#, fuzzy\nmsgid \"item\"\nmsgid_plural \"items\"\nmsgstr[0] \"Eintrag\"\nmsgstr[1] \"Einträge\"\n"
	expected, err := parseReviewInputEntries([]byte(first+"\n"+second), "expected.po", false)
	if err != nil || len(expected) != 2 {
		t.Fatalf("parse expected entries: %v, %v", expected, err)
	}
	alternate := "msgid \"\"\nmsgstr \"Language: de\\n\"\n\n" +
		second + "\n#: source:42\n" + strings.Replace(first, "msgid \"File\"", "msgid \"\"\n\"Fi\"\n\"le\"", 1) +
		"\n#~ msgid \"obsolete\"\n#~ msgstr \"alt\"\n"
	const jsonInput = `{"entries":[{"msgid":"item","msgid_plural":"items","msgstr":["Eintrag","Einträge"],"fuzzy":true},{"msgctxt":"menu","msgid":"File","msgstr":"Datei"}]}`
	for _, tt := range []struct {
		name, path, data string
		valid            bool
	}{
		{"PO formatting", "input.po", alternate, true},
		{"JSON equivalent", "input.json", jsonInput, true},
		{"context", "input.po", strings.Replace(first, "\"menu\"", "\"\"", 1) + "\n" + second, false},
		{"plural identity", "input.po", first + "\n" + strings.Replace(second, "\"items\"", "\"things\"", 1), false},
		{"plural translation order", "input.json", strings.Replace(jsonInput, "\"Eintrag\",\"Einträge\"", "\"Einträge\",\"Eintrag\"", 1), false},
		{"fuzzy", "input.po", first + "\n" + strings.TrimPrefix(second, "#, fuzzy\n"), false},
		{"translation", "input.po", strings.Replace(first, "Datei", "Ordner", 1) + "\n" + second, false},
		{"missing", "input.po", first, false},
		{"extra", "input.po", first + "\n" + second + "\nmsgid \"extra\"\nmsgstr \"extra\"\n", false},
		{"duplicate", "input.po", first + "\n" + second + "\n" + first, false},
		{"broken PO", "input.po", first + "\n" + second + "\nbroken declaration", false},
		{"unquoted msgid", "input.po", strings.Replace(first, `msgid "File"`, "msgid File", 1) + "\n" + second, false},
		{"repeated translation", "input.po", first + "msgstr \"\"\n\n" + second, false},
		{"repeated plural translation", "input.po", first + "\n" + second + "msgstr[1] \"\"\n", false},
		{"negative plural index", "input.po", first + "\n" + strings.Replace(second, "msgstr[1]", "msgstr[-1]", 1), false},
		{"broken JSON", "input.json", strings.TrimSuffix(jsonInput, "}"), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := expected.validate([]byte(tt.data), tt.path, IsReviewJSONPath(tt.path)); (err == nil) != tt.valid {
				t.Fatalf("validate() = %v, want success %t", err, tt.valid)
			}
		})
	}
}

func TestReviewInputAdjacentContexts(t *testing.T) {
	const first = "msgctxt \"menu\"\nmsgid \"File\"\nmsgstr \"\"\n"
	const second = "msgctxt \"action\"\nmsgid \"File\"\nmsgstr \"Ablegen\"\n"
	expected, err := parseReviewInputEntries([]byte(first+"\n"+second), "expected.po", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := expected.validate([]byte(first+second), "input.po", false); err != nil {
		t.Fatalf("valid adjacent entries: %v", err)
	}
	missingTranslation := strings.TrimSuffix(first, "msgstr \"\"\n") + second
	if err := expected.validate([]byte(missingTranslation), "input.po", false); err == nil {
		t.Fatal("missing translation matched a declared empty translation")
	}
}

func TestPrepareExpectedReviewInput(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.po")
	newPath := filepath.Join(dir, "new.po")
	const oldPO = "msgid \"File\"\nmsgstr \"Alt\"\n"
	const newPO = "msgid \"File\"\nmsgstr \"Datei\"\n"
	for path, data := range map[string]string{oldPath: oldPO, newPath: newPO} {
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	expected, err := prepareExpectedReviewInput(&CompareTarget{OldFile: oldPath, NewFile: newPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := expected.validate([]byte(newPO), "review-input.po", false); err != nil {
		t.Fatal(err)
	}
	if err := expected.validate(nil, "review-input.po", false); err == nil {
		t.Fatal("empty input matched a changed translation")
	}
	expected, err = prepareExpectedReviewInput(&CompareTarget{OldFile: oldPath, NewFile: oldPath})
	if err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"empty.po":   "",
		"empty.json": `{"entries":[]}`,
		"header.po":  "msgid \"\"\nmsgstr \"Language: de\\n\"\n",
	} {
		if err := expected.validate([]byte(data), path, IsReviewJSONPath(path)); err != nil {
			t.Errorf("empty %s: %v", path, err)
		}
	}
	if err := expected.validate([]byte("malformed"), "review-input.po", false); err == nil {
		t.Fatal("malformed PO matched the empty extraction")
	}
}
