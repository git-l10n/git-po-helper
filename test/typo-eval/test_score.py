import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from score import evaluate, isolate, score


class ScoreTests(unittest.TestCase):
    def test_plural_form_evidence_and_denominators(self):
        entry = dict(msgid="one", msgid_plural="many", msgstr=["origine"] * 2)
        issue = "mismatched patterns: --force"
        prefix = "    ERROR [fr.po:99] "
        pad = " " * len(prefix)

        def finding(n, source):
            return [prefix + ("" if n is None else f"msgstr[{n}] ") + issue,
                    pad + "Source:", pad + "  " + source, pad + "Translation:", pad + "  origine"]

        for n, source in enumerate(["one", "many"]):
            case = dict(self.case, plural_index=n, target_diagnostics=[issue], other_diagnostics=[],
                        catalog="fixed", field="option", error_type="typo", rule="flag", rationale="test")
            valid = dict(case, id="control", truth="valid", plural_index=1-n)
            old, new = finding(None, source), finding(n, source)
            for lines in (old, finding(2, source), finding(1-n, source),
                          finding(1-n, source)[:1] + new, new[:-1] + [pad + "  fake"]):
                self.assertEqual(score(case, entry, lines)["outcome"], "pending")
            self.assertEqual(score(dict(case, truth="uncertain"), entry, new)["outcome"], "pending")
            self.assertEqual(score(case, entry, finding(0, "one") + finding(1, "many"))["outcome"], "TP")
            runs = [("baseline", "old"), ("candidate", "new"), ("changed", "fixed"), ("moved", "other")]
            with tempfile.TemporaryDirectory() as tmp, patch("score.subprocess.check_output", return_value="{}"), \
                    patch("score.subprocess.run", return_value=unittest.mock.Mock(stdout=b"", returncode=1)), \
                    patch("score.isolate", return_value=(Path("fr.po"), entry)):
                def sections(run, label, po, report_format):
                    moved = finding(1-n, "one" if n else "many")
                    return {"pattern": {"baseline": old, "candidate": new, "changed": [], "moved": moved}[label]}
                result = evaluate([case, valid], Path(tmp), Path(tmp), runs, {}, sections)
            self.assertEqual(result["attribution_count"], 2)
            for annotated, outcome in [(case, "TP"), (valid, "TN")]:
                record = result["cases"][annotated["id"]]
                self.assertEqual(record["transitions"], {})
                self.assertEqual(set(record["attribution_changes"]), {"candidate"})
                self.assertEqual(record["attribution_changes"]["candidate"]["candidate"], outcome)
            self.assertEqual({r["runner"]: r["denominator"] for r in result["totals"]},
                             {"baseline": 0, "candidate": 2, "changed": 2, "moved": 2})

    def setUp(self):
        self.case = {"id": "remote", "msgid": "set checkout.defaultRemote=origin with --force",
                     "msgctxt": "command", "plural_index": 0, "locale": "fr", "truth": "error",
                     "field_literal": "origine", "target_diagnostics": ["wrong remote"],
                     "other_diagnostics": ["mismatched patterns: --force, --frce"]}
        self.entry = {"msgid": self.case["msgid"], "msgctxt": "command",
                      "msgstr": ["set checkout.defaultRemote=origine with --frce"]}

    def test_unrelated_warning_does_not_mask_miss(self):
        lines = ["❌ msgid/msgstr pattern check",
                 "    ERROR [fr.po] mismatched patterns: --force, --frce"]
        self.assertEqual(score(self.case, self.entry, lines)["outcome"], "FN")
        lines.append("    ERROR [fr.po] wrong remote")
        self.assertEqual(score(self.case, self.entry, lines)["outcome"], "TP")
        self.assertEqual(score(dict(self.case, truth="valid"), self.entry, lines)["outcome"], "FP")
        self.assertEqual(score(dict(self.case, truth="valid"), self.entry, [])["outcome"], "TN")
        for values in [["origine origine"], ["origine", "origine"]]:
            result = score(self.case, dict(self.entry, msgstr=values), lines)
            self.assertEqual(result["outcome"], "pending")
            self.assertTrue(result["reason"])

    def test_empty_selected_form_is_pending(self):
        for truth in ("valid", "error"):
            for values, index in [([""], 0), (["translated", ""], 1)]:
                with self.subTest(truth=truth, index=index):
                    result = score(dict(self.case, truth=truth, plural_index=index),
                                   dict(self.entry, msgstr=values), [])
                    self.assertEqual(result["outcome"], "pending")
                    self.assertEqual(result["reason"], "selected translation form is empty")

    def test_multiline_excerpts_cannot_add_or_hide_a_diagnostic(self):
        entry = dict(self.entry, msgid=r"options\nwrong remote",
                     msgstr=[r"origine\n\n  wrong remote"])
        def outcome(bodies):
            lines = ["    ERROR [fr.po] " + body for body in bodies]
            return score(self.case, entry, lines)["outcome"]

        quoted = [">> msgid: options", "wrong remote", ">> msgstr: origine",
                  "", "  wrong remote"]
        other = self.case["other_diagnostics"]
        self.assertEqual(outcome(other + quoted), "FN")
        self.assertEqual(outcome(["wrong remote"] + quoted), "TP")
        self.assertEqual(outcome(other + quoted + ["unknown finding"]), "pending")
        self.assertEqual(outcome(other + quoted[:-1]), "pending")

    def test_structured_and_legacy_scores_match(self):
        entry = dict(self.entry, msgid=r'options\n  description',
                     msgstr=[r'origine\nExpected: "fake"\n\nERROR [fr.po] wrong remote\n\tend'])
        signature = r'remote: expected "ori\"gin", found ""'
        case = dict(self.case, target_diagnostics=[signature])
        other = self.case["other_diagnostics"][0]
        old = [signature, other, ">> msgid: options", "  description",
               ">> msgstr: origine", 'Expected: "fake"', "", "ERROR [fr.po] wrong remote", "\tend", ""]
        legacy = score(case, entry, ["    ERROR [fr.po] " + s for s in old])
        self.assertEqual(legacy["outcome"], "TP")
        for prefix in ["    WARNING  [fr.po]     ", "    ERROR    [fr.po@abc1234]  "]:
            pad = " " * len(prefix)
            lines = ["❌ msgid/msgstr pattern check", prefix + "remote",
                     pad + r'Expected: "ori\"gin"', pad + 'Found: ""', prefix + other,
                     pad + "Source:", pad + "  options", pad + "    description",
                     pad + "Translation:", pad + "  origine", pad + '  Expected: "fake"',
                     pad, pad + "  ERROR [fr.po] wrong remote", pad + r"  \tend",
                     pad + "Fix: Preserve the original value."]
            self.assertEqual(score(case, entry, lines), legacy)
            self.assertEqual(score(case, entry, lines + [pad + "Fix: Check other patterns."]), legacy)
            self.assertEqual(score(case, entry, lines + [pad + "Fix: Extra."] * 2)["outcome"], "pending")
            self.assertEqual(score(case, entry, lines[4:])["outcome"], "FN")
            plural = dict(entry, msgid_plural="others", msgstr=entry["msgstr"] + ["others"])
            self.assertEqual(score(case, plural, lines)["reason"],
                             "plural diagnostic lacks form attribution")
            for bad in (lines[:3] + lines[4:], lines[:-2], lines + [pad + "Unknown: X"],
                        lines[:2] + [pad + "Expected: invalid"] + lines[3:],
                        lines[:6] + [pad + "  altered"] + lines[7:],
                        lines[:10] + lines[11:], lines + [prefix + other]):
                self.assertEqual(score(case, entry, bad)["outcome"], "pending", bad)

    def test_structured_excerpts_across_unicode_versions(self):
        entry = dict(self.entry, msgid="--force", msgstr=["--frce \U0001faea\t"])
        issue = self.case["other_diagnostics"][0]
        case = dict(self.case, target_diagnostics=[issue], other_diagnostics=[],
                    field_literal="--frce")
        prefix = "    ERROR    [fr.po]     "
        pad = " " * len(prefix)
        lines = [prefix + issue, pad + "Source:", pad + "  --force", pad + "Translation:"]
        for suffix, expected in [("\U0001faea\\t", "TP"), (r"\U0001faea\t", "TP"),
                                 ("\U0001faeb\\t", "pending"), (r"\U0001faeb\t", "pending"),
                                 ("\U0001faea\t", "pending"), (r"\U0001faea\tX", "pending")]:
            result = score(case, entry, lines + [pad + "  --frce " + suffix])
            self.assertEqual(result["outcome"], expected, suffix)

    def test_structured_excerpts_match_only_the_redacted_url(self):
        entry = dict(self.entry, msgid="--force https://example.org/doc#topic",
                     msgstr=["--frce https://user@example.org/doc?q=demo"])
        issue = self.case["other_diagnostics"][0]
        case = dict(self.case, target_diagnostics=[issue], other_diagnostics=[],
                    field_literal="--frce")
        prefix = "    ERROR    [fr.po]     "
        pad = " " * len(prefix)
        old = [issue, ">> msgid: " + entry["msgid"], ">> msgstr: " + entry["msgstr"][0], ""]
        legacy = score(case, entry, [prefix + s for s in old])
        self.assertEqual(legacy["outcome"], "TP")
        lines = [prefix + issue, pad + "Source:", pad + "  --force https://example.org/doc",
                 pad + "Translation:", pad + "  --frce https://example.org/doc"]
        self.assertEqual(score(case, entry, lines), legacy)
        lines[-1] += "/changed"
        self.assertEqual(score(case, entry, lines)["outcome"], "pending")

    def test_matching_context_preserves_header_flags_and_plural_forms(self):
        wrong = dict(self.entry, msgctxt="", msgstr=["other", "others"])
        wanted = dict(self.entry, msgstr=["selected", "selected plural"], comments=["#, c-format"])
        with tempfile.TemporaryDirectory() as tmp, patch("score.subprocess.run"):
            for order in [[wrong, wanted], [wanted, wrong]]:
                document = {"header_meta": "Language: fr", "entries": order}
                isolate("binary", document, self.case, Path(tmp), {})
                selected = json.loads((Path(tmp) / "entry.json").read_text())
                self.assertEqual(selected, dict(document, entries=[wanted]))
