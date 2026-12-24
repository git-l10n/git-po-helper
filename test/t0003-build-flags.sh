#!/bin/sh

test_description="incremental builds and release flags"

. ./lib/test-lib.sh

test_expect_success 'set up a minimal tree and count go build calls' '
	cp "$TEST_DIRECTORY/../Makefile" "$TEST_DIRECTORY/../VERSION-GEN" . &&
	mkdir bin data &&
	echo 1.2.3 >version &&
	touch go.mod go.sum main.go &&
	touch data/iso-3166.csv data/iso-3166.t data/iso-3166.go &&
	touch data/iso-639.csv data/iso-639.t data/iso-639.go &&
	write_script bin/go <<-\EOF &&
	case "$1" in
	env) echo mock ;;
	test) printf "%s\n" "$@" >>go-tests ;;
	build)
		echo "$*" >>calls &&
		test -z "$FAIL_BUILD" &&
		touch git-po-helper
		;;
	*) exit 1 ;;
	esac
	EOF
	PATH="$PWD/bin:$PATH" &&
	export PATH
'

test_expect_success 'unchanged builds skip Go and switching modes rebuilds' '
	make build RELEASE=0 &&
	make build RELEASE=0 &&
	test_line_count = 1 calls &&
	make build RELEASE=1 &&
	make build RELEASE=1 &&
	test_line_count = 2 calls &&
	grep -e "-trimpath.*-s -w" calls &&
	make build RELEASE=0 &&
	test_line_count = 3 calls &&
	! grep -e "-trimpath" BUILD-FLAGS
'

test_expect_success 'newer source triggers a build with unchanged flags' '
	touch -t 200001010000 git-po-helper &&
	make build RELEASE=0 &&
	test_line_count = 4 calls
'

test_expect_success 'failed builds do not save flags and clean removes them' '
	cp BUILD-FLAGS previous &&
	! env FAIL_BUILD=1 make build RELEASE=1 &&
	test_cmp previous BUILD-FLAGS &&
	make clean &&
	test_path_is_missing BUILD-FLAGS
'

test_expect_success 'L1 runs one focused Go suite and one offline replay suite' '
	write_script bin/record-python <<-\EOF &&
	echo "$*" >>python-tests
	EOF
	MAKEFLAGS= make PYTHON=bin/record-python test-l1 &&
	test_line_count = 1 python-tests &&
	test_grep "unittest discover -s test/typo-eval" python-tests &&
	test_line_count = 4 go-tests &&
	test_grep "^./util$" go-tests &&
	test_grep "^\^Test(.*Report.*Typo.*Commit" go-tests
'

test_expect_success 'ut passes a regex as one argument and defaults to all packages' '
	pattern="^Test(Report|CheckPo)$" &&
	>go-tests &&
	MAKEFLAGS= make ut RUN="$pattern" &&
	test_line_count = 4 go-tests &&
	test_grep -Fx -e "-run" go-tests &&
	test_grep -Fx "$pattern" go-tests &&
	>go-tests &&
	MAKEFLAGS= make ut &&
	test_line_count = 2 go-tests &&
	test_grep -Fx "github.com/git-l10n/git-po-helper/..." go-tests
'

test_expect_success 'L2 and L3 share one set of checks and differ only in script selection' '
	write_script bin/record-make <<-\EOF &&
	printf "%s\n" "$@" >>goals
	EOF
	# A focused outer L2 run exports its own script selection.
	env -u COMMIT_TESTS MAKEFLAGS= make MAKE=bin/record-make test-l2 &&
	test_grep "^T=t0030-check-po.sh t0039-typo-eval.sh t0041-check-commits-with-typos.sh t0045-report-visibility.sh$" goals &&
	sed "/^T=/d" goals >default-goals &&
	>goals &&
	MAKEFLAGS= make MAKE=bin/record-make test-l2 COMMIT_TESTS=t0045-report-visibility.sh &&
	test_grep "^T=t0045-report-visibility.sh$" goals &&
	sed "/^T=/d" goals >selected-goals &&
	>goals &&
	MAKEFLAGS= make MAKE=bin/record-make test-l3 &&
	test_cmp default-goals goals &&
	test_cmp selected-goals goals &&
	test_line_count = 5 goals &&
	for goal in gh-it ut lint py-test
	do
		test_grep "^$goal$" goals || return 1
	done &&
	test_grep ! "^T=" goals
'

test_expect_success 'reject overlapping runs and partial tiers before launching tests' '
	>goals &&
	>go-tests &&
	for args in "test-l1 test-l2" "test-l2 test-l3" "test-l3 ut" \
		"test-bench test-l1" "it gh-it" "test gh-it" "test-l2 COMMIT_TESTS=" \
		"test-l3 T=t0045-report-visibility.sh" "test-l3 RUN=Report" "test-l2 RUN=Report"
	do
		test_must_fail env MAKEFLAGS= make MAKE=bin/record-make PYTHON=bin/record-python $args || return 1
	done &&
	test_must_be_empty goals &&
	test_must_be_empty go-tests
'

test_done
