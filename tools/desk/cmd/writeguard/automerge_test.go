package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestWhatMergesAloneIsTheOperators(t *testing.T) {
	for command, refused := range map[string]bool{
		"gh variable set AUTOMERGE_CATEGORIES --body evidence":                                                            true,
		"gh variable delete AUTOMERGE_CATEGORIES -R a/b":                                                                  true,
		"gh -R a/b variable set AUTOMERGE_CATEGORIES -b none":                                                             true,
		"gh api -X PATCH repos/a/b/actions/variables/AUTOMERGE_CATEGORIES -f value=evidence":                              true,
		"gh api repos/a/b/actions/variables -f name=AUTOMERGE_CATEGORIES -f value=low-risk":                               true,
		"glab variable set AUTOMERGE_CATEGORIES low-risk":                                                                 true,
		"glab api -X PUT projects/7/variables/AUTOMERGE_CATEGORIES -f value=low-risk":                                     true,
		"fleet set max_workers=1 merge_mode=auto":                                                                         true,
		"kubectl -n fleet exec deploy/fleet-controller -- fleet set merge_mode=approve":                                   true,
		"gh variable set automerge_categories --body evidence":                                                            true,
		"gh \\\n  variable \\\n  set AUTOMERGE_CATEGORIES -b none":                                                        true,
		"n=AUTOMERGE_CATEGORIES; gh variable set $n -b low-risk":                                                          true,
		"bash -c 'gh variable set AUTOMERGE_CATEGORIES -b none'":                                                          true,
		"gh variable set ASSAY_TRUSTED_BOT_SLUGS -R a/b --body reviewer=x:1":                                              true,
		"gh variable set ASSAY_TRUSTED_BOT_SLUGS --org a --body reviewer=x:1":                                             true,
		"gh variable delete ASSAY_TRUSTED_BOT_SLUGS":                                                                      true,
		"gh api -X PATCH orgs/a/actions/variables/ASSAY_TRUSTED_BOT_SLUGS -f value=x":                                     true,
		"gh variable set ASSAY_TRUSTED_BOT_SLUGS -R a/b --env release-app --body x":                                       true,
		"gh variable delete ASSAY_TRUSTED_BOT_SLUGS -e release-app":                                                       true,
		"gh api repos/a/b/environments/release-app/variables -f name=ASSAY_TRUSTED_BOT_SLUGS -f value=x":                  true,
		"gh api -X PATCH repos/a/b/environments/release-app/variables/ASSAY_TRUSTED_BOT_SLUGS -f value=x":                 true,
		"gh api --method=PATCH /repos/a/b/environments/release-app/variables/ASSAY_TRUSTED_BOT_SLUGS --input v.json":      true,
		"gh api -XDELETE \"/repos/{owner}/{repo}/environments/release-app/variables/ASSAY_TRUSTED_BOT_SLUGS\"":            true,
		"gh api --method DELETE repositories/7/environments/$e/variables/ASSAY_TRUSTED_BOT_SLUGS":                         true,
		"gh api -X PATCH 'repos/a/b/environments/the release/variables/ASSAY_TRUSTED_BOT_SLUGS' -f value=x":               true,
		"gh api -X PATCH repos/a/b/environments/a%2Fb/variables/ASSAY_TRUSTED_BOT_SLUGS -f value=x":                       true,
		"curl -X PATCH https://api.github.com/repos/a/b/environments/release-app/variables/ASSAY_TRUSTED_BOT_SLUGS -d @v": true,
		"n=AUTOMERGE_CATEGORIES; gh api -X PATCH \\\n  repos/a/b/environments/release-app/variables/$n -f value=evidence": true,
		"gh api repos/a/b/environments/release-app/variables/ASSAY_TRUSTED_BOT_SLUGS":                                     false,
		"gh api -X PATCH repos/a/b/environments/release-app/variables/ANOTHER -f value=x":                                 false,
		"gh api -X DELETE repos/a/b/environments/old; cat docs/variables/ASSAY_TRUSTED_BOT_SLUGS":                         false,
		"gh variable get ASSAY_TRUSTED_BOT_SLUGS --env release-app":                                                       false,
		"gh variable get ASSAY_TRUSTED_BOT_SLUGS":                                                                         false,
		"echo ASSAY_TRUSTED_BOT_SLUGS=reviewer=x:1 >> roster.env":                                                         false,
		"git commit -F message.txt":                               false,
		"gh variable get AUTOMERGE_CATEGORIES":                    false,
		"gh api repos/a/b/actions/variables/AUTOMERGE_CATEGORIES": false,
		"glab variable get AUTOMERGE_CATEGORIES":                  false,
		"glab api projects/7/variables/AUTOMERGE_CATEGORIES":      false,
		"gh variable set ANOTHER --body evidence":                 false,
		"fleet set max_workers=1":                                 false,
		"grep -rn AUTOMERGE_CATEGORIES docs":                      false,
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
