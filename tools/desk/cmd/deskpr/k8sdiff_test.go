package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// gitNewFile renders a manifest as git prints a new file in a branch diff.
func gitNewFile(path, manifest string) []string {
	body := strings.Split(strings.TrimRight(manifest, "\n"), "\n")
	out := []string{
		"diff --git a/" + path + " b/" + path,
		"new file mode 100644",
		"index 0000000..1234567",
		"--- /dev/null",
		"+++ b/" + path,
		"@@ -0,0 +1," + strconv.Itoa(len(body)) + " @@",
	}
	for _, ln := range body {
		out = append(out, "+"+ln)
	}
	return out
}

// TestBranchDiffK8sSecretOwnership runs the decrypted-k8s-secret rule over the surface
// deskpr really scans — a git-format branch diff through stripDiffMetaLines — rather
// than a hand-built approximation of it: one sops-encrypted Secret file beside a new
// ConfigMap file passes, and a decrypted Secret value keeps refusing, whether it is a new
// file or an edit to an existing List whose next item's kind sits in the hunk context.
func TestBranchDiffK8sSecretOwnership(t *testing.T) {
	enc := func(d string) string {
		return "ENC[" + "AES256_GCM,data:" + d + ",iv:aXZpdml2aXZpdml2,tag:dGFndGFndGFn,type:str]"
	}
	encrypted := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: app-creds\ndata:\n  password: " +
		enc("Zm9vYmFyZm9vYmFyZm9vYmFy") + "\nsops:\n  mac: " + enc("bWFjbWFjbWFjbWFjbWFj") + "\n  version: 3.7.3\n"
	decrypted := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: app-creds\ndata:\n  password: aHVudGVyMg==\n"
	configMap := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: cfg\ndata:\n  MODE: weekly\n  PREFIX: snapshots/\n"
	template := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: tmpl\ndata:\n  password: ${PASSWORD}\n"
	listEdit := []string{
		"diff --git a/deploy/list.yaml b/deploy/list.yaml",
		"index 1111111..2222222 100644",
		"--- a/deploy/list.yaml",
		"+++ b/deploy/list.yaml",
		"@@ -7,7 +7,7 @@ items:",
		"     app: x",
		"     tier: y",
		"   data:",
		"-    password: b2xkb2xk",
		"+    password: aHVudGVyMg==",
		" - apiVersion: v1",
		"   kind: ConfigMap",
		"   data:",
	}
	// A ConfigMap item anchored and merged into a Secret item: one data node, two owners.
	merged := "apiVersion: v1\nkind: List\nitems:\n- &cm\n  apiVersion: v1\n  kind: ConfigMap\n  data:\n" +
		"    password: aHVudGVyMg==\n- <<: *cm\n  apiVersion: v1\n  kind: Secret\n"
	// A LINE SEPARATOR run in a leading comment shifts the parser's line numbers six lines
	// past a split on LF, lining the decrypted Secret's data up with the ConfigMap's.
	shifted := "#" + strings.Repeat("\u2028", 6) + "\napiVersion: v1\nkind: ConfigMap\ndata: {MODE: weekly}\n---\n" +
		"kind: !!str Secret\nmetadata: {name: h}\n---\napiVersion: v1\ndata:\n  password: aHVudGVyMg==\n" +
		"kind: Secret\nmetadata:\n  name: app-creds\n"
	// One text read two ways: split on LF, line 1 is a decrypted Secret's data; to the YAML
	// parser, switched to UTF-16 by the leading byte-order mark, it is a ConfigMap's.
	var u16 strings.Builder
	for _, b := range []byte("data:\n  MODE: weekly\nkind: ConfigMap\n") {
		u16.WriteByte(b)
		u16.WriteByte(0)
	}
	bom := "\xff\xfe#\x00x\ndata:\n  password: aHVudGVyMg==\n\x00" + u16.String()
	cases := []struct {
		name   string
		diff   []string
		refuse bool
	}{
		{"encrypted Secret file and ConfigMap file",
			append(gitNewFile("deploy/secret.enc.yaml", encrypted), gitNewFile("deploy/cm.yaml", configMap)...), false},
		{"DECRYPTED Secret file and ConfigMap file",
			append(gitNewFile("deploy/secret.yaml", decrypted), gitNewFile("deploy/cm.yaml", configMap)...), true},
		{"template Secret file and List edit carrying a DECRYPTED value",
			append(gitNewFile("deploy/tmpl.yaml", template), listEdit...), true},
		{"List file merging a ConfigMap item into a Secret item",
			gitNewFile("deploy/list.yaml", merged), true},
		{"encrypted Secret file and a line-shifted DECRYPTED Secret file",
			append(gitNewFile("deploy/secret.enc.yaml", encrypted), gitNewFile("deploy/shifted.yaml", shifted)...), true},
		{"encrypted Secret file and a UTF-16 byte-order-mark file",
			append(gitNewFile("deploy/secret.enc.yaml", encrypted), gitNewFile("deploy/bom.yaml", bom)...), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			surface := stripDiffMetaLines(strings.Join(c.diff, "\n") + "\n")
			err := deskkit.ScanSurfaceSecrets("branch diff vs origin/main", []byte(surface))
			hit := err != nil && strings.Contains(err.Error(), "DECRYPTED Kubernetes Secret")
			if hit != c.refuse {
				t.Fatalf("decrypted-k8s-secret hit = %v, want %v (err=%v)\nsurface:\n%s", hit, c.refuse, err, surface)
			}
		})
	}
}

// A grep in another file's context cannot change who owns a complete
// new manifest's settings. A separate placeholder Secret arms the whole diff.
// regression: #8916
func TestBranchDiffK8sFileProof(t *testing.T) {
	template := strings.Join(gitNewFile("template.yaml", "kind: Secret\nstringData:\n  example: ${EXAMPLE}\n"), "\n") + "\n"
	edit := template + "diff --git a/brief.md b/brief.md\n--- a/brief.md\n+++ b/brief.md\n@@ -6,2 +6,2 @@\n grep 'kind: Secret'\n-old\n+new\n"
	file := func(body string) string {
		return strings.Join(gitNewFile("store.yaml", body), "\n") + "\n"
	}
	store := file("kind: ObjectStore\nspec:\n  configuration:\n    data:\n      encryption: AES256\n")
	secret := file("kind: Secret\ndata:\n  example: YWJj\n")
	partial := "diff --git a/existing.yaml b/existing.yaml\n--- a/existing.yaml\n+++ b/existing.yaml\n@@ -9,2 +9,2 @@\n data:\n-  example: YWJj\n+  example: ZGVm\n"
	for _, tc := range []struct {
		name, diff string
		refuse     bool
	}{
		{"edit first", edit + store, false},
		{"manifest first", store + edit, false},
		{"ConfigMap beside edit", edit + file("kind: ConfigMap\ndata:\n  mode: daily\n"), false},
		{"no final newline", store + "\\ No newline at end of file\n" + edit, false},
		{"Secret first", secret + edit, true},
		{"Secret last", edit + secret, true},
		{"partial edit lacking its own kind", edit + store + partial, true},
		{"ambiguous owner", edit + file("data:\n  example: YWJj\n"), true},
		{"later Secret document", edit + file("kind: ObjectStore\ndata:\n  mode: daily\n---\nkind: Secret\nstringData:\n  example: sample\n"), true},
		{"missing new-file provenance", edit + strings.Replace(store, "--- /dev/null", "--- a/store.yaml", 1), true},
		{"unaccounted extra line", edit + store + "+  tail: extra\n", true},
		{"modified index", edit + strings.Replace(store, "new file mode 100644", "old mode 100644", 1), true},
		{"truncated file", edit + strings.Replace(store, "+1,5", "+1,6", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, refs := deskkit.DiffLineIndex(tc.diff)
			err := deskkit.ScanDiffSecrets("branch", []byte(raw), refs)
			if (err != nil) != tc.refuse || (err != nil && !strings.Contains(err.Error(), "DECRYPTED Kubernetes Secret")) {
				t.Fatalf("want refusal=%v, got %v", tc.refuse, err)
			}
		})
	}
	raw, refs := deskkit.DiffLineIndex(edit + store)
	if deskkit.ScanSurfaceSecrets("body", []byte(raw)) == nil {
		t.Fatal("unindexed prose must not acquire file provenance")
	}
	refs[len(refs)-2].FileLine = 0
	if deskkit.ScanDiffSecrets("branch", []byte(raw), refs) == nil {
		t.Fatal("unplaced file content must not prove an owner")
	}
}
