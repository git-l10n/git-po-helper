package util

import (
	"reflect"
	"strings"
	"testing"
)

func TestTranslationGroups(t *testing.T) {
	const alice = "Alice <alice@example.com>"
	const igor = "Igor <igor@example.com>"
	groups := make(translationGroups)
	for _, file := range []string{"po/TEAMS", "po/git.pot", "po/sub/fr.po", "else/fr.po"} {
		groups.add(file, alice, "one", 0)
	}
	groups.add("po/fr.po", "", "one", 0)
	if len(groups) != 0 {
		t.Fatalf("unexpected groups: %v", groups)
	}
	first := strings.Repeat("a", 40)
	second := first[:39] + "b"
	for _, author := range []string{igor, alice, "Alice <Alice@example.com>", "Al <alice@example.com>"} {
		groups.add("po/fr.po", author, first, 0)
		groups.add("po/fr.po", author, first, 0)
	}
	groups.add("po/de.po", alice, first, 0)
	if got := groups.repeated(); len(got) != 0 {
		t.Fatalf("unexpected repeats: %v", got)
	}
	want := []translationKey{{"po/de.po", alice}, {"po/fr.po", alice}, {"po/fr.po", igor}}
	for _, key := range want {
		groups.add(key.file, key.author, second, 0)
		groups.add(key.file, key.author, first, 0)
		if len(groups[key]) != 2 || groups[key][first].order != 0 || groups[key][second].order != 1 {
			t.Fatalf("wrong commit order or count: %v", groups[key])
		}
	}
	if got := groups.repeated(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseCommitWindow(t *testing.T) {
	for value, days := range map[string]int64{"1d": 1, "30d": 30, "60d": 60, "1m": 30, "2m": 60} {
		if got, err := parseCommitWindow(value); err != nil || got != days*secondsPerDay {
			t.Errorf("%q: got %d, %v", value, got, err)
		}
	}
	for _, value := range []string{"", "d", "0m", "-2d", "30", "2w", "1.5m", "1m2d", "99999999999999m", "9999999999999999999999d"} {
		if _, err := parseCommitWindow(value); err == nil {
			t.Errorf("accepted %q", value)
		}
	}
}

func TestTranslationWindows(t *testing.T) {
	const window = 30 * secondsPerDay
	for _, tc := range []struct {
		name  string
		times []int64
		want  []string
		peaks []int
	}{
		{"exclusive endpoint", []int64{0, window}, nil, nil},
		{"last second", []int64{window - 1, 0}, []string{"ab"}, []int{2}},
		{"same second", []int64{0, 0, 0}, []string{"abc"}, []int{3}},
		{"overlapping warnings", []int64{window, 0, window / 2}, []string{"abc"}, []int{2}},
		{"overlapping errors", []int64{0, 10, 20, window}, []string{"abcd"}, []int{3}},
		{"late peak", []int64{0, window - 1, window, window + 1, window + 2}, []string{"abcde"}, []int{4}},
		{"independent windows", []int64{window + 1, 0, window, 0, window * 3, window + 2}, []string{"bd", "acf"}, []int{2, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := make(translationGroups)
			for i, ts := range tc.times {
				g.add("po/fr.po", "Alice", string(rune('a'+i)), ts)
			}
			var ids []string
			var peaks []int
			for _, w := range translationWindows(g[translationKey{"po/fr.po", "Alice"}], window) {
				var id string
				for _, c := range w.commits {
					id += c.oid
				}
				ids = append(ids, id)
				peaks = append(peaks, w.peak)
			}
			if !reflect.DeepEqual(ids, tc.want) || !reflect.DeepEqual(peaks, tc.peaks) {
				t.Fatalf("got %v peaks %v, want %v peaks %v", ids, peaks, tc.want, tc.peaks)
			}
		})
	}
}
