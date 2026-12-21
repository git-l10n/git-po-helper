package util

import "testing"

func TestParseMappedContacts(t *testing.T) {
	const first = "王小明 <new@example.org>\n"
	const second = "Original <other@example.org>\n"
	got, err := parseMappedContacts(first+second, 2)
	if err != nil || len(got) != 2 || got[0]+"\n" != first || got[1]+"\n" != second {
		t.Fatalf("unexpected mapped contacts %q, err %v", got, err)
	}
	for _, output := range []string{"", first, first + second + first, first + "\n", first + "broken\n"} {
		if got, err := parseMappedContacts(output, 2); err == nil || got != nil {
			t.Errorf("expected entire batch to be rejected for %q, got %q", output, got)
		}
	}
}
