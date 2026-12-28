<!-- GENERATED from plugins/assay/skills/trace-path-to-live/references/milestone.md by deskinstall --harness cursor. Do not edit. -->
# Milestone report

Use this when the objective is one milestone version. The readers below own the facts. Do not
parse milestone YAML, `depends:` lists or lifecycle history by hand, and do not write a report
script that does.

## 1. Check support first

Run `statusgen milestone-report --help` and `deskboard milestones --help`. If the first is an
unknown subcommand, or the second lists no `--html`, the installed tools predate this report. Say so, trace the listed briefs with the normal
steps, and label the result a manual assessment. Do not build a replacement reader.

A stream whose reader requirements do not name `milestone-v1`, or a build that does not advertise
it, yields a report with unknown coverage and no milestone. That is a result to show, not an error
to work around. The same holds for a milestone that exists only as a proposal in prose.

## 2. Read the canonical records

Membership over time comes from first-parent history, so an extracted archive or a shallow
checkout is not enough. Read a full, clean checkout of the root that owns the milestone, at its
fetched default branch. Use a workspace you were given; this report creates none.

```bash
statusgen milestone-report --root <checkout> \
  --milestone <cell>:<repo>:<stream>:m-<NN>@<version> --tz <report timezone> > <scratch>/report.json
```

`--as-of <RFC3339>` fixes the last reading; without it the report ends now. Exit 0 means a valid
document was written, including one whose coverage is unknown. The report reads one root. A
prerequisite in another root is `could-not-check`; run the report again in that root and show the
two results side by side without merging their counts.

## 3. Render outside repositories

```bash
OUT=$(deskboard scratch)/milestone.html
deskboard milestones --html --out "$OUT" <scratch>/report.json
```

`--table` prints the same facts as text. The renderer refuses a document whose parts contradict
each other. Fix the source record or report the refusal; never edit the JSON.

## 4. Read it correctly

- **Counts are briefs.** They are neither effort nor a percentage of usable capability. The six
  lines cover three seven-day period ends, then seven days, each with the plan in force at that
  time, prerequisite milestones included and each brief counted once. This replaces the rule in [Report presentation](report.md) that pins today's scope backwards.
- **An unknown reading is a gap.** Never fill it, carry the last value forward or call it zero.
- **Scope changes explain movement.** A higher total may be added scope. A receipt covers the
  work it accepted, never work added later.
- **No remaining briefs is not acceptance.** State acceptance separately: accepted, outstanding,
  not due or could not check. Never infer it from `done` briefs, a closed issue or a merged change.
- **Parked prerequisites stay parked.** Show the hold and its owner. Activating that stream is a
  decision to put to the driver, not a move this report makes.
- **A provisional path may change.** Keep the label and its reasons whenever a reading is missing.
- **Completed work leaves the graph, not the page.** Its evidence stays in the completed section.
  A satisfied prerequisite milestone stands for its own briefs; read its own report for their evidence.

The report is read-only. It claims nothing, accepts nothing and contacts no cluster.
