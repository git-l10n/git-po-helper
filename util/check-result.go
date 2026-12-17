package util

// CheckResult classifies a check independently of its diagnostic output.
// The zero value means no blocking findings.
type CheckResult uint8

const (
	CheckPassed CheckResult = iota
	CheckFailed
	CheckError
)

// Merge retains execution errors ahead of confirmed rule violations.
func (r CheckResult) Merge(other CheckResult) CheckResult {
	if other > r {
		return other
	}
	return r
}
