# assay-record: save real runs, with secrets removed

Records what the desk commands really do on a machine that has the Assay app keys, so the rebuilt commands can be compared on it.
**Linux only.** On macOS and Windows every command runs as usual and nothing is recorded.

## Set it up

From a checkout of this branch, on the desk's machine. Replace `/path/to/desk/bin` with the directory that holds the real commands now.

```bash
cd rebuild/lab && GOWORK=off go build -o ~/assay-record/assay-record ./live
```

```bash
~/assay-record/assay-record install --real /path/to/desk/bin --shim ~/assay-record/bin --repo medici-finance/assay --days 5
```

```bash
~/assay-record/assay-record on
```

Then start one desk session with the links first on its PATH:

```bash
export PATH="$HOME/assay-record/bin:$PATH"
```

`assay-record status` says how many runs are saved, and why others were not. `off` stops at once. It also stops by itself after `--days`.
To remove it: `assay-record uninstall`, and take the directory off PATH.

## What it does to a command

It runs the real command with the same arguments, input, output, exit code and signals. The command's forge traffic passes through a local
proxy that sends every request on unchanged, so **a command that posts or merges really posts or merges, exactly as without the recorder.**
If the recorder cannot start, the command runs without it.

Differences to know about:

- A command starts a little later: about a tenth of a second.
- Output that went to a file now goes through a pipe first. Runs typed by hand in a terminal are not recorded, so nothing changes there.
- If the connection to the forge breaks, the error text can differ. Such a run is not saved.
- If the recorder is killed hard, the command is killed too.
- Commands that a hook calls by their full path do not go through the links, so they are not recorded.

Never recorded: `cellctl`, `deskapps`, `deskboot`, `deskdispatch`, `deskinstall`, `deskkube`, `deskrun`, `desksupervise`, `desktoken`, `muhar`,
`upgrade-assay` and the cluster command links. They handle keys or clusters, replace programs, or start sessions that outlive them.

## What is saved

Saved on this machine only, readable by you only, in `~/.local/state/assay-record`: arguments, input, output, exit code, the commit, the desk's
settings files, and each request to GitHub (or a `--host` you add) with its answer. Nothing is sent anywhere.

Removed before anything is written:

- tokens and keys: by value (from the environment, the settings directory, the requests, and tokens handed out during the run) and by shape;
- email addresses, the home directory, the machine's name, and repositories in the settings that are not on your `--repo` list.

A run is thrown away, not cleaned, when it touches a repository that is not listed, when an answer describes something private, when a question
names no repository, when it is too large or not text, or when a last check still finds a secret. Traffic to any other host is passed on unread.

**It cannot recognise private facts written in plain words**, for example a customer's name in an issue. List only public repositories.

## Hand the runs over

Look first: `assay-record list`, `assay-record show ID`, and `assay-record drop ID` for anything you do not want to share. Then:

```bash
~/assay-record/assay-record pack ~/assay-record/out
```

This writes `builders.tar.gz` and `sealed.tar.gz`, split at random. Send `builders.tar.gz`. Keep `sealed.tar.gz` until the final check.

In the lab, `tape import -out DIR -keys LABHOME.json RUNS` keeps a run only if the old build, given the recording alone, answers as it did live.
