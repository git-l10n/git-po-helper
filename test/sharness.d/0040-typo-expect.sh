# Expand the existing static catalog fixtures, never the program output.
expect_typo_report () {
	perl -ne '
		BEGIN { $pattern = !@ARGV }
		sub finish_group {
			return unless $excerpt;
			die "missing separator" unless $blank;
			print " Fix: $fix\n";
			$blank = $excerpt = $fix = "";
		}
		END { finish_group() }
		if (/msgid\/msgstr pattern check$/) {
			$pattern = 1;
			print;
			next;
		}
		if ($pattern && /^( (?:ERROR|WARNING) \[[^]]+\])(?: (.*))?$/) {
			($prefix, $line) = ($1, $2 // "");
			if ($line =~ /^(.*): expected (".*"), found (".*")$/) {
				finish_group();
				print "$prefix $1\n Expected: $2\n Found: $3\n";
				$fix = "Restore the expected literals and review any other mismatches.";
			} elsif ($line =~ /^(?:msgstr\[\d+\] )?(mismatched patterns:|initial letter case mismatch|field overlap needs review:)/) {
				finish_group();
				print;
				$fix ||= $1 eq "initial letter case mismatch" ? "Check whether the change in capitalization was intentional."
					: "Check whether the highlighted patterns changed unintentionally.";
			} else {
				print "\n" if $blank;
				$excerpt = 1;
				if ($line =~ s/^>> msgid: ?//) { print " Source:\n" }
				if ($line =~ s/^>> msgstr: ?//) { print " Translation:\n" }
				$blank = !length($line);
				print " $line\n" unless $blank;
			}
			next;
		}
		finish_group();
		$pattern = 0;
		print;
	' "$@"
}

expect_typo_rows () {
	sed -e "s|^| $1 [$2] |" -e "s/] \([0-9][0-9]*\): /:\1] /" -e "s/ $//" | expect_typo_report
}

# The same two shell variable mismatches occur in worktree and commit checks.
expect_shell_typos () {
	expect_typo_rows "$1" "$2" <<-\EOF
	15: mismatched patterns: $command, $res
	>> msgid: exit code $res from $command is < 0 or >= 128
	>> msgstr: 命令的退出码res 应该 < 0 或 >= 128

	18: mismatched patterns: $branch, $remote_name, $sm_path, sm_path
	>> msgid: Unable to find current ${remote_name}/${branch} revision in submodule path ${sm_path}
	>> msgstr: 无法在子模块路径 sm_path 中找到当前的 远程/分支 版本

	EOF
}
