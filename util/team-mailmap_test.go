package util

import (
	"os/exec"
	"testing"
)

func TestReadTeamContacts(t *testing.T) {
	read := func(output string) ([]string, error) {
		return readTeamContacts(exec.Command("printf", "%s", output), []string{"a", "b"})
	}
	const first = "王小明 <new@example.org>\n"
	const second = "Original <other@example.org>\n"
	got, err := read(first + second)
	if err != nil || len(got) != 2 || got[0]+"\n" != first || got[1]+"\n" != second {
		t.Fatalf("unexpected mapped contacts %q, err %v", got, err)
	}
	got, err = read("<local>\nAlias <user at example.com>\n")
	if err != nil || len(got) != 2 || got[0] != "<local>" || got[1] != "Alias <user at example.com>" {
		t.Fatalf("unexpected Git contacts %q, err %v", got, err)
	}
	for _, output := range []string{
		"", first, first + second + first, first + "\n", first + "broken\n",
		first + " <>\n", first + "broken<>\n", first + "Name <  >\n",
		first + "Name<local>\n", first + "Name <one> <two>\n", first + "Name <a\rb>\n",
	} {
		if got, err := read(output); err == nil || got != nil {
			t.Errorf("expected entire batch to be rejected for %q, got %q", output, got)
		}
	}
}
