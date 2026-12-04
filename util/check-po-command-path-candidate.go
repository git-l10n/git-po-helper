//go:build typo_command_path
// +build typo_command_path

package util

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, commandPathFields)
}
