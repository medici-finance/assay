package ownfile

import (
	"strings"
	"testing"
)

func TestACL(t *testing.T) {
	mine := acl{owner: "me", user: "me", trusted: []string{"system"}}
	with := func(e ...ace) acl { l := mine; l.entries = e; return l }
	for name, c := range map[string]struct {
		l    acl
		want string
	}{
		"mine alone":           {mine, ""},
		"no owner":             {acl{user: "me"}, "cannot determine the Windows owner"},
		"no user":              {acl{owner: "me"}, "cannot determine the invoking Windows user"},
		"somebody else's":      {acl{owner: "x", user: "me"}, "owned by Windows SID x"},
		"system may write":     {with(ace{sid: "system", write: true}), ""},
		"others may read":      {with(ace{sid: "x"}), ""},
		"others may write":     {with(ace{sid: "x", write: true}), "write-capable Windows access to SID x"},
		"nameless may write":   {with(ace{write: true}), "write-capable"},
		"only for children":    {with(ace{sid: "x", write: true, inheritOnly: true}), ""},
		"a refusal is no harm": {with(ace{sid: "x", write: true, kind: aceDeny}), ""},
		"an unknown entry":     {with(ace{sid: "x", kind: aceUnsupported, inheritOnly: true}), "entry (#0)"},
	} {
		err := c.l.check("f")
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
