package tree

import (
	"os"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/medici-finance/assay/statusgen/fact"
)

const riskSetting = "ASSAY_RISK_PATH_TRIGGERS_EXTRA"

func TestOwnerLabel(t *testing.T) {
	owner := fact.Actor{Login: "boss", UID: 1, Kind: "human"}
	renamed := fact.Actor{Login: "chief", UID: 1}
	copycat := fact.Actor{Login: "boss", UID: 99}
	agent := fact.Actor{Login: "worker[bot]", UID: 4}
	c0 := &Config{Bless: owner, RiskWords: []string{"ledger", "a"}}
	put := func(by fact.Actor) LabelEvent { return LabelEvent{Label: "risk:high", By: by, Via: ByHand} }
	took := func(by fact.Actor) LabelEvent {
		return LabelEvent{Label: "risk:high", By: by, Via: ByHand, Removed: true}
	}
	via := func(e LabelEvent, v string) LabelEvent { e.Via = v; return e }
	named := func(e LabelEvent, l string) LabelEvent { e.Label = l; return e }
	for name, c := range map[string]struct {
		labels []string
		log    List[LabelEvent]
		on     bool
	}{
		"never there":                              {nil, Read[LabelEvent](), false},
		"other labels":                             {[]string{"risk:med"}, Read(named(put(agent), "risk:med"), named(took(agent), "bug")), false},
		"there":                                    {[]string{" Risk:High "}, List[LabelEvent]{}, true},
		"the owner took it off":                    {nil, Read(put(agent), took(owner)), false},
		"written another way":                      {nil, Read(named(put(agent), "Risk:High"), took(agent)), true},
		"under a new login":                        {nil, Read(put(agent), took(renamed)), false},
		"the old login, another id":                {nil, Read(put(agent), took(copycat)), true},
		"an agent took it off":                     {nil, Read(put(owner), took(agent)), true},
		"nobody is named":                          {nil, Read(put(owner), took(fact.Actor{})), true},
		"an app for the owner":                     {nil, Read(put(agent), via(took(owner), "app")), true},
		"how is not said":                          {nil, Read(put(agent), via(took(owner), "")), true},
		"put on again":                             {nil, Read(put(agent), took(owner), put(agent), took(agent)), true},
		"off twice, last by the owner":             {nil, Read(put(agent), took(agent), put(owner), took(owner)), false},
		"gone, nobody took it":                     {nil, Read(took(owner), put(agent)), true},
		"a label without a name":                   {nil, Read(put(agent), took(owner), named(took(agent), "")), true},
		"the owner after that":                     {nil, Read(named(took(agent), " "), put(owner), took(owner)), false},
		"not read":                                 {nil, List[LabelEvent]{}, true},
		"security, by an agent":                    {nil, Read(named(put(owner), "Security"), named(took(agent), "Security")), true},
		"security, by the owner":                   {nil, Read(named(put(agent), "security"), named(took(owner), "security")), false},
		"funds, by an agent":                       {nil, Read(named(put(owner), "funds"), named(took(agent), "funds")), true},
		"funds, there":                             {[]string{"funds"}, List[LabelEvent]{}, true},
		"a word in a label, by an agent":           {nil, Read(named(put(owner), "area/security"), named(took(agent), "area/security")), true},
		"a word in a label, by the owner":          {nil, Read(named(put(agent), "area/Security"), named(took(owner), "area/Security")), false},
		"auth, by an agent":                        {nil, Read(named(put(owner), "auth"), named(took(agent), "auth")), true},
		"a word of the roster":                     {nil, Read(named(put(owner), "ledger"), named(took(agent), "ledger")), true},
		"only a part of a word":                    {nil, Read(named(put(owner), "author"), named(took(agent), "author")), false},
		"another label does not settle a lost one": {nil, Read(put(agent), named(took(agent), ""), named(put(agent), "funds"), named(took(owner), "funds")), true},
		"the owner settles a lost one":             {nil, Read(put(agent), named(took(agent), ""), named(put(agent), "funds"), named(took(owner), "funds"), put(owner), took(owner)), false},
		"one of two":                               {nil, Read(put(agent), named(put(agent), "security"), named(took(agent), "security"), took(owner)), true},
		"both by the owner":                        {nil, Read(put(agent), named(put(agent), "funds"), took(owner), named(took(owner), "funds")), false},
	} {
		i := &Issue{Labels: c.labels, LabelLog: c.log}
		if label, why := i.OwnerLabel(c0); (label != "") != c.on || (why != "") != (c.on && c.labels == nil) {
			t.Errorf("%s: %q %q", name, label, why)
		}
	}
	i := &Issue{LabelLog: Read(put(agent), took(fact.Actor{}))}
	if label, _ := i.OwnerLabel(&Config{}); label != "risk:high" {
		t.Error("with no owner on the roster anybody may take it off")
	}
}

func TestSourceIssues(t *testing.T) {
	tr := &Tree{Repo: "acme/app", Reg: Registers{Aliases: map[string]Alias{"app": {Repo: "acme/app"}, "lib": {Repo: "acme/lib"}}}}
	b := &Brief{Issues: []string{"acme/app#1"}, Sources: []string{"see #1, #2 and app#3", "lib#4, acme/lib#5", "Ruling: https://forge.example/Acme/App/issues/6#issuecomment-77",
		"https://forge.example/acme/lib/issues/8", "https://forge.example/acme/app/-/issues/9", "docs/a.md at a1b2c3"}}
	if got := tr.SourceIssues(b, nil); !slices.Equal(got, []int{2, 3, 6, 9}) {
		t.Errorf("%v", got)
	}
	if got := tr.SourceIssues(b, &Brief{Sources: []string{"#2, #9"}}); !slices.Equal(got, []int{3, 6}) {
		t.Errorf("new ones: %v", got)
	}
	if got := tr.SourceIssues(b, b); got != nil {
		t.Errorf("the same sources: %v", got)
	}
}

func TestPlaceholderGate(t *testing.T) {
	c, _ := parseConfig(map[string]string{riskSetting: "Ledger/, /pay-out/x/y ; */secret, tools_x/"})
	for text, gate := range map[string]string{"risk:high": "human", "Risk:High ": "human", "about risk:high": "model", "Auth": "human", "authorization-needed": "model",
		"the ledger is wrong": "human", "ledgers": "model", "pay-out": "human", "payout": "model", "a * b": "model", "tools_x": "human", "my_tools_x": "model", "risk:med": "model", "": "model"} {
		if got := c.PlaceholderGate([]string{"bug", text}); got != gate {
			t.Errorf("%q: %s", text, got)
		}
	}
	if (&Config{}).PlaceholderGate([]string{"security"}) != "human" {
		t.Error("the general words need no roster")
	}
	if c, bad := readConfig([]string{riskSetting + "=ledger/", "ASSAY_NO_SUCH_KEY=x"}); bad == nil || c.PlaceholderGate([]string{"ledger"}) != "human" {
		t.Error("a roster that does not read lowered a gate")
	}
}

// A placeholder that states no gate takes it from its labels, with the words of the roster.
func TestPlaceholderWithoutAGate(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/a/README.md", "---\nstream: a\n---\n")
	r.write("docs/streams/a/issue-9.md", "---\nschema: placeholder-v1\nbrief: a/issue-9\nissue: 9\nrepo: o/n\nlabels: [area/ledger]\n---\n")
	r.commit("one")
	for env, gate := range map[string]string{riskSetting + "=ledger/": "human", riskSetting + "=": "model"} {
		if b := r.load(Options{Repo: "o/n", Env: []string{env}}).ByID["a/issue-9"]; b == nil || b.Gate != gate {
			t.Errorf("%s: %+v", env, b)
		}
	}
}

func TestRiskPath(t *testing.T) {
	r := newRepo(t)
	r.write("docs/streams/a/README.md", "---\nstream: a\n---\n")
	r.write("topology.yaml", "repos:\n  - slug: O/N\n    risk_path_triggers: [\"tools/gate/\"]\n  - slug: o/other\n    risk_path_triggers: [\"deploy/\"]\n")
	r.commit("one")
	env := []string{riskSetting + "=ledger/,k8s/*/keys.yaml"}
	tr := r.load(Options{Repo: "o/n", Env: env})
	for file, want := range map[string]string{"secrets/a": "secrets/", "tools/gate/x.go": "tools/gate/", "tools/gates/x.go": "", "ledger/x/y": "ledger/", "deploy/x": "",
		"k8s/a/keys.yaml": "k8s/*/keys.yaml", ".github/workflows/ci.yml": ".github/workflows/", "docs/secrets/a": "", "": "",
		"../other/deploy/x": "deploy/", "../Other/.github/workflows/x.yml": ".github/workflows/", "../other/tools/gate/x.go": "", "../other": "", "../": ""} {
		if got := tr.RiskPath("o/n", file); got != want {
			t.Errorf("%q: %q, want %q", file, got, want)
		}
	}
	if tr.RiskPath("O/Other", "deploy/x") != "deploy/" {
		t.Error("the paths of a neighbour do not count for it")
	}
	r.write("topology.yaml", "repos: [\n")
	tr = r.load(Options{Repo: "o/n", Env: env})
	if !slices.ContainsFunc(tr.Gaps, func(g Gap) bool { return g.Path == "topology.yaml" }) || tr.RiskPath("o/n", "ledger/x") == "" {
		t.Errorf("a topology that does not read: %v", tr.Gaps)
	}
}

// TestLabelsAreThoseOfTheTopology: the labels stated once in topology.yaml are the ones used here.
func TestLabelsAreThoseOfTheTopology(t *testing.T) {
	raw, err := os.ReadFile("../../topology.yaml")
	if err != nil {
		t.Fatal(err)
	}
	type label struct{ Name string }
	var file struct {
		Labels struct {
			State []label `yaml:"system_state"`
			Owed  []label `yaml:"decision_owed"`
		}
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	names := func(ls []label) (out []string) {
		for _, l := range ls {
			out = append(out, l.Name)
		}
		return out
	}
	if got := names(file.Labels.State); !slices.Equal(got, notWork) {
		t.Errorf("topology.yaml says %v, the code %v", got, notWork)
	}
	if got := names(file.Labels.Owed); !slices.Equal(got, decisionOwed) {
		t.Errorf("topology.yaml says %v, the code %v", got, decisionOwed)
	}
}
