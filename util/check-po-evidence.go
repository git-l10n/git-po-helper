package util

import (
	"fmt"
	"sync/atomic"
)

// FormatEvidence records one observed msgfmt result for a fixture in
// test/format-eval. Missing observations have no implied result.
type FormatEvidence struct {
	Rule, Fixture string
	Rejected      bool
}

// FormatGroup contains only measured versions with identical observations.
type FormatGroup struct {
	Versions []string
	Evidence []FormatEvidence
}

var formatMatrix = []FormatGroup{
	{[]string{"0.14.4", "0.15", "0.16", "0.17", "0.18", "0.19", "0.21", "0.22", "0.23"}, []FormatEvidence{
		{"newline", "empty-later-form", true},
		{"header", "duplicate-entry", true},
		{"header", "duplicate-field", false},
		{"header", "invalid-utf8", true},
		{"header", "invalid-ascii", true},
		{"header", "latin1", false},
		{"c-format", "valid", false},
		{"c-format", "invalid", true},
		{"c-format", "legacy", false},
		{"fuzzy", "mixed", true},
	}},
	{[]string{"0.26", "1.0"}, []FormatEvidence{
		{"newline", "empty-later-form", true},
		{"header", "duplicate-entry", true},
		{"header", "duplicate-field", false},
		{"header", "invalid-utf8", true},
		{"header", "invalid-ascii", true},
		{"header", "latin1", false},
		{"c-format", "valid", false},
		{"c-format", "invalid", true},
		{"c-format", "legacy", true},
		{"fuzzy", "mixed", false},
	}},
}

// FormatCoverage is shared by all files and phases of one invocation.
// Leave it nil when checks are disabled.
type FormatCoverage struct {
	target GettextTargetVersion
	groups []FormatGroup
	gap    string
	warned atomic.Bool
}

func measuredVersion(value string) GettextTargetVersion {
	v, err := ParseGettextTargetVersion(value)
	if err != nil {
		panic(err)
	}
	return v
}

// NewFormatCoverage filters individual points even within a capability group.
func NewFormatCoverage(minimum string) (*FormatCoverage, error) {
	target, err := ParseGettextTargetVersion(minimum)
	if err != nil {
		return nil, err
	}
	coverage := &FormatCoverage{target: target}
	covered := target.Compare(measuredVersion("0.14")) == 0
	for _, profile := range formatMatrix {
		group := FormatGroup{Evidence: profile.Evidence}
		for _, point := range profile.Versions {
			cmp := target.Compare(measuredVersion(point))
			if cmp == 0 {
				covered = true
			}
			if cmp <= 0 {
				group.Versions = append(group.Versions, point)
			}
		}
		if len(group.Versions) > 0 {
			coverage.groups = append(coverage.groups, group)
		}
	}
	if !covered {
		last := formatMatrix[len(formatMatrix)-1].Versions
		coverage.gap = fmt.Sprintf("gettext minimum %s is unverified (tested points from %s to %s)", minimum, formatMatrix[0].Versions[0], last[len(last)-1])
	}
	return coverage, nil
}

// Groups selects observations for one rule. Treat returned data as read-only.
func (c *FormatCoverage) Groups(rule string) []FormatGroup {
	var groups []FormatGroup
	if c == nil {
		return nil
	}
	for _, group := range c.groups {
		selected := FormatGroup{Versions: group.Versions}
		for _, item := range group.Evidence {
			if item.Rule == rule {
				selected.Evidence = append(selected.Evidence, item)
			}
		}
		if len(selected.Evidence) > 0 {
			groups = append(groups, selected)
		}
	}
	return groups
}

// GenericOnly distinguishes an empty version set from an unmeasured rule.
func (c *FormatCoverage) GenericOnly() bool { return c != nil && len(c.groups) == 0 }

// TakeWarning returns the coverage warning at most once per invocation.
func (c *FormatCoverage) TakeWarning() string {
	if c != nil && c.gap != "" && !c.warned.Swap(true) {
		return c.gap
	}
	return ""
}
