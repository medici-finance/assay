# Consumer checks after delivery

A brief's `consumers:` field says who reads what it changes, and what happens to each reader.
`statusgen consumers` compares those lines with the change itself.

```sh
statusgen consumers                                  # the briefs that this change touches
statusgen consumers --brief <stream>/<NN>            # one brief: this change, or the delivery on record
statusgen consumers --brief <stream>/<NN> --delivery <commit>   # that commit against its parent
```

Before the merge the change is compared with its base. After the merge the command takes the delivery
from the brief's own records, so a check row needs no commit in it.

| Disposition | Says | Is |
|---|---|---|
| `<path>: fixed-here` | the change edits that reader | CORROBORATED when the change touches every path the line names, else DISPROVED |
| `<reader>: follow-up <stream>/<NN>` | another brief does it | CORROBORATED when that brief exists and names this one; DISPROVED when it does not exist |
| `<reader>: out-of-scope (<why>)` | nobody does it | UNCHECKED: a reviewer decides |

A line that an earlier change wrote is not held against this one: it is UNCHECKED, not DISPROVED.

| Exit | Meaning |
|---|---|
| 0 | no line is disproved |
| 1 | at least one is |
| 2 | could not check: no base, no delivery on record, or a delivery that corroborates no line |

**What it cannot see.** A reader that no line names. It also proves that paths changed, not that they
changed correctly; that is for the review.

**In a check of a brief**, assert the summary line, unchecked count included, and chain a test of the
delivered feature in front of it with `&&`, so the row fails before the work and passes after it.
Changing such a row later follows
[Recording closure after re-derivation](protected-paths.md#recording-closure-after-re-derivation).
