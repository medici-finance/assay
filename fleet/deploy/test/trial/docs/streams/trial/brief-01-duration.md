---
schema: brief-v2
brief: trial/01
title: "Read a length of time as seconds"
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
  - duration.py
  - test_duration.py
checks:
  - id: "1"
    class: ci
    run: "python3 -m unittest -v test_duration"
    expect:
      - {kind: exit, op: ==, value: "0"}
---
# Read a length of time as seconds

Write `duration.py` with a function `seconds(text)` that turns a length of time such as `90s`, `5m`, `1h30m` or `2d` into a whole number
of seconds. The units are `d`, `h`, `m` and `s`, each at most once and in this order. Anything else, also an empty text, a sign or a number
without a unit, raises `ValueError`.

Write `test_duration.py` with `unittest`: every unit, a mix, and the texts that must be refused.
