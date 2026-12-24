package handoff

import (
	"strings"
	"testing"
)

const manifestText = `{"schema":"amendment-manifest-v1","declared_by":"example:repo-a:alpha:03","handoff":"sha256:HASH","entries":[
{"obligation":"ob-1","brief":"example:repo-a:beta:01","action":"amend","delivery_paths":["docs/x.md"],"contract_version":null,
"depends":[],"test_commands":[],"active_work":"none","effort":"S"BINDING}]}`

func TestManifestNamesTheObligationLeftUnbound(t *testing.T) {
	for binding, want := range map[string]string{
		``:                 `amend-unbound: $.entries[0].binding: "amend" obligation "ob-1" is`,
		`,"binding":null`:  `amend-unbound: $.entries[0].binding: "amend" obligation "ob-1" is`,
		`,"binding":"zz"`:  `amend-unbound: $.entries[0].binding: binding is`,
		`,"bindings":null`: `$.entries[0].bindings`,
	} {
		text := strings.NewReplacer("HASH", strings.Repeat("a", 64), "BINDING", binding).Replace(manifestText)
		if _, err := DecodeManifest([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", binding, err, want)
		}
	}
}
