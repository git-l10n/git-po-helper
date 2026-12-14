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

test_done
