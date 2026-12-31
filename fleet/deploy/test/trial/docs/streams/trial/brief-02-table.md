---
schema: brief-v2
brief: trial/02
title: "Print rows as a table in plain text"
why: "a first job for the fleet, small enough to read in a minute"
wave: 0
depends: []
unblocks: []
effort: S
gate: model
risk: {regulatory: "no", customer: "no", irreversible: "no", sensitive-data: "no"}
issues: []
authored: 2026-12-28
sources: []
files:
  - table.py
  - test_table.py
checks:
  - id: "1"
    class: ci
    run: "python3 -m unittest -v test_table"
    expect:
      - {kind: exit, op: ==, value: "0"}
---
# Print rows as a table in plain text

Write `table.py` with a function `table(rows)` that takes a list of rows, each a list of values, and gives back one text: every column as
wide as its longest value, columns two blanks apart, numbers to the right and everything else to the left, and no blanks at the end of a
line. A row with fewer values than the first is filled up with empty ones, and one with more raises `ValueError`.

Write `test_table.py` with `unittest`: widths, numbers, a short row, a long row, and no rows at all.
