//go:build typo_dynamic_config
// +build typo_dynamic_config

package util

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, dynamicConfigFields)
}
