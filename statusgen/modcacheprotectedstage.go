package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/medici-finance/assay/gitcore"
)

const (
	protectedStageDelivery = contractDelivery
	protectedStageParent   = contractParent
	protectedStageOwner    = "medici-finance"
	// Same case-insensitive transitive owner exclusion as stage-cache.sh.
	protectedStagePrivate = "github.com/[mM][eE][dD][iI][cC][iI]-[fF][iI][nN][aA][nN][cC][eE]"
)

// protectedStageRequest is the bounded input the stage adapter projects
// from the admitted comparison request. No credential or command
// is transported. The cache digest is checked again in the offline witness.
type protectedStageRequest struct {
	Profile, Source, Delivery, Base, Tree, CacheDigest string
}

// Each selector pins both sides of its delivery boundary. Never accept a
// caller-supplied revision or mix coordinates from separate comparisons.
func stageCoordinates(profile string) (delivery, parent string, ok bool) {
	switch profile {
	case "forge-neutral/39-v1":
		return protectedStageDelivery, protectedStageParent, true
	case "graph-execution/41-v1":
		return journalDelivery, journalParent, true
	default:
		return "", "", false
	}
}

// prepareProtectedStageCache takes a fresh private output directory outside the
// ambient cache. Only a matching digest permits promotion to the PVC's mod path.
// Only an explicit protected stage projection selects this function.
func prepareProtectedStageCache(home, fresh string, request protectedStageRequest, stdout io.Writer) (receiptModuleCache, error) {
	return prepareModuleCache(home, fresh, []string{protectedStageOwner}, request.Base, stdout, request)
}

func (r protectedStageRequest) validate(home string) error {
	delivery, parent, ok := stageCoordinates(r.Profile)
	if !ok || r.Delivery != delivery || r.Base != parent ||
		!isObjectID(r.Source) || !sha256DigestRe.MatchString(r.CacheDigest) || !sha256DigestRe.MatchString(r.Tree) {
		return fmt.Errorf("invalid protected stage coordinates")
	}
	read := gitCoreForCommits(home, r.Source, r.Delivery, r.Base)
	if read.err != nil || read.native != "" || read.prefix != "" {
		return fmt.Errorf("protected stage requires a qualified complete checkout")
	}
	if err := checkStageOrigin(read.repo, home); err != nil {
		return err
	}
	for _, ref := range []string{"HEAD", "refs/remotes/origin/main"} {
		got, err := read.repo.Resolve(ref)
		if err != nil || got.String() != r.Source {
			return fmt.Errorf("stage source mismatch for %s", ref)
		}
	}
	if err := checkStageDelivery(read.repo, r.Source, r.Delivery, r.Base); err != nil {
		return err
	}
	if digest, err := homeTreeDigest(home); err != nil || digest != r.Tree {
		return fmt.Errorf("stage source differs from admitted host tree")
	}
	if delivery == journalDelivery {
		raw, err := readHomeFile(home, journalBrief)
		if err != nil {
			return fmt.Errorf("stage journal source: %w", err)
		}
		verify, _ := briefSectionsOf(string(raw))
		if acceptanceSHA([]byte(verify)) != journalSourceSHA {
			return fmt.Errorf("stage journal table differs from the reviewed definition")
		}
	}
	return nil
}

// checkStageOrigin requires the one public repository address twice: exactly as
// the checkout records it, and as git resolves it once every configuration scope
// and url rewrite is applied.
func checkStageOrigin(repo *gitcore.Repo, home string) error {
	const want = "https://github.com/" + publicAssayRepo + ".git"
	urls, err := repo.RemoteURLs("origin")
	if err != nil || !slices.Equal(urls, []string{want}) {
		return fmt.Errorf("unexpected protected stage origin")
	}
	if effective, err := gitcore.OriginAuthority(home); err != nil || effective != want {
		return fmt.Errorf("unexpected protected stage origin")
	}
	return nil
}

// stageReplacements preserves the stager's refusal of off-tree, vendor,
// testdata and symlink directory replacements. A local replacement outside
// the manifest is allowed only for a leaf with no dependency graph of its own.
func stageReplacements(home string, roots, env []string) error {
	for _, root := range roots {
		raw, err := goModEditJSON(filepath.Join(home, root, "go.mod"), env)
		var m struct {
			Replace []struct {
				New struct{ Path, Version string }
			}
		}
		if err != nil || json.Unmarshal(raw, &m) != nil {
			return fmt.Errorf("stage cannot read module root %s", root)
		}
		for _, rp := range m.Replace {
			if rp.New.Version != "" {
				continue
			}
			rel := filepath.ToSlash(filepath.Join(root, rp.New.Path))
			if filepath.IsAbs(rp.New.Path) || !filepath.IsLocal(rel) {
				return fmt.Errorf("stage replacement escapes the checkout")
			}
			for _, part := range strings.Split(rel, "/") {
				if part == "vendor" || part == "testdata" || part == ".git" {
					return fmt.Errorf("stage replacement inside an excluded directory")
				}
			}
			if _, err := homeRegularFile(home, rel+"/go.mod"); err != nil {
				return err
			}
			if slices.Contains(roots, rel) {
				continue
			}
			raw, err := goModEditJSON(filepath.Join(home, rel, "go.mod"), env)
			var dep struct{ Require, Replace []json.RawMessage }
			if err != nil || json.Unmarshal(raw, &dep) != nil || len(dep.Require)+len(dep.Replace) != 0 {
				return fmt.Errorf("stage replacement outside the manifest is not a leaf")
			}
		}
	}
	return nil
}
