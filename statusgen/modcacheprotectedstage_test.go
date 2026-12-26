package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/gitcore"
)

func stageFixtureModule(t *testing.T, root, name, mod, sum string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(p, 0700); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(p, "go.mod"), "module example.org/"+name+"\n\ngo 1.27.0\n\n"+mod)
	putFile(t, filepath.Join(p, "go.sum"), sum)
}

func TestProtectedStageSignals(t *testing.T) {
	h, cache := t.TempDir(), t.TempDir()
	d := stubDownload(t)
	requests := stubPublicAssay(t, 200, publicAssayMetadata)
	digest := "sha256:" + strings.Repeat("1", 64)
	good := protectedStageRequest{Profile: "forge-neutral/39-v1", Source: strings.Repeat("a", 40), Delivery: protectedStageDelivery, Base: protectedStageParent, Tree: digest, CacheDigest: digest}
	for name, mutate := range map[string]func(*protectedStageRequest){
		"delivery":    func(r *protectedStageRequest) { r.Delivery = r.Source },
		"table-base":  func(r *protectedStageRequest) { r.Base = "c2a42d69402f96ec7a1812f4996197452e57344c" },
		"abbreviated": func(r *protectedStageRequest) { r.Source = r.Source[:8] },
		"tree":        func(r *protectedStageRequest) { r.Tree = "bad" },
		"digest":      func(r *protectedStageRequest) { r.CacheDigest = "" },
	} {
		t.Run(name, func(t *testing.T) {
			x := good
			mutate(&x)
			if _, err := prepareProtectedStageCache(h, cache, x, io.Discard); err == nil || !strings.Contains(err.Error(), "coordinates") {
				t.Fatalf("invalid signal: %v", err)
			}
		})
	}
	if _, err := prepareProtectedStageCache(h, cache, good, io.Discard); err == nil || !strings.Contains(err.Error(), "complete checkout") {
		t.Fatalf("refuse unbound source: %v", err)
	}
	if *requests != 0 || len(d.calls) > 0 {
		t.Fatal("invalid stage reached the network")
	}
}

func TestProtectedStageEgress(t *testing.T) {
	requests := stubPublicAssay(t, 200, publicAssayMetadata)
	env := moduleDownloadEnv(t.TempDir(), t.TempDir())
	roots := []string{"desk"}
	normal := "require golang.org/x/text v0.43.0\n"
	m := publicAssayModulePrefix + "/tools/desk"
	private := "require " + m + " v1.0.0\n"
	sum := m + " v1.0.0 " + publicAssayFixtureSum() + "\n" + m + " v1.0.0/go.mod " + publicAssayFixtureSum() + "\n"
	for _, tc := range []struct{ name, head, headSum, base, baseSum, want string }{
		{"clean", normal, plantSum, normal, plantSum, ""},
		{"base-owner", normal, plantSum, private, sum, "cannot fetch"},
		{"head-owner", private, sum, normal, plantSum, "cannot fetch"},
		{"both-owner", private, sum, private, sum, "cannot fetch"},
		{"base-sum", normal, plantSum, normal, plantSum + "github.com/Medici-Finance/private v1.0.0 h1:fixture=\n", "under the verified repository"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, b := t.TempDir(), t.TempDir()
			stageFixtureModule(t, h, "desk", tc.head, tc.headSum)
			stageFixtureModule(t, b, "desk", tc.base, tc.baseSum)
			proof, err := moduleEgressProblem(h, roots, []string{protectedStageOwner}, env, io.Discard, egressBase{stage: true, commit: protectedStageParent, tree: b, roots: roots})
			if proof != nil || (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("screen: %v", err)
			}
			if *requests != 0 {
				t.Fatal("stage attempted a host-only proof")
			}
		})
	}
}

func TestProtectedStageReplacements(t *testing.T) {
	env := moduleDownloadEnv(t.TempDir(), t.TempDir())
	for _, tc := range []struct {
		name, target, leaf string
		ok                 bool
	}{
		{"local", "../leaf", "", true},
		{"outside", "../../leaf", "", false},
		{"testdata", "../testdata/leaf", "", false},
		{"absolute", "/tmp/leaf", "", false},
		{"missing", "../unlisted", "", false},
		{"non-leaf", "../leaf", "require golang.org/x/text v0.43.0\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			stageFixtureModule(t, home, "leaf", tc.leaf, "")
			stageFixtureModule(t, home, "desk", "replace example.org/leaf => "+tc.target+"\n", "")
			if err := stageReplacements(home, []string{"desk"}, env); (err == nil) != tc.ok {
				t.Fatalf("replacement: %v", err)
			}
		})
	}
}

func TestProtectedStageDelivery(t *testing.T) {
	root := t.TempDir()
	commit := func() string { return mustGitOut(t, root, "rev-parse", "HEAD") }
	mustWriteFile(t, root, "payload", "parent")
	mustGitInit(t, root)
	base := commit()
	mustWriteFile(t, root, "payload", "delivered")
	mustGitCommitAll(t, root, "delivery")
	delivery := commit()
	mustWriteFile(t, root, "payload", "head")
	mustGitCommitAll(t, root, "head")
	head := commit()
	runGit(t, root, "checkout", "-q", "-b", "sibling", base)
	mustWriteFile(t, root, "payload", "delivered")
	mustGitCommitAll(t, root, "same bytes on another branch")
	sibling := commit()
	read := gitCoreForCommits(root, head, delivery, base, sibling)
	if read.err != nil || read.native != "" || read.repo == nil {
		t.Fatalf("fixture requires a qualified Git reader: %v %s", read.err, read.native)
	}
	for _, source := range []string{delivery, head} {
		if err := checkStageDelivery(read.repo, source, delivery, base); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkStageDelivery(read.repo, sibling, delivery, base); err == nil {
		t.Fatal("sibling source without delivery accepted")
	}
	if err := checkStageDelivery(read.repo, head, delivery, sibling); err == nil {
		t.Fatal("wrong parent accepted")
	}
}

// regression: #9630
func TestStageOriginEffective(t *testing.T) {
	const plain = "https://github.com/" + publicAssayRepo + ".git"
	for _, tc := range []struct {
		name, origin, global string
		ok                   bool
	}{
		{"plain", plain, "", true},
		{"other-rule", plain, "[url \"https://other.example/\"]\n\tinsteadOf = https://unrelated.example/\n", true},
		{"rewritten", plain, "[url \"https://other.example/\"]\n\tinsteadOf = https://github.com/\n", false},
		{"rewritten-to-plain", "https://other.example/" + publicAssayRepo + ".git", "[url \"https://github.com/\"]\n\tinsteadOf = https://other.example/\n", false},
		{"user", "https://one:***@github.com/" + publicAssayRepo + ".git", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			global := filepath.Join(t.TempDir(), "global")
			putFile(t, global, tc.global)
			t.Setenv("GIT_CONFIG_GLOBAL", global)
			t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			root := originRoot(t, tc.origin)
			repo, err := gitcore.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := checkStageOrigin(repo, root); (err == nil) != tc.ok {
				t.Errorf("checkStageOrigin = %v, want accepted %v", err, tc.ok)
			}
		})
	}
}
