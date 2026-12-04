#!/bin/sh

test_description='offline translation typo evaluation'

. ./lib/test-lib.sh

test_expect_success PYTHON 'run the offline replay regression tests' '
	python3 -B -m unittest discover -s "$TEST_DIRECTORY/typo-eval"
'

test_expect_success PYTHON 'semantic annotations leave CLI output and exit status unchanged' '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	(
		cd workdir &&
		python3 - "$TEST_DIRECTORY/typo-eval/semantic/cases.jsonl" <<-\EOF &&
		import json
		from pathlib import Path
		import sys

		for line in Path(sys.argv[1]).read_text(encoding="utf-8").splitlines():
		    case = json.loads(line)
		    filename = case["locale"] + ".po"
		    header = (Path("po") / filename).read_text(encoding="utf-8").split("\n\n", 1)[0]
		    directory = Path("examples") / case["id"]
		    directory.mkdir(parents=True)
		    entry = "\n".join(key + " " + json.dumps(case[key], ensure_ascii=False)
		                      for key in ("msgid", "msgstr"))
		    (directory / filename).write_text(header + "\n\n" + entry + "\n", encoding="utf-8")
		EOF
		for pass in absent present
		do
			if test "$pass" = present
			then
				mkdir -p test/typo-eval &&
				cp -R "$TEST_DIRECTORY/typo-eval/semantic" test/typo-eval/ || exit 1
			fi &&
			for mode in none warn error
			do
				for example in examples/*/*.po
				do
					git po-helper --no-special-gettext-versions check-po --pot-file=no \
						--no-check-filter --report-typos="$mode" "$example" || exit 1
				done >"$pass-$mode" 2>&1 || exit 1
			done || exit 1
		done &&
		for mode in none warn error
		do
			test_cmp "absent-$mode" "present-$mode" || exit 1
		done
	)
'

test_done
