package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComparisonStageProjection(t *testing.T) {
	source := strings.Repeat("a", 40)
	tree := "sha256:" + strings.Repeat("b", 64)
	good := "forge-neutral/39-v1 " + source + " " + tree + " " + tree
	if r, err := parseStageComparison([]byte(good), source); err != nil || r.Base != contractParent || r.Delivery != contractDelivery {
		t.Fatal(err)
	}
	for _, bad := range []string{good + "\n", good + " extra", strings.Replace(good, "39", "51", 1), strings.Replace(good, source, contractDelivery, 1), strings.Replace(good, "sha256", "sha1", 1), good[:len(good)-1]} {
		if _, err := parseStageComparison([]byte(bad), source); err == nil {
			t.Fatal("invalid projection admitted")
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data"), []byte(good), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("data", filepath.Join(dir, "request")); err != nil {
		t.Skip(err)
	}
	if _, err := readStageComparison(dir, source); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "data"), filepath.Join(other, "request")); err != nil {
		t.Fatal(err)
	}
	if _, err := readStageComparison(other, source); err == nil {
		t.Fatal("projection escaped mount")
	}
	if runComparisonStage([]string{source}, io.Discard) != 2 {
		t.Fatal("implicit network selection")
	}
}

func TestComparisonStagePromotion(t *testing.T) {
	for _, fault := range []string{"", "old", "cache", "source", "base", "download"} {
		t.Run("case-"+fault, func(t *testing.T) {
			dir := t.TempDir()
			clone := filepath.Join(dir, "clone")
			target := filepath.Join(dir, "mod")
			if err := os.Mkdir(clone, 0700); err != nil {
				t.Fatal(err)
			}
			digest, err := homeTreeDigest(clone)
			if err != nil {
				t.Fatal(err)
			}
			r := protectedStageRequest{Tree: digest, Base: contractParent, CacheDigest: digest}
			if fault == "old" {
				if err := os.Mkdir(target, 0700); err != nil {
					t.Fatal(err)
				}
			}
			called := false
			err = publishStageCache(dir, r, func(home, cache string, r protectedStageRequest, _ io.Writer) (receiptModuleCache, error) {
				called = true
				if home != clone || cache == target {
					t.Fatal("wrong stage paths")
				}
				got := receiptModuleCache{Base: r.Base, Roots: []string{"forgeread"}, BaseRoots: []string{"forgeread"}, Digest: digest}
				switch fault {
				case "cache", "source":
					p := cache
					if fault == "source" {
						p = clone
					}
					if err := os.WriteFile(filepath.Join(p, "change"), []byte("x"), 0600); err != nil {
						t.Fatal(err)
					}
				case "base":
					got.Base = contractOriginal
				case "download":
					return got, io.ErrUnexpectedEOF
				}
				return got, nil
			})
			if (err == nil) != (fault == "") || called == (fault == "old") {
				t.Fatalf("stage result %v, called=%v", err, called)
			}
			_, err = os.Stat(target)
			if (err == nil) != (fault == "" || fault == "old") {
				t.Fatal("wrong publication outcome")
			}
		})
	}
}

// regression: #9588
func TestJournalStageProjection(t *testing.T) {
	source := strings.Repeat("a", 40)
	tree := "sha256:" + strings.Repeat("b", 64)
	cache := "sha256:" + strings.Repeat("c", 64)
	request := "graph-execution/41-v1 " + source + " " + tree + " " + cache
	r, err := parseStageComparison([]byte(request), source)
	if err != nil || r.Base != journalParent || r.Delivery != journalDelivery || r.Tree != tree || r.CacheDigest != cache {
		t.Fatalf("journal stage did not select the approved pair: %+v %v", r, err)
	}
	for _, bad := range []string{request + "\n", request + " " + journalParent, strings.Replace(request, "41-v1", "41-v2", 1), strings.Replace(request, "41-v1", "39-v1", 1), strings.Replace(request, "graph-execution", "forge-neutral", 1), strings.Replace(request, source, journalDelivery, 1)} {
		if _, err := parseStageComparison([]byte(bad), source); err == nil {
			t.Fatalf("accepted malformed journal projection %q", bad)
		}
	}
	downloads := stubDownload(t)
	requests := stubPublicAssay(t, 200, publicAssayMetadata)
	for _, tc := range []struct{ delivery, base, want string }{
		{journalDelivery, journalParent, "complete checkout"},
		{contractDelivery, journalParent, "coordinates"},
		{journalDelivery, contractParent, "coordinates"},
		{contractDelivery, contractParent, "coordinates"},
		{journalDelivery, journalDelivery, "coordinates"},
	} {
		x := r
		x.Delivery, x.Base = tc.delivery, tc.base
		if _, err := prepareProtectedStageCache(t.TempDir(), t.TempDir(), x, io.Discard); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("stage %s/%s expected %s, got %v", tc.delivery, tc.base, tc.want, err)
		}
	}
	if len(downloads.calls) > 0 || *requests != 0 {
		t.Fatal("invalid stage reached the network")
	}
}
