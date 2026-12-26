# What `statusgen --lint` may reach

What the check that gates every pull request is allowed to touch on the network and in the process
table.

| Without `--forge` | With `--forge` |
|---|---|
| No request goes to a forge, and `deskread` is not started. | `deskread` is started once for each kind of thing that is read, with the login that it resolves. |
| Whatever only the forge can tell (an approval, a review, an open pull request) is reported as not checked, as a notice. | The same questions are answered. A list that was cut off or could not be read is could-not-check, never empty. |
| The working tree and the history of the local clone are read through `git`. | The same. |

`--forge` is the only thing that switches those reads on. `--forge-snapshot <file>` answers them from
a saved read and reaches nothing. In a CI job, `--ci-workflow-token` tells `deskread` to read with the
job's own token. statusgen itself never holds a token.

A run that reads the forge says on stderr how many requests it used.

Lint always reads the whole repository. Naming rules after the command (`statusgen lint dead-link`)
runs only those, for work at the desk; the gate names none.
