//go:build typo_short_option
// +build typo_short_option

package util

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, shortOptionFields)
}
