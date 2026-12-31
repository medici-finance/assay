package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/tools/desk/internal/forgereads"
)

// The cache readcost_test.go was written for is the shared read layer's now. These give its tests
// the names they use, over that layer's own store.

type cacheEntry struct {
	ETag string
	Body []byte
}

func cachePath(req *http.Request) string {
	root, err := boardCacheDir()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(req.URL.String()))
	repo := strings.Split(strings.TrimPrefix(req.URL.Path, "/repos/"), "/")
	return filepath.Join(root, "http", repo[0]+"__"+repo[1], hex.EncodeToString(sum[:]))
}

func storeCacheEntry(path string, req *http.Request, h http.Header, body []byte) {
	e := &forgereads.Entry{URL: req.URL.String(), Accept: req.Header.Get("Accept"), Body: body}
	e.SetValidator(forgereads.Validator{Token: "one", ETag: h.Get("ETag")})
	_ = forgereads.StoreEntry(path, e)
}

func loadCacheEntry(path string, req *http.Request) *cacheEntry {
	e := forgereads.LoadEntry(path, req.URL.String(), req.Header.Get("Accept"))
	if e == nil {
		return nil
	}
	v, _ := e.Validator("one")
	return &cacheEntry{ETag: v.ETag, Body: e.Body}
}
