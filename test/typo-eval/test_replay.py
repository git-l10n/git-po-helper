import json
import subprocess
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import replay
import remaining
from score import score


class ReplayTests(unittest.TestCase):
    def test_mixed_cli(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "fixed/po").mkdir(parents=True)
            old, new = root / "old", root / "new"
            for program, code in [(old, 255), (new, 1)]:
                program.write_text("""#!/bin/sh
case "$*" in *--legacy-exit-code*) exit 2 ;; esac
if test "$1" = msg-select; then echo '{}'; exit 0; fi
case "$*" in *" bg.po") ;; *) exit 2 ;; esac
echo 'ℹ️ Syntax check with msgfmt'
echo '    INFO [bg.po] 1 translated message.'
echo '❌ msgid/msgstr pattern check'
echo '    ERROR [bg.po] mismatched patterns: --force'
echo '    ERROR [bg.po] >> msgid: A'
echo '    ERROR [bg.po] >> msgstr: B'
echo '    ERROR [bg.po] '
echo 'ERROR: check-po command failed'
""" + f"exit {code}\n")
                program.chmod(0o755)
            case = dict(id="one", locale="bg", catalog="fixed", field="value", error_type="typo",
                        rule="flag", rationale="test", truth="error", field_literal="B",
                        target_diagnostics=["mismatched patterns: --force"], plural_index=0)
            (root / "cases").write_text(json.dumps([case]))
            argv = ["replay.py", tmp, str(root / "output"), "--baseline", str(old),
                    "--candidate", str(new), "--candidate-revision", "example",
                    "--cases", str(root / "cases"), "--family", "previous", str(old)]
            valid = argv + ["--legacy-exit-code", "baseline", "--report-format", "previous=legacy",
                            "--report-format", "candidate=classic"]
            with patch("replay.verify", return_value={"files": ["fixed/po/bg.po"]}) as verify, \
                    patch("replay.entries", return_value=[]), \
                    patch("score.isolate", return_value=(root / "bg.po", {"msgid": "A", "msgstr": ["B"]})):
                for option in ("missing=result", "baseline=result", "previous=legacy",
                               "candidate=invalid", "candidate"):
                    with patch("sys.argv", valid + ["--report-format", option]), \
                            patch("sys.stderr"), self.assertRaises(SystemExit) as error:
                        replay.main()
                    self.assertEqual(error.exception.code, 1)
                verify.assert_not_called()
                self.assertFalse((root / "output").exists())
                with patch("sys.argv", argv + ["--legacy-exit-code", "candidate"]), \
                        patch("sys.stderr"), self.assertRaises(SystemExit) as error:
                    replay.main()
                self.assertEqual(error.exception.code, 1)
                self.assertFalse((root / "output").exists())
                with patch("sys.argv", valid):
                    replay.main()
            report = json.loads((root / "output/report.json").read_text())
            for runs in [report["catalogs"]["fixed/po/bg.po"]["runs"],
                         report["labeled"]["cases"]["one"]["runs"]]:
                for runner, code in [("baseline", 255), ("candidate", 1), ("previous", 255)]:
                    self.assertEqual(runs[runner]["exit_code"], code)
                    self.assertEqual(runs[runner]["legacy_exit_code"], code == 255)
                    self.assertEqual(runs[runner]["report_format"], "legacy" if code == 255 else "classic")

    def test_expected_format_prevents_fallback(self):
        stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] 1 translated message.\n"
        table = "Translation statistics\n\nFile  Translated Fuzzy Untranslated\nbg.po  1 0 0\n\n"
        passed = "✅ Result: PASSED\n"
        warning = "⚠️ Incomplete translations found\n    WARNING [bg.po] 1 fuzzy string(s)\n"
        summary = "Summary\n\nCheck  Result\nFiles  1 checked, 1 passed\nSyntax  1 passed\n"
        warned = summary + "Warnings  1\n\n✅ Result: PASSED WITH WARNINGS\n"
        failed = (summary.replace("1 passed\nSyntax", "1 failed\nSyntax")
                  + "Errors  2\nPattern checks  2 errors\n\nFailures\n\n- bg.po: 2 pattern issues\n\n❌ Result: FAILED\n")

        def check(fmt, log, code=0):
            run = subprocess.CompletedProcess([], code, log.encode())
            return replay.checked_sections(run, "candidate", "bg.po", report_format=fmt)

        def finding(number):
            prefix = f"    ERROR [bg.po:{number}] "
            pad = " " * len(prefix)
            return (prefix + "mismatched patterns: --force\n" + pad + "Source:\n" + pad + "  --force\n"
                    + pad + "Translation:\n" + pad + "  ✅ Result: PASSED\n")

        body = "❌ msgid/msgstr pattern check\n" + finding(9) + finding(123) + " " * 22 + "Fix: Preserve flags.\n"
        check("classic", stats)
        for fmt, before, after in [("result", stats, ""), ("summary", "", table)]:
            clean = before + after + passed
            failure = before + body + "\n" + after + failed
            for log, code in [(before + after, 0), (stats, 0), (passed, 0), (clean, 1), (clean, -9),
                              (clean + passed, 0), (clean.replace("PASSED", "INCOMPLETE"), 2),
                              (failure, 0), (failure.replace("Translation:", "Excerpt:"), 1),
                              (failure.replace("bg.po:123", "fr.po:123"), 1),
                              (failure.replace("Errors  2", "Errors  99"), 1),
                              (failure.replace("2 errors", "1 error"), 1),
                              (failure.replace("2 pattern issues", "1 pattern issue"), 1),
                              (failure.replace(finding(9), ""), 1),
                              (before + warning + after + warned.replace("Warnings  1", "Warnings  2"), 0),
                              (failure.replace("Errors  2", ""), 1), (failure.replace("bg.po", "fr.po"), 1)]:
                with self.subTest(fmt=fmt, log=log), self.assertRaises(ValueError):
                    check(fmt, log, code)
            check(fmt, clean)
            check(fmt, before + warning + after + warned)
            sections = check(fmt, failure, 1)
            self.assertEqual(sections["pattern"], body.splitlines())
            self.assertIn("Summary", sections["other"])

    def test_recover_same_field_score_after_truncated_reports(self):
        stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] 1 translated message.\n"
        table = "Translation statistics\n\nFile  Translated Fuzzy Untranslated\nbg.po  1 0 0\n\n"
        title = "❌ msgid/msgstr pattern check\n"
        issue = "mismatched patterns: --force, --frce"
        old = title + "".join("    ERROR [bg.po] " + line + "\n" for line in
                              [issue, ">> msgid: --force", ">> msgstr: --frce", ""])
        prefix = "    ERROR [bg.po:123] "
        pad = " " * len(prefix)
        new = title + prefix + issue + "\n" + "".join(pad + line + "\n" for line in
                                                    ["Source:", "  --force", "Translation:", "  --frce"])
        failed = ("Summary\n\nCheck  Result\nFiles  1 checked, 1 failed\nSyntax  1 passed\n"
                  "Errors  1\nPattern checks  1 error\n\nFailures\n\n- bg.po: 1 pattern issue\n\n")
        case = dict(id="flag", truth="error", plural_index=0, field_literal="--frce",
                    target_diagnostics=[issue])
        entry = dict(msgid="--force", msgstr=["--frce"])
        scores = []
        for fmt, code, body in [("legacy", 255, stats + old), ("classic", 1, stats + new),
                                ("result", 1, stats + new + "\n" + failed),
                                ("summary", 1, new + "\n" + table + failed)]:
            with self.subTest(fmt=fmt):
                tail = "ERROR: check-po command failed\n" if fmt in ("legacy", "classic") else "❌ Result: FAILED\n"
                run = subprocess.CompletedProcess([], code, body.encode())
                with self.assertRaises(ValueError):
                    replay.checked_sections(run, "probe", "bg.po", report_format=fmt)
                run.stdout += tail.encode()
                rows = replay.checked_sections(run, "probe", "bg.po", report_format=fmt)["pattern"]
                scores.append(score(case, entry, rows))
        self.assertEqual(scores[0]["outcome"], "TP")
        self.assertEqual(scores, [scores[0]] * 4)

    def test_remaining_cli(self):
        def check(args, **kwargs):
            self.assertNotIn("--legacy-exit-code", args)
            source, target = args[-1].read_text().splitlines()[-2:]
            output = "ℹ️ Syntax check with msgfmt\n    INFO [zh_TW.po] 1 translated message.\n"
            if "arbre" not in target:
                return subprocess.CompletedProcess(args, 0, output.encode())
            output += "❌ msgid/msgstr pattern check\n"
            for body in ['revision: expected "^{tree}", found "^{arbre}"',
                         ">> msgid: " + source[7:-1], ">> msgstr: " + target[8:-1], ""]:
                output += "    ERROR [zh_TW.po] " + body + "\n"
            return subprocess.CompletedProcess(args, 255, (output + "ERROR: check-po command failed\n").encode())

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "fixed/po").mkdir(parents=True)
            (root / "fixed/po/zh_TW.po").write_text("header\n\n")
            argv = ["remaining.py", "old", tmp, str(root / "out"), "--legacy-exit-code"]
            with patch("sys.argv", argv), patch("sys.stdout"), patch("remaining.verify"), \
                    patch("remaining.replay_fields") as fields, patch("subprocess.run", check):
                remaining.main()
                self.assertTrue(fields.call_args.args[-1])
            result = json.loads((root / "out/controls.json").read_text())
            self.assertEqual(result["zh_TW-peel-error"]["exit"], 255)
            self.assertTrue(result["zh_TW-peel-error"]["legacy_exit_code"])

    def test_legacy_evidence(self):
        stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] 1 translated message.\n"
        failure = "ERROR: check-po command failed\n"

        def section(title, *bodies):
            return "❌ " + title + "\n" + "".join("    ERROR [bg.po] " + s + "\n" for s in bodies)

        def check(code, output, legacy=True):
            run = subprocess.CompletedProcess([], code, output.encode())
            return replay.checked_sections(run, "old", "fixed/po/bg.po", legacy=legacy)

        typo = "msgid/msgstr pattern check"
        missing = "Incomplete translations found"
        excerpts = [">> msgid: A", "B", ">> msgstr: failed to read POT file: example", "", "B", "", ""]
        pattern = section(typo, "mismatched patterns: --force", *excerpts)
        count = "1 new string(s) in POT file, but not in your PO file"
        incomplete = section(missing, count, "", "> POT file:failed to parse PO file")
        order = section("Entry order mismatch", "1 entr(ies) out of order compared to the POT file")
        obsolete = section("Obsolete #~ entries", "you have 7 obsolete entries, please remove them")
        self.assertEqual(check(0, stats), replay.classify(stats))
        for body in [pattern, incomplete, order, obsolete, pattern + incomplete + order,
                     section(typo, 'revision: expected "A", found "B"', *excerpts)]:
            output = stats + body + failure
            self.assertEqual(check(255, output), replay.classify(output))
            with self.assertRaises(ValueError):
                check(255, output, legacy=False)
            for code in [0, 1, 2, -9, 3]:
                with self.assertRaises(ValueError):
                    check(code, output)

        read = "failed to read POT file: no such file"
        fault = section(missing, read)
        for body in ["", section(missing), section(typo, *excerpts), section(typo, *excerpts, count),
                     section(typo, "mismatched patterns: --force", ">> msgid: A"),
                     section(missing, "> PO file:" + count), fault, section(missing, "failed to parse PO file"),
                     section(missing, count, read), section(missing, read, count),
                     pattern + fault, fault + pattern, incomplete + "ERROR: unknown failure\n",
                     pattern.replace("bg.po", "fr.po")]:
            with self.subTest(body=body), self.assertRaises(ValueError):
                check(255, stats + body + failure)
        for output in [pattern + failure, stats + pattern, stats.replace("bg.po", "fr.po") + pattern + failure]:
            with self.assertRaises(ValueError):
                check(255, output)
        with self.assertRaises(ValueError):
            check(0, stats + pattern)

    def test_run_qualification(self):
        stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] 1 translated message.\n"
        def completed(code, output):
            return subprocess.CompletedProcess([], code, output.encode())

        failure = "ERROR: check-po command failed\n"
        failed = stats + "❌ Obsolete #~ entries\n    ERROR [bg.po] you have 1 obsolete entries\n" + failure
        no_stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] unrelated\n"
        for code, output in [(0, ""), (1, failure), (1, stats), (0, failed), (1, stats + failure),
                             (0, no_stats), (1, no_stats + failure),
                             (-9, failed), (2, failed), (255, failed), (1, "usage: probe")]:
            with self.subTest(code=code, output=output):
                with self.assertRaisesRegex(ValueError, "candidate .*reference/po/bg.po"):
                    replay.checked_sections(completed(code, output), "candidate", "reference/po/bg.po")
        self.assertEqual(replay.checked_sections(completed(0, stats), "candidate", "bg.po"),
                         replay.classify(stats))
        self.assertEqual(replay.checked_sections(completed(1, failed), "candidate", "bg.po"),
                         replay.classify(failed))

    def test_current_catalog_locations(self):
        stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] 1 translated message.\n"
        body = ("⚠️ PO Unicode controls\n    WARNING [bg.po:23] extra space\n"
                "❌ PO format compatibility\n    ERROR [bg.po:42] flag mismatch\n"
                "❌ Plural mismatch\n    ERROR [bg.po] changed declaration\n")
        output = body.replace("❌ PO format", stats + "❌ PO format") + "ERROR: check-po command failed\n"
        def check(log):
            run = subprocess.CompletedProcess([], 1, log.encode())
            return replay.checked_sections(run, "candidate", "fixed/po/bg.po")
        self.assertEqual(check(output), replay.classify(output))
        for wrong in ("fr.po:42", "bg.po:abc", "bg.po:0"):
            with self.assertRaises(ValueError):
                check(output.replace("bg.po:42", wrong))

    def test_pattern_layouts_and_exit_contracts(self):
        stats = ["ℹ️ Syntax check with msgfmt", "    INFO [bg.po] 1 translated message."]
        title = "❌ msgid/msgstr pattern check"
        failure = "ERROR: check-po command failed"
        prefix = "    ERROR    [bg.po]     "
        pad = " " * len(prefix)
        old = [prefix + s for s in ['action: expected "A", found "B"',
                                     ">> msgid: A", ">> msgstr: B", ""]]
        new = [prefix + "action", pad + 'Expected: "A"', pad + 'Found: "B"',
               pad + "Source:", pad + "  A", pad + "Translation:", pad + "  B",
               "", pad + "  ❌ msgid/msgstr pattern check", pad + "Fix: Use A."]
        following = ["⚠️ Incomplete translations found", "    WARNING [bg.po] 1 fuzzy string(s)"]

        def check(lines, code=1, legacy=False):
            run = subprocess.CompletedProcess([], code, ("\n".join(lines) + "\n").encode())
            return replay.checked_sections(run, "probe", "bg.po", legacy=legacy)

        obsolete = ["❌ Obsolete #~ entries", prefix + "you have 1 obsolete entries"]
        for extra in ([prefix + "", prefix + "please remove them"],
                      [pad + "Fix: Remove obsolete entries.", "", pad + "  Check again."]):
            lines = stats + obsolete + extra + [failure]
            self.assertEqual(check(lines)["other"], lines)
        for extra in ("    ERROR [fr.po] unrelated", "    WARNING [bg.po] unrelated",
                      pad[1:] + "Fix: misaligned"):
            with self.subTest(extra=extra), self.assertRaises(ValueError):
                check(stats + obsolete + [extra, failure])

        for body in (old, new):
            lines = stats + [title] + body + following + [failure]
            sections = check(lines)
            self.assertEqual(sections["pattern"], [title] + body)
            self.assertEqual(sections["other"], stats + following + [failure])
            for code in (0, 2, 255, -9):
                with self.assertRaises(ValueError):
                    check(lines, code)
            with self.assertRaises(ValueError):
                check(lines[:-1])
            with self.assertRaises(ValueError):
                check(lines[:-1], 0)
        self.assertTrue(check(stats + [title] + old + [failure], 255, True)["pattern"])
        limit = [prefix + '--filter=blob:limit value: expected "<n>", found "BROJ"',
                 prefix + '>> msgid: --filter=blob:limit=<n>',
                 prefix + '>> msgstr: --filter=blob:limit=BROJ', prefix]
        self.assertEqual(check(stats + [title] + limit + [failure])["pattern"], [title] + limit)
        with self.assertRaises(ValueError):
            check(stats + [title] + limit + [failure], 255, True)
        for bad in (limit[:2], [limit[0].replace("--filter=blob", "fatal")] + limit[1:]):
            with self.assertRaises(ValueError):
                check(stats + [title] + bad + [failure])
        with self.assertRaises(ValueError):
            check(stats + [title] + new + [failure], 255, True)
        for bad in [new[:6], old[:2], old + new, new + old, new + [title] + new,
                    [prefix + "action", " " + new[1]] + new[2:],
                    new + ["ERROR: failed to read PO file"], new + stats,
                    new + ["❌ Translation comparison", prefix + "failed to read POT file"],
                    [new[0].replace("bg.po", "fr.po")] + new[1:]]:
            with self.subTest(body=bad), self.assertRaises(ValueError):
                check(stats + [title] + bad + [failure])
        for bad in [stats[::-1], stats[:-1], [stats[0], stats[1][:-1]], stats + [" " + title]]:
            with self.assertRaises(ValueError):
                check(bad + [title] + new + [failure])

    def test_coverage(self):
        template = [{"msgid": "same"}, {"msgid": "same", "msgctxt": ""},
                    {"msgid": "one", "msgid_plural": "many"}, {"msgid": "f"}]
        entries = [dict(template[0], msgstr=["ok"]), dict(template[1], obsolete=True),
                   dict(template[2], msgstr=["ok", ""]), dict(template[3], fuzzy=True),
                   {"msgid": "gone"}]
        self.assertEqual(replay.coverage(template, entries),
                         {"translated": 1, "obsolete": 1, "missing": 1,
                          "empty": 1, "fuzzy": 1, "extra": 1})

    def test_repeatable_runner(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "reference/po").mkdir(parents=True)
            program = root / "probe"
            program.write_text("#!/bin/sh\n"
                               'test "$LC_ALL" = C && test -z "$CI" || exit 4\n'
                               "echo 'ℹ️ Syntax check with msgfmt'\n"
                               "echo '    INFO [bg.po] 1 translated message.'\n"
                               "echo '❌ msgid/msgstr pattern check'\n"
                               "echo '    ERROR [bg.po] mismatched patterns: --force' >&2\n"
                               "echo '    ERROR [bg.po] >> msgid: A'\n"
                               "echo '    ERROR [bg.po] >> msgstr: B'\n"
                               "echo '    ERROR [bg.po] '\n"
                               "echo 'ERROR: check-po command failed' >&2\nexit 1\n")
            program.chmod(0o755)
            reports = []
            with patch("replay.verify", return_value={"files": ["reference/po/bg.po"]}), \
                    patch("replay.entries", return_value=[{"msgid": "example", "msgstr": ["ok"]}]):
                for name in ["one", "two"]:
                    replay.replay(root, root / name, program, program, "example", [])
                    report = json.loads((root / name / "report.json").read_text())
                    for label, run in report["catalogs"]["reference/po/bg.po"]["runs"].items():
                        run.pop("seconds")
                        self.assertEqual(run["exit_code"], 1)
                        self.assertIn("    ERROR [bg.po] mismatched patterns: --force", run["sections"]["pattern"])
                        self.assertIn("ERROR: check-po command failed", run["sections"]["other"])
                        self.assertTrue((root / name / label / "reference/po/bg.po.log").is_file())
                    reports.append(report)
            self.assertEqual(reports[0], reports[1])
