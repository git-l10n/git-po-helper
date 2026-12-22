package util

import (
	"math"
	"strconv"
	"testing"
)

func TestGettextTargetVersionCompare(t *testing.T) {
	parse := func(value string) GettextTargetVersion {
		t.Helper()
		v, err := ParseGettextTargetVersion(value)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tc := range []struct {
		left, right string
		want        int
	}{
		{"0.9", "0.14", -1},
		{"0.14", "0.14.4", -1},
		{"0.14.4", "0.15", -1},
		{"0.15.0", "0.15", 0},
		{"0.014.4.0.0", "0.14.4", 0},
		{"0.14.0.1", "0.14", 1},
		{"0.26", "1.0", -1},
		{"1." + strconv.Itoa(math.MaxInt), "1.0", 1},
	} {
		left, right := parse(tc.left), parse(tc.right)
		if left.Compare(right) != tc.want || right.Compare(left) != -tc.want {
			t.Errorf("Compare(%q, %q) = %d, reverse = %d, want %d and %d",
				tc.left, tc.right, left.Compare(right), right.Compare(left), tc.want, -tc.want)
		}
	}
}

func TestInvalidGettextTargetVersion(t *testing.T) {
	for _, value := range []string{
		"", "1", ".14", "0.", "0..14", "0.14.", "+0.14", "0.-0", "0.14.+4",
		"0.14.4rc1", "0.14 ", " 0.14", "0.1_4", "0.14." + strconv.FormatUint(uint64(math.MaxInt)+1, 10),
	} {
		if _, err := ParseGettextTargetVersion(value); err == nil {
			t.Errorf("accepted invalid gettext target version %q", value)
		}
	}
}
