# Prefix static expected lines only. Keep the empty row after each excerpt.
expect_typo_rows () {
	sed -e "s/^/ $1 [$2] /" -e "s/ $//"
}

# The same two shell variable mismatches occur in worktree and commit checks.
expect_shell_typos () {
	expect_typo_rows "$1" "$2" <<-\EOF
	mismatched patterns: $command, $res
	>> msgid: exit code $res from $command is < 0 or >= 128
	>> msgstr: 命令的退出码res 应该 < 0 或 >= 128

	mismatched patterns: $branch, $remote_name, $sm_path, sm_path
	>> msgid: Unable to find current ${remote_name}/${branch} revision in submodule path ${sm_path}
	>> msgstr: 无法在子模块路径 sm_path 中找到当前的 远程/分支 版本

	EOF
}
