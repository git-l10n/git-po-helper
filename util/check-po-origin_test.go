package util

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestMappedTypoOccurrences(t *testing.T) {
	const dst = "„--mode=ok“ и „--mode=bad“"
	f := evaluateTypoForm(typoForm{locale: "bg", source: "--mode=ok --mode=ok", target: dst}, false)
	at := strings.LastIndex(dst, "--mode")
	if len(f) != 1 || f[0].observed != "--mode=bad" || !reflect.DeepEqual(f[0].target, &typoSpan{at, at + len("--mode=bad")}) {
		t.Fatalf("incorrect raw position for the second option: %+v", f)
	}
}

func TestKeepWordOccurrenceSegmentation(t *testing.T) {
	for _, tt := range []struct {
		target string
		count  int
	}{
		{"t_l đặt_lại", 1},
		// Preserve the legacy set decision when the first spelling is embedded.
		{"đặt_lại t_l", 0},
	} {
		f := findMismatchedVariables("fr", originalText("none"), originalText(tt.target))
		if len(f) != tt.count || (tt.count == 1 && (f[0].observed != "t_l" ||
			!reflect.DeepEqual(f[0].target, &typoSpan{0, 3}))) {
			t.Errorf("incorrect occurrence for %q: %+v", tt.target, f)
		}
	}
}

func TestCollapsedFieldOrigins(t *testing.T) {
	const raw = "%%(align:ШИРОЧИНА,ПОЗИЦИЯ)"
	_, m := normalizeTypoText(typoForm{locale: "bg", target: raw})
	if m.text != "%%(align:)" || m.origin(0, len(m.text)) != nil ||
		!reflect.DeepEqual(m.origin(len(m.text)-1, len(m.text)), &typoSpan{len(raw) - 1, len(raw)}) {
		t.Fatalf("collapsed format %q has incorrect raw spans: %+v", m.text, m.runs)
	}
	for _, field := range []string{"ШИРОЧИНА,ПОЗИЦИЯ", "ШИРОЧИНА"} {
		m := originalText(field).replace(regexp.MustCompile(`.+`), "<x>")
		got := m.origin(0, len(m.text))
		if (strings.Contains(field, ",") && got != nil) ||
			(!strings.Contains(field, ",") && !reflect.DeepEqual(got, &typoSpan{0, len(field)})) {
			t.Errorf("generated placeholder for %q has origin %+v", field, got)
		}
	}
}

func TestComposedTypoOrigins(t *testing.T) {
	const raw = "前„--arg=ИМЕ“"
	m := originalText(raw).replace("„", "\"").replace(regexp.MustCompile(`(--arg)=(\p{L}+)`), "${1}=<x>").replace(regexp.MustCompile(`<[^>]+>`), "<...>")
	if m.text != "前\"--arg=<...>“" {
		t.Fatal(m.text)
	}
	for _, tt := range []struct{ normalized, original string }{
		{"--arg", "--arg"}, {"--arg=<...>", "--arg=ИМЕ"}, {"...", ""},
	} {
		at := strings.Index(m.text, tt.normalized)
		got := m.origin(at, at+len(tt.normalized))
		if tt.original == "" {
			if got != nil {
				t.Errorf("partial generated text claimed %+v", got)
			}
		} else if got == nil || raw[got.start:got.end] != tt.original {
			t.Errorf("%q maps to %+v, want %q", tt.normalized, got, tt.original)
		}
	}
}

func TestUnlocatableTypoOrigins(t *testing.T) {
	for _, tt := range []struct{ pattern, replacement, want string }{
		{"X", "", "--ab"}, {"(a)(X)b", "$2$1", "--Xa"}, {"(a)Xb", "$1$1", "--aa"},
	} {
		m := originalText("--aXb").replace(regexp.MustCompile(tt.pattern), tt.replacement)
		if m.text != tt.want || m.origin(0, len(m.text)) != nil {
			t.Errorf("%q normalized to %q with origin %+v", tt.pattern, m.text, m.origin(0, len(m.text)))
		}
	}
}
