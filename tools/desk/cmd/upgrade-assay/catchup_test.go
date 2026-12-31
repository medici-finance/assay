package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest"
	"github.com/medici-finance/assay/tools/desk/internal/releaseattest/attesttest"
)

const installedTag = "v0.14.0"

// settingsAt is a settings file whose layout, escapes and other refs an edit must keep.
func settingsAt(ref string) string {
	return "{\n\t\"note\": \"caf\\u00e9 \\/ <b>\",  \"n\": 1.0,\n" +
		"  \"extraKnownMarketplaces\": {\n" +
		"    \"other\": {\"source\": {\"ref\": \"v0.12.0\"}},\n" +
		"    \"assay\": { \"source\": {\"source\":\"github\", \"repo\": \"medici-finance/assay\", \"ref\" : \"" + ref + "\"} }\n" +
		"  },\n  \"ref\": \"v0.12.0\"\n}"
}

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// stamped makes the running build look like release tag for one test.
func stamped(t *testing.T, tag string) {
	old := deskkit.ReleaseTag
	deskkit.ReleaseTag = tag
	t.Cleanup(func() { deskkit.ReleaseTag = old })
}

// regression: #9460
func TestToInstalledRepins(t *testing.T) {
	for _, c := range []struct {
		name, stamp, settings, plugin string
		publish                       func(h *releaseHome)
		binding                       string
	}{
		{"tag ref", installedTag, settingsAt("v0.12.0"), "v0.12.0 -> v0.14.0",
			func(h *releaseHome) { h.publish(installedTag, checksumsFor('3'), attesttest.Options{}) },
			"signed at `refs/tags/v0.14.0`\n"},
		{"main ref, prefixed stamp", "desk-tools/" + installedTag, settingsAt(installedTag), "already v0.14.0",
			func(h *releaseHome) { h.publishAtMain(installedTag, checksumsFor('3'), record(installedTag)) },
			"signed at `refs/heads/main`; `release-images.json` names version `v0.14.0`, sha256 `" + sha256Hex([]byte(record(installedTag)))},
		{"no plugin key", installedTag, "{\"extraKnownMarketplaces\": {\"assay\": {}}}\n", "not pinned here",
			func(h *releaseHome) { h.publish(installedTag, checksumsFor('3'), attesttest.Options{}) }, "refs/tags/"},
		{"no settings file", installedTag, "", "not pinned here",
			func(h *releaseHome) { h.publish(installedTag, checksumsFor('3'), attesttest.Options{}) }, "refs/tags/"},
	} {
		t.Run(c.name, func(t *testing.T) {
			stamped(t, c.stamp)
			root := writeDerivedFixture(t)
			if c.settings != "" {
				put(t, root, settingsFile, c.settings)
			}
			h := newReleaseHome(t)
			c.publish(h)
			before := snapshot(t, root)
			receipt := filepath.Join(t.TempDir(), "receipt.md")

			code, out := h.run("--root", root, "--to-installed", "--fetch", "--dry-run")
			if code != exitOK || snapshot(t, root) != before {
				t.Fatalf("dry-run: exit %d, want 0 and nothing written\n%s", code, out)
			}
			if !strings.Contains(out, "plugin ref: "+c.plugin+"\n") || !strings.Contains(out, "statusgen v0.12.0 -> v0.14.0") {
				t.Errorf("dry-run does not show both changes:\n%s", out)
			}

			code, out = h.run("--root", root, "--to-installed", "--fetch", "--receipt", receipt)
			if code != exitOK {
				t.Fatalf("exit %d, want 0\n%s", code, out)
			}
			for _, want := range []string{
				"# adopter pin file\nassay v0.14.0\n",
				"statusgen v0.14.0 " + strings.Repeat("3", 63) + "6  # linux-amd64 (CI-built)\n",
				"desk-tools-linux-amd64 v0.14.0 " + strings.Repeat("3", 63) + "4  # CI runners\n",
			} {
				if !strings.Contains(pins(t, root), want) {
					t.Errorf("pins miss %q:\n%s", want, pins(t, root))
				}
			}
			if c.settings != "" {
				want := c.settings
				if strings.Contains(want, `"ref" : "`) {
					want = settingsAt(installedTag)
				}
				if got := get(t, filepath.Join(root, settingsFile)); got != want {
					t.Errorf("settings:\n%s\nwant\n%s", got, want)
				}
			}
			rec := get(t, receipt)
			for _, want := range []string{
				"installed release: `" + c.stamp + "`; previous umbrella pin: `v0.12.0`",
				h.url(installedTag, deskkit.ChecksumsAsset),
				"sha256: `" + sha256Hex(h.served[h.url(installedTag, deskkit.ChecksumsAsset)]) + "`",
				"repository `" + deskkit.DefaultReleaseHome + "`", "Rekor log index: ", c.binding,
				"plugin ref: " + c.plugin + "\n", "migrations: none in this span", "pin check: checked-clean",
				"releaseTag=" + c.stamp,
				"| `assay` | `v0.12.0` | `v0.14.0` | none (umbrella line) |",
				"| `statusgen-darwin-arm64` | `v0.12.0` | `v0.14.0` | `333333333333` |",
			} {
				if !strings.Contains(rec, want) {
					t.Errorf("receipt misses %q:\n%s", want, rec)
				}
			}
			if strings.Contains(rec, root) || strings.Contains(rec, filepath.Dir(receipt)) {
				t.Errorf("receipt carries a local path:\n%s", rec)
			}
		})
	}
}

// Each refusal has its own exit code and message, and leaves every file as it was.
//
// regression: #9460
func TestToInstalledRefusals(t *testing.T) {
	published := func(h *releaseHome) { h.publish(installedTag, checksumsFor('3'), attesttest.Options{}) }
	mine := []string{"--to-installed", "--fetch"}
	with := func(more ...string) []string { return append(append([]string{}, mine...), more...) }
	const goodYAML = "umbrella: v0.14.0\nartifacts:\n  - tag: statusgen/v0.14.0\n"

	for _, c := range []struct {
		name    string
		stamp   string // installedTag when ""
		args    []string
		file    string // written with body before the run
		body    string
		publish func(h *releaseHome)
		code    int
		want    []string
		offline bool // refused before any request
	}{
		{name: "dev", stamp: "dev", args: mine, code: 12, want: []string{"unstamped build (dev)"}, offline: true},
		{name: "hotfix_message", stamp: "v1.0.41+hotfix-0123456789ab", args: mine, code: 12, want: []string{"v1.0.41+hotfix-0123456789ab is a hotfix"}, offline: true},
		{name: "malformed", stamp: "v0.14", args: mine, code: 12, want: []string{`"v0.14" is not a release tag`}, offline: true},
		{name: "build stamp", stamp: "v1.0.41+build.7", args: mine, code: 12, want: []string{`"v1.0.41+build.7" is not a release tag`}, offline: true},
		{name: "two prefixes", stamp: "a/b/v0.14.0", args: mine, code: 12, want: []string{"not a release tag"}, offline: true},
		{name: "behind", stamp: "v0.11.0", args: mine, code: 12, want: []string{"v0.11.0 is behind", "v0.12.0", "never re-pins down"}, offline: true},
		{name: "migration", args: mine, file: "migrations/0001-example.md",
			body: "---\nid: \"0001\"\nfrom: v0.12.0\nto: v0.13.0\nsteps:\n  - ensure-line: {file: docs/UPGRADING.txt, line: upgraded}\n---\nNote.\n",
			code: 12, want: []string{"0001 (v0.12.0 -> v0.13.0)", "--to v0.14.0 --fetch", "Nothing was written"}, offline: true},
		{name: "with --to", args: with("--to", installedTag), code: 7, want: []string{"does not go with"}, offline: true},
		{name: "with --adopt", args: with("--adopt-umbrella-from-pins"), code: 7, want: []string{"does not go with"}, offline: true},
		{name: "with --harness", args: with("--harness", "cursor"), code: 7, want: []string{"does not go with"}, offline: true},
		{name: "receipt alone", args: []string{"--to", installedTag, "--receipt", "r.md"}, code: 7, want: []string{"only with --to-installed"}, offline: true},
		{name: "receipt of a dry-run", args: with("--dry-run", "--receipt", "r.md"), code: 7, want: []string{"not with --dry-run"}, offline: true},
		{name: "no --fetch", args: []string{"--to-installed"}, code: 8, want: []string{"pass --fetch"}, offline: true},
		{name: "no umbrella line", args: mine, file: deskkit.AssayVersionsFile, body: "statusgen v0.12.0 " + strings.Repeat("a", 64) + "\n",
			code: 6, want: []string{"no `assay` umbrella line"}, offline: true},
		{name: "other home", args: with("--release-home", "example.invalid/none"), code: 11, want: []string{"only the default release home"}, offline: true},
		{name: "settings ref main", args: mine, file: settingsFile, body: settingsAt("main"), code: 5, want: []string{`"main"`}, offline: true},
		{name: "settings ref twice", args: mine, file: settingsFile, body: strings.Replace(settingsAt("v0.12.0"), `"ref" :`, `"ref": "main", "ref" :`, 1), code: 5, want: []string{"appears twice"}, offline: true},
		{name: "settings ref number", args: mine, file: settingsFile, body: strings.Replace(settingsAt("X"), `"X"`, "1", 1), code: 5, want: []string{"not a string"}, offline: true},
		{name: "settings not JSON", args: mine, file: settingsFile, body: "{", code: 5, want: []string{"not valid JSON"}, offline: true},
		{name: "unpublished", args: mine, publish: func(*releaseHome) {}, code: 8, want: []string{"no release v0.14.0"}},
		{name: "no bundle", args: mine, publish: func(h *releaseHome) {
			published(h)
			delete(h.served, h.url(installedTag, deskkit.ChecksumsAsset+releaseattest.BundleAssetExt))
		}, code: 11, want: []string{"bundle could not be fetched"}},
		{name: "invalid bundle", args: mine, publish: func(h *releaseHome) {
			published(h)
			h.served[h.url(installedTag, deskkit.ChecksumsAsset)] = []byte(checksumsFor('4'))
		}, code: 11, want: []string{"does not verify"}},
		{name: "not bound", args: mine, publish: func(h *releaseHome) {
			h.publishAtMain(installedTag, checksumsFor('3'), record("v0.13.0"))
		}, code: 11, want: []string{"v0.13.0"}},
		{name: "local checksums", args: mine, file: "releases/v0.14.0.checksums.txt", body: checksumsFor('4'), code: 5, want: []string{"v0.14.0.checksums.txt has sha256"}},
		{name: "local yaml tag", args: mine, file: "releases/v0.14.0.yaml", body: strings.Replace(goodYAML, "statusgen/v0.14.0", "statusgen/v0.13.0", 1), code: 5, want: []string{"names statusgen at"}},
		{name: "local yaml digest", args: mine, file: "releases/v0.14.0.yaml", body: goodYAML + "    sha256: " + strings.Repeat("4", 64) + "\n", code: 5, want: []string{"gives statusgen the sha256"}},
		{name: "asset missing", args: mine, publish: func(h *releaseHome) {
			h.publish(installedTag, checksumsWithout('3', "statusgen-darwin-arm64"), attesttest.Options{})
		}, code: 9, want: []string{"lists no digest"}},
		// The same line twice: the marker reads it as one release, the pin check does not.
		{name: "pin check", args: mine, file: deskkit.AssayVersionsFile,
			body: "assay v0.12.0\n" + strings.Repeat("statusgen-linux-amd64 v0.12.0 "+strings.Repeat("a", 64)+"\n", 2),
			code: 5, want: []string{"does not pass the pin check", "restored"}},
		{name: "receipt unwritable", args: with("--receipt", filepath.Join("no-such-dir", "r.md")), code: 10, want: []string{"receipt could not be written", "restored"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			stamp := c.stamp
			if stamp == "" {
				stamp = installedTag
			}
			stamped(t, stamp)
			root := writeDerivedFixture(t)
			put(t, root, settingsFile, settingsAt("v0.12.0"))
			if c.file != "" {
				put(t, root, c.file, c.body)
			}
			h := newReleaseHome(t)
			if c.publish == nil {
				c.publish = published
			}
			c.publish(h)
			before := snapshot(t, root)

			code, out := h.run(append([]string{"--root", root}, c.args...)...)
			if code != c.code {
				t.Errorf("exit %d, want %d\n%s", code, c.code, out)
			}
			for _, want := range c.want {
				if !strings.Contains(out, want) {
					t.Errorf("output misses %q:\n%s", want, out)
				}
			}
			if snapshot(t, root) != before {
				t.Error("a refused run changed a file")
			}
			if c.offline && len(h.asked) > 0 {
				t.Errorf("fetched before refusing: %v", h.asked)
			}
		})
	}

	t.Run("receipt over a pin file", func(t *testing.T) {
		stamped(t, installedTag)
		root := writeDerivedFixture(t)
		before := snapshot(t, root)
		code, out := newReleaseHome(t).run("--root", root, "--to-installed", "--fetch", "--receipt", filepath.Join(root, deskkit.AssayVersionsFile))
		if code != exitWrongVersionKind || snapshot(t, root) != before {
			t.Errorf("exit %d, want %d and nothing written\n%s", code, exitWrongVersionKind, out)
		}
	})
}

// regression: #9460
func TestToInstalledAtPinNoop(t *testing.T) {
	for ref, note := range map[string]bool{"v0.12.0": false, "v0.11.0": true, "main": true} {
		t.Run(ref, func(t *testing.T) {
			stamped(t, "v0.12.0")
			root := writeDerivedFixture(t)
			put(t, root, settingsFile, settingsAt(ref))
			before := snapshot(t, root)
			h := newReleaseHome(t)
			code, out := h.run("--root", root, "--to-installed", "--fetch")
			if code != exitOK || snapshot(t, root) != before || len(h.asked) > 0 {
				t.Errorf("exit %d after %d requests, want 0 and nothing touched\n%s", code, len(h.asked), out)
			}
			if got := strings.Contains(out, `"`+ref+`", but the umbrella pin is v0.12.0`); got != note {
				t.Errorf("ref difference named: %v, want %v\n%s", got, note, out)
			}
		})
	}
}

// A run cut short after the ref write leaves the old pin, and the next run finishes.
//
// regression: #9460
func TestToInstalledResumes(t *testing.T) {
	stamped(t, installedTag)
	root := writeDerivedFixture(t)
	put(t, root, settingsFile, settingsAt("v0.12.0"))
	pinPath := filepath.Join(root, deskkit.AssayVersionsFile)
	if err := os.Chmod(pinPath, 0o444); err != nil {
		t.Fatal(err)
	}
	h := newReleaseHome(t)
	h.publish(installedTag, checksumsFor('3'), attesttest.Options{})
	before := snapshot(t, root)
	if code, out := h.run("--root", root, "--to-installed", "--fetch"); code != exitLocalWriteFailed || snapshot(t, root) != before {
		t.Fatalf("unwritable pin file: exit %d, want %d and both files as they were\n%s", code, exitLocalWriteFailed, out)
	}

	if err := os.Chmod(pinPath, 0o644); err != nil {
		t.Fatal(err)
	}
	put(t, root, settingsFile, settingsAt(installedTag))
	if code, out := h.run("--root", root, "--to-installed", "--fetch"); code != exitOK || !strings.Contains(pins(t, root), "assay v0.14.0\n") {
		t.Fatalf("second run: exit %d\n%s", code, out)
	}
}
