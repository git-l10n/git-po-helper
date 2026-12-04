# Offline semantic review

`cases.jsonl` pairs source strings from the frozen `po/git.pot` with
constructed translation variants. Each line identifies one example by
a stable ID and locale. The three variants of a source share its literal
syntax so reviewers can assess the meaning independently.

| Phenomenon | Question for the reviewer |
| --- | --- |
| `quantity` | Does the translation preserve the required number or bounds? |
| `negation` | Does it preserve whether the action should happen? |
| `relation` | Does it preserve the direction and participants of the relationship? |

Record `error` for a demonstrable change in meaning, `valid` for an
equivalent rendering, or `uncertain` when the available context admits
more than one reading. Explain the decision in `reason`. Keep uncertain
cases in a separate count when evaluating results.

Run `python3 test/typo-eval/semantic/validate.py` from the repository root
to validate the entries and print totals by verdict. The offline integration
test runs the same PO through all three typo-reporting modes with and
without the annotations present. The labels guide human review only.
