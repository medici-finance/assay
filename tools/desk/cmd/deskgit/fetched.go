package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/medici-finance/assay/gitcore"

	"github.com/medici-finance/assay/tools/desk/internal/cellscratch"
)

// fetchedRecordLimit stops the record growing for ever in a repository that lives long.
const fetchedRecordLimit = 1 << 20

// recordFetched notes that a server had what the fetch of spec ("<source>:<local ref>") just
// brought, in the form of git's own FETCH_HEAD. The in-process fetch leaves neither that
// file nor a reflog row, and without a record the scratch sweep cannot tell a fetched
// pull request head from a commit made here, so it would keep the clone for ever.
//
// It is called only after a fetch of that one ref succeeded: then the local ref is exactly
// what the server advertised (gitcore.Fetch reports a ref it did not move). address is
// written without any userinfo.
func recordFetched(dir, spec, address string) error {
	source, local, ok := strings.Cut(strings.TrimPrefix(spec, "+"), ":")
	if !ok {
		return errors.New("refspec has no destination")
	}
	repo, err := gitcore.Open(dir)
	if err != nil {
		return err
	}
	sha, err := repo.Resolve(local)
	if err != nil {
		return err
	}
	common, err := gitcore.CommonDir(dir)
	if err != nil {
		return err
	}
	line := fmt.Sprintf("%s\t\t'%s' of %s\n", sha, source, withoutUserinfo(address))
	path := filepath.Join(common, cellscratch.FetchedFile)
	st, err := os.Lstat(path)
	if err == nil {
		if !st.Mode().IsRegular() || st.Size() > fetchedRecordLimit {
			return errors.New("fetch record is full or not a file")
		}
		if had, err := os.ReadFile(path); err != nil || strings.Contains(string(had), line) {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	return errors.Join(err, f.Close())
}

func withoutUserinfo(address string) string {
	if u, err := url.Parse(address); err == nil && u.Scheme != "" && u.Host != "" {
		u.User = nil
		return u.String()
	}
	if _, rest, ok := strings.Cut(address, "@"); ok {
		return rest
	}
	return address
}
