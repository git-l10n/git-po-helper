package util

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// GettextTargetVersion is a minimum gettext version for format checks.
type GettextTargetVersion struct {
	parts []int
}

// ParseGettextTargetVersion parses an explicit minimum. Callers resolve
// an empty setting using project policy before parsing.
func ParseGettextTargetVersion(value string) (GettextTargetVersion, error) {
	var version GettextTargetVersion
	for part := range strings.SplitSeq(value, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || part[0] == '+' || part[0] == '-' {
			return GettextTargetVersion{}, fmt.Errorf("invalid gettext target version %q: expected decimal integers separated by dots", value)
		}
		version.parts = append(version.parts, n)
	}
	if len(version.parts) < 2 {
		return GettextTargetVersion{}, fmt.Errorf("invalid gettext target version %q: expected at least two components", value)
	}
	// Strip trailing zeros so lexical slice order treats missing parts as zero.
	for len(version.parts) > 2 && version.parts[len(version.parts)-1] == 0 {
		version.parts = version.parts[:len(version.parts)-1]
	}
	return version, nil
}

// Compare returns -1, 0 or 1 according to the numeric version order.
func (v GettextTargetVersion) Compare(other GettextTargetVersion) int {
	return slices.Compare(v.parts, other.parts)
}
