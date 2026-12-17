import unittest
from unittest.mock import call, mock_open, patch

from pr_tools.confirm import confirm


class ConfirmTest(unittest.TestCase):
    def test_answers(self):
        for answer, expected in (
            (" y\n", True),
            ("\tYeS  \n", True),
            ("no\n", False),
            ("yes please\n", False),
            ("\n", False),
            ("N\n", False),
            ("", None),
        ):
            with (
                self.subTest(answer=answer),
                patch("builtins.open", mock_open(read_data=answer)) as tty,
            ):
                self.assertIs(confirm("preview\n", "Proceed?"), expected)
                self.assertEqual(
                    tty.call_args_list,
                    [
                        call("/dev/tty", encoding="utf-8"),
                        call("/dev/tty", "w", encoding="utf-8"),
                    ],
                )
                writer = tty.return_value
                self.assertEqual(
                    "".join(c.args[0] for c in writer.write.call_args_list),
                    "preview\nProceed? [y/N] ",
                )
                writer.flush.assert_called_once_with()

    def test_default_yes(self):
        for answer, expected in (
            ("\n", True),
            ("YES\n", True),
            ("n\n", False),
            ("no\n", False),
            ("maybe\n", False),
            ("", None),
        ):
            with (
                self.subTest(answer=answer),
                patch("builtins.open", mock_open(read_data=answer)) as tty,
            ):
                self.assertIs(
                    confirm("preview", "Proceed?", default_yes=True), expected
                )
                tty.return_value.write.assert_any_call("Proceed? [Y/n] ")

    def test_unavailable(self):
        with patch("builtins.open", side_effect=OSError), self.assertRaises(OSError):
            confirm("preview", "Proceed?")

    def test_interrupt(self):
        with patch("builtins.open", mock_open()) as tty:
            tty.return_value.readline.side_effect = KeyboardInterrupt
            with self.assertRaises(KeyboardInterrupt):
                confirm("preview", "Proceed?")
