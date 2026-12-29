package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
)

// countingReader serves n bytes and records how many were pulled from it.
type countingReader struct {
	left, read int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > c.left {
		n = c.left
	}
	for i := range p[:n] {
		p[i] = 'x'
	}
	c.left -= n
	c.read += n
	return int(n), nil
}

// TestReadBounded: a stream over the bound is refused, and no more than
// limit+1 bytes are pulled from it — the bound applies while reading, not
// after the whole response has been buffered.
func TestReadBounded(t *testing.T) {
	const limit = 1024

	t.Run("at the bound reads", func(t *testing.T) {
		b, err := readBounded(bytes.NewReader(bytes.Repeat([]byte("x"), limit)), limit)
		if err != nil || len(b) != limit {
			t.Fatalf("got %d bytes, err %v; want %d bytes, no error", len(b), err, limit)
		}
	})

	t.Run("over the bound refuses without buffering it", func(t *testing.T) {
		r := &countingReader{left: 64 * limit}
		b, err := readBounded(r, limit)
		if err == nil {
			t.Fatalf("SECURITY: a %d-byte stream passed a %d-byte bound", 64*limit, limit)
		}
		if b != nil {
			t.Errorf("refusal still returned %d bytes", len(b))
		}
		if !strings.Contains(err.Error(), "1024-byte bound") {
			t.Errorf("refusal %q does not name the bound", err)
		}
		if r.read > limit+1 {
			t.Errorf("pulled %d bytes from an oversized stream, want at most %d", r.read, limit+1)
		}
	})
}

// TestHTTPFetchBundleBounded: the production bundle downloader applies
// releaseattest.MaxBundleBytes to the HTTP response itself.
func TestHTTPFetchBundleBounded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			_, _ = w.Write(bytes.Repeat([]byte("x"), releaseattest.MaxBundleBytes+10))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	if b, err := httpFetchBundle(srv.URL + "/small"); err != nil || string(b) != `{"ok":true}` {
		t.Fatalf("small bundle: got %q, %v", b, err)
	}
	b, err := httpFetchBundle(srv.URL + "/big")
	if err == nil {
		t.Fatalf("SECURITY: a %d-byte bundle response was accepted (bound %d)", len(b), releaseattest.MaxBundleBytes)
	}
	if !strings.Contains(err.Error(), "-byte bound") {
		t.Errorf("refusal %q does not name the bound", err)
	}
}

// TestHTTPFetchLimits: a release asset has a largest size and a longest time.
func TestHTTPFetchLimits(t *testing.T) {
	size, wait := maxAssetBytes, downloadTime
	t.Cleanup(func() { maxAssetBytes, downloadTime = size, wait })
	if size != 4<<30 || wait != 30*time.Minute {
		t.Errorf("limits are %d and %v; the changelog says 4 GiB and 30 minutes", size, wait)
	}
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stalled" {
			<-hold
		}
		_, _ = w.Write([]byte("1234"))
	}))
	defer srv.Close()
	defer close(hold)
	maxAssetBytes = 4
	if b, err := httpFetch(srv.URL); err != nil || string(b) != "1234" {
		t.Errorf("at the limit: %q, %v", b, err)
	}
	maxAssetBytes = 3
	if _, err := httpFetch(srv.URL); err == nil || !strings.Contains(err.Error(), "-byte bound") {
		t.Errorf("over the limit: %v", err)
	}
	downloadTime = 50 * time.Millisecond
	if _, err := httpFetch(srv.URL + "/stalled"); err == nil {
		t.Error("a stalled server was waited for")
	}
}

// TestUnboundedReadSitesAllowList is the class guard for unbounded reads of a
// network response. Every io.ReadAll in this package's non-test source is
// listed here by file and count: readBounded's one (behind io.LimitReader) and
// httpGet's asset branch (unbounded on purpose: the sha256 pin decides those
// bytes). A new io.ReadAll anywhere in the package fails this test until a
// reviewer adds it to the list, which is the moment to ask whether it reads
// something a remote party controls.
func TestUnboundedReadSitesAllowList(t *testing.T) {
	allowed := map[string]int{"install.go": 2}

	got := map[string]int{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(src), "io.ReadAll("); n > 0 {
			got[f] = n
		}
	}
	for f, n := range got {
		if allowed[f] != n {
			t.Errorf("%s has %d io.ReadAll call(s), allow-list says %d — read a network response through readBounded, or add the site here with a reason", f, n, allowed[f])
		}
	}
	for f, n := range allowed {
		if got[f] != n {
			t.Errorf("allow-list expects %d io.ReadAll call(s) in %s, found %d — the guard is stale", n, f, got[f])
		}
	}
}
