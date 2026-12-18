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
		groups.add(file, alice, "one")
	}
	groups.add("po/fr.po", "", "one")
	if len(groups) != 0 {
		t.Fatalf("unexpected groups: %v", groups)
	}
	first := strings.Repeat("a", 40)
	second := first[:39] + "b"
	for _, author := range []string{igor, alice, "Alice <Alice@example.com>", "Al <alice@example.com>"} {
		groups.add("po/fr.po", author, first)
		groups.add("po/fr.po", author, first)
	}
	groups.add("po/de.po", alice, first)
	if got := groups.repeated(); len(got) != 0 {
		t.Fatalf("unexpected repeats: %v", got)
	}
	want := []translationKey{{"po/de.po", alice}, {"po/fr.po", alice}, {"po/fr.po", igor}}
	for _, key := range want {
		groups.add(key.file, key.author, second)
		groups.add(key.file, key.author, first)
		if !reflect.DeepEqual(groups[key], []string{first, second}) {
			t.Fatalf("wrong commit order or count: %v", groups[key])
		}
	}
	if got := groups.repeated(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
