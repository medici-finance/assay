package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
)

// folderWorld is a machine with a root for inputs, a home beside it and a private folder.
//
//	root/data/f, root/more, root/out -> private, root/in -> data, root/up -> home's parent
func folderWorld(t *testing.T) (top, commit string, r Runner) {
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	top = filepath.Join(top, "own-folder") // a name that no digest in a record can hold
	for _, d := range []string{"root/data", "root/more", "root/data2", "private/root", "homes/me/inputs", "root/home", "root/links", "root/leaky", "root/lost"} {
		if err := os.MkdirAll(filepath.Join(top, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for at, to := range map[string]string{"root/out": "private", "root/in": "root/data", "root/up": "homes", "typed": "root", "root/turn": "homes/me/inputs",
		"root/links/f": "root/links/real", "root/leaky/f": "root/data/f", "root/lost/f": "nowhere"} {
		if err := os.Symlink(filepath.Join(top, to), filepath.Join(top, at)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(top, "root/data/f"), []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(top, "root/links/real"), []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rp := newRepo(t)
	commit = rp.commit(map[string]string{"f": "x\n"})
	r = testRunner(t, rp)
	r.Lanes = map[string]Lane{"host": {Sandbox: None{}, Target: "lab"}}
	r.Inputs = filepath.Join(top, "root")
	r.UserHome = func(context.Context) (string, error) { return filepath.Join(top, "homes/me"), nil }
	return top, commit, r
}

func TestFolderInputs(t *testing.T) {
	const a, list = "ASSAY_INPUT_A", "ASSAY_INPUT_LIST"
	const reads = `test "$(cat "$ASSAY_INPUT_A/f")" = kept`
	for name, c := range map[string]struct {
		env  string // of the check; host:lab:ASSAY_INPUT_A=dir when empty
		run  string // reads when empty
		give map[string]string
		do   func(top string, r *Runner)
		want fact.Result
	}{
		"inside":                      {give: map[string]string{a: "root/data"}, want: fact.Pass},
		"a link that stays inside":    {give: map[string]string{a: "root/in"}, want: fact.Pass},
		"by a link to the root":       {give: map[string]string{a: "typed/data"}, want: fact.Pass},
		"the root by a link":          {give: map[string]string{a: "root/data"}, do: func(top string, r *Runner) { r.Inputs = top + "/typed" }, want: fact.Pass},
		"a link that leads out":       {give: map[string]string{a: "root/out"}, want: fact.Held},
		"with a link inside it":       {give: map[string]string{a: "root/links"}, want: fact.Pass},
		"with a link inside, out":     {give: map[string]string{a: "root/leaky"}, want: fact.Held},
		"with a link to nothing":      {give: map[string]string{a: "root/lost"}, want: fact.Held},
		"outside":                     {give: map[string]string{a: "private"}, want: fact.Held},
		"above the root":              {give: map[string]string{a: ""}, want: fact.Held},
		"a name that starts the same": {give: map[string]string{a: "root/data2"}, run: "true", do: func(top string, r *Runner) { r.Inputs = top + "/root/data" }, want: fact.Held},
		"with ..":                     {give: map[string]string{a: "root/more/../data"}, want: fact.Held},
		"a file":                      {give: map[string]string{a: "root/data/f"}, want: fact.Held},
		"not there":                   {give: map[string]string{a: "root/none"}, want: fact.Held},
		"not named":                   {want: fact.Held},
		"named twice":                 {give: map[string]string{a: "root/data"}, do: func(top string, r *Runner) { r.Host = append(r.Host, a+"="+top+"/root/more") }, want: fact.Held},
		"no root":                     {give: map[string]string{a: "root/data"}, do: func(_ string, r *Runner) { r.Inputs = "" }, want: fact.Held},
		"the whole disk":              {give: map[string]string{a: "root/data"}, do: func(_ string, r *Runner) { r.Inputs = "/" }, want: fact.Held},
		"a home":                      {give: map[string]string{a: "homes/me/inputs"}, do: func(top string, r *Runner) { r.Inputs = top + "/homes/me" }, want: fact.Held},
		"above a home":                {give: map[string]string{a: "homes/me/inputs"}, do: func(top string, r *Runner) { r.Inputs = top + "/homes" }, want: fact.Held},
		"a home by a link":            {give: map[string]string{a: "homes/me/inputs"}, do: func(top string, r *Runner) { r.Inputs = top + "/root/up" }, want: fact.Held},
		"below a home":                {give: map[string]string{a: "homes/me/inputs"}, run: "true", do: func(top string, r *Runner) { r.Inputs = top + "/homes/me/inputs" }, want: fact.Pass},
		"the home that HOME says": {give: map[string]string{a: "root/data"}, do: func(top string, r *Runner) {
			r.Host = append(r.Host, "HOME="+top+"/root/home")
		}, want: fact.Held},
		"nobody knows the home": {give: map[string]string{a: "root/data"}, do: func(_ string, r *Runner) {
			r.UserHome = func(context.Context) (string, error) { return "", errors.New("no answer") }
		}, want: fact.Held},
		"another check's":          {env: "host:lab", run: `env | grep INPUT && exit 1; exit 0`, give: map[string]string{a: "root/data"}, want: fact.Pass},
		"not declared":             {env: "host:lab", give: map[string]string{a: "root/data"}, want: fact.Held},
		"no kind":                  {env: "host:lab:ASSAY_INPUT_A", give: map[string]string{a: "root/data"}, want: fact.Unknown},
		"declared twice":           {env: "host:lab:ASSAY_INPUT_A=dir,ASSAY_INPUT_A=map", give: map[string]string{a: "root/data"}, want: fact.Unknown},
		"in place of the delivery": {env: "host:lab:ASSAY_DELIVERY_SHA=dir", run: `test "$ASSAY_DELIVERY_SHA"`, give: map[string]string{"ASSAY_DELIVERY_SHA": "root/data"}, want: fact.Held},
		"in place of PATH":         {env: "host:lab:PATH=dir", run: "true", give: map[string]string{"PATH": "root/data"}, want: fact.Unknown},
		"it writes there":          {give: map[string]string{a: "root/data"}, run: `echo >"$ASSAY_INPUT_A/new"`, want: fact.Unknown},
		"it changes a file":        {give: map[string]string{a: "root/data"}, run: `echo more >>"$ASSAY_INPUT_A/f"`, want: fact.Unknown},
		"a map": {env: "host:lab:ASSAY_INPUT_LIST=map", run: `test "$ASSAY_INPUT_LIST" = "$(printf '{"a":"%s","b-2":"%s"}' "$(dirname "$(pwd)")" x)" || echo "$ASSAY_INPUT_LIST" | grep -q '^{"a":"[^"]*/root/data","b-2":"[^"]*/root/more"}$'`,
			give: map[string]string{list: `{"b-2":"TOP/root/more","a":"TOP/root/in"}`}, want: fact.Pass},
		"a map with one outside":    {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: `{"a":"TOP/root/data","b":"TOP/root/out"}`}, want: fact.Held},
		"a map with a name twice":   {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: `{"a":"TOP/root/data","a":"TOP/root/more"}`}, want: fact.Held},
		"a map with a capital":      {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: `{"A":"TOP/root/data"}`}, want: fact.Held},
		"a map and more":            {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: `{"a":"TOP/root/data"} {}`}, want: fact.Held},
		"a map in a map":            {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: `{"a":{"b":"TOP/root/data"}}`}, want: fact.Held},
		"a map of nine":             {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: `{` + strings.Repeat(`"xN":"TOP/root/data",`, 9) + `}`}, want: fact.Held},
		"a folder where a map goes": {env: "host:lab:ASSAY_INPUT_LIST=map", run: "true", give: map[string]string{list: "TOP/root/data"}, want: fact.Held},
	} {
		t.Run(name, func(t *testing.T) {
			top, commit, r := folderWorld(t)
			for k, v := range c.give {
				if strings.Contains(v, "TOP") {
					for n := 1; strings.Contains(v, "xN"); n++ {
						v = strings.Replace(v, "xN", "x"+string(rune('0'+n)), 1)
					}
					v = strings.ReplaceAll(strings.Replace(v, ",}", "}", 1), "TOP", top)
				} else {
					v = filepath.Clean(top) + "/" + v
				}
				if k != "PATH" {
					r.Host = append(r.Host, k+"="+v)
				}
			}
			if c.do != nil {
				c.do(top, &r)
			}
			check := one("1", "host", reads)
			if c.run != "" {
				check.Run = c.run
			}
			if check.Env = "host:lab:ASSAY_INPUT_A=dir"; c.env != "" {
				check.Env = c.env
			}
			got, seen, e := ask(t, r, commit, check)
			if got.Result != c.want {
				t.Errorf("%s, want %s: %+v %+v", got.Result, c.want, seen, got.Blocker)
			}
			if raw, err := json.Marshal(e); err != nil || strings.Contains(string(raw), filepath.Base(top)) {
				t.Errorf("the record tells where it was: %s %v", raw, err)
			}
			if _, _, asks := strings.Cut(check.Env, "ASSAY_INPUT_"); c.want == fact.Pass && (len(got.Inputs) == 1) != asks {
				t.Errorf("recorded inputs: %q", got.Inputs)
			}
			// Whatever a check did there, nothing is taken out of a folder that is not ours.
			if c.run != "" && strings.Contains(c.run, "/new") {
				if _, err := os.Stat(filepath.Join(top, "root/data/new")); err != nil {
					t.Error("the runner removed a file from the folder")
				}
			}
		})
	}
}

// The record says which folder it was, by its real place below the root, and names nobody.
func TestTheRecordSaysWhichFolder(t *testing.T) {
	const dir, list = "ASSAY_INPUT_A=dir", "ASSAY_INPUT_A=map"
	for name, c := range map[string]struct{ root, env, give, want string }{
		"a folder":             {"root", dir, "TOP/root/data", "dir:<input-root>/data"},
		"further down":         {"root", dir, "TOP/root/deep/er", "dir:<input-root>/deep/er"},
		"by a link":            {"typed", dir, "TOP/typed/in", "dir:<input-root>/data"},
		"the root itself":      {"root/data", dir, "TOP/root/data", "dir:<input-root>"},
		"below a home":         {"homes/me/inputs", dir, "TOP/homes/me/inputs", "dir:<input-root>"},
		"a map":                {"root", list, `{"b":"TOP/root/more","a":"TOP/root/in"}`, "map:{a:<input-root>/data,b:<input-root>/more}"},
		"the name of the home": {"root", dir, "TOP/root/of-Me/x", "dir:<input-root>/<hidden>/x"},
		"the login":            {"root", dir, "TOP/root/kim/x", "dir:<input-root>/<hidden>/x"},
		"in a map":             {"root", list, `{"kim":"TOP/root/kim/x"}`, "map:{<hidden>:<input-root>/<hidden>/x}"},
		"a sealed repository":  {"root", dir, "TOP/root/closed-lib/x", "dir:<input-root>/<hidden>/x"},
	} {
		top, commit, r := folderWorld(t)
		for _, d := range []string{"deep/er", "of-Me/x", "kim/x", "closed-lib/x"} {
			if err := os.MkdirAll(filepath.Join(top, "root", d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		r.Inputs = filepath.Join(top, c.root)
		r.Beside = map[string]Neighbour{"closed-lib": {Seal: true}}
		r.Host = append(r.Host, "LOGNAME=kim", "ASSAY_INPUT_A="+strings.ReplaceAll(c.give, "TOP", top))
		check := one("1", "host", "true")
		check.Env = "host:lab:" + c.env
		got, seen, _ := ask(t, r, commit, check)
		if want := "ASSAY_INPUT_A=" + c.want; len(got.Inputs) != 1 || got.Inputs[0] != want {
			t.Errorf("%s: %q, want %q (%s)", name, got.Inputs, want, seen.Why)
		}
	}
}

// What a check prints of the folder, or of a program that is missing there, does not say where it is.
func TestFoldersAreMasked(t *testing.T) {
	top, commit, r := folderWorld(t)
	r.Inputs = top + "/typed"
	r.Host = append(r.Host, "ASSAY_INPUT_A="+top+"/typed/data")
	for _, run := range []string{`echo "$ASSAY_INPUT_A"; echo ` + top + `/typed; exit 1`, `"$ASSAY_INPUT_A/no-such-tool"`} {
		c := one("1", "host", run)
		c.Env = "host:lab:ASSAY_INPUT_A=dir"
		_, seen, _ := ask(t, r, commit, c)
		text := seen.Tail + seen.Why
		if seen.Blocker != nil {
			text += seen.Blocker.Ref
		}
		if strings.Contains(text, top+"/root") || strings.Contains(text, top+"/typed") || !strings.Contains(text, "[redacted]") {
			t.Errorf("%q", text)
		}
	}
}

func TestUserHomeIsNotTakenFromHOME(t *testing.T) {
	want, err := userHome(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	if got, err := userHome(t.Context()); err != nil || got != want {
		t.Errorf("%q %v, want %q", got, err, want)
	}
}

// A home may be known by one name and the folder by another, as with a second mount of it.
func TestAHomeUnderAnotherName(t *testing.T) {
	top, _, _ := folderWorld(t)
	homes := []string{filepath.Join(top, "root/up/me")}
	for dir, want := range map[string]bool{"homes": true, "homes/me": true, "homes/me/inputs": false, "root/data": false, "gone": true} {
		if got := holdsHome(filepath.Join(top, dir), homes); got != want {
			t.Errorf("%s: %v", dir, got)
		}
	}
}
