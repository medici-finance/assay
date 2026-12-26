package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The cache container never receives the source credential or a verifier
// receipt. Only this fixed request is projected by the dispatch host. It is
// a selector, not authority: repository, history, file and egress checks
// remain mandatory, including before the first module request.
func parseStageComparison(data []byte, source string) (protectedStageRequest, error) {
	fields := strings.Split(string(data), " ")
	delivery, parent, ok := stageCoordinates(fields[0])
	if !ok || len(fields) != 4 || fields[1] != source ||
		!hex40Re.MatchString(source) || !sha256DigestRe.MatchString(fields[2]) || !sha256DigestRe.MatchString(fields[3]) {
		return protectedStageRequest{}, fmt.Errorf("invalid protected stage projection")
	}
	return protectedStageRequest{Profile: fields[0], Source: source, Delivery: delivery, Base: parent, Tree: fields[2], CacheDigest: fields[3]}, nil
}

func readStageComparison(dir, source string) (protectedStageRequest, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return protectedStageRequest{}, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open("request")
	if err != nil {
		return protectedStageRequest{}, err
	}
	defer func() { _ = f.Close() }()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > 256 {
		return protectedStageRequest{}, fmt.Errorf("invalid projection file")
	}
	data, err := io.ReadAll(io.LimitReader(f, 257))
	if err != nil {
		return protectedStageRequest{}, err
	}
	return parseStageComparison(data, source)
}

func publishStageCache(cache string, r protectedStageRequest, fill func(string, string, protectedStageRequest, io.Writer) (receiptModuleCache, error)) error {
	target := filepath.Join(cache, "mod")
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return fmt.Errorf("stage output must be new")
	}
	tmp, err := os.MkdirTemp(cache, ".comparison-")
	if err != nil {
		return err
	}
	// Scratch remains on the dedicated PVC until its normal teardown on error.
	clone := filepath.Join(cache, "clone")
	got, err := fill(clone, tmp, r, io.Discard)
	if err != nil {
		return err
	}
	if got.Base != r.Base || got.Digest != r.CacheDigest || got.PublicAssay != nil || receiptModuleCacheProblem(&got) != nil {
		return fmt.Errorf("stage cache receipt mismatch")
	}
	if digest, err := homeTreeDigest(clone); err != nil || digest != r.Tree {
		return fmt.Errorf("stage source moved")
	}
	if digest, err := homeTreeDigest(tmp); err != nil || digest != r.CacheDigest {
		return fmt.Errorf("stage cache changed")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return fmt.Errorf("stage output changed")
	}
	return os.Rename(tmp, target)
}

func runComparisonStage(args []string, out io.Writer) int {
	if len(args) != 2 || args[0] != "--allow-public-module-downloads" || os.Getenv("GOMODCACHE") != "/cache/mod" {
		return 2
	}
	const dir = "/run/verify-baseline"
	if ok, err := mountReadOnly(dir); err != nil || !ok {
		return 2
	}
	r, err := readStageComparison(dir, args[1])
	if err != nil {
		return 2
	}
	if _, err := fmt.Fprintln(out, "Protected stage targets proxy.golang.org and sum.golang.org"); err != nil {
		return 2
	}
	if err := publishStageCache("/cache", r, prepareProtectedStageCache); err != nil {
		return 3
	}
	return 0
}
