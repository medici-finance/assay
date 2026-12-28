package tree

import (
	"encoding/base64"
	"maps"
	"slices"
	"strings"

	"github.com/medici-finance/assay/deskcore/trust"
)

const verifierKey = "ASSAY_VERIFIER_PUBKEY" // gate.VerifierKey, a public key

// copied are the keys a check gets of the roster as they are: the accounts, their roles and what else
// changes the answer of the lint. Whatever is not named in this file stays on the machine.
var copied = []string{"ASSAY_ROSTER_SCHEMA", "ASSAY_TRUSTED_BOT_SLUGS", roleEmailsKey, trust.HumanAssertionsKey, "ASSAY_TRUSTED_LOGINS",
	"ASSAY_BLESS_LOGIN", "ASSAY_AUTHORIZED_AUTHORS", "ASSAY_HUMAN_LOGIN_MAP", "ASSAY_FORMER_HUMAN_LOGIN_MAP", trust.StrongModelsKey,
	"ASSAY_RISK_PATH_TRIGGERS_EXTRA", "ASSAY_STREAM_CAP"}

// copyHead opens such a copy. What is said of its entries is masked as in CI, as the output of a check
// can reach a public log or the record.
const copyHead = "# what statusgen gives a check of the roster\n"

// ForChecks is the part of the roster that a check of repo may read, and the file it was taken from, if
// it was one. Repositories that may not be named are left out, which the lint takes for the same. It is
// empty when there is no roster that reads.
func (c *Config) ForChecks(repo string) (roster []byte, file string) {
	if c == nil || c.Bad || c.Unread {
		return nil, ""
	}
	vals := map[string]string{}
	for _, k := range copied {
		if v := c.Opts[k]; v != "" {
			vals[k] = strings.TrimSpace(strings.NewReplacer("\r", "", "\n", ",").Replace(v))
		}
	}
	if key := strings.TrimSpace(c.Opts[verifierKey]); strings.HasPrefix(key, "-----BEGIN") { // the file has one line for it
		vals[verifierKey] = base64.StdEncoding.EncodeToString([]byte(key))
	} else if key != "" {
		vals[verifierKey] = strings.Join(strings.Fields(key), "")
	}
	if repo != "" { // a check sees no remote that says so
		vals["ASSAY_HOME_REPO"] = repo
	}
	var repos []string
	for _, slug := range slices.Sorted(maps.Keys(c.Repos)) {
		if v := c.Repos[slug]; v == "public" || strings.EqualFold(slug, repo) {
			repos = append(repos, strings.TrimSuffix(slug+":"+v, ":unknown"))
		}
	}
	if repos != nil {
		vals[ReposKey] = strings.Join(repos, ",")
	}
	out := copyHead
	for _, k := range slices.Sorted(maps.Keys(vals)) {
		out += k + "=" + vals[k] + "\n"
	}
	if back := trust.ParseDotenv(out); !maps.Equal(back, vals) {
		return nil, ""
	} else if _, bad := parseConfig(back); bad != nil {
		return nil, ""
	}
	return []byte(out), c.file
}
