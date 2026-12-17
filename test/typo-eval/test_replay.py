import json
import subprocess
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import replay


class ReplayTests(unittest.TestCase):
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
        failed = stats + failure
        no_stats = "ℹ️ Syntax check with msgfmt\n    INFO [bg.po] unrelated\n"
        for code, output in [(0, ""), (1, failure), (1, stats), (0, failed),
                             (0, no_stats), (1, no_stats + failure),
                             (-9, failed), (2, failed), (255, failed), (1, "usage: probe")]:
            with self.subTest(code=code, output=output):
                with self.assertRaisesRegex(ValueError, "candidate .*reference/po/bg.po"):
                    replay.checked_sections(completed(code, output), "candidate", "reference/po/bg.po")
        self.assertEqual(replay.checked_sections(completed(0, stats), "candidate", "bg.po"),
                         replay.classify(stats))
        self.assertEqual(replay.checked_sections(completed(1, failed), "candidate", "bg.po"),
                         replay.classify(failed))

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
                               "echo 'msgid/msgstr pattern check'\n"
                               "echo '    mismatched patterns: --force' >&2\n"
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
                        self.assertEqual(run["sections"]["pattern"][-1], "    mismatched patterns: --force")
                        self.assertIn("ERROR: check-po command failed", run["sections"]["other"])
                        self.assertTrue((root / name / label / "reference/po/bg.po.log").is_file())
                    reports.append(report)
            self.assertEqual(reports[0], reports[1])
