package poll

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/importer"
)

const (
	streams      = "docs/streams"
	deliveryFile = "delivery.yaml"
)

var (
	// checkRE matches the files beside a brief's checks.
	checkRE = regexp.MustCompile(`^` + streams + `/([^/]+)/checks/([^/]+)/([^/]+\.(?:ya?ml|json))$`)
	briefRE = regexp.MustCompile(`^` + streams + `/([^/]+)/brief-([0-9]+[a-z]*)-[^/]*\.md$`)
)

// briefOf names the brief a file belongs to, as <stream>/<NN>.
func briefOf(file string) (brief string, isBrief, ok bool) {
	if m := checkRE.FindStringSubmatch(file); m != nil {
		return m[1] + "/" + m[2], false, true
	}
	if m := briefRE.FindStringSubmatch(file); m != nil {
		return m[1] + "/" + m[2], true, true
	}
	return "", false, false
}

// brief is one brief that has a checks directory.
type brief struct {
	id       string
	rows     []credit.Row
	items    []item // every check that could be read
	listed   []credit.Row
	problems []string
}

// item is one accepted check of a delivered brief.
type item struct {
	check    v1alpha1.Check
	digest   string
	delivery v1alpha1.Delivery
	differs  string // in what a converted check is not what its row gives
	// refused is why the check may not run although it could be read.
	refused error
}

func (it item) row() string {
	_, row, _ := strings.Cut(it.check.ID, "#")
	return row
}

// briefs reads every brief that has a checks directory. A file that cannot be used is a
// problem of its own brief and stops no other one.
func (s *snapshot) briefs(report *Report) []*brief {
	files, docs := map[string][]string{}, map[string][]string{}
	for _, f := range slices.Sorted(maps.Keys(s.files)) {
		id, isBrief, _ := briefOf(f)
		if isBrief {
			docs[id] = append(docs[id], f)
		} else {
			files[id] = append(files[id], f)
		}
	}
	var out []*brief
	for _, id := range slices.Sorted(maps.Keys(files)) {
		b := &brief{id: id}
		refuse := func(what string, err error) {
			report.refuse(what, err)
			b.problems = append(b.problems, path.Base(what)+": "+err.Error())
		}
		digests, doc := map[string]string{}, ""
		if docs := docs[id]; len(docs) != 1 {
			refuse(id, fmt.Errorf("the brief has %d files, want 1", len(docs)))
		} else if rows, sums, err := verifyTable(s.files[docs[0]]); err != nil {
			refuse(docs[0], fmt.Errorf("its Verify table: %w", err))
		} else {
			b.rows, digests, doc = rows, sums, docs[0]
		}
		dir := path.Dir(files[id][0])
		d, delivered, err := s.delivery(dir)
		switch {
		case err != nil:
			refuse(path.Join(dir, deliveryFile), err)
		case !delivered:
			b.problems = append(b.problems, "the delivering change is not known, so nothing is run")
			report.Undelivered++
		}
		if text, ok := s.files[path.Join(dir, importer.Unconverted)]; ok {
			if b.listed, err = listed(text); err != nil {
				refuse(path.Join(dir, importer.Unconverted), err)
			}
		}
		seen := map[string]string{}
		for _, f := range files[id] {
			if base := path.Base(f); base == deliveryFile || base == importer.Unconverted {
				continue
			}
			it, err := s.item(f, id)
			if err == nil && seen[it.check.ID] != "" {
				err = fmt.Errorf("id %s is also used by %s", it.check.ID, seen[it.check.ID])
			}
			if err == nil && delivered && d.Base == "" && it.check.ConvertedFrom == "" {
				err = errors.New("the delivery file has no base, and this is not a converted check")
			}
			if err != nil {
				refuse(f, err)
				continue
			}
			seen[it.check.ID], it.delivery = f, d
			row, c := it.row(), it.check
			switch want, ok := digests[row]; {
			case doc == "":
				it.refused = errors.New("the brief's Verify table cannot be read")
			case !ok:
				it.refused = fmt.Errorf("the brief has no row %s", row)
			case c.RowDigest == "":
				it.refused = fmt.Errorf("the check has no row-digest for row %s", row)
			case c.RowDigest != want:
				it.refused = fmt.Errorf("row %s changed since the check was written", row)
			case c.ConvertedFrom != "" && c.ConvertedFrom != importer.Origin(doc, row, want):
				it.refused = fmt.Errorf("converted-from does not name row %s of %s with the row-digest of the check", row, doc)
				b.problems = append(b.problems, it.refused.Error()) // the rows alone do not show it
			case c.ConvertedFrom != "" && c.Amended == "":
				if it.differs, err = importer.Differs(c, s.files[doc]); err != nil {
					it.differs = err.Error()
				}
			}
			if it.refused != nil {
				report.refuse(c.ID, it.refused)
			}
			b.items = append(b.items, it)
		}
		if !delivered {
			b.stop(errors.New("not delivered"))
		}
		out = append(out, b)
	}
	return out
}

// stop keeps every check of the brief from running.
func (b *brief) stop(why error) {
	for i := range b.items {
		if b.items[i].refused == nil {
			b.items[i].refused = why
		}
	}
}

func verifyTable(text string) (rows []credit.Row, digests map[string]string, err error) {
	ids, err := importer.RowIDs(text)
	if err != nil {
		return nil, nil, err
	}
	if digests, err = importer.RowDigests(text); err != nil {
		return nil, nil, err
	}
	for _, id := range ids {
		rows = append(rows, credit.Row{ID: id, Digest: digests[id]})
	}
	return rows, digests, nil
}

func listed(text string) ([]credit.Row, error) {
	var rows []importer.Row
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		return nil, err
	}
	var out []credit.Row
	for _, r := range rows {
		out = append(out, credit.Row{ID: r.ID, Digest: r.Digest})
	}
	return out, nil
}

// delivery reads which change delivered the brief. Without the file nobody has said that
// it was delivered.
func (s *snapshot) delivery(dir string) (d v1alpha1.Delivery, delivered bool, err error) {
	text, ok := s.files[path.Join(dir, deliveryFile)]
	if !ok {
		return d, false, nil
	}
	var f importer.Delivery
	if err := yaml.UnmarshalStrict([]byte(text), &f); err != nil {
		return d, false, err
	}
	if f.APIVersion != importer.DeliveryAPIVersion || !commitRE.MatchString(f.Head) || f.Base != "" && !commitRE.MatchString(f.Base) || f.Base == f.Head {
		return d, false, fmt.Errorf("needs apiVersion %s and two different full commits, base and head", importer.DeliveryAPIVersion)
	}
	if _, ok := s.history.Position(f.Head); !ok {
		return d, false, fmt.Errorf("head %s is not in the history of %s's main, so it is not known to be delivered there", f.Head, s.repo)
	}
	return v1alpha1.Delivery{Base: f.Base, Head: f.Head}, true, nil
}

func (s *snapshot) item(file, brief string) (it item, err error) {
	c, err := check.Parse([]byte(s.files[file]))
	if err != nil {
		return it, err
	}
	if !strings.HasPrefix(c.ID, brief+"#") {
		return it, fmt.Errorf("id %q does not belong to brief %s", c.ID, brief)
	}
	if len(c.Sources) == 0 || c.Sources[0].Repo != s.repo {
		return it, fmt.Errorf("the subject is not %s", s.repo)
	}
	digest, err := check.Digest(c)
	if err != nil {
		return it, err
	}
	return item{check: c, digest: digest}, nil
}
