# Expand the existing static catalog fixtures, never the program output.
expect_typo_report () {
	perl -ne '
		BEGIN { $pattern = !@ARGV }
		# Each static excerpt may carry several rules. Keep only the
		# final advice for each one in a direct catalog report.
		sub advice {
			my ($rule, $text, $preferred) = @_;
			# History keeps one fix per excerpt. Literal and case
			# advice take precedence over generic pattern advice.
			if ($prefix =~ /\@rev/) {
				return if @fixes && !$preferred;
				@fixes = ();
			}
			push @fixes, [$rule, $text];
		}
		sub finish_group {
			return unless $excerpt;
			die "missing separator" unless $blank;
			for my $fix (@fixes) {
				my ($rule, $text) = @$fix;
				if ($prefix !~ /\@rev/) {
					$rows[$last{$rule}] = "" if exists $last{$rule};
					$last{$rule} = scalar @rows;
				}
				push @rows, " Fix: $text\n";
			}
			@fixes = ();
			$blank = $excerpt = "";
		}
		END { finish_group(); print @rows }
		if (/msgid\/msgstr pattern check$/) {
			$pattern = 1;
			push @rows, $_;
			next;
		}
		if ($pattern && /^( (?:ERROR|WARNING) \[[^]]+\])(?: (.*))?$/) {
			($prefix, $line) = ($1, $2 // "");
			if ($line =~ /^(.*): expected (".*"), found (".*")$/) {
				finish_group();
				push @rows, "$prefix $1\n Expected: $2\n Found: $3\n";
				(my $rule = $1) =~ s/^msgstr\[\d+\] //;
				advice($rule, "Restore the expected literals and review any other mismatches.", 1);
			} elsif ($line =~ /^(?:msgstr\[\d+\] )?(mismatched patterns:|initial letter case mismatch|field overlap needs review:)/) {
				finish_group();
				push @rows, $_;
				my $case = $1 eq "initial letter case mismatch";
				advice($1, $case ? "Check whether the change in capitalization was intentional."
					: "Check whether the highlighted patterns changed unintentionally.", $case);
			} else {
				push @rows, "\n" if $blank;
				$excerpt = 1;
				if ($line =~ s/^>> msgid: ?//) { push @rows, " Source:\n" }
				if ($line =~ s/^>> msgstr: ?//) { push @rows, " Translation:\n" }
				$blank = !length($line);
				push @rows, " $line\n" unless $blank;
			}
			next;
		}
		finish_group();
		$pattern = 0;
		push @rows, $_;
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
