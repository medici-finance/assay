package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// candidateFixtures maps each candidate file to its synthetic fixture. The
// fixture record is a v1.2.3 release of fakeHome; the consumers pin its refs.
var candidateFixtures = map[string]string{
	candidatePath:                  "candidate/candidate.json",
	candidateRecordPath:            "candidate/candidate-release-images.json",
	candidateWorkloadsPath:         "candidate/workloads.yaml",
	candidateExamplePath:           "candidate/cellctl-config.example.json",
	candidateDir + "/custody.json": "candidate/custody.json",
}

// fixtureRecordSHA is what the published v1.2.3 lists for release-images.json.
var fixtureRecordSHA = func() string {
	b, err := os.ReadFile(filepath.Join("testdata", "candidate", "candidate-release-images.json"))
	if err != nil {
		panic(err)
	}
	return sha256Hex(b)
}()

func edit(t *testing.T, root, rel, old, new string) {
	t.Helper()
	p := filepath.Join(root, rel)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(old)) {
		t.Fatalf("%s does not contain %q", rel, old)
	}
	if err := os.WriteFile(p, bytes.ReplaceAll(b, []byte(old), []byte(new)), 0o644); err != nil {
		t.Fatal(err)
	}
}

const fixtureWorker = "ghcr.io/" + fakeHome + "/worker-desk:v1.2.3@sha256:3333333333333333333333333333333333333333333333333333333333333333"

// TestCandidateFails — every way the candidate pin can disagree with itself,
// its consumers or the published release reddens the run, and names itself.
// regression: #8261
func TestCandidateFails(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, root string)
		src   func() fakeSource
		want  string
	}{{
		name: "pin lagged a newer release past the grace window",
		src: func() fakeSource {
			return fakeSource{rels: srcWith(publishedV123()).rels, lists: listWith(releaseMeta{Tag: "v1.2.4", PublishedAt: daysAgo(7.5)})}
		},
		want: candidatePath + " pins v1.2.3, but v1.2.4 is the latest published release",
	}, {
		name:  "record copy edited after it was pinned",
		setup: func(t *testing.T, root string) { edit(t, root, candidateRecordPath, `"images"`, `"images" `) },
		want:  "record_sha256 is " + fixtureRecordSHA,
	}, {
		name: "record copy is not the published release-images.json",
		src: func() fakeSource {
			r := publishedV123()
			r.Checksums[imagesAsset] = shaA
			return srcWith(r)
		},
		want: "publishes release-images.json with sha256 " + shaA,
	}, {
		name: "release lists no release-images.json",
		src: func() fakeSource {
			r := publishedV123()
			delete(r.Checksums, imagesAsset)
			return srcWith(r)
		},
		want: "could-not-check: " + candidatePath + ": release v1.2.3 of " + fakeHome + " lists no release-images.json",
	}, {
		name:  "candidate.json image differs from its record",
		setup: func(t *testing.T, root string) { edit(t, root, candidatePath, "3333333333", "4444444444") },
		want:  candidatePath + " pins worker-desk as",
	}, {
		name: "workloads image differs from the candidate",
		setup: func(t *testing.T, root string) {
			edit(t, root, candidateWorkloadsPath, fixtureWorker, strings.Replace(fixtureWorker, "v1.2.3", "v1.0.65", 1))
		},
		want: candidateWorkloadsPath + " names worker-desk as",
	}, {
		name: "example profile still names an old image",
		setup: func(t *testing.T, root string) {
			edit(t, root, candidateExamplePath, fixtureWorker, strings.Replace(fixtureWorker, "3333", "9999", 1))
		},
		want: candidateExamplePath + " names worker-desk as",
	}, {
		name:  "workloads drops a role",
		setup: func(t *testing.T, root string) { edit(t, root, candidateWorkloadsPath, "/the-desk:", "/the-desk-old:") },
		want:  candidateWorkloadsPath + " names no the-desk image",
	}, {
		name: "source revision differs from the record",
		setup: func(t *testing.T, root string) {
			edit(t, root, candidatePath, strings.Repeat("a", 40), strings.Repeat("b", 40))
		},
		want: "source_revision " + strings.Repeat("b", 40) + " differs",
	}, {
		name: "candidate absent",
		setup: func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, candidatePath)); err != nil {
				t.Fatal(err)
			}
		},
		want: "could-not-check: reading " + candidatePath,
	}, {
		name: "pinned tag is not a published release",
		src: func() fakeSource {
			return fakeSource{rels: map[string]*release{fakeHome + "@v1.2.3": publishedV123()}, lists: listWith()}
		},
		setup: func(t *testing.T, root string) {
			// Re-pin the whole fixture to v1.2.9, which was never cut.
			for _, rel := range []string{candidateRecordPath, candidatePath, candidateWorkloadsPath, candidateExamplePath} {
				edit(t, root, rel, ":v1.2.3@", ":v1.2.9@")
			}
			edit(t, root, candidateRecordPath, `"version": "v1.2.3"`, `"version": "v1.2.9"`)
			b, _ := os.ReadFile(filepath.Join(root, candidateRecordPath))
			edit(t, root, candidatePath, fixtureRecordSHA, sha256Hex(b))
		},
		want: candidatePath + " pins v1.2.9, which is NOT a published release of " + fakeHome,
	}, {
		name: "record names another repository",
		setup: func(t *testing.T, root string) {
			edit(t, root, candidateRecordPath, `"repository": "`+fakeHome+`"`, `"repository": "other-org/other"`)
		},
		want: `record names repository "other-org/other"`,
	}, {
		name: "record lacks a role image",
		setup: func(t *testing.T, root string) {
			edit(t, root, candidateRecordPath, `"name": "verify-desk"`, `"name": "deskd2"`)
		},
		want: "record carries no verify-desk image digest",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := tree(t, "ok.yaml", "plugin-0.5.0.json")
			if tc.setup != nil {
				tc.setup(t, root)
			}
			src := srcWith(publishedV123())
			if tc.src != nil {
				src = tc.src()
			}
			ok, out := run(t, root, src)
			if ok {
				t.Fatalf("want the candidate check to fail:\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("report does not name the problem.\nwant substring: %s\ngot:\n%s", tc.want, out)
			}
		})
	}
}

// TestCandidateCurrentPasses — a candidate pinned to the latest release, and
// one inside the grace window, pass; the lagging one says when it turns red.
// regression: #8261
func TestCandidateCurrentPasses(t *testing.T) {
	ok, out := run(t, tree(t, "ok.yaml", "plugin-0.5.0.json"), srcWith(publishedV123()))
	if !ok || !strings.Contains(out, "compatibility candidate is the published release-images.json") {
		t.Fatalf("a current candidate failed:\n%s", out)
	}
	src := fakeSource{rels: srcWith(publishedV123()).rels, lists: listWith(releaseMeta{Tag: "v1.2.4", PublishedAt: daysAgo(6.5)})}
	ok, out = run(t, tree(t, "ok.yaml", "plugin-0.5.0.json"), src)
	if !ok {
		t.Fatalf("a candidate inside the grace window failed:\n%s", out)
	}
	if !strings.Contains(out, candidatePath+" pins v1.2.3; v1.2.4 is the latest") {
		t.Errorf("a lagging candidate inside the window must not be silent:\n%s", out)
	}
}

// v124 writes a v1.2.4 record of fakeHome and its checksums.txt, returning
// their paths' bytes. Each role's digest differs from the v1.2.3 fixture.
func v124(t *testing.T, root string) (record, sums []byte) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, candidateRecordPath))
	if err != nil {
		t.Fatal(err)
	}
	record = bytes.ReplaceAll(b, []byte("v1.2.3"), []byte("v1.2.4"))
	for _, d := range []string{"1", "2", "3", "4", "5"} {
		record = bytes.ReplaceAll(record, []byte(strings.Repeat(d, 64)), []byte(strings.Repeat(d, 63)+"0"))
	}
	sums = []byte(shaA + "  statusgen-linux-amd64\n" + sha256Hex(record) + "  " + imagesAsset + "\n")
	return record, sums
}

// TestStampCandidate — the release step re-pins every candidate file from the
// published record, the result passes the check against that release, and
// custody is never touched.
// regression: #8261
func TestStampCandidate(t *testing.T) {
	root := tree(t, "ok.yaml", "plugin-0.5.0.json")
	custody := filepath.Join(root, candidateDir, "custody.json")
	before, _ := os.ReadFile(custody)
	record, sums := v124(t, root)
	msg, err := stampCandidate(root, fakeHome, record, sums)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "pinned to v1.2.4") {
		t.Errorf("summary: %s", msg)
	}
	if after, _ := os.ReadFile(custody); !bytes.Equal(before, after) {
		t.Error("stamp changed custody.json")
	}
	for _, rel := range candidatePaths() {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(":v1.2.3@")) || !bytes.Contains(b, []byte(":v1.2.4@")) {
			t.Errorf("%s was not re-pinned to v1.2.4", rel)
		}
	}
	r := publishedV123()
	r.Tag = "v1.2.4"
	r.Checksums = map[string]string{imagesAsset: sha256Hex(record)}
	src := srcWith(publishedV123())
	src.rels[fakeHome+"@v1.2.4"] = r
	src.lists = listWith(releaseMeta{Tag: "v1.2.4", PublishedAt: daysAgo(30)})
	c := &checker{src: src, now: testNow, cache: map[string]*release{}, errs: map[string]error{}, lists: map[string][]releaseMeta{}, listErrs: map[string]error{}}
	c.checkCandidate(root, fakeHome)
	if len(c.problems) != 0 {
		t.Fatalf("a stamped candidate does not pass the check: %v", c.problems)
	}

	// The floor rule: a re-run for an older release leaves the newer pin.
	old, _ := os.ReadFile(filepath.Join("testdata", "candidate", "candidate-release-images.json"))
	oldSums := []byte(fixtureRecordSHA + "  " + imagesAsset + "\n")
	pinned, _ := os.ReadFile(filepath.Join(root, candidatePath))
	if msg, err := stampCandidate(root, fakeHome, old, oldSums); err != nil || !strings.Contains(msg, "already pins v1.2.4") {
		t.Fatalf("older stamp: %q %v", msg, err)
	}
	if now, _ := os.ReadFile(filepath.Join(root, candidatePath)); !bytes.Equal(pinned, now) {
		t.Error("an older release moved the pin backwards")
	}
}

// TestStampCandidateRefuses — a record the checksums do not list, or one
// missing a role image, writes nothing.
// regression: #8261
func TestStampCandidateRefuses(t *testing.T) {
	cases := []struct {
		name string
		mod  func(record, sums []byte) ([]byte, []byte)
		want string
		home string
	}{{
		name: "checksums list another record",
		mod:  func(r, s []byte) ([]byte, []byte) { return r, []byte(shaA + "  " + imagesAsset + "\n") },
		want: "but checksums.txt lists " + shaA,
	}, {
		name: "checksums omit the record",
		mod:  func(r, s []byte) ([]byte, []byte) { return r, []byte(shaA + "  statusgen-linux-amd64\n") },
		want: "checksums.txt lists no release-images.json",
	}, {
		name: "a role image is missing",
		mod: func(r, s []byte) ([]byte, []byte) {
			r = bytes.Replace(r, []byte(`"name": "pr-review-desk"`), []byte(`"name": "deskd"`), 1)
			return r, []byte(sha256Hex(r) + "  " + imagesAsset + "\n")
		},
		want: "record carries no pr-review-desk image digest",
	}, {
		name: "the record is another repository's",
		home: "other-org/other",
		mod:  func(r, s []byte) ([]byte, []byte) { return r, s },
		want: "record names repository",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := tree(t, "ok.yaml", "plugin-0.5.0.json")
			record, sums := tc.mod(v124(t, root))
			home := fakeHome
			if tc.home != "" {
				home = tc.home
			}
			before := map[string][]byte{}
			for _, rel := range candidatePaths() {
				before[rel], _ = os.ReadFile(filepath.Join(root, rel))
			}
			if _, err := stampCandidate(root, home, record, sums); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want refusal %q, got %v", tc.want, err)
			}
			for _, rel := range candidatePaths() {
				if now, _ := os.ReadFile(filepath.Join(root, rel)); !bytes.Equal(before[rel], now) {
					t.Errorf("a refused stamp wrote %s", rel)
				}
			}
		})
	}
}

// TestRepositoryCandidateIsConsistent reads this repository's own candidate
// offline: the record copy, candidate.json and every consumer agree. The
// release-side half (checksums.txt, currency) runs in the online check.
// regression: #8261
func TestRepositoryCandidateIsConsistent(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, candidatePath)); errors.Is(err, os.ErrNotExist) {
		// Only an isolated copy of this module (the mutation harness) lacks
		// the repository around it; in the repository the file must exist.
		t.Skip("not inside the repository: no " + candidatePath)
	}
	m, err := readManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.Join(root, candidateRecordPath))
	if err != nil {
		t.Fatal(err)
	}
	rec, _, err := parseImageRecord(record, m.Statusgen.ReleaseHome)
	if err != nil {
		t.Fatal(err)
	}
	src := fakeSource{
		rels:  map[string]*release{m.Statusgen.ReleaseHome + "@" + rec.Version: {Tag: rec.Version, Checksums: map[string]string{imagesAsset: sha256Hex(record)}}},
		lists: map[string][]releaseMeta{m.Statusgen.ReleaseHome: {{Tag: rec.Version, PublishedAt: daysAgo(1)}}},
	}
	c := &checker{src: src, now: testNow, cache: map[string]*release{}, errs: map[string]error{}, lists: map[string][]releaseMeta{}, listErrs: map[string]error{}}
	c.checkCandidate(root, m.Statusgen.ReleaseHome)
	if len(c.problems) != 0 {
		t.Fatalf("the repository's candidate disagrees with itself: %v", c.problems)
	}
}
