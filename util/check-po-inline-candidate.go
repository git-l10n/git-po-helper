//go:build typo_inline_config
// +build typo_inline_config

package util

// Build with -tags typo_inline_config for replay.py --family.
func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, inlineConfigFields)
}
