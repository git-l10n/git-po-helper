import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from score import isolate, score


class ScoreTests(unittest.TestCase):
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

    def test_matching_context_preserves_header_flags_and_plural_forms(self):
        wrong = dict(self.entry, msgctxt="", msgstr=["other", "others"])
        wanted = dict(self.entry, msgstr=["selected", "selected plural"], comments=["#, c-format"])
        with tempfile.TemporaryDirectory() as tmp, patch("score.subprocess.run"):
            for order in [[wrong, wanted], [wanted, wrong]]:
                document = {"header_meta": "Language: fr", "entries": order}
                isolate("binary", document, self.case, Path(tmp), {})
                selected = json.loads((Path(tmp) / "entry.json").read_text())
                self.assertEqual(selected, dict(document, entries=[wanted]))
