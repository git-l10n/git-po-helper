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

test_expect_success PYTHON 'score actual grouped findings without counting quoted diagnostics' '
	PYTHONPATH="$TEST_DIRECTORY/typo-eval" python3 -B - <<-\EOF
	import json
	import subprocess
	from pathlib import Path
	from replay import checked_sections
	from score import diagnostic_messages, score

	po = Path("fr.po")
	header = Path("workdir/po/fr.po").read_text().split("\n\n", 1)[0]
	source = "Use checkout.defaultRemote=origin with --force"
	target = "Utiliser checkout.defaultRemote=origine avec --frce\n\nExpected: fake\nERROR [fr.po] mismatched patterns: fake"
	po.write_text(header + "\n\nmsgid " + json.dumps(source) +
	              "\nmsgstr " + json.dumps(target) + "\n")
	run = subprocess.run(["git", "po-helper", "--no-special-gettext-versions", "check-po",
	                      "--pot-file=no", "--no-check-filter", "--report-typos=error", po],
	                     stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
	lines = checked_sections(run, "candidate", po, report_format="summary")["pattern"]
	pot = Path("git.pot")
	pot.write_text(header + "\n\nmsgid " + json.dumps(source) + "\nmsgstr \"\"\n")
	command = list(run.args)
	command[command.index("--pot-file=no")] = "--pot-file=git.pot"
	with_pot = subprocess.run(command, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
	assert checked_sections(with_pot, "candidate", po, report_format="summary")["pattern"] == lines
	entry = dict(msgid=source, msgstr=[target])
	messages, verified = diagnostic_messages(entry, lines)
	assert verified and sorted(messages) == [
	    "checkout.defaultRemote value: expected \"origin\", found \"origine\"",
	    "mismatched patterns: --force, --frce"], lines
	assert sum(line.strip() == "Translation:" for line in lines) == 1
	assert sum(line.strip().startswith("Fix: ") for line in lines) == 2, lines
	assert sum(f"[fr.po:{len(header.splitlines()) + 2}]" in line for line in lines) == 2, lines

	# An identical translation can be correct for just one of two sources.
	for bad in (0, 1):
	    sources = ["Use --frce", "Use --frce"]
	    sources[bad] = "Use --force"
	    entry = dict(msgid=sources[0], msgid_plural=sources[1], msgstr=["--frce"] * 2)
	    body = (header + "\n\nmsgid " + json.dumps(sources[0]) +
	            "\nmsgid_plural " + json.dumps(sources[1]))
	    for path, value in [(po, "--frce"), (pot, "")]:
	        path.write_text(body + "".join(f"\nmsgstr[{n}] \"{value}\"" for n in (0, 1)) + "\n")
	    run = subprocess.run(command, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
	    rows = checked_sections(run, "candidate", po, report_format="summary")["pattern"]
	    for n in (0, 1):
	        case = dict(id="plural", truth="error" if bad == n else "valid", plural_index=n,
	                    field_literal="--frce", target_diagnostics=["mismatched patterns: --force, --frce"])
	        result = score(case, entry, rows)
	        assert result["forms"] == [bad], rows
	        assert result["outcome"] == ("TP" if bad == n else "TN"), result

	# A truncated candidate must never fall back to the classic parser.
	po.write_text(header + "\n\nmsgid \"Hello\"\nmsgstr \"Bonjour\"\n")
	clean = subprocess.run(run.args[:3] + ["check-po", "--pot-file=no", "--no-check-filter", po],
	                       stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=True)
	prefix = "ℹ️ Syntax check with msgfmt\n INFO [fr.po] 1 translated message.\n".encode()
	short = subprocess.CompletedProcess(clean.args, 0, stdout=prefix)
	assert not checked_sections(short, "baseline", po, report_format="classic")["pattern"]
	assert not checked_sections(clean, "candidate", po, report_format="summary")["pattern"]
	lines = clean.stdout.splitlines(keepends=True)
	assert b"Summary" not in clean.stdout
	for fragment in (prefix, lines[-1], b"".join(lines[:-1])):
	    short = subprocess.CompletedProcess(clean.args, 0, stdout=fragment)
	    try:
	        checked_sections(short, "candidate", po, report_format="summary")
	    except ValueError:
	        pass
	    else:
	        raise AssertionError("accepted a truncated candidate")
	EOF
'

test_done
