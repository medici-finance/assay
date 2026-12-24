package board

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
	"github.com/medici-finance/assay/rebuild/internal/handoff"
)

// contextPin names the receipt that explains a withdrawal, and the digest it had.
type contextPin struct{ path, digest string }

func readContextPin(r *fieldReader) *contextPin {
	m, ok := r.data["withdrawal-context"].(map[string]any)
	if !ok {
		r.badf("withdrawal-context must be an object with path and digest")
		return nil
	}
	for k := range m {
		if k != "path" && k != "digest" {
			r.badf("withdrawal-context has unknown key %q", k)
		}
	}
	c := &contextPin{}
	c.path, _ = m["path"].(string)
	c.digest, _ = m["digest"].(string)
	if c.path == "" || !filepath.IsLocal(c.path) || filepath.ToSlash(filepath.Clean(c.path)) != c.path {
		r.badf("withdrawal-context.path must be a clean repository-relative file path")
	}
	if !handoffDigestRe.MatchString(c.digest) {
		r.badf("withdrawal-context.digest must be sha256:<64 lower-case hex>")
	}
	return c
}

var handoffDigestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type handoffRead struct {
	h   *handoff.Handoff
	err error
}

// handoffAt reads a receipt that lies within the root, links included.
func (v *View) handoffAt(path string) (*handoff.Handoff, error) {
	got := once(v, "handoff "+path, func() handoffRead {
		const most = 4 << 20
		dir, err := os.OpenRoot(v.root)
		if err != nil {
			return handoffRead{err: err}
		}
		defer dir.Close()
		info, err := dir.Stat(path)
		if err != nil {
			return handoffRead{err: err}
		}
		if !info.Mode().IsRegular() || info.Size() > most {
			return handoffRead{err: errors.New("handoff must be a regular file no larger than 4 MiB")}
		}
		f, err := dir.Open(path)
		if err != nil {
			return handoffRead{err: err}
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, most+1))
		if err == nil && len(raw) > most {
			err = errors.New("handoff exceeds 4 MiB")
		}
		if err != nil {
			return handoffRead{err: err}
		}
		h, err := handoff.Decode(raw)
		return handoffRead{h, err}
	})
	return got.h, got.err
}

// contextFaults is why the receipt that a withdrawn brief cites does not account for its withdrawal.
func (v *View) contextFaults(bf *BriefFile) (faults []string) {
	fail := func(format string, a ...any) []string {
		faults = append(faults, fmt.Sprintf(format, a...))
		return faults
	}
	cell, alias, stream, num, ok := splitGlobalID(bf.Brief)
	if !ok {
		return fail("brief must have a qualified v2-family identity")
	}
	home := cell + ":" + alias + ":"
	id := home + stream + ":" + num
	pin := bf.Withdrawal.context
	h, err := v.handoffAt(pin.path)
	if err != nil {
		return fail("%v", err)
	}
	if h.Digest() != pin.digest {
		return fail("digest does not match the canonical handoff; re-evaluate the amendment")
	}
	if err := h.Approved(); err != nil {
		return fail("%v", err)
	}
	var impact *handoff.Impact
	var owed *handoff.Amendment
	for i := range h.Impacts {
		if h.Impacts[i].Subject == id {
			impact = &h.Impacts[i]
		}
	}
	for i := range h.Amendments {
		if h.Amendments[i].Subject == id {
			owed = &h.Amendments[i]
		}
	}
	if impact == nil || owed == nil || !in(owed.Action, "retire", "replace", "split") {
		return fail("no retire/replace/split obligation for %s", id)
	}
	var named []string
	for _, ref := range bf.Withdrawal.SupersededBy {
		if refInRepoBrief.MatchString(ref) {
			ref = home + strings.Replace(ref, "/", ":", 1)
		}
		named = append(named, ref)
	}
	slices.Sort(named)
	if !slices.Equal(named, slices.Sorted(slices.Values(owed.ReplacedBy))) {
		return fail("successors do not match the bound amendment's replaced_by")
	}
	for _, w := range h.ActiveWork {
		if w.Subject == id && !w.Acknowledged {
			fail("active-work treatment for %s is not acknowledged by its owner", id)
		}
	}
	executed := briefdoc.HasContent(bf.Evidence) || impact.Evidence != nil || in(impact.Lifecycle, "in-progress", "implemented", "verified", "done")
	if executed && !slices.ContainsFunc(h.History, func(o handoff.History) bool { return o.Subject == id }) {
		fail("executed work has no preserved-history record for %s", id)
	}
	return faults
}
