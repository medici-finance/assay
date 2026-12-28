# When the configuration cannot be read, lint gives no verdict

Who is trusted comes from a file outside the repository, or from the job's variables. When that file
names a key nobody knows, has a schema nobody knows, belongs to another account or is not there, no
question about trust has an answer.

`statusgen --lint` then prints

```text
LINT: REFUSED configuration; trust-dependent checks could-not-check
```

and exits **5**, whatever else it found. What is wrong with the file stands on stderr. A caller that
requires exit 0 needs no special case.

| Exit | Meaning |
|---|---|
| 0 | no problem |
| 1 | at least one problem |
| 2 | could not check: a bad flag, or a repository that could not be read |
| 5 | refused: the configuration does not read |

A repository without a roster can still be linted by rule (`statusgen lint dead-link table-agreement`).
Held by `TestLintWithoutARoster` in `statusgen/cli`.
