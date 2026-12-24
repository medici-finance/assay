package board

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/rebuild/internal/briefdoc"
)

//go:embed schemas
var schemaFiles embed.FS

var briefSchemas = []string{schemaV1, schemaV2, schemaV3, schemaV4}

const (
	conformClean    = "checked-clean"
	conformFailed   = "checked-failed"
	conformUnread   = "could-not-check"
	conformTooNew   = "schema-version mismatch"
	conformNotAsked = "exempt"
)

// Conform holds every brief that declares a schema to that schema, or prints one of the schemas.
func Conform(args []string, stdout, stderr io.Writer) int {
	flags := verbFlags("conform", stderr)
	var roots repeated
	flags.Var(&roots, "root", `repository root to scan (repeatable; default ".")`)
	emit := flags.Bool("emit-schema", false, "print one embedded brief schema to stdout and exit")
	which := flags.String("schema", schemaV1, "with --emit-schema: which embedded contract to print ("+strings.Join(briefSchemas, ", ")+")")
	if flags.Parse(args) != nil {
		return 2
	}
	bad := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "conform: "+format+"\n", a...)
		return 2
	}
	if *emit {
		if !in(*which, briefSchemas...) {
			return bad("--schema %q is not a contract this binary embeds (have: %s)", *which, strings.Join(briefSchemas, ", "))
		}
		if _, err := stdout.Write(schemaFile(*which)); err != nil {
			return bad("writing schema: %v", err)
		}
		return 0
	}
	for i, r := range roots {
		if in(r, roots[:i]...) {
			return bad("--root %q given twice — each root must be distinct", r)
		}
	}
	if len(roots) == 0 {
		roots = repeated{"."}
	}
	known := map[string]schema{}
	for _, name := range briefSchemas {
		s, err := parseSchema(schemaFile(name))
		if err != nil {
			return bad("embedded schema is not valid JSON: schemas/%s.json: %v", name, err)
		}
		known[name] = s
	}
	count, scanned := map[string]int{}, 0
	unread := func(format string, a ...any) {
		count[conformUnread]++
		fmt.Fprintf(stdout, conformUnread+": "+format+"\n", a...)
	}
	for _, root := range roots {
		dir := filepath.Join(root, "docs", "streams")
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			unread("%s: no docs/streams directory to scan (%v)", root, err)
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				unread("%s: %v", path, err)
				return nil
			}
			if d.IsDir() || !briefNameRe.MatchString(d.Name()) {
				return nil
			}
			scanned++
			state, why := conformsTo(path, known)
			switch state {
			case conformFailed:
				fmt.Fprintf(stdout, "%s: %s\n", state, why)
			case conformTooNew, conformUnread:
				unread("%s", why)
			}
			if state != conformUnread {
				count[state]++
			}
			return nil
		})
	}
	fmt.Fprintf(stdout, "conform: %d checked-clean, %d checked-failed, %d could-not-check (of which %d schema-version mismatch), %d exempt (%d brief files scanned)\n", count[conformClean], count[conformFailed], count[conformUnread], count[conformTooNew],
		count[conformNotAsked], scanned)
	switch {
	case count[conformFailed] > 0:
		return 1
	case count[conformUnread] > 0:
		return 2
	}
	return 0
}

func schemaFile(name string) []byte {
	raw, err := schemaFiles.ReadFile("schemas/" + name + ".json")
	if err != nil {
		panic(err)
	}
	return raw
}

func conformsTo(path string, known map[string]schema) (state, why string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return conformUnread, path + ": " + err.Error()
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if first, _, _ := strings.Cut(content, "\n"); strings.TrimSpace(first) != "---" {
		return conformNotAsked, ""
	}
	front, _, err := briefdoc.Split(content)
	if err != nil {
		return conformUnread, path + ": " + err.Error()
	}
	var data map[string]any
	if err := yaml.Unmarshal([]byte(front), &data); err != nil {
		return conformUnread, path + ": frontmatter: " + err.Error()
	}
	name, _ := data["schema"].(string)
	contract, ok := known[name]
	switch {
	case ok:
	case strings.HasPrefix(name, "brief-v"):
		return conformTooNew, fmt.Sprintf("%s: schema marker %q is newer than this binary's brief contracts (%s) — upgrade statusgen to a build whose embedded schema describes %q (schema-version mismatch, not a field error)", path, name, strings.Join(briefSchemas, ", "), name)
	default:
		return conformNotAsked, ""
	}
	faults := contract.faults(data, "")
	if len(faults) == 0 {
		return conformClean, ""
	}
	slices.Sort(faults)
	return conformFailed, path + ": " + strings.Join(faults, "; ")
}
