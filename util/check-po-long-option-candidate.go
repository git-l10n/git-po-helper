//go:build typo_long_option
// +build typo_long_option

package util

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, longOptionFields)
}
