#!/bin/sh

test_description='offline translation typo evaluation'

. ./lib/test-lib.sh

test_expect_success PYTHON 'run the offline replay regression tests' '
	python3 -B -m unittest discover -s "$TEST_DIRECTORY/typo-eval"
'

test_done
