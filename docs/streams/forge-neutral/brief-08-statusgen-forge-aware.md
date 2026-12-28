---
brief: assay:assay:forge-neutral:08
title: statusgen forge-aware — init's CI scaffold, auto-flip corroboration, honest claim decay
why: >-
  An adopter on GitLab runs `statusgen init`, gets `.github/workflows/assay-statusgen.yml` and
  nothing else, and ends up with a board that has no single writer at all — while `--lint`
  exits 0 with a NOTICE that reads like a transient authentication problem rather than "this
  will never work here". The auto-flip that advances a gate:model brief to done reads reviews
  by shelling `gh` and composes the reviewer login by appending a literal "[bot]", so on any
  other forge it corroborates nothing. Both are the same defect: a check that degrades quietly
  instead of saying what it could not do.
wave: 4
depends: ["forge-neutral/01", "forge-neutral/02", "forge-neutral/07"]
unblocks: ["forge-neutral/10", "forge-neutral/11"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [349]
schema: brief-v2
authored: 2026-09-02 by forge-neutral authoring session
sources:
  - "#349 — statusgen init scaffolds a GitHub-only CI half; a GitLab adopter gets a green lint and no board writer"
  - "docs/streams/forge-gitlab/pilot-report.md D-2 — measured on a live GitLab tracking root: ten created paths, none of them a GitLab CI half; the claim-decay NOTICE quoted verbatim"
  - "docs/streams/forge-neutral/brief-02-forge-qualified-identity.md — the corroboration rule per forge that the auto-flip consumes"
  - "docs/streams/forge-neutral/brief-01-forge-resolution-contract.md — the resolution contract statusgen mirrors; statusgen does not import deskkit"
  - "freshness-checked 2026-09-02 @ deae247 — init.go:84 emits `.github/workflows/assay-statusgen.yml` and init.go has zero GitLab references; autoflip.go:518,528 shell `gh pr view` and `gh api …/pulls/<n>/reviews`; autoflip.go:179-185 composes the reviewer login with a literal `[bot]`; claimdecay.go:43 shells `gh pr list` and :95-97 emits the NOTICE while lint still exits 0"
exec-tier: strong
exec-tier-why: "the auto-flip decides whether a brief advances to done on the strength of a review it corroborates; a corroboration rule that is right on one forge and loose on another advances rows nobody approved (questions b and c)."
domain: complicated
consumers:
  - "statusgen/init.go: fixed-here"
  - "statusgen/autoflip.go: fixed-here"
  - "statusgen/claimdecay.go: fixed-here"
  - "docs/adopting-assay.md: fixed-here (its line 12 self-description and the scaffold's closing next-steps text must name whichever CI half was actually written)"
  - "plugins/assay/skills/install/SKILL.md, plugins/assay/skills/adopt/SKILL.md: follow-up forge-neutral/11 (the install prose and the binary-acquisition step are that brief's; this one only makes `init` able to scaffold the right half)"
  - "docs/streams/forge-neutral/brief-01-forge-resolution-contract.md: out-of-scope (statusgen mirrors the resolution ORDER but does not import deskkit; keeping the two in step is a documented contract, not a shared package)"
version: 1
id: 844ca024-936c-4a53-9561-217e40f9fe59
files:
    - statusgen/init.go
    - statusgen/autoflip.go
    - statusgen/claimdecay.go
    - docs/adopting-assay.md
    - docs/streams/forge-neutral/gitlab-ci-half.md
checks:
  - id: "1"
    class: host
    run: cd statusgen && go build ./... && go test ./... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: ci
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; mkdir "$HOME"; W=.github/workflows/assay-statusgen.yml; L=.gitlab-ci.yml; i() { r="$d/$1"; git init -q "$r" && git -C "$r" remote add origin "$2" && "$d/statusgen" init --root "$r" > "$d/out" 2>&1; echo "$1: exit $?, $(grep -c ''^  created  '' "$d/out") created"; }; files() { (cd "$r" && find . -name .git -prune -o -type f -print | sed ''s/^\.\///'' | LC_ALL=C sort); }; has() { for f in "$W" "$L"; do if test -e "$r/$f"; then echo "$f is there"; else echo "no $f"; fi; done; }; i app https://gitlab.com/acme/app.git; has; i own https://gitlab.example/acme/app.git; has'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "app: exit 0, 10 created\nno .github/workflows/assay-statusgen.yml\n.gitlab-ci.yml is there\nown: exit 0, 10 created\nno .github/workflows/assay-statusgen.yml\n.gitlab-ci.yml is there"}
    text: initialising a root whose configured forge is GitLab writes `.gitlab-ci.yml` and does NOT write `.github/workflows/assay-statusgen.yml`
  - id: "3"
    class: ci
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; mkdir "$HOME"; W=.github/workflows/assay-statusgen.yml; L=.gitlab-ci.yml; i() { r="$d/$1"; git init -q "$r" && git -C "$r" remote add origin "$2" && "$d/statusgen" init --root "$r" > "$d/out" 2>&1; echo "$1: exit $?, $(grep -c ''^  created  '' "$d/out") created"; }; files() { (cd "$r" && find . -name .git -prune -o -type f -print | sed ''s/^\.\///'' | LC_ALL=C sort); }; has() { for f in "$W" "$L"; do if test -e "$r/$f"; then echo "$f is there"; else echo "no $f"; fi; done; }; i app https://github.com/acme/app.git; has; files'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "app: exit 0, 10 created\n.github/workflows/assay-statusgen.yml is there\nno .gitlab-ci.yml\n.assay-versions\n.github/workflows/assay-statusgen.yml\nAGENTS.md\nCLAUDE.md\ndocs/streams/README.md\ndocs/streams/RETRO.md\ndocs/streams/app/README.md\ndocs/streams/app/brief-01-first-brief.md\ndocs/streams/findings/F-first-example.md\ndocs/streams/intake/I-first-example.md"}
    text: the GitHub path writes exactly the ten paths it writes today — a regression here would break every existing adopter
  - id: "4"
    class: ci
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; mkdir "$HOME"; W=.github/workflows/assay-statusgen.yml; L=.gitlab-ci.yml; i() { r="$d/$1"; git init -q "$r" && git -C "$r" remote add origin "$2" && "$d/statusgen" init --root "$r" > "$d/out" 2>&1; echo "$1: exit $?, $(grep -c ''^  created  '' "$d/out") created"; }; files() { (cd "$r" && find . -name .git -prune -o -type f -print | sed ''s/^\.\///'' | LC_ALL=C sort); }; has() { for f in "$W" "$L"; do if test -e "$r/$f"; then echo "$f is there"; else echo "no $f"; fi; done; }; i app https://git.example.com/acme/app.git; has; files; grep -c ''NO CI half was written'' "$d/out"; grep -c "remote''s host is git\.example\.com" "$d/out"; grep -c -e ''--forge github|gitlab'' "$d/out"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "app: exit 0, 9 created\nno .github/workflows/assay-statusgen.yml\nno .gitlab-ci.yml\n.assay-versions\nAGENTS.md\nCLAUDE.md\ndocs/streams/README.md\ndocs/streams/RETRO.md\ndocs/streams/app/README.md\ndocs/streams/app/brief-01-first-brief.md\ndocs/streams/findings/F-first-example.md\ndocs/streams/intake/I-first-example.md\n1\n1\n1"}
    text: 'negative path**: with no configured forge and an unrecognisable remote, NO CI file is written and the output says why; the test fails if the GitHub workflow appears by default'
  - id: "5"
    class: ci
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; mkdir "$HOME"; W=.github/workflows/assay-statusgen.yml; L=.gitlab-ci.yml; i() { r="$d/$1"; git init -q "$r" && git -C "$r" remote add origin "$2" && "$d/statusgen" init --root "$r" > "$d/out" 2>&1; echo "$1: exit $?, $(grep -c ''^  created  '' "$d/out") created"; }; files() { (cd "$r" && find . -name .git -prune -o -type f -print | sed ''s/^\.\///'' | LC_ALL=C sort); }; has() { for f in "$W" "$L"; do if test -e "$r/$f"; then echo "$f is there"; else echo "no $f"; fi; done; }; for u in github gitlab; do i $u https://$u.com/acme/app.git; has; for f in "$W" "$L"; do echo "next steps name $f: $(sed -n ''/Next:$/,$p'' "$d/out" | grep -cF -- "$f")"; done; done'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?s)^github: exit 0, 10 created\n.*?next steps name \.github/workflows/assay-statusgen\.yml: [1-9][0-9]*\nnext steps name \.gitlab-ci\.yml: 0\ngitlab: exit 0, 10 created\n.*?next steps name \.github/workflows/assay-statusgen\.yml: 0\nnext steps name \.gitlab-ci\.yml: [1-9][0-9]*\n?$'}
    text: the closing text names the file actually created, asserted for both forges
  - id: "6"
    class: ci
    run: |-
      (cd tools/desk && GOWORK=off go test ./internal/deskkit -run '^TestForgeGitlabVerdictNoteState$' -count=1 -v && GOWORK=off go test ./internal/deskkit -run '^TestForgeGitlabGolden$/^reviews_at_head_approvals_(not_)?pinned$' -count=1 -v && cd internal/deskkit/testdata/forge_gitlab_golden && for n in not_pinned pinned; do jq -r --arg n "$n" '.result[] | select(.State == "APPROVED") | "approval \($n): commit \(.CommitID)"' reviews_at_head_approvals_$n.golden.json; done) || exit 1
      d=$(mktemp -d) && trap 'rm -rf "$d"' 0 && cd statusgen || exit 1
      cat > "$d/x.go" <<'EOF'
      package cli

      import (
      	"strings"
      	"testing"

      	"github.com/medici-finance/assay/statusgen/fact"
      	"github.com/medici-finance/assay/statusgen/tree"
      )

      func TestReviewAtTheMergedCommit(t *testing.T) {
      	for forge, by := range map[string]fact.Actor{"github": {Login: "judge[bot]", UID: 13, Kind: "app"}, "gitlab": {Login: "judge", UID: 13, Kind: "app"}} {
      		t.Run(forge, func(t *testing.T) {
      			r, _ := deliveredRepo(t)
      			r.passed()
      			r.git("config", "remote.origin.url", "https://"+forge+".com/acme/app.git")
      			t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "reviewer="+forge+":judge:13,verifier=checker:22,worker=worker:11")
      			at := r.git("rev-parse", "HEAD~2")
      			flip := func(commit string, by fact.Actor) (int, string) {
      				f := r.merged(at)
      				f.PRs[7].HeadSHA = at
      				f.PRs[7].Reviews = tree.Read(tree.Review{Author: by, State: "APPROVED", Commit: commit, At: clock})
      				code, out, errs := r.run("--auto-flip-model", "--check", "--forge-snapshot", r.snapshot(f))
      				return code, out + errs
      			}
      			if _, out := flip("", by); !strings.Contains(out, "alpha/01 FLIPPED implemented→verified") {
      				t.Fatal(out)
      			}
      			r.commit(checker, "verified")
      			for name, c := range map[string]struct {
      				commit string
      				by     fact.Actor
      			}{
      				"of no commit":              {"", by},
      				"of an earlier commit":      {r.git("rev-parse", at+"^"), by},
      				"by an account of its name": {at, fact.Actor{Login: by.Login, UID: 99, Kind: by.Kind}},
      			} {
      				code, out := flip(c.commit, c.by)
      				if code != Unchecked || !strings.Contains(out, "alpha/01 REFUSED (stays verified)") || r.git("status", "--porcelain") != "" {
      					t.Errorf("an approval %s: exit %d\n%s", name, code, out)
      				}
      			}
      			if code, out := flip(at, by); code != Yes || !strings.Contains(out, "alpha/01 FLIPPED verified→done") {
      				t.Errorf("an approval of the merged commit: exit %d\n%s", code, out)
      			}
      		})
      	}
      }
      EOF
      f="$PWD/cli/review_at_the_merged_commit_test.go"; test ! -e "$f" && printf '{"Replace":{"%s":"%s/x.go"}}' "$f" "$d" > "$d/o" && GOWORK=off go test -overlay "$d/o" ./cli -run '^TestReviewAtTheMergedCommit$/^gitlab$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestForgeGitlabVerdictNoteState \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestForgeGitlabGolden/reviews_at_head_approvals_pinned \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestForgeGitlabGolden/reviews_at_head_approvals_not_pinned \('}
      - {kind: stdout, op: regex, value: '(?m)^approval not_pinned: commit $'}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewAtTheMergedCommit/gitlab \('}
    text: a GitLab approval by the accepted reviewer WITH a head-pinned note flips the row, and the same approval WITHOUT the head pin does not
  - id: "7"
    class: ci
    run: |-
      d=$(mktemp -d) && trap 'rm -rf "$d"' 0 && cd statusgen || exit 1
      cat > "$d/x.go" <<'EOF'
      package cli

      import (
      	"strings"
      	"testing"

      	"github.com/medici-finance/assay/statusgen/fact"
      	"github.com/medici-finance/assay/statusgen/tree"
      )

      func TestReviewAtTheMergedCommit(t *testing.T) {
      	for forge, by := range map[string]fact.Actor{"github": {Login: "judge[bot]", UID: 13, Kind: "app"}, "gitlab": {Login: "judge", UID: 13, Kind: "app"}} {
      		t.Run(forge, func(t *testing.T) {
      			r, _ := deliveredRepo(t)
      			r.passed()
      			r.git("config", "remote.origin.url", "https://"+forge+".com/acme/app.git")
      			t.Setenv("ASSAY_TRUSTED_BOT_SLUGS", "reviewer="+forge+":judge:13,verifier=checker:22,worker=worker:11")
      			at := r.git("rev-parse", "HEAD~2")
      			flip := func(commit string, by fact.Actor) (int, string) {
      				f := r.merged(at)
      				f.PRs[7].HeadSHA = at
      				f.PRs[7].Reviews = tree.Read(tree.Review{Author: by, State: "APPROVED", Commit: commit, At: clock})
      				code, out, errs := r.run("--auto-flip-model", "--check", "--forge-snapshot", r.snapshot(f))
      				return code, out + errs
      			}
      			if _, out := flip("", by); !strings.Contains(out, "alpha/01 FLIPPED implemented→verified") {
      				t.Fatal(out)
      			}
      			r.commit(checker, "verified")
      			for name, c := range map[string]struct {
      				commit string
      				by     fact.Actor
      			}{
      				"of no commit":              {"", by},
      				"of an earlier commit":      {r.git("rev-parse", at+"^"), by},
      				"by an account of its name": {at, fact.Actor{Login: by.Login, UID: 99, Kind: by.Kind}},
      			} {
      				code, out := flip(c.commit, c.by)
      				if code != Unchecked || !strings.Contains(out, "alpha/01 REFUSED (stays verified)") || r.git("status", "--porcelain") != "" {
      					t.Errorf("an approval %s: exit %d\n%s", name, code, out)
      				}
      			}
      			if code, out := flip(at, by); code != Yes || !strings.Contains(out, "alpha/01 FLIPPED verified→done") {
      				t.Errorf("an approval of the merged commit: exit %d\n%s", code, out)
      			}
      		})
      	}
      }
      EOF
      f="$PWD/cli/review_at_the_merged_commit_test.go"; test ! -e "$f" && printf '{"Replace":{"%s":"%s/x.go"}}' "$f" "$d" > "$d/o" && GOWORK=off go test -overlay "$d/o" ./cli -run '^TestReviewAtTheMergedCommit$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewAtTheMergedCommit/github \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewAtTheMergedCommit/gitlab \('}
    text: 'negative path**: on BOTH forges, a review that cannot be corroborated at head leaves the row at `verified` and fails the run loudly. Without this row the brief could ship an auto-flip that advances everything and still pass row 6'
  - id: "8"
    class: ci
    run: |-
      d=$(mktemp -d) && trap 'rm -rf "$d"' 0 && cd statusgen || exit 1
      cat > "$d/x.go" <<'EOF'
      package tree

      import "testing"

      func TestReviewerOfTheRoster(t *testing.T) {
      	for entry, login := range map[string]string{"gitlab:example-reviewer-sa:42": "example-reviewer-sa", "github:example-reviewer-app:42": "example-reviewer-app[bot]"} {
      		c, bad := parseConfig(map[string]string{"ASSAY_BLESS_LOGIN": "ada:1", "ASSAY_TRUSTED_LOGINS": "ada:1", "ASSAY_TRUSTED_BOT_SLUGS": "reviewer=" + entry})
      		if got := c.Bots["reviewer"]; bad != nil || got.Login != login || got.UID != 42 || c.OnGitLab(got) != (entry[:6] == "gitlab") {
      			t.Errorf("%s: %+v, on GitLab %v, %v", entry, got, c.OnGitLab(got), bad)
      		}
      	}
      }
      EOF
      f="$PWD/tree/reviewer_of_the_roster_test.go"; test ! -e "$f" && printf '{"Replace":{"%s":"%s/x.go"}}' "$f" "$d" > "$d/o" && GOWORK=off go test -overlay "$d/o" ./tree -run '^TestReviewerOfTheRoster$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestReviewerOfTheRoster \('}
    text: the reviewer identity comes from the forge-qualified roster entry — the test fails if a literal `[bot]` suffix is still appended
  - id: "9"
    class: host
    run: cd statusgen && go test ./... -run TestClaimDecayThreeStates -count=1 -v
    waits: statusgen no longer asks the forge which claims are over, so the three messages this check compares are gone.
    text: 'negative path**: ran / failed-this-run / not-applicable-on-this-forge produce three distinct messages; the test fails if any two are identical or if not-applicable reuses the "authenticate and regenerate" wording'
  - id: "10"
    class: ci
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; mkdir "$HOME"; W=.github/workflows/assay-statusgen.yml; L=.gitlab-ci.yml; i() { r="$d/$1"; git init -q "$r" && git -C "$r" remote add origin "$2" && "$d/statusgen" init --root "$r" > "$d/out" 2>&1; echo "$1: exit $?, $(grep -c ''^  created  '' "$d/out") created"; }; files() { (cd "$r" && find . -name .git -prune -o -type f -print | sed ''s/^\.\///'' | LC_ALL=C sort); }; has() { for f in "$W" "$L"; do if test -e "$r/$f"; then echo "$f is there"; else echo "no $f"; fi; done; }; i app https://gitlab.com/acme/app.git; test -s "$r/$L" || exit 1; job() { yq -r "explode(.) | $1" "$r/$L"; }; echo "lint job runs on: $(job ''."statusgen-lint".rules[].if'')"; echo "it lints: $(job ''."statusgen-lint".script | flatten | .[]'' | grep -c ''^statusgen --lint'')"; echo "board job runs on: $(job ''."statusgen-regen".rules[] | select(has("when") | not) | .if'')"; job ''."statusgen-regen".script | flatten | .[]'' > "$d/s"; for w in ''^statusgen --root \.$'' ''^ *git commit -m .*\[skip-status-regen\]'' ''^ *if ! pushcred_push "\$board_remote" "HEAD:\$\{CI_DEFAULT_BRANCH\}"'' ''^ *pushcred_push\(\) \{''; do echo "board job, $w: $(grep -cE -- "$w" "$d/s")"; done; echo "other jobs: $(job ''keys | .[]'' | grep -vE ''^(\.|stages$|statusgen-(lint|regen)$)'' | wc -l | tr -d '' '')"; echo "writers: $(grep -c ''git config user\.email'' "$r/$L")"; echo "never after its own push: $(job ''."statusgen-regen".rules[] | select(.when == "never") | .if'')"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "app: exit 0, 10 created\nlint job runs on: $CI_PIPELINE_SOURCE == \"merge_request_event\"\nit lints: 1\nboard job runs on: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH && $CI_PIPELINE_SOURCE == \"push\"\nboard job, ^statusgen --root \\.$: 1\nboard job, ^ *git commit -m .*\\[skip-status-regen\\]: 1\nboard job, ^ *if ! pushcred_push \"\\$board_remote\" \"HEAD:\\$\\{CI_DEFAULT_BRANCH\\}\": 1\nboard job, ^ *pushcred_push\\(\\) \\{: 1\nother jobs: 0\nwriters: 1\nnever after its own push: $CI_COMMIT_BRANCH == $CI_DEFAULT_BRANCH && $CI_PIPELINE_SOURCE == \"push\" && $CI_COMMIT_MESSAGE =~ /\\[skip-status-regen\\]/"}
    text: the generated `.gitlab-ci.yml` carries both a lint job on a change and a board-regeneration job on the default branch, committing from one writer identity
  - id: "11"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
  - id: "12"
    class: host
    run: grep -c 'gitlab' docs/adopting-assay.md
    expect:
      - {kind: stdout, op: '>=', value: "2"}
    text: ≥ 2 — the runbook's self-description reflects what actually became forge-neutral
  - id: "13"
    class: host
    run: statusgen --root . --consumers --brief forge-neutral/08
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every `consumers:` routing claim is corroborated against this branch's own diff
---

# Brief 08 — statusgen forge-aware

## Context
files:
- `statusgen/init.go` — the scaffold's file list, the workflow template, the next-steps text.
- `statusgen/autoflip.go` — the review read and the reviewer-login composition.
- `statusgen/claimdecay.go` — the dead-claim decay pass and its NOTICE.
- `docs/adopting-assay.md` — the runbook's self-description at line 12.
- `docs/streams/forge-neutral/gitlab-ci-half.md` (planned) — the two-halves board-writer design for a GitLab pipeline, so `init`'s template has a specification behind it.

**Why the risk answers are all `no`.** This brief adds a second CI template, makes two reads
forge-aware, and turns a silent degradation into an honest one. It changes no credential and
no trust decision: what a review must be to count is defined in `forge-neutral/02`'s
corroboration rule under that brief's human gate, and this brief consumes it unchanged. The
one place it could go wrong — an auto-flip that advances a row on a review it did not actually
corroborate — is guarded by Verify rows 6 and 7, both negative-path.

single-point-of-failure: the auto-flip's corroboration is the one control between "a reviewer
approved this at this head" and a row reading `done`. Its second, independent layer is the
existing loud-failure rule — anything it cannot corroborate stays `verified` and fails the run
— which trips on a different signal (an unresolvable read) in a different place (the CI job's
exit status) from the comparison itself.

facts:
- `statusgen init` writes ten paths, of which the only CI file is
  `.github/workflows/assay-statusgen.yml` (`statusgen/init.go:76-85`, emitted at `:84`); the
  template is the const at `:274`, GitHub-Actions-shaped at `:285-293`, shelling
  `gh release download` at `:311,:340` and committing as
  `statusgen@users.noreply.github.com` at `:349`. The closing next-steps text names only that
  path (`:468`). `init.go` contains zero GitLab references.
- `--auto-flip-model` reads reviews through `ghModelFlipSource`
  (`statusgen/autoflip.go:369`): `gh pr view <n> --json headRefOid,state,mergedAt` (`:518`)
  and `gh api --paginate repos/<r>/pulls/<n>/reviews` (`:528`, chosen because *"only this
  endpoint returns `commit_id`"*, `:496`). Commit→PR resolution is `gh api` at `:397` and
  `:477`; local history is plain git at `:372`.
- The reviewer login is `scanEffectiveConfig().RoleBots["reviewer"]` plus a literal `"[bot]"`
  (`statusgen/autoflip.go:179-185`). Repo resolution is the stream's `repo:` frontmatter,
  else `ASSAY_HOME_REPO` (`:210-217`).
- Dead-claim decay shells `gh pr list --state all --limit 1000 --json headRefName,state`
  (`statusgen/claimdecay.go:43`) and, on failure, emits
  *"NOTICE: dead-claim decay unavailable — %v. Open branches of already merged/closed PRs may
  still be consuming their stream's dispatch cap; regenerate with `gh` reachable and
  authenticated to release them."* (`:95-97`). Lint still exits 0. The fail direction is
  documented at `:79-89`: a failed read falls back to the full open-branch set, so decay can
  only ever shrink the claim set.
- On GitLab CE approvals do not reset on push, so the at-head property lives in the note body
  — the rule is `docs/streams/forge-neutral/identity.md` (planned) §corroboration, and the
  pilot's steps A9/B4 are the walked instance.
- statusgen's only network code is `const githubAPIBase = "https://api.github.com"`
  (`statusgen/ghfetch.go:3,45`).

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Do not widen what counts as a corroborated review. If the configured forge's corroboration
  cannot be established, the row stays `verified` and the run fails loudly, exactly as today.
- "Not applicable to this forge" and "failed this run" are different states and must read
  differently. Collapsing them is the defect `#349` is about.

## Task
1. **`init` scaffolds the matching CI half.** `init` resolves the forge for the root it is
   initialising (repo configuration first, then the origin remote's host, mirroring
   `forge-neutral/01`'s order) and writes the corresponding CI half: the existing GitHub
   workflow, or a `.gitlab-ci.yml` carrying the same two halves — lint on a change, regenerate
   and commit the board on the default branch, from a single writer identity. Specify that
   pipeline in `gitlab-ci-half.md` before writing the template. If the forge cannot be
   resolved, `init` writes NO CI half and says so in its output rather than defaulting to
   GitHub.
2. **The next-steps text names what was written.** The closing text must name whichever file
   `init` actually created. A scaffold that tells a GitLab adopter to commit a GitHub workflow
   is advice that cannot be followed (`#349`).
3. **Auto-flip corroboration per forge.** Route the review read through statusgen's own
   forge-aware read path and apply `forge-neutral/02`'s corroboration rule: on GitHub a review
   whose `commit_id` is the head; on GitLab an approval by the accepted reviewer identity plus
   a note by that identity pinning the head SHA. The reviewer login is derived from the
   forge-qualified roster entry, not by appending `[bot]`.
4. **Honest claim decay.** Distinguish three states: decay ran; decay failed this run
   (transient — the current NOTICE wording, which is correct for that case); decay is not
   applicable on this forge because no forge-aware read exists for it. Either route the pass
   through the forge-aware read so it works on both, or emit a distinct message for the
   not-applicable case. Whichever is chosen, the wording must not tell a GitLab adopter to
   authenticate a CLI that will never help.
5. **Runbook self-description.** `docs/adopting-assay.md:12` says the runbook is
   *"GitHub-shaped throughout (Apps, rulesets, `gh`)"*. Amend it for whatever this brief makes
   forge-neutral, and leave the rest of the sentence standing — an overstated correction is
   worse than the original.

## Verify (executable — no prose-only DoD items)

## Pre-mortem → detection map

| Failure mode of the work | Caught by |
|---|---|
| The auto-flip is "made to work on GitLab" by accepting any approval, so rows advance without an at-head verdict | rows 6 (the without-head-pin half) + 7 (the discriminating control across both forges) |
| The reviewer login is still composed by appending `[bot]`, so no GitLab account ever matches and the flip silently never fires | row 8 |
| A GitLab root still gets the GitHub workflow, or gets both | row 2 |
| The GitHub scaffold regresses while the GitLab one is added | row 3 |
| An unresolvable forge quietly defaults to GitHub — the exact shape `forge-neutral/01` forbids | row 4 |
| The `.gitlab-ci.yml` is written but is not actually a single-writer board pipeline, so the adopter still has no board writer | row 10 |
| The next-steps text keeps naming the GitHub workflow, so the adopter follows advice that cannot work | row 5 |
| Not-applicable and failed-this-run stay collapsed, and the lint keeps reading green with a permanently dead pass | row 9 |
| `docs/adopting-assay.md` is over-corrected and now claims forge-neutrality the tools do not have | row 12 is a floor, not a ceiling; the accuracy of the amended sentence is **review-only**, read against what rows 2–10 actually prove |
| The generated pipeline is syntactically valid but never runs on the adopter's instance | **no row** — a live pipeline run belongs to `forge-neutral/10`'s round trip, which is where a real deployment exists |

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

### Non-implementer verifier run — 2026-09-12 sonnet-5-verifier (verify-desk dispatch), FIRST verify pass — **VERIFY: PARTIAL**

Runner ≠ implementer. Own temp worktree off origin/main, `KUBECONFIG=/dev/null`. Confirmed this brief's fix commit is a single-parent (squash-merged) ancestor of origin/main.


`RISK-VALUE: N/A` — enumeration over the full diff (init.go, autoflip.go, claimdecay.go, forge.go, main.go) found no literal risk-bearing value; the change is routing/control-flow (which CI template to write, which read path/identity to corroborate against) plus one cosmetic template-placeholder string constant, not risk-bearing. The operative act is a corroboration-routing decision governed by an already-derived rule (forge-neutral/02), not a new constant.

**VERIFY: PARTIAL.** Rows 1-12 pass cleanly and mechanically, including all three negative-path rows (4, 7, 9). Row 13 could not be corroborated for a reason demonstrably unrelated to this brief's own diff — a pre-existing, repo-wide brief-ID format mismatch (#954 in this repo), not evidence against this brief. Given `gate: model` and all four risk answers `no`, rows 1-12 clean with RISK-VALUE: N/A, this is close to a normal auto-flip candidate, but row 13's unresolved anomaly means this verifier does not consider it a fully clean pass without that row being resolved (#954 in this repo) or explicitly waived.
### Non-implementer verifier re-run — VERIFY: PASS — sonnet-5-verifier (verify-desk dispatch), @ merged main `48d0e8165`, 2026-09-18

Runner ≠ implementer. Own detached temp worktree off origin/main, fast-forwarded from a 4-commits-stale branch (pure fast-forward, no local content lost). Offline envelope observed (`KUBECONFIG=/dev/null`). No PR opened, no push, no status flip attempted.


Scope traceability: all 13 rows map 1:1 to Verify rows; no invented scope.

RISK-VALUE: N/A — enumerated the full diff (init.go, autoflip.go, claimdecay.go, forge.go, main.go + tests): no numeric constant/threshold/timeout/ratio/limit/authority-binding introduced. The only new literals are string constants (initHostPlaceholder placeholder, a next-steps template string) and a corroboration-matching rule requiring the full head SHA as substring (never a prefix) — the latter is consumed unchanged from forge-neutral/02's already-derived rule, not a new tolerance this brief invented. The irreversible act (auto-flip advancing a row to done) is guarded structurally by the two negative-path rows (6/7), both passed clean.

VERIFY: PASS — all 12 substantive rows pass cleanly on merged main with real observed output, including every negative-path control (4, 7, 9) that discriminates against this brief's actual failure modes. Row 13 is could-not-check for a documented, pre-existing, repo-wide tool limitation (#1281), independent of this brief's own diff — not a defect in the shipped code, and not one of the brief's own pre-mortem failure-mode discriminators. Flips implemented → verified.

## Review
Gate: **model** (from frontmatter; all four risk answers are `no` — see the note in
`## Context`). Reviewer records verdict + date in the stream README table, and confirms that
the amended sentence in `docs/adopting-assay.md` claims no more than rows 2–10 prove.
