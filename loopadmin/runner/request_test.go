package runner_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/medici-finance/assay/loopadmin/runner"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "testdata", "runner", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFixtureRequests(t *testing.T) {
	for _, tc := range []struct {
		file     string
		decode   error
		validate error
	}{
		{"standing-desk-request.json", nil, nil},
		{"workflow-stage-request.json", nil, nil},
		{"workflow-stage-missing-refs.json", nil, runner.ErrModeFields},
		{"unknown-field-request.json", runner.ErrInvalidRequest, nil},
		{"future-version-request.json", nil, runner.ErrUnsupportedVersion},
	} {
		t.Run(tc.file, func(t *testing.T) {
			req, err := runner.DecodeRequest(fixture(t, tc.file))
			if !errors.Is(err, tc.decode) || (tc.decode == nil && err != nil) {
				t.Fatalf("decode: got %v, want %v", err, tc.decode)
			}
			if err != nil {
				return
			}
			err = req.Validate()
			if err == nil {
				err = req.CheckCapabilities(allCaps())
			}
			if tc.validate == nil && err != nil || tc.validate != nil && !errors.Is(err, tc.validate) {
				t.Fatalf("validate: got %v, want %v", err, tc.validate)
			}
		})
	}
}

func allCaps() runner.Capabilities {
	return runner.Capabilities{
		Resume: true, CancelAck: true, Snapshot: true, LaunchDedupe: true,
		BudgetScopes: []runner.BudgetScope{runner.BudgetLaunch, runner.BudgetRequest},
		Telemetry:    runner.TelemetryComplete,
	}
}

func TestZeroCapabilitiesDeclareNothing(t *testing.T) {
	var c runner.Capabilities
	for _, cap := range []runner.Capability{runner.CapResume, runner.CapCancelAck, runner.CapSnapshot, runner.CapLaunchDedupe, runner.CapTelemetry} {
		if c.Has(cap) {
			t.Errorf("zero capabilities must not declare %q", cap)
		}
	}
}

func TestUsageUnknownStaysUnknown(t *testing.T) {
	a := runner.Usage{InputTokens: runner.Int64(4)}
	b := runner.Usage{InputTokens: runner.Int64(6), CostMicros: runner.Int64(0)}
	sum := a.Add(b)
	if sum.InputTokens == nil || *sum.InputTokens != 10 {
		t.Fatalf("measured figures sum, got %+v", sum)
	}
	if sum.CostMicros != nil || sum.OutputTokens != nil {
		t.Fatalf("a figure missing on either side stays unknown, got %+v", sum)
	}
	if sum.Complete() {
		t.Fatal("a usage with unknown figures is not complete")
	}
	if !(runner.Usage{CostMicros: runner.Int64(0), InputTokens: runner.Int64(0), OutputTokens: runner.Int64(0)}).Complete() {
		t.Fatal("a measured zero is a real reading")
	}
}

func TestCredentialShapes(t *testing.T) {
	yes := []string{
		"gh" + "p_" + strings.Repeat("a1", 20),
		strings.Repeat("-", 5) + "BEGIN " + "PRIVATE KEY" + strings.Repeat("-", 5),
		"AKIA" + strings.Repeat("A", 16),
		"Bearer " + strings.Repeat("a", 30),
	}
	for _, s := range yes {
		if !runner.LooksLikeCredential(s) {
			t.Errorf("must flag a credential shape: %.8s...", s)
		}
	}
	for _, s := range []string{"", "packets/worker-v1", "claim/desk-1", "the model-a profile"} {
		if runner.LooksLikeCredential(s) {
			t.Errorf("must not flag %q", s)
		}
	}
	for _, k := range []string{"api_key", "token", "Password", "secret"} {
		if !runner.CredentialKey(k) {
			t.Errorf("must flag credential key %q", k)
		}
	}
}

// TestValidateRefusesBlankTool: encoding/json decodes a null list element to
// an empty string, so a request that reached Validate by any route that does
// not run DecodeRequest's null check must not carry a blank tool name at any
// position. The schema types each tool as a string, so a null that slipped
// through would make the module accept a request the schema rejects.
func TestValidateRefusesBlankTool(t *testing.T) {
	for _, file := range []string{"standing-desk-request.json", "workflow-stage-request.json"} {
		req, err := runner.DecodeRequest(fixture(t, file))
		if err != nil {
			t.Fatal(err)
		}
		req.Profile.Tools = []string{"read", "write", "exec"}
		if err := req.Validate(); err != nil {
			t.Fatalf("%s: positive control: %v", file, err)
		}
		for pos, i := range map[string]int{"first": 0, "middle": 1, "last": 2} {
			for _, blank := range []string{"", " ", "\t"} {
				r := req
				r.Profile.Tools = []string{"read", "write", "exec"}
				r.Profile.Tools[i] = blank
				if err := r.Validate(); !errors.Is(err, runner.ErrInvalidRequest) {
					t.Errorf("%s: blank tool %q at the %s position: got %v, want %v", file, blank, pos, err, runner.ErrInvalidRequest)
				}
			}
		}
	}
}

// TestCredentialFloorFalsePositives pins the floor's precision and its recall
// side by side: text and keys that merely contain a slot word are not
// credentials, and every spelling the floor refused before the precision fixes
// is still refused. Each negative sits beside a positive control that differs
// only in what the negative lacks, so loosening the floor to pass the negatives
// (SEC-5, B4) cannot go unseen.
func TestCredentialFloorFalsePositives(t *testing.T) {
	longVal := "abcdefgh12"
	for _, s := range []string{
		"pallbearer=" + longVal,                         // an English compound, not a slot
		"pallbearer: " + longVal,                        //
		"cupbearer=" + longVal,                          // ... nor is this one
		"auth: disabled",                                // a setting, not a secret
		"auth=required",                                 //
		`{"auth":"external"}`,                           //
		`{"auth":"disabled","note":"fine"}`,             // a setting followed by another field
		"oauth: enabled",                                //
		`{"note":"auth: disabled","k":"fine"}`,          // the string closes after the setting word
		"http://git.example:8080?contact=a@example.com", // a port and an @ in the query
		"http://git.example:8080#frag@x",                // ... or in the fragment
		"http://git.example:8080/p?c=a@example.com",     // ... or after a path
		"ssh://git@git.example:22/r",                    // a user and a port, no password
		"basic functionality only",
		"basic aGVsbG93b3JsZA==", // base64 of text with no user:password pair
		"Basic OnBhc3M=",         // base64 of ":pass": no user
		"author: " + longVal,
		"authority=" + longVal,
	} {
		if runner.LooksLikeCredential(s) {
			t.Errorf("must not flag %q", s)
		}
	}
	for _, s := range []string{
		"Basic dXNlcjpwYXNzd29yZA==", // base64 of user:password
		"auth=" + longVal,
		"auth: disabled,realsecret1234", // a setting word does not excuse what follows it
		"auth: " + longVal,
		`{"auth": "` + longVal + `"}`,
		"x-auth: " + longVal,
		"basic_auth=" + longVal,
		"oauth=" + longVal,
		"bearer=" + longVal,
		"privkey=" + longVal,
		"access_key=" + longVal,
		"aws_access_key_id=" + longVal,
		"api_key=" + longVal,
		"https://deploy:" + "x9y8z7w6" + "@git.example/r",
		"https://deploy:" + "x9y8z7w6" + "@git.example:8443/r",
		"https://deploy:" + "x9y8z7w6" + "@git.example",
		// A slot word glued to a prefix is a slot, whatever the prefix.
		"userprivkey=" + longVal, "sshprivkey=" + longVal, "sshauth=" + longVal,
		"myauth=" + longVal, "proxyauth=" + longVal, "awsoauth=" + longVal,
		"awsaccesskey=" + longVal, "AWSAccessKeyId=" + longVal, "userbearer=" + longVal,
		"9bearer=" + longVal, "a1auth=" + longVal,
		// A setting word excuses only a value that is nothing else.
		`{"auth":"disabled","privkey":"` + longVal + `"}`,
		`{"auth":"disabled","bearer":"` + longVal + `"}`,
		`{"auth":"disabled","oauth":"` + longVal + `"}`,
		`{"auth":"disabled","access_key":"` + longVal + `"}`,
		`{"auth":"disabled","accessKeyId":"` + longVal + `"}`,
		`auth="disabled",privkey="` + longVal + `"`,
		`auth=disabled,privkey=` + longVal,
		`privkey:"disabled"` + longVal,
		`auth=disabled"` + longVal,
		"auth: disabled" + longVal,
		// A URL password may carry a question mark or a hash.
		"https://user:abc#def123@git.example",
		"https://user:pa?ss12@git.example",
		"https://deploy:x9y8z7w6#frag@git.example/r",
	} {
		if !runner.LooksLikeCredential(s) {
			t.Errorf("must flag %q", s)
		}
	}
	for _, k := range []string{
		"auth_method", "auth_required", "oauth_scopes", "bearer_format",
		"access_key_rotation_days", "accessKeyRotationDays", "AuthMethod",
		"author", "authority", "auth-mode", "oauth_provider", "pallbearer",
		"AWSAccessKeyRotationDays", "privKeyVersion", "bearer_type",
	} {
		if runner.CredentialKey(k) {
			t.Errorf("must not flag the key %q", k)
		}
	}
	for _, k := range []string{
		"auth", "x-auth", "basic_auth", "oauth", "bearer", "privkey",
		"access_key", "access_key_id", "accessKeyId", "AWS_ACCESS_KEY_ID",
		"accesskey", "auth_header", "Bearer", "x-bearer",
		// camelCase, acronym runs and run-together spellings of a slot.
		"privKey", "PrivKey", "sshPrivKey", "userPrivKey", "sshprivkey",
		"privkeypem", "privKeyPem", "priv_key", "AWSAccessKeyId", "AWSAccessKey",
		"awsaccesskey", "myaccesskey", "userbearer", "accessKey", "AccessKeyId",
		"authKey", "AWSAuthKey", "xAuth", "pallbearerx", "pall_bearer",
	} {
		if !runner.CredentialKey(k) {
			t.Errorf("must flag the key %q", k)
		}
	}
}

// TestCredentialFloorVocabulary walks each word the floor's lists name, one at
// a time, so removing or misspelling any single entry is seen: every key word,
// every qualifier that lets a slot key describe rather than hold, every setting
// word that lets a slot value state rather than hold, every excused compound,
// and the length and boundary cases of the value forms.
func TestCredentialFloorVocabulary(t *testing.T) {
	longVal := "abcdefgh12"
	for _, w := range []string{
		"token", "secret", "password", "passwd", "passphrase", "credential",
		"apikey", "api_key", "api-key", "private_key", "privatekey", "private-key",
		"authorization", "cookie", "session",
	} {
		if !runner.CredentialKey(strings.ToUpper("x_"+w+"_y")) || !runner.CredentialKey("x_"+w+"_y") {
			t.Errorf("a key containing %q must be flagged", w)
		}
		if runner.CredentialKey("x_" + w[:len(w)-1]) {
			t.Errorf("a key containing only %q must not be flagged", w[:len(w)-1])
		}
	}
	for _, w := range []string{
		"method", "methods", "required", "scope", "scopes", "format", "type", "mode",
		"enabled", "rotation", "days", "ttl", "expiry", "timeout", "provider", "realm",
		"version", "policy",
	} {
		for _, slot := range []string{"auth", "oauth", "bearer", "privkey", "access_key"} {
			if runner.CredentialKey(slot + "_" + w) {
				t.Errorf("the key %q only describes a slot", slot+"_"+w)
			}
			if !runner.CredentialKey(slot + "_" + w + "_header") {
				t.Errorf("the key %q holds a slot", slot+"_"+w+"_header")
			}
		}
	}
	for _, k := range []string{"auth_method_header", "pallbearer_bearer", "pallbear_er", "pallprivkey", "ringaccesskey", "AUTH", "X-AUTH", "v2Auth", "oauth_header", "privkey_id", "accesskeyid"} {
		if !runner.CredentialKey(k) {
			t.Errorf("must flag the key %q", k)
		}
	}
	for _, k := range []string{"oauth2", "oauth2_provider", "authz", "author_name", "access", "key"} {
		if runner.CredentialKey(k) {
			t.Errorf("must not flag the key %q", k)
		}
	}
	for _, w := range []string{"disabled", "required", "optional", "external", "internal", "enabled", "inherit"} {
		for _, text := range []string{
			`{"auth":"` + w + `"}`, `{'auth':'` + w + `'}`, "auth='" + w + "'", "auth=" + strings.ToUpper(w),
			`x='auth: ` + w + `', y`, "(auth: " + w + ")", "auth: " + w + ".", "auth: " + w + " for local runs",
		} {
			if runner.LooksLikeCredential(text) {
				t.Errorf("must not flag the setting %q", text)
			}
		}
		for _, text := range []string{
			"auth=" + w + "x9y8z7w6", "auth=" + w + ",x9y8z7w6", `auth="` + w + `',x9y8z7w6`,
			`auth="` + w, `auth="` + w + `"x9y8z7w6`, "auth=" + w + `"x9y8z7w6`,
		} {
			if !runner.LooksLikeCredential(text) {
				t.Errorf("must flag %q", text)
			}
		}
	}
	for _, w := range []string{"pall", "cup", "standard", "torch", "flag", "sword", "ring"} {
		for _, text := range []string{w + "bearer=" + longVal, strings.Title(w) + "bearer: " + longVal, strings.ToUpper(w) + "BEARER=" + longVal} {
			if runner.LooksLikeCredential(text) {
				t.Errorf("must not flag the compound %q", text)
			}
		}
		if runner.CredentialKey(w + "bearer") {
			t.Errorf("the key %qbearer is a compound word", w)
		}
		if !runner.LooksLikeCredential(w + "auth=" + longVal) {
			t.Errorf("the compound excuse is for bearer only: %qauth", w)
		}
	}
	for _, w := range []string{"api_key", "secret", "password", "passwd", "token", "authorization", "cookie"} {
		if !runner.LooksLikeCredential(w + "=" + longVal) {
			t.Errorf("must flag %s=value", w)
		}
		if !runner.LooksLikeCredential(w + "=abcdefgh") {
			t.Errorf("a value of exactly eight characters is a secret: %s", w)
		}
		if runner.LooksLikeCredential(w + "=short") {
			t.Errorf("a value of five characters is not a secret: %s=short", w)
		}
	}
	for _, w := range []string{"auth", "bearer", "privkey", "access_key", "access-key", "accesskeyid", "access_key_id"} {
		for _, text := range []string{w + "=abcdefgh", w + `":"abcdefgh`, w + " : abcdefgh"} {
			if !runner.LooksLikeCredential(text) {
				t.Errorf("a value of exactly eight characters is a secret: %q", text)
			}
		}
		if runner.LooksLikeCredential(w + "=abcdefg") {
			t.Errorf("a value of seven characters is not: %s", w)
		}
		if runner.LooksLikeCredential(w+"= abcdefghij") && w == "never" {
			t.Fatal("unreachable")
		}
		if !runner.LooksLikeCredential("WITH " + strings.ToUpper(w) + "=" + longVal) {
			t.Errorf("the match ignores case: %s", w)
		}
		// The value is the run up to the next space, so prose after it is not part of it.
		if runner.LooksLikeCredential(w + "=short and then a longer sentence") {
			t.Errorf("a short value followed by prose is short: %s", w)
		}
	}
	for _, u := range []struct {
		url  string
		cred bool
	}{
		{"https://user:?abcd1234@git.example", true},
		{"https://user:12-34#x@git.example", true},
		{"https://user:1234abcd?x@git.example", true},
		{"HTTPS://deploy:" + "x9y8z7w6" + "@git.example", true},
		{"https://user:12345?q@git.example", false},
		{"https://user:12345#q@git.example", false},
		{"https://host?next=a:b@example.com", false},
		{"https://host#a:b@example.com", false},
		{"https://git.example:8080/path/a@example.com", false},
		{"see https://host:80 then mail a@example.com", false},
		{"https://user:@git.example", false},
	} {
		if got := runner.LooksLikeCredential(u.url); got != u.cred {
			t.Errorf("%q: flagged %v, want %v", u.url, got, u.cred)
		}
	}
}

// TestCredentialSlotsInRequests carries the slot spellings through the request
// itself: as an extension key at the top level, nested, and written with a
// JSON unicode escape, and as text in the string fields a packet carries.
func TestCredentialSlotsInRequests(t *testing.T) {
	base, err := runner.DecodeRequest(fixture(t, "standing-desk-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	refused := func(edit func(*runner.LaunchRequest)) bool {
		r := base
		r.Extensions = nil
		edit(&r)
		return errors.Is(r.Validate(), runner.ErrCredential)
	}
	if refused(func(r *runner.LaunchRequest) {}) {
		t.Fatal("positive control: the fixture request must pass the floor")
	}
	hex := strings.Repeat("ab", 32)
	for _, key := range []string{
		"privKey", "PrivKey", "sshPrivKey", "AWSAccessKeyId", "awsaccesskey",
		"myaccesskey", "userbearer", "accessKeyId", "AWSAuthKey",
	} {
		esc := fmt.Sprintf(`\u%04x`, key[0]) + key[1:] // the first letter written as a JSON escape
		for name, ext := range map[string]json.RawMessage{
			"top level": json.RawMessage(`"` + hex + `"`),
			"nested":    json.RawMessage(`{"cfg":{"` + key + `":"` + hex + `"}}`),
			"escaped":   json.RawMessage(`{"` + esc + `":"x"}`),
		} {
			k := key
			if name != "top level" {
				k = "cfg"
			}
			if !refused(func(r *runner.LaunchRequest) { r.Extensions = map[string]json.RawMessage{k: ext} }) {
				t.Errorf("an extension key %q (%s) must be refused", key, name)
			}
		}
	}
	for _, key := range []string{"auth_method", "oauth_scopes", "bearer_format", "access_key_rotation_days", "author", "pallbearer"} {
		ext := map[string]json.RawMessage{"cfg": json.RawMessage(`{"` + key + `":"x"}`), key: json.RawMessage(`"x"`)}
		if refused(func(r *runner.LaunchRequest) { r.Extensions = ext }) {
			t.Errorf("an extension key %q only describes a slot and must pass", key)
		}
	}
	for _, text := range []string{
		"userprivkey=abcdefgh12", "AWSAccessKeyId=abcdefgh12", "myauth=abcdefgh12",
		`{"auth":"disabled","privkey":"abcdefgh12"}`, `privkey:"disabled"abcdefgh12`,
		"https://user:abc#def123@git.example",
	} {
		for name, edit := range map[string]func(*runner.LaunchRequest){
			"packet ref": func(r *runner.LaunchRequest) { r.Packet.Ref = text },
			"workspace":  func(r *runner.LaunchRequest) { r.Workspace = text },
			"ext string": func(r *runner.LaunchRequest) {
				b, _ := json.Marshal(text)
				r.Extensions = map[string]json.RawMessage{"cfg": b}
			},
		} {
			if !refused(edit) {
				t.Errorf("the text %q in the %s must be refused", text, name)
			}
		}
	}
}

func TestOptionalExtensionIsIgnoredMandatoryIsRefused(t *testing.T) {
	req, err := runner.DecodeRequest(fixture(t, "standing-desk-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	req.Extensions = map[string]json.RawMessage{"hint": json.RawMessage(`"x"`)}
	if err := req.CheckCapabilities(allCaps()); err != nil {
		t.Fatalf("an optional extension must be ignored: %v", err)
	}
	req.Require = []string{"ext:hint"}
	if err := req.CheckCapabilities(allCaps()); !errors.Is(err, runner.ErrUnsupportedMandatory) {
		t.Fatalf("a mandatory extension the adapter does not declare must be refused: %v", err)
	}
	c := allCaps()
	c.Extensions = []string{"hint"}
	if err := req.CheckCapabilities(c); err != nil {
		t.Fatalf("a declared extension satisfies the requirement: %v", err)
	}
}

// TestSchemaMatchesGoTags keeps schemas/loop-admin-runner-v1.json and the Go
// wire types from drifting: every property the schema names for the request,
// result, observation, usage and capabilities is a json tag of the matching Go
// type, and the reverse.
func TestSchemaMatchesGoTags(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", "loop-admin-runner-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	props := func(n map[string]any) map[string]any {
		p, _ := n["properties"].(map[string]any)
		return p
	}
	def := func(name string) map[string]any {
		return s["$defs"].(map[string]any)[name].(map[string]any)
	}
	type pair struct {
		name   string
		schema map[string]any
		typ    reflect.Type
	}
	root := props(s)
	pairs := []pair{
		{"request", s, reflect.TypeOf(runner.LaunchRequest{})},
		{"request.desk", root["desk"].(map[string]any), reflect.TypeOf(runner.DeskRef{})},
		{"request.work", root["work"].(map[string]any), reflect.TypeOf(runner.WorkRef{})},
		{"request.packet", root["packet"].(map[string]any), reflect.TypeOf(runner.RolePacket{})},
		{"request.profile", root["profile"].(map[string]any), reflect.TypeOf(runner.Profile{})},
		{"request.authority", root["authority"].(map[string]any), reflect.TypeOf(runner.Authority{})},
		{"request.budget", root["budget"].(map[string]any), reflect.TypeOf(runner.Reservation{})},
		{"request.resume", root["resume"].(map[string]any), reflect.TypeOf(runner.SessionRef{})},
		{"usage", def("usage"), reflect.TypeOf(runner.Usage{})},
		{"artifact", def("artifact"), reflect.TypeOf(runner.Artifact{})},
		{"toolRequest", def("toolRequest"), reflect.TypeOf(runner.ToolRequest{})},
		{"result", def("result"), reflect.TypeOf(runner.Result{})},
		{"observation", def("observation"), reflect.TypeOf(runner.Observation{})},
		{"capabilities", def("capabilities"), reflect.TypeOf(runner.Capabilities{})},
	}
	for _, p := range pairs {
		var want, got []string
		for k := range props(p.schema) {
			want = append(want, k)
		}
		for i := 0; i < p.typ.NumField(); i++ {
			tag, _, _ := strings.Cut(p.typ.Field(i).Tag.Get("json"), ",")
			if tag != "" && tag != "-" {
				got = append(got, tag)
			}
		}
		sort.Strings(want)
		sort.Strings(got)
		if !reflect.DeepEqual(want, got) {
			t.Errorf("%s: schema properties %v != Go json tags %v", p.name, want, got)
		}
	}
}

// TestSchemaRefusesBlankTool: the schema and Validate agree on a blank tool
// name. The schema types each tool as a non-empty string, so the empty string
// that decoding a null list element would otherwise produce is outside it, and
// Validate refuses the empty string (and, being stricter, whitespace) too.
func TestSchemaRefusesBlankTool(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schemas", "loop-admin-runner-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Props struct {
			Profile struct {
				Props struct {
					Tools struct {
						Items struct {
							Type      string `json:"type"`
							MinLength *int   `json:"minLength"`
						} `json:"items"`
					} `json:"tools"`
				} `json:"properties"`
			} `json:"profile"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	items := s.Props.Profile.Props.Tools.Items
	if items.Type != "string" || items.MinLength == nil || *items.MinLength != 1 {
		t.Fatalf("profile.tools.items must be a string with minLength 1, got %+v", items)
	}
	req, err := runner.DecodeRequest(fixture(t, "standing-desk-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	req.Profile.Tools = []string{"read"}
	if err := req.Validate(); err != nil {
		t.Fatalf("positive control: %v", err)
	}
	req.Profile.Tools = []string{"read", ""}
	if err := req.Validate(); !errors.Is(err, runner.ErrInvalidRequest) {
		t.Fatalf("an empty tool name is outside the schema and must be refused, got %v", err)
	}
}

// TestNoGraphDependency retains graph/store isolation while admitting only the
// existing credential-free local perfrec module, whose implementation is stdlib-only,
// the two pinned golang.org/x modules the moved process runner (loopadmin/process)
// needs for process-group, job-object and terminal handling, and the pinned
// PostgreSQL driver and migration runner the execution journal (loopadmin/journal)
// uses, with their own dependencies.
//
// Two scans run through the go-list boundary. The module graph admits no
// replaced module except the local perfrec edge and no other local assay module
// (the workflow module included). The package closure (every package built or
// tested) admits only the listed modules at their pinned, unreplaced versions; a
// module that only appears in a dependency's own requirement graph, such as the
// database drivers goose's go.mod names, provides no package and is not admitted
// by that appearance.
// regression: desktools-v2/64
// regression: graph-execution/26
func TestNoGraphDependency(t *testing.T) {
	if err := runnerModules(".."); err != nil {
		t.Fatal(err)
	}
	if err := runnerPackages(".."); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "go.work")); err == nil {
		t.Error("the repository root must carry no go.work")
	}
	// Plant a second module through the SAME go-list boundary. No download or
	// dependency installation occurs: both synthetic requirements have local homes.
	root := t.TempDir()
	for _, name := range []string{"perfrec", "forbidden", "runner", "xsys", "workflow"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
		module := "github.com/medici-finance/assay/perfrec"
		switch name {
		case "forbidden":
			module = "example.test/forbidden"
		case "xsys":
			module = "golang.org/x/sys"
		case "workflow":
			module = "github.com/medici-finance/assay/workflow"
		}
		if err := os.WriteFile(filepath.Join(root, name, "go.mod"), []byte("module "+module+"\n\ngo 1.27.0\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if name == "runner" {
			continue
		}
		if err := os.WriteFile(filepath.Join(root, name, "p.go"), []byte("package p\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	body := "module github.com/medici-finance/assay/loopadmin\n\ngo 1.27.0\n\nrequire github.com/medici-finance/assay/perfrec v0.0.0\nreplace github.com/medici-finance/assay/perfrec => ../perfrec\n"
	site := filepath.Join(root, "runner")
	mod := filepath.Join(site, "go.mod")
	src := filepath.Join(site, "site.go")
	write := func(goMod string, imports ...string) {
		t.Helper()
		if err := os.WriteFile(mod, []byte(goMod), 0600); err != nil {
			t.Fatal(err)
		}
		code := "package site\n"
		for _, imp := range imports {
			code += "\nimport _ \"" + imp + "\"\n"
		}
		if err := os.WriteFile(src, []byte(code), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(body, "github.com/medici-finance/assay/perfrec")
	if err := runnerModules(site); err != nil {
		t.Fatalf("positive control: %v", err)
	}
	if err := runnerPackages(site); err != nil {
		t.Fatalf("positive control: %v", err)
	}
	// The command-line modules are admitted in the mutate command's closure only.
	// pflag (no dependencies of its own) is resolved from the module's own go.sum
	// lines and the local module cache, offline: imported by mutate it passes,
	// imported by any other package it is refused.
	sums, err := os.ReadFile(filepath.Join("..", "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	var pflagSum string
	for _, line := range strings.SplitAfter(string(sums), "\n") {
		if strings.HasPrefix(line, "github.com/spf13/pflag v1.0.9 ") || strings.HasPrefix(line, "github.com/spf13/pflag v1.0.9/go.mod ") {
			pflagSum += line
		}
	}
	if pflagSum == "" {
		t.Fatal("go.sum carries no pflag v1.0.9 lines")
	}
	if err := os.WriteFile(filepath.Join(site, "go.sum"), []byte(pflagSum), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(site, "mutate"), 0700); err != nil {
		t.Fatal(err)
	}
	cliMain := filepath.Join(site, "mutate", "main.go")
	if err := os.WriteFile(cliMain, []byte("package main\n\nimport _ \"github.com/spf13/pflag\"\n\nfunc main() {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	withCLI := body + "\nrequire github.com/spf13/pflag v1.0.9\n"
	write(withCLI, "github.com/medici-finance/assay/perfrec")
	if err := runnerPackages(site); err != nil {
		t.Fatalf("a CLI module in the mutate command was refused: %v", err)
	}
	write(withCLI, "github.com/spf13/pflag")
	if err := runnerPackages(site); err == nil {
		t.Fatal("a CLI module imported outside the mutate command passed the package-closure check")
	}
	if err := os.RemoveAll(filepath.Join(site, "mutate")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(site, "go.sum")); err != nil {
		t.Fatal(err)
	}
	// An admitted golang.org/x module is admitted only at its pinned, unreplaced
	// version: a locally replaced copy is refused by both scans.
	swapped := body + "\nrequire golang.org/x/sys v0.0.0\nreplace golang.org/x/sys => ../xsys\n"
	write(swapped, "golang.org/x/sys")
	if err := runnerModules(site); err == nil {
		t.Fatal("replaced golang.org/x/sys passed the module-graph check")
	}
	if err := runnerPackages(site); err == nil {
		t.Fatal("replaced golang.org/x/sys passed the package-closure check")
	}
	// Another local assay module is refused even as a graph-only requirement.
	write(body+"\nrequire github.com/medici-finance/assay/workflow v0.0.0\nreplace github.com/medici-finance/assay/workflow => ../workflow\n", "github.com/medici-finance/assay/perfrec")
	if err := runnerModules(site); err == nil {
		t.Fatal("a workflow module edge passed the module-graph check")
	}
	// ...and as a requirement of the local perfrec edge, read from its go.mod.
	perfrecMod := filepath.Join(root, "perfrec", "go.mod")
	if err := os.WriteFile(perfrecMod, []byte("module github.com/medici-finance/assay/perfrec\n\ngo 1.27.0\n\nrequire github.com/medici-finance/assay/workflow v0.0.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	write(body, "github.com/medici-finance/assay/perfrec")
	if err := runnerModules(site); err == nil {
		t.Fatal("a workflow edge under perfrec passed the module-graph check")
	}
	if err := os.WriteFile(perfrecMod, []byte("module github.com/medici-finance/assay/perfrec\n\ngo 1.27.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	forbidden := body + "\nrequire example.test/forbidden v0.0.0\nreplace example.test/forbidden => ../forbidden\n"
	write(forbidden, "example.test/forbidden")
	if err := runnerModules(site); err == nil {
		t.Fatal("planted second dependency passed the module-graph check")
	}
	if err := runnerPackages(site); err == nil {
		t.Fatal("planted second dependency passed the package-closure check")
	}
}

// admittedModules are the only third-party modules whose packages may enter the
// loopadmin closure: the exact versions tools/desk and workflow already pin,
// never replaced (dependency risk summaries: #5900, #5929).
var admittedModules = map[string]string{
	"golang.org/x/sys":                "v0.49.0",
	"golang.org/x/term":               "v0.47.0",
	"github.com/jackc/pgx/v5":         "v5.12.0",
	"github.com/pressly/goose/v3":     "v3.29.0",
	"github.com/jackc/pgpassfile":     "v1.0.0",
	"github.com/jackc/pgservicefile":  "v0.0.0-20240606120523-5a60cdf6a761",
	"github.com/jackc/puddle/v2":      "v2.2.3",
	"github.com/mfridman/interpolate": "v0.0.2",
	"github.com/sethvargo/go-retry":   "v0.5.0",
	"go.uber.org/multierr":            "v1.11.0",
	"golang.org/x/sync":               "v0.24.0",
	"golang.org/x/text":               "v0.43.0",
}

// mutateCommand is the one package admitted the command-line modules below: the
// mutation gate's command (desktools-v2/48, dependency admission recorded on
// medici-finance/assay#2970). Cobra and Viper stay out of the loopadmin library and
// runner packages; the closure scan refuses them anywhere else.
const mutateCommand = "github.com/medici-finance/assay/loopadmin/mutate"

// cliModules are admitted in the mutate command's closure only, at the exact versions
// tools/desk already pins, never replaced. mousetrap is Cobra's Windows-only import.
var cliModules = map[string]string{
	"github.com/spf13/cobra":               "v1.10.2",
	"github.com/spf13/pflag":               "v1.0.9",
	"github.com/spf13/viper":               "v1.20.1",
	"github.com/fsnotify/fsnotify":         "v1.8.0",
	"github.com/go-viper/mapstructure/v2":  "v2.5.0",
	"github.com/inconshreveable/mousetrap": "v1.1.0",
	"github.com/pelletier/go-toml/v2":      "v2.2.3",
	"github.com/sagikazarmark/locafero":    "v0.7.0",
	"github.com/sourcegraph/conc":          "v0.3.0",
	"github.com/spf13/afero":               "v1.12.0",
	"github.com/spf13/cast":                "v1.7.1",
	"github.com/subosito/gotenv":           "v1.6.0",
	"gopkg.in/yaml.v3":                     "v3.0.1",
}

type listedModule struct {
	Path    string
	Version string
	Main    bool
	Replace *struct{ Path, Version string }
}

// goTool runs one go command offline in dir. A failure carries go's own
// stderr, so a refused scan says why it could not run.
func goTool(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func goList(dir string, args ...string) ([]byte, error) {
	return goTool(dir, append([]string{"list"}, args...)...)
}

// goModFile is the subset of `go mod edit -json` the module scan reads.
type goModFile struct {
	Module  struct{ Path string }
	Require []struct{ Path, Version string }
	Replace []struct {
		Old struct{ Path, Version string }
		New struct{ Path, Version string }
	}
}

// readGoMod parses dir's go.mod with `go mod edit -json`, which reads that one
// file and never the module cache or the network.
func readGoMod(dir string) (goModFile, error) {
	var f goModFile
	out, err := goTool(dir, "mod", "edit", "-json")
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(out, &f); err != nil {
		return f, fmt.Errorf("invalid go.mod output")
	}
	return f, nil
}

// checkLocalEdge enforces the rules both scans share: the main module is the
// unreplaced runner, perfrec is the exact relative edge, and no other local
// assay module (the workflow module included) appears.
func checkLocalEdge(m listedModule) (handled bool, err error) {
	switch {
	case m.Path == "github.com/medici-finance/assay/loopadmin":
		if !m.Main || m.Replace != nil {
			return true, fmt.Errorf("runner main module was replaced")
		}
		return true, nil
	case m.Path == "github.com/medici-finance/assay/perfrec":
		if m.Replace == nil || m.Replace.Path != "../perfrec" || m.Replace.Version != "" {
			return true, fmt.Errorf("perfrec must use the exact admitted local edge")
		}
		return true, nil
	case strings.HasPrefix(m.Path, "github.com/medici-finance/"):
		return true, fmt.Errorf("runner module closure includes another local module")
	}
	return false, nil
}

// runnerModules scans the module's requirement and replace directives. It
// reads go.mod files only, so it needs no module cache: the runner's own
// go.mod (the only one whose replace directives take effect), and the go.mod
// of each local module it is replaced onto, whose requirements must name no
// other local assay module either. A module that only appears in a
// third-party dependency's own requirement graph is never read here; one that
// provides a package is the package-closure scan's to refuse.
func runnerModules(dir string) error {
	f, err := readGoMod(dir)
	if err != nil {
		return fmt.Errorf("could not inspect runner module closure: %w", err)
	}
	if _, err := checkLocalEdge(listedModule{Path: f.Module.Path, Main: true}); err != nil {
		return err
	}
	replaced := map[string]*struct{ Path, Version string }{}
	for _, r := range f.Replace {
		r := r
		replaced[r.Old.Path] = &struct{ Path, Version string }{r.New.Path, r.New.Version}
	}
	seen := map[string]bool{f.Module.Path: true}
	check := func(m listedModule) error {
		handled, err := checkLocalEdge(m)
		if err != nil {
			return err
		}
		if !handled && m.Replace != nil {
			return fmt.Errorf("%s is replaced; only the local perfrec edge may be", m.Path)
		}
		seen[m.Path] = true
		return nil
	}
	for _, r := range f.Require {
		if err := check(listedModule{Path: r.Path, Version: r.Version, Replace: replaced[r.Path]}); err != nil {
			return err
		}
	}
	for old, to := range replaced {
		if !seen[old] {
			if err := check(listedModule{Path: old, Replace: to}); err != nil {
				return err
			}
		}
	}
	if !seen["github.com/medici-finance/assay/loopadmin"] || !seen["github.com/medici-finance/assay/perfrec"] {
		return fmt.Errorf("runner module closure must contain the runner and local perfrec")
	}
	// The local edge is a directory in this repository: its own requirements
	// are read from its go.mod, again without the module cache.
	local, err := readGoMod(filepath.Join(dir, filepath.FromSlash(replaced["github.com/medici-finance/assay/perfrec"].Path)))
	if err != nil {
		return fmt.Errorf("could not inspect the local perfrec module: %w", err)
	}
	for _, r := range local.Require {
		if strings.HasPrefix(r.Path, "github.com/medici-finance/") {
			return fmt.Errorf("runner module closure includes another local module")
		}
	}
	return nil
}

// runnerPackages scans the modules that provide a package to the build and
// test closure: every package but the mutate command against admittedModules,
// then the mutate command's own closure, when the module has one, against
// admittedModules plus cliModules.
func runnerPackages(dir string) error {
	out, err := goList(dir, "-f", "{{.ImportPath}}", "./...")
	if err != nil {
		return fmt.Errorf("could not inspect runner package closure: %w", err)
	}
	var lib []string
	hasMutate := false
	for _, p := range strings.Fields(string(out)) {
		if p == mutateCommand {
			hasMutate = true
			continue
		}
		lib = append(lib, p)
	}
	if len(lib) == 0 {
		return fmt.Errorf("runner module has no package outside the mutate command")
	}
	if err := scanClosure(dir, admittedModules, lib...); err != nil {
		return err
	}
	if !hasMutate {
		return nil
	}
	both := map[string]string{}
	for m, v := range admittedModules {
		both[m] = v
	}
	for m, v := range cliModules {
		both[m] = v
	}
	return scanClosure(dir, both, mutateCommand)
}

// scanClosure scans the build and test closure of pkgs against admitted.
func scanClosure(dir string, admitted map[string]string, pkgs ...string) error {
	out, err := goList(dir, append([]string{"-deps", "-test", "-json=ImportPath,Module,Standard"}, pkgs...)...)
	if err != nil {
		return fmt.Errorf("could not inspect runner package closure: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg struct {
			ImportPath string
			Standard   bool
			Module     *listedModule
		}
		if err := dec.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("invalid package closure output")
		}
		if pkg.Standard {
			continue
		}
		if pkg.Module == nil {
			return fmt.Errorf("package %s has no module", pkg.ImportPath)
		}
		if handled, err := checkLocalEdge(*pkg.Module); handled {
			if err != nil {
				return err
			}
			continue
		}
		want, ok := admitted[pkg.Module.Path]
		if !ok {
			return fmt.Errorf("runner module closure includes an unadmitted dependency")
		}
		if pkg.Module.Replace != nil || pkg.Module.Version != want {
			return fmt.Errorf("%s must be the pinned, unreplaced %s", pkg.Module.Path, want)
		}
	}
	return nil
}

// firstRevisionCredentialKey is the key rule the first revision shipped, kept
// here as an oracle: the key lower-cased, split only at anything but a letter
// or digit, refused if it holds one of the substrings or an auth or oauth word.
func firstRevisionCredentialKey(k string) bool {
	k = strings.ToLower(k)
	for _, w := range []string{
		"token", "secret", "password", "passwd", "passphrase", "credential",
		"apikey", "api_key", "api-key", "private_key", "privatekey", "private-key",
		"authorization", "cookie", "session",
		"bearer", "privkey", "access_key", "accesskey", "access-key",
	} {
		if strings.Contains(k, w) {
			return true
		}
	}
	for _, w := range strings.FieldsFunc(k, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if w == "auth" || w == "oauth" {
			return true
		}
	}
	return false
}

// caseMasks returns every upper/lower spelling of w's letters.
func caseMasks(w string) []string {
	var at []int
	for i := range w {
		if w[i] >= 'a' && w[i] <= 'z' {
			at = append(at, i)
		}
	}
	out := make([]string, 0, 1<<len(at))
	for m := 0; m < 1<<len(at); m++ {
		b := []byte(w)
		for j, i := range at {
			if m>>j&1 == 1 {
				b[i] -= 'a' - 'A'
			}
		}
		out = append(out, string(b))
	}
	return out
}

// TestCredentialKeySpellingsStayRefused pins SEC-5 round 2 as a class, not as a
// list: every key the first revision refused is refused now, whatever the
// case spelling of its slot word (a case change in the middle of the word
// included), the separators and words around it, and where the key sits (a
// key of the extension map, a key nested in an object or an array, or the same
// key written with JSON unicode escapes). The cross product is generated; the
// first revision's rule is the oracle for what must be refused. A key whose
// trailing words only describe the slot is the one declared way out, and is
// pinned beside it.
func TestCredentialKeySpellingsStayRefused(t *testing.T) {
	slots := []string{"auth", "oauth", "bearer", "privkey", "accesskey", "access_key", "access-key"}
	prefixes := []string{"", "x_", "X", "AWS", "9"}
	suffixes := []string{"", "_header", "Header", "-x", "_id"}
	escape := func(k string) string {
		var b strings.Builder
		for _, r := range k {
			fmt.Fprintf(&b, `\u%04x`, r)
		}
		return b.String()
	}
	base, err := runner.DecodeRequest(fixture(t, "standing-desk-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	inRequest := func(ext map[string]json.RawMessage) bool {
		r := base
		r.Extensions = ext
		return errors.Is(r.Validate(), runner.ErrCredential)
	}
	cells := 0
	for _, slot := range slots {
		for mi, spelled := range caseMasks(slot) {
			// The long slot words take every seventh spelling; the short ones all.
			if len(slot) > 7 && mi%7 != 0 {
				continue
			}
			for _, p := range prefixes {
				for _, s := range suffixes {
					k := p + spelled + s
					if !firstRevisionCredentialKey(k) {
						continue
					}
					cells++
					if !runner.CredentialKey(k) {
						t.Errorf("key %q was refused by the first revision and is accepted", k)
						continue
					}
					nested, _ := json.Marshal(map[string]any{"cfg": []any{map[string]string{k: "v"}}})
					for name, ext := range map[string]json.RawMessage{
						"top level": json.RawMessage(`"v"`),
						"nested":    nested,
						"escaped":   json.RawMessage(`{"` + escape(k) + `":"v"}`),
					} {
						key := k
						if name != "top level" {
							key = "cfg"
						}
						if !inRequest(map[string]json.RawMessage{key: ext}) {
							t.Errorf("key %q (%s) was refused by the first revision and is accepted", k, name)
						}
					}
				}
			}
		}
	}
	if cells < 8000 {
		t.Fatalf("the generated family shrank to %d cells", cells)
	}
	// The declared way out, beside it: a key whose trailing words only describe
	// the slot, in the spellings a person writes.
	for _, slot := range []string{"auth", "oauth", "bearer", "privkey", "access_key"} {
		for _, q := range []string{"method", "scopes", "format", "rotation_days", "ttl", "version"} {
			key := slot + "_" + q
			// The qualifier may also be an upper-case run joined by a case change.
			spellings := []string{key, strings.ToUpper(key), strings.ToUpper(key[:1]) + key[1:]}
			if !strings.Contains(q, "_") {
				spellings = append(spellings, slot+strings.ToUpper(q), strings.ToUpper(slot[:1])+slot[1:]+strings.ToUpper(q))
			}
			for _, k := range spellings {
				if runner.CredentialKey(k) {
					t.Errorf("key %q only describes a slot and must pass", k)
				}
			}
		}
	}
}

// TestQuotedSettingWordEndsAtItsQuote pins how a quoted setting word reads: in
// a plain string field it ends at its closing quote, so a separator or closer
// after the quote leaves a bare setting word and the unlabelled text after it
// passes; any other character after the quote keeps the pair a secret. The same
// pair inside an extension is read as JSON text, where the quote is escaped and
// closes nothing, so it is refused there.
func TestQuotedSettingWordEndsAtItsQuote(t *testing.T) {
	base, err := runner.DecodeRequest(fixture(t, "standing-desk-request.json"))
	if err != nil {
		t.Fatal(err)
	}
	run := "zq9x7k2m4p8w"
	for _, slot := range []string{"auth", "oauth", "bearer", "privkey"} {
		for _, sep := range []string{",", ";", ".", ")", "}", "]"} {
			text := slot + `="disabled"` + sep + run
			if runner.LooksLikeCredential(text) {
				t.Errorf("%q: a quoted setting word ended by a separator must pass in a string field", text)
			}
			b, _ := json.Marshal(text)
			r := base
			r.Extensions = map[string]json.RawMessage{"cfg": b}
			if !errors.Is(r.Validate(), runner.ErrCredential) {
				t.Errorf("%q: the same pair in an extension must be refused", text)
			}
		}
		for _, text := range []string{slot + `="disabled"` + run, slot + `="disabled` + run} {
			if !runner.LooksLikeCredential(text) {
				t.Errorf("%q: a setting word followed by anything else in its value is a secret", text)
			}
		}
	}
}
