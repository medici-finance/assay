# assay-record: save real runs, with secrets removed

Records what the desk commands really do on a machine that has the Assay app keys, so the rebuilt commands can be compared on it.
Tested with Go 1.27.5 on amd64; the build flag below needs a Go version that still has what `os_linux.go` reads.
**Linux only.** On macOS and Windows `install` refuses, and nothing is changed.

## Set it up

From a checkout of this branch, on the desk's machine. Replace `/path/to/desk/bin` with the directory that holds the real commands now.

```bash
cd rebuild/lab && GOWORK=off go build -ldflags=-checklinkname=0 -o ~/assay-record/assay-record ./live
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

The link becomes the real command: same process, arguments, output, signals and exit code. A separate helper passes its forge traffic on
and never changes a request, so **a command that posts or merges really posts or merges, exactly as without the recorder.** If the helper
does not start within 3 seconds, or this program's settings cannot be read, the command runs as usual and is not recorded.

Differences to know about:

- A command starts later, by the time of about ten small `git` calls. On a very busy machine that was 0.8 seconds.
- A command that is recorded has `ASSAY_RECORD_INSIDE` and the helper's proxy and certificate file in its environment.
- Input through a pipe is read to its end before the command starts, for the guards and for a `-` argument. If such a command fails without
  reading, the rest of that input is gone.
- A command started with its input closed (`<&-`) finds an empty input instead.
- A `-` command that would answer before its input ends waits for the end, for ever if the other side keeps the pipe open.
- If the forge refuses a very large request before reading it all, the command can see a broken connection instead of the refusal.
- Signals that the caller blocked (not: ignored) can arrive.
- An unreachable forge shows as a refused proxy connection (`curl` ends with 56, not 7).
- A child that clears its environment, and was given the proxy some other way, can lose its connection when everything else has ended.
- Every request uses a new connection to the forge, so a command with many requests takes a little longer.
- If the helper is killed while a command runs, the rest of that command's forge requests fail.
- Commands that a hook calls by their full path do not go through the links, so they are not recorded.

These run as usual and are not recorded: commands typed by hand in a terminal, commands started by a recorded command (they belong to its
record), and commands run where git or the environment has a proxy or certificate setup that the helper could change.

Never recorded: `cellctl`, `deskapps`, `deskboot`, `deskdispatch`, `deskinstall`, `deskkube`, `deskrun`, `desksupervise`, `desktoken`, `muhar`,
`upgrade-assay` and the cluster command links. They handle keys or clusters, replace programs, or start sessions that outlive them.

Cleaning runs afterwards, at low priority. It took 4 to 5 seconds for each megabyte of traffic on a busy machine.

## What is saved

Saved on this machine only, readable by you only, in `~/.local/state/assay-record`: arguments, the commit, each request to GitHub (or a
`--host` you add) with its answer, and the settings the desk commands are known to read. Input is saved only for the guards and for a `-`
argument. **Output is never saved.** Nothing is sent anywhere.

Of the settings directory, only these are saved: a fixed list of known settings (`savedKeys` in `prepare.go`; not the withheld names and streams, the
maps from accounts to people, or free text), app and installation numbers, claims and `audit.jsonl` lines about listed repositories, and that a stop file is
there, without its words. A cached token is replaced by a made-up one. Any other file is only counted. So are other hosts that were reached.

Removed before anything is written:

- tokens and keys: by value (from the environment, secret arguments and the files they name, all settings files, the requests, and tokens
  handed out during the run), in the usual encodings, and by shape; and signatures in links;
- email addresses, the home directory, the machine's name, and repositories that are not on your `--repo` list, where the settings, a comment or another text
  mentions them.

A run is thrown away, not cleaned, when the call, the checkout, a question or an answer is about a repository that is not listed, when an answer
describes something private, when a secret is too short to remove safely or sits in git data, when it is too large, when a connection broke,
or when a last check still finds a secret. Traffic to any other host is passed on unread, and so is git over ssh. `deskgit push` and `deskmerge merge`
start git without the proxy setting, so that part of their work is not in the record, and the import leaves these runs out.

**What it cannot do:**

- It cannot recognise private facts written in plain words, for example a customer's name in an issue. List only public repositories.
- It cannot recognise the plain name of a repository that is not listed, unless the settings name it, its owner also owns a listed one, or the
  text gives an address or a number. Account names stay, and so do names inside
  directory settings such as `ASSAY_CLAIM_DIR`.
- It cannot recognise a password that appears nowhere in the settings, the environment or the arguments and looks like ordinary text.
- Pushed and fetched git data is saved as it is, so names and email addresses of commit authors stay in it.

## Hand the runs over

Start with one session: first a command that only reads, then one harmless write, and compare both with GitHub.
Look at every run first: `assay-record list`, `assay-record show ID`, and `assay-record drop ID` for anything you do not want to share. Then:

```bash
~/assay-record/assay-record pack ~/assay-record/out
```

This writes `builders.tar.gz` and `sealed.tar.gz`, split at random. Send `builders.tar.gz`. Keep `sealed.tar.gz` until the final check.

In the lab, `tape import -out DIR -keys LABHOME.json RUNS` keeps a run only if the old build, given the recording alone, makes the same requests as it did live.
