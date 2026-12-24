#!/bin/sh

test_description="check output for --github-action-event"

. ./lib/test-lib.sh

HELPER="po-helper --github-action-event=pull_request_target"
POT_FILE="--pot-file=use_if_exist"
POT_NO="--pot-file=no"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	(
		cd workdir &&
		git switch po-2.31.1 &&
		test -f po/git.pot
	)
'

test_expect_success "bad syntax of zh_CN.po" '
	cat >workdir/po/zh_CN.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Report-Msgid-Bugs-To: Git Mailing List <git@vger.kernel.org>\n"
	"POT-Creation-Date: 2021-03-04 22:41+0800\n"
	"PO-Revision-Date: 2021-03-04 22:41+0800\n"
	"Last-Translator: Automatically generated\n"
	"Language-Team: none\n"
	"Language: zh_CN\n"
	"MIME-Version: 1.0\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Plural-Forms: nplurals=2; plural=(n != 1);\n"

	#: remote.c:399
	msgid "more than one receivepack given, using the first"
	msgstr "提供了一个以上的 receivepack，使用第一个"

	#: remote.c:407
	msgid "more than one uploadpack given, using the first"
	msgstr "提供了一个以上的 uploadpack，使用第一个"

	msgid "po-helper test: not a real l10n message: xyz"
	msgstr "po-helper 测试：不是一个真正的本地化字符串: xyz""
	EOF

	test_expect_code 1 git -C workdir $HELPER \
		check-po $POT_FILE po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp "$TEST_DIRECTORY/t0060-bad-syntax.expect" actual
'

test_expect_success "after fixing syntax, report missing and obsolete translations" '
	sed "\$s/\"\"$/\"/" workdir/po/zh_CN.po >fixed &&
	mv fixed workdir/po/zh_CN.po &&
	test_expect_code 1 git -C workdir $HELPER check-po $POT_FILE po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp "$TEST_DIRECTORY/t0060-incomplete.expect" actual
'

test_expect_success "update zh_CN (with location)" '
	cat >workdir/po/zh_CN.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Report-Msgid-Bugs-To: Git Mailing List <git@vger.kernel.org>\n"
	"POT-Creation-Date: 2021-03-04 22:41+0800\n"
	"PO-Revision-Date: 2021-03-04 22:41+0800\n"
	"Last-Translator: Automatically generated\n"
	"Language-Team: none\n"
	"Language: zh_CN\n"
	"MIME-Version: 1.0\n"
	"Content-Type: text/plain; charset=UTF-8\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Plural-Forms: nplurals=2; plural=(n != 1);\n"

	#: remote.c:399
	msgid "more than one receivepack given, using the first"
	msgstr "提供了一个以上的 receivepack，使用第一个"

	#: remote.c:407
	msgid "more than one uploadpack given, using the first"
	msgstr "提供了一个以上的 uploadpack，使用第一个"
	EOF

	git -C workdir $HELPER update --pot-file=po/git.pot po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out |
		sed "/^\.\./ d" >actual &&
	cp "$TEST_DIRECTORY/t0060-update.expect" expect &&
	test_cmp expect actual
'

test_expect_success "check update of zh_CN.po" '
	git -C workdir $HELPER \
		check-po $POT_FILE --report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	cp "$TEST_DIRECTORY/t0060-check-update.expect" expect &&
	test_cmp expect actual
'

test_expect_success "check core update of zh_CN.po" '
	git -C workdir $HELPER \
		check-po $POT_FILE --core --report-file-locations=none po/zh_CN.po >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	cp "$TEST_DIRECTORY/t0060-check-core.expect" expect &&
	test_cmp expect actual
'

cat >expect <<-\EOF
❌ Team configuration
 ERROR commit <OID>: bad syntax at po/TEAMS:79 (unknown key "Respository"): Respository:    https://github.com/l10n-tw/git-po
 ERROR commit <OID>: bad syntax at po/TEAMS:80 (need two tabs between k/v): Leader:     Yi-Jyun Pan <pan93412 AT gmail.com>
⚠️ Author and committer
 WARNING commit <OID>: author (A U Thor <author@example.com>) and committer (C O Mitter <committer@example.com>) are different
❌ Commit subject
 ERROR commit <OID>: subject ("Add files ...") does not have prefix "l10n:"
 Fix: Start with lowercase "l10n:" followed by an ASCII space.
 Example: l10n: zh_CN: update translation
❌ Commit message body
 ERROR commit <OID>: empty body of the commit message, no s-o-b signature
 Reason: Signing off certifies your contribution under the Developer Certificate of Origin (DCO).
 Fix: Add your own Signed-off-by trailer in the final block after a blank line.
 Example: Signed-off-by: Your Name <you@example.com>
 Note: Sign only for yourself and only if you can certify the contribution.
 For a new commit:
 git commit -s
 For your own latest commit, check your identity and staged changes first:
 git commit --amend -s --no-edit
 For earlier commits, use edit in an interactive rebase.
 See: https://github.com/git/git/blob/master/Documentation/SubmittingPatches
INFO: checking commits: 0 passed, 1 failed.
❌ Result: FAILED
EOF

test_expect_success "check-commits (old-oid is zero)" '
	git init zero-base &&
	mkdir zero-base/po &&
	cp workdir/po/TEAMS zero-base/po/TEAMS &&
	git -C zero-base add po/TEAMS &&
	git -C zero-base commit -m "Add files from git-2.31.1" &&
	test_must_fail git -C zero-base $HELPER \
		check-commits $POT_NO 0000000000000000000000000000000000000000..HEAD >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "create new non-l10n commit" '
	(
		cd workdir &&
		echo A >A.txt &&
		git add A.txt &&
		test_tick &&
		git commit -m "A"
	)
'

cat >expect <<-\EOF
❌ Changes outside po/
 ERROR commit <OID>: found changes beyond the allowed localization paths
 Files:
 - A.txt
 Allowed paths: po/ and .github/workflows/l10n.yml
 Reason: Localization changes are reviewed separately from unrelated changes.
 Fix: Move unrelated changes to a separate contribution.
 Impact: Checking stopped at this commit. Remaining commits were not checked.
INFO: checking commits: 0 passed, 1 failed, 1 skipped.
❌ Result: FAILED
EOF

test_expect_success "check-commits (non-l10n commit)" '
	test_must_fail git -C workdir $HELPER \
		check-commits $POT_NO 0000000000000000000000000000000000000000..HEAD >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "check-commits --github-action-event=pull_request" '
	test_must_fail git -C workdir po-helper \
		check-commits --pot-file=no \
		--github-action-event=pull_request \
		0000000000000000000000000000000000000000..HEAD >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

test_expect_success "check-commits --github-action-event=pull_request_target" '
	test_must_fail git -C workdir po-helper \
		check-commits --pot-file=no \
		--github-action-event=pull_request_target \
		0000000000000000000000000000000000000000..HEAD >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

cat >expect <<-\EOF
⚠️ Changes outside po/
 WARNING commit <OID>: found changes beyond the allowed localization paths
 Files:
 - A.txt
 Allowed paths: po/ and .github/workflows/l10n.yml
 Reason: Localization changes are reviewed separately from unrelated changes.
 Fix: Move unrelated changes to a separate contribution.
 Impact: Checking stopped at this commit. Remaining commits were not checked.
INFO: checking commits: 0 passed, 0 failed, 2 skipped.
✅ Result: PASSED WITH WARNINGS
EOF

test_expect_success "check-commits --github-action-event=push" '
	git -C workdir po-helper \
		check-commits --pot-file=no \
		--github-action-event push \
		0000000000000000000000000000000000000000..HEAD >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&
	test_cmp expect actual
'

# Keep the invocation identical to the workflow, including the leading --.
workflow_check () {
	event=$1 &&
	BASE=$2 &&
	head_oid=$3 &&
	exit_code=0 &&
	{
		git-po-helper check-commits \
			--github-action-event="$event" -- \
			"$BASE..$head_oid" \
			>git-po-helper.out 2>&1 || exit_code=$?
	} &&
	test "$exit_code" = "$4"
}

test_expect_success "full CI ranges check all commits after an outside change" '
	git init coverage &&
	(
		cd coverage &&
		git commit --allow-empty -m base &&
		git tag common &&
		echo upstream >upstream &&
		git add upstream &&
		git commit -m upstream &&
		git tag target &&
		git switch -c topic common &&
		echo forbidden >outside &&
		git add outside &&
		git commit -m "bad subject" &&
		git rm outside &&
		git commit -s -m "l10n: revert" &&
		base=$(git rev-parse target) &&
		head=$(git rev-parse HEAD) &&
		common=$(git rev-parse common) &&
		for event in pull_request pull_request_target push
		do
			workflow_check "$event" "$base" "$head" 1 &&
			test_grep "bad subject" git-po-helper.out &&
			test_grep "tree.path-denied" git-po-helper.out &&
			test_grep ! "Checking stopped" git-po-helper.out &&
			test_grep ! "Changes outside po/" git-po-helper.out &&
			test_grep "merge base $common, head $head" git-po-helper.out &&
			test_grep "2 of 2 commits checked, 0 final paths" git-po-helper.out || exit 1
		done &&
		workflow_check push "$ZERO_OID" "$head" 0 &&
		test_grep "Checking stopped" git-po-helper.out &&
		test_grep ! "Range coverage" git-po-helper.out
	)
'

test_expect_success "full CI ranges reject truncated, invalid and ambiguous inputs before checking" '
	(
		cd coverage &&
		base=$(git rev-parse target) &&
		head=$(git rev-parse HEAD) &&
		common=$(git rev-parse common) &&
		(
			MAX_COMMITS=1 &&
			export MAX_COMMITS &&
			workflow_check pull_request_target "$base" "$head" 2 &&
			workflow_check push "$base" "$head" 2
		) &&
		test_grep "exceed MAX_COMMITS" git-po-helper.out &&
		test_grep "0 of 2 commits checked, final paths: unknown" git-po-helper.out &&
		test_grep ! "0 final paths" git-po-helper.out &&
		workflow_check pull_request_target "$base" "$common" 0 &&
		test_grep "no commit checked" git-po-helper.out &&
		test_grep "0 of 0 commits checked, 0 final paths" git-po-helper.out &&
		workflow_check pull_request_target "$ZERO_OID" "$head" 1 &&
		test_grep ! "Range coverage" git-po-helper.out &&
		workflow_check pull_request "$ZERO_OID" "$head" 1 &&
		test_grep ! "Range coverage" git-po-helper.out &&
		workflow_check pull_request_target "$base" "$ZERO_OID" 2 &&
		missing=$(echo missing | git hash-object --stdin) &&
		workflow_check pull_request_target "$base" "$missing" 2 &&
		workflow_check push "$base" "$missing" 2 &&
		tree=$(git rev-parse HEAD^{tree}) &&
		workflow_check pull_request_target "$tree" "$head" 2 &&
		root=$(git commit-tree "$tree" -m unrelated) &&
		workflow_check pull_request_target "$root" "$head" 2 &&
		a=$(git commit-tree "$tree" -p "$base" -p "$head" -m first) &&
		b=$(git commit-tree "$tree" -p "$head" -p "$base" -m second) &&
		workflow_check pull_request_target "$a" "$b" 2 &&
		workflow_check push "$a" "$b" 2 &&
		test_grep "unique merge base" git-po-helper.out
	)
'

test_expect_success "full CI ranges ignore upstream paths inherited by a sync merge in ordinary, bare and partial clones" '
	(
		cd coverage &&
		git switch -c sync common &&
		mkdir po &&
		echo text >po/README.md &&
		git add po &&
		git commit -s -m "l10n: docs" &&
		git merge --no-ff -m "Merge target" -m "Synchronize upstream." target &&
		git config uploadpack.allowFilter true
	) &&
	git clone --bare coverage bare.git &&
	git clone --bare --filter=blob:none "file://$PWD/coverage" partial.git &&
	for repo in coverage bare.git partial.git
	do
		(
			cd "$repo" &&
			base=$(git rev-parse target) &&
			head=$(git rev-parse sync) &&
			workflow_check pull_request_target "$base" "$head" 0 &&
			test_grep "WARNING .*Files requiring review.*tree.review-required" git-po-helper.out &&
			test_grep "^po/README.md  *1  *Yes" git-po-helper.out &&
			test_grep ! "tree.path-denied" git-po-helper.out &&
			test_grep "2 of 2 commits checked, 1 final path" git-po-helper.out &&
			test_grep ! "Changes outside" git-po-helper.out
		) || return 1
	done
'

test_expect_success "shallow CI history cannot establish complete coverage" '
	git clone --depth=2 --bare "file://$PWD/coverage" shallow.git &&
	(
		cd shallow.git &&
		base=$(git rev-parse HEAD^1) &&
		head=$(git rev-parse HEAD) &&
		for event in pull_request pull_request_target push
		do
			workflow_check "$event" "$base" "$head" 2 &&
			test_grep "fetch complete history" git-po-helper.out || exit 1
		done
	)
'

test_expect_success "local and push checks fail if a shallow clone lacks the selected parent" '
	git init shallow-source &&
	(
		cd shallow-source &&
		echo inherited >outside &&
		git add outside &&
		git commit -m base &&
		mkdir po &&
		echo docs >po/README.md &&
		git add po &&
		git commit -s -m "l10n: docs"
	) &&
	git clone --depth=1 "file://$PWD/shallow-source" shallow-local &&
	(
		cd shallow-local &&
		head=$(git rev-parse HEAD) &&
		parent=$(git -C ../shallow-source rev-parse HEAD^) &&
		short=$(echo "$head" | cut -c1-7) &&
		test_expect_code 2 env -u GITHUB_EVENT_NAME git po-helper check-commits HEAD 2>err &&
		test_grep "commit $short: cannot check changes" err &&
		test_grep "shallow clone.*parent $parent" err &&
		test_grep "git fetch --unshallow" err &&
		test_grep ! "1 passed" err &&
		workflow_check push "$ZERO_OID" "$head" 2 &&
		test_grep "shallow clone.*parent $parent" git-po-helper.out &&
		workflow_check pull_request_target "$head" "$head" 2 &&
		test_grep "cannot verify range ancestry in a shallow clone" git-po-helper.out &&
		workflow_check pull_request_target "$parent" "$head" 2 &&
		test_grep "missing or invalid range commit" git-po-helper.out &&
		workflow_check push "$parent" "$head" 2 &&
		test_grep "missing or invalid range commit" git-po-helper.out &&
		echo change >>outside &&
		git commit -as -m "l10n: change outside" &&
		test_expect_code 2 env -u GITHUB_EVENT_NAME git po-helper check-commits HEAD^..HEAD 2>err &&
		test_grep "cannot verify range ancestry in a shallow clone" err &&
		git fetch --unshallow &&
		test_expect_code 1 env -u GITHUB_EVENT_NAME git po-helper check-commits HEAD^..HEAD >report &&
		test_grep "tree.path-denied .*outside" report &&
		test_grep ! "Changes outside po/" report &&
		env -u GITHUB_EVENT_NAME git po-helper check-commits "$parent..$head" >report &&
		test_grep "1 passed" report &&
		test_grep "Range coverage" report
	)
'

test_expect_success "failed final tree comparison reports an unknown path count" '
	(
		cd coverage &&
		base=$(git rev-parse target) &&
		head=$(git rev-parse topic) &&
		common=$(git rev-parse common) &&
		real_git=$(command -v git) &&
		mkdir bin &&
		write_script bin/git <<-EOF &&
		case "\$*" in
		"diff-tree "*" $common $head --") exit 1 ;;
		esac
		exec "$real_git" "\$@"
		EOF
		PATH="$PWD/bin:$PATH" &&
		export PATH &&
		workflow_check pull_request_target "$base" "$head" 2 &&
		test_grep "git diff-tree failed" git-po-helper.out &&
		test_grep "2 of 2 commits checked, final paths: unknown" git-po-helper.out &&
		test_grep ! "0 final paths" git-po-helper.out
	)
'

# Only the merge introduces the outside path. Its po/ file comes from
# the topic commit, so finding errors there requires walking past the merge.
make_ci_merge () {
	git commit --allow-empty -m base &&
	base=$(git rev-parse HEAD) &&
	git commit --allow-empty -s -m "l10n: prepare" &&
	first=$(git rev-parse HEAD) &&
	git switch -c topic "$base" &&
	mkdir po &&
	echo "$2" >"po/$1" &&
	git add po &&
	git commit -s -m "$3" &&
	topic=$(git rev-parse HEAD) &&
	echo resolved >outside &&
	git add outside &&
	merged=$(git write-tree) &&
	head=$(git commit-tree "$merged" -p "$first" -p "$topic" -m "Merge topic" -m "Resolve changes.")
}

test_expect_success "push rejects an outside merge change and checks the merged commits" '
	git init push-merge &&
	(
		cd push-merge &&
		make_ci_merge README.md docs "bad subject" &&
		workflow_check push "$base" "$head" 1 &&
		test_grep "ERROR: tree.path-denied .*outside" git-po-helper.out &&
		test_grep ! "found changes beyond" git-po-helper.out &&
		test_grep "bad subject" git-po-helper.out &&
		test_grep "1 passed, 2 failed" git-po-helper.out &&
		test_grep ! "Checking stopped" git-po-helper.out &&
		workflow_check push "$topic" "$head" 1 &&
		test_grep "ERROR: tree.path-denied .*outside" git-po-helper.out &&
		test_grep ! "found changes beyond" git-po-helper.out &&
		test_grep "1 passed, 1 failed" git-po-helper.out &&
		test_grep ! "Checking stopped" git-po-helper.out
	)
'

test_expect_success "push checks a malformed PO inherited by a merge with an outside change" '
	git init push-merge-po &&
	(
		cd push-merge-po &&
		make_ci_merge fr.po "msgid \"unfinished\"" "l10n: translate" &&
		test_expect_code 1 git po-helper check-commits $POT_NO --github-action-event=push -- "$base..$head" >report &&
		short=$(echo "$topic" | cut -c1-7) &&
		test_grep "ERROR: tree.path-denied .*outside" report &&
		test_grep ! "found changes beyond" report &&
		test_grep "ERROR .*fr.po@$short" report &&
		test_grep "1 passed, 2 failed" report &&
		test_grep ! "Checking stopped" report
	)
'

test_expect_success "push checks the root message even when all paths are outside po/" '
	git init push-root &&
	(
		cd push-root &&
		echo unrelated >outside &&
		git add outside &&
		git commit -m "bad root" &&
		head=$(git rev-parse HEAD) &&
		workflow_check push "$ZERO_OID" "$head" 1 &&
		test_grep "WARNING .*found changes beyond" git-po-helper.out &&
		test_grep "bad root.*does not have prefix" git-po-helper.out &&
		test_grep "no s-o-b signature" git-po-helper.out &&
		test_grep ! "Checking stopped" git-po-helper.out &&
		git commit --amend -s -m "l10n: initial import" &&
		head=$(git rev-parse HEAD) &&
		workflow_check push "$ZERO_OID" "$head" 0 &&
		test_grep "WARNING .*found changes beyond" git-po-helper.out &&
		test_grep "1 passed" git-po-helper.out &&
		test_grep ! "Checking stopped" git-po-helper.out
	)
'

test_expect_success "non-push CI reports both outside paths and root message errors" '
	git init ci-root &&
	(
		cd ci-root &&
		echo unrelated >outside &&
		git add outside &&
		git commit -m "bad root" &&
		for event in pull_request pull_request_target workflow
		do
			test_expect_code 1 git po-helper check-commits $POT_NO --github-action-event="$event" -- -1 HEAD >report &&
			test_grep "ERROR .*found changes beyond" report &&
			test_grep "bad root.*does not have prefix" report &&
			test_grep "no s-o-b signature" report &&
			test_grep ! "Checking stopped" report || exit 1
		done
	)
'

test_expect_success "non-push CI checks inherited PO errors after an outside merge change" '
	git init ci-merge &&
	(
		cd ci-merge &&
		make_ci_merge fr.po "msgid \"unfinished\"" "l10n: translate" &&
		git branch target "$base" &&
		git branch merged "$head" &&
		short=$(echo "$topic" | cut -c1-7) &&
		for event in pull_request pull_request_target workflow
		do
			test_expect_code 1 git po-helper check-commits $POT_NO --github-action-event="$event" -- target..merged >report &&
			test_grep "tree.path-denied .*outside" report &&
			test_grep ! "found changes beyond" report &&
			test_grep "ERROR .*fr.po@$short" report &&
			test_grep "1 passed, 2 failed" report &&
			test_grep ! "Checking stopped" report || exit 1
		done
	)
'

test_done
