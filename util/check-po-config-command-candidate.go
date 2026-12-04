//go:build typo_config_command
// +build typo_config_command

package util

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, configCommandFields)
}
