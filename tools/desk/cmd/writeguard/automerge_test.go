package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestWhatMergesAloneIsTheOperators(t *testing.T) {
	for command, refused := range map[string]bool{
		"gh variable set AUTOMERGE_CATEGORIES --body evidence":                               true,
		"gh variable delete AUTOMERGE_CATEGORIES -R a/b":                                     true,
		"gh -R a/b variable set AUTOMERGE_CATEGORIES -b none":                                true,
		"gh api -X PATCH repos/a/b/actions/variables/AUTOMERGE_CATEGORIES -f value=evidence": true,
		"gh api repos/a/b/actions/variables -f name=AUTOMERGE_CATEGORIES -f value=low-risk":  true,
		"glab variable set AUTOMERGE_CATEGORIES low-risk":                                    true,
		"glab api -X PUT projects/7/variables/AUTOMERGE_CATEGORIES -f value=low-risk":        true,
		"fleet set max_workers=1 merge_mode=auto":                                            true,
		"kubectl -n fleet exec deploy/fleet-controller -- fleet set merge_mode=approve":      true,
		"gh variable set automerge_categories --body evidence":                               true,
		"gh \\\n  variable \\\n  set AUTOMERGE_CATEGORIES -b none":                           true,
		"n=AUTOMERGE_CATEGORIES; gh variable set $n -b low-risk":                             true,
		"bash -c 'gh variable set AUTOMERGE_CATEGORIES -b none'":                             true,
		"gh variable set ASSAY_TRUSTED_BOT_SLUGS -R a/b --body reviewer=x:1":                 true,
		"gh variable set ASSAY_TRUSTED_BOT_SLUGS --org a --body reviewer=x:1":                true,
		"gh variable delete ASSAY_TRUSTED_BOT_SLUGS":                                         true,
		"gh api -X PATCH orgs/a/actions/variables/ASSAY_TRUSTED_BOT_SLUGS -f value=x":        true,
		"gh variable get ASSAY_TRUSTED_BOT_SLUGS":                                            false,
		"echo ASSAY_TRUSTED_BOT_SLUGS=reviewer=x:1 >> roster.env":                            false,
		"git commit -F message.txt":                                                          false,
		"gh variable get AUTOMERGE_CATEGORIES":                                               false,
		"gh api repos/a/b/actions/variables/AUTOMERGE_CATEGORIES":                            false,
		"glab variable get AUTOMERGE_CATEGORIES":                                             false,
		"glab api projects/7/variables/AUTOMERGE_CATEGORIES":                                 false,
		"gh variable set ANOTHER --body evidence":                                            false,
		"fleet set max_workers=1":                                                            false,
		"grep -rn AUTOMERGE_CATEGORIES docs":                                                 false,
	} {
		raw, err := json.Marshal(map[string]any{"tool_name": "Bash", "cwd": t.TempDir(), "tool_input": map[string]string{"command": command}})
		if err != nil {
			t.Fatal(err)
		}
		if v, _ := run(bytes.NewReader(raw)); v.Block != refused {
			t.Errorf("%s: blocked %v %s", command, v.Block, v.Reason)
		}
	}
}
