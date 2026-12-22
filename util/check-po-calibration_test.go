package util

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const calibrationPOT = `#, c-format
msgid "%s"
msgstr ""

#, no-c-format
msgctxt ""
msgid "%s"
msgstr ""

#, possible-sh-format
msgid "$name"
msgstr ""

#, c-format
msgid "%d file"
msgid_plural "%d files"
msgstr[0] ""
msgstr[1] ""

#, perl-format
msgid "Hello %s"
msgstr ""
`

const calibrationPO = `msgid ""
msgstr "Content-Type: text/plain; charset=UTF-8\nPlural-Forms: nplurals=2; plural=(n != 1);\n"

#, fuzzy
msgid "%s"
msgstr "%d"

#, no-c-format
msgctxt ""
msgid "%s"
msgstr "%d"

msgid "$name"
msgstr "$other"

msgid "%d file"
msgid_plural "%d documents"
msgstr[0] "one"
msgstr[1] "many"

#, perl-format
msgid "Hello %s"
msgstr "Hello %d"
`

type calibrationInput struct {
	Manifest string
	Files    map[string][]byte
}

func calibrationInputs(dir string, explicit bool) (calibrationInput, error) {
	if !explicit {
		return calibrationInput{
			Manifest: fmt.Sprintf("builtin-%x", sha256.Sum256([]byte(calibrationPOT+"\x00"+calibrationPO))),
			Files:    map[string][]byte{"po/git.pot": []byte(calibrationPOT), "po/fr.po": []byte(calibrationPO)},
		}, nil
	}
	var data calibrationInput
	if !filepath.IsAbs(dir) {
		return data, fmt.Errorf("FORMAT_SNAPSHOT must be absolute")
	}
	// Pass exactly the bytes verified for CLI replay, including blob checks.
	cmd := exec.Command("python3", "-B", "-c", `
import base64, json, replay, sys
from pathlib import Path
digest, inputs = replay.verify(Path(sys.argv[1]))
print(json.dumps(dict(Manifest=digest, Files={
    k: base64.b64encode(v).decode() for k, v in inputs.items()})))
`, dir)
	cmd.Dir = "../test/format-eval"
	raw, err := cmd.CombinedOutput()
	if err != nil {
		return data, fmt.Errorf("verify snapshot: %w: %s", err, raw)
	}
	err = json.Unmarshal(raw, &data)
	return data, err
}

func TestFormatCalibration(t *testing.T) {
	dir, explicit := os.LookupEnv("FORMAT_SNAPSHOT")
	input, err := calibrationInputs(dir, explicit)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := parseSnapshot(input.Files["po/git.pot"], "po/git.pot")
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := NewFormatCoverage("0.14")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]any{}
	total := 0
	for path, data := range input.Files {
		if !strings.HasSuffix(path, ".po") {
			continue
		}
		locale := strings.TrimSuffix(filepath.Base(path), ".po")
		entries, err := decodePoCatalog(path, "", data)
		if err != nil || len(entries) == 0 {
			t.Fatalf("%s: empty or invalid catalog: %v", path, err)
		}
		total += len(entries)
		decodedProject(entries)
		var out FormatFindings
		checkFormatHeader(locale, coverage, entries, &out)
		checkFormatNewlines(locale, coverage, entries, &out)
		d := checkFormatPlurals(locale, coverage, entries, &out)
		formatParsers().check(locale, coverage, entries, d, &out)
		for _, e := range entries {
			compareTrustedFlags(locale, nil, e, &out)
		}
		snap.checkTrusted(locale, coverage, entries, d, &out)
		items := out.Ordered()
		if !explicit {
			if len(items) != 5 || items[0].Reason != "mismatch" || items[0].HasContext ||
				items[1].Variable != "name" || items[2].Variable != "other" || items[3].Reason != "possible mismatch" ||
				items[4].Reason != "type" || strings.Join(items[4].Sources, ",") != "Go,Git POT" {
				t.Fatalf("unexpected calibration: %+v", items)
			}
		}
		findings := []any{}
		for _, f := range items {
			key, err := json.Marshal(f.FormatFindingKey)
			if err != nil {
				t.Fatal(err)
			}
			findings = append(findings, map[string]any{
				"id": fmt.Sprintf("%x", sha256.Sum256(key)), "severity": f.Level.String(),
				"key": f.FormatFindingKey, "sources": f.Sources, "targets": f.TargetGroups,
			})
		}
		cases[path] = map[string]any{"path": path, "findings": findings}
	}
	if len(cases) == 0 {
		t.Fatal("no calibration cases")
	}
	record, err := json.Marshal(map[string]any{"manifest": input.Manifest, "cases": cases, "entries": total})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("manifest=%s cases=%d entries=%d", input.Manifest, len(cases), total)
	t.Logf("calibration=%s", record)
}
