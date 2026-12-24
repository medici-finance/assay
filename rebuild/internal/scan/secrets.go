// Package scan reads text on its way out for credentials, personal data, claims made in a human's name and
// references an outsider could not follow, and reads untrusted text on its way in.
package scan

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/kit"
)

var (
	reGitHubToken = regexp.MustCompile(`(ghp_|github_pat_|ghs_|gho_|ghu_|ghr_)[A-Za-z0-9_]+`)
	reAWSKeyID    = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	reGitLabToken = regexp.MustCompile(`glpat-[0-9A-Za-z_-]{20,}`)
	reJWT         = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	reBase64ish   = regexp.MustCompile(`[A-Za-z0-9+/=]{32,}`)
	reUserinfo    = regexp.MustCompile(`://([^:/@\s]*):([^@\s]+)@`)

	rePEMBegin   = regexp.MustCompile(`-----BEGIN ([A-Z0-9 ]+?)-----`)
	reArmorBegin = regexp.MustCompile(`-{5}BEGIN([^\n]*)`)
	reArmorLabel = regexp.MustCompile(`^ ([A-Z0-9][A-Z0-9 ]*)-{5}`)

	reSopsEncVal = regexp.MustCompile(`ENC\[AES256_GCM,data:`)
	reSopsKey    = regexp.MustCompile(`(?m)^\s*"?sops"?\s*:`)
	reSopsField  = regexp.MustCompile(`(?m)^\s*"?(mac|lastmodified|unencrypted_suffix|kms|gcp_kms|azure_kv|pgp|age)"?\s*:`)
)

// WorkpadMarker is the one line of tool markup a body may carry.
const WorkpadMarker = "<!-- assay:workpad -->"

func StripWorkpadMarkerLine(raw string) string {
	if !strings.Contains(raw, WorkpadMarker) {
		return raw
	}
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == WorkpadMarker {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

// Body, Surface and SurfaceSecrets refuse text that holds a credential; the first two also refuse text that claims
// a named human's ruling.
func Body(body []byte) error { return Surface("body", body) }

func Surface(surface string, content []byte) error {
	return scanSource(surface, content, true, nil, nil)
}

func SurfaceSecrets(surface string, content []byte) error {
	return scanSource(surface, content, false, nil, nil)
}

// DiffSecrets scans a diff that DiffLineIndex stripped; refs say which file each line belongs to.
func DiffSecrets(surface string, content []byte, refs []DiffLineRef) error {
	return scanSource(surface, content, false, previousInDiff(refs), refs)
}

func surfaceName(s string) string {
	if s == "" {
		return "body"
	}
	return s
}

func scanSource(surface string, content []byte, rulingClaim bool, prev previousLine, refs []DiffLineRef) error {
	surface = surfaceName(surface)
	raw := StripWorkpadMarkerLine(string(content))
	if len(raw) != len(content) {
		refs = nil
	}
	s := markerText(raw)
	refuse := func(why string, f kit.ScanFinding) error {
		return kit.RefusedFinding("refused: "+surface+" contains "+why, &f)
	}
	for _, t := range []struct {
		re        *regexp.Regexp
		rule, why string
	}{
		{reGitHubToken, "github-token", "a GitHub token prefix (ghp_/github_pat_/gho_/ghu_/ghs_/ghr_)"},
		{reGitLabToken, "gitlab-token", "a GitLab access-token prefix (glpat-)"},
		{reAWSKeyID, "aws-key-id", "an AWS access-key ID (AKIA…)"},
		{nil, "pem-block", "an unencrypted PEM key block (-----BEGIN …-----)"},
		{reJWT, "jwt", "a JWT-shaped token (eyJ….….…)"},
	} {
		if t.re == nil {
			if hasPlaintextPEM(s) {
				return refuse(t.why, kit.ScanFinding{Rule: t.rule, Line: lineOf(s, strings.Index(s, "-----BEGIN")), Shape: "pem (armor)"})
			}
		} else if loc := t.re.FindStringIndex(s); loc != nil {
			m := s[loc[0]:loc[1]]
			return refuse(t.why, kit.ScanFinding{Rule: t.rule, Line: lineOf(s, loc[0]), Length: len(m), Shape: redactShape(m)})
		}
	}
	if line := plaintextSecretLine(raw, refs); line > 0 {
		return refuse("a DECRYPTED Kubernetes Secret (kind: Secret with a data/stringData value that is not ENC[AES256_GCM…]) — "+
			"sops-encrypt every value before committing", kit.ScanFinding{Rule: "decrypted-k8s-secret", Line: line, Shape: "k8s-plaintext-value"})
	}
	if reSopsEncVal.MatchString(s) || reSopsKey.MatchString(s) && reSopsField.MatchString(s) {
		at := reSopsEncVal.FindStringIndex(s)
		if at == nil {
			at = reSopsKey.FindStringIndex(s)
		}
		return refuse("a sops-encrypted secret block or ENC[ marker — cite sops material by path:line and describe it in words; never "+
			"quote its sops: footer or an ENC[…] envelope (a quotation is refused inside a code fence "+
			"too). Committed sops content must be a complete encrypted document.",
			kit.ScanFinding{Rule: "sops-block", Line: lineOf(s, at[0]), Shape: "sops-marker"})
	}
	if rulingClaim {
		if err := refuseRulingClaim(surface, s); err != nil {
			return err
		}
	}
	checksums := append(append(goSumSpans(raw), sriSpans(raw)...), sopsDocumentSpans(raw)...)
	for _, loc := range reBase64ish.FindAllStringIndex(raw, -1) {
		r := run{raw: raw, lo: loc[0], hi: loc[1], text: raw[loc[0]:loc[1]], checksums: checksums, prev: prev}
		if slices.ContainsFunc(benignShapes, func(b benignShape) bool { return b.admits(r) }) {
			continue
		}
		return refuse(fmt.Sprintf("a %d-char high-entropy run (possible secret); %s", len(r.text), benignText()),
			kit.ScanFinding{Rule: "high-entropy-run", Line: lineOf(raw, r.lo), Length: len(r.text), Shape: redactShape(r.text)})
	}
	if at, pw := urlPassword(s); at >= 0 {
		return refuse("a URL carrying a password in its userinfo (scheme://user:<password>@host) — remove the credential; a placeholder "+
			"such as <token>, ${VAR}, $VAR or *** is accepted",
			kit.ScanFinding{Rule: "url-userinfo", Line: lineOf(s, at), Length: len(pw), Shape: "userinfo-password (" + runClass(pw) + ")"})
	}
	return nil
}

func lineOf(s string, at int) int {
	if at < 0 {
		return 1
	}
	return 1 + strings.Count(s[:at], "\n")
}

func runClass(s string) string {
	switch {
	case all(s, isDigit):
		return "digits"
	case all(s, isHex):
		return "hex"
	case all(s, func(c byte) bool { return isDigit(c) || c == '/' }):
		return "digits+/"
	}
	return "base64"
}

func redactShape(s string) string {
	if len(s) < 5 {
		return "… (" + runClass(s) + ")"
	}
	return s[:2] + "…" + s[len(s)-2:] + " (" + runClass(s) + ")"
}

// markerText is the text the credential markers are looked for in: armour that holds no secret, and the envelopes
// of a complete encrypted sops document, are made unrecognisable first.
func markerText(raw string) string {
	s := reArmorBegin.ReplaceAllStringFunc(raw, func(m string) string {
		rest := strings.TrimPrefix(m, "-----BEGIN")
		label := reArmorLabel.FindStringSubmatch(rest)
		if strings.Contains(rest, "PRIVATE KEY") || label != nil && !publicArmor[strings.TrimSpace(label[1])] {
			return m
		}
		return "-----begin" + rest
	})
	if len(sopsDocumentSpans(raw)) == 0 {
		return s
	}
	s = reSopsEncVal.ReplaceAllString(s, "enc[AES256_GCM,data:")
	return reSopsKey.ReplaceAllStringFunc(s, func(m string) string { return strings.Replace(m, "sops", "sops-recognised", 1) })
}

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	encryptedArmor = set("AGE ENCRYPTED FILE", "PGP MESSAGE")
	publicArmor    = set("AGE ENCRYPTED FILE", "PGP MESSAGE", "PGP PUBLIC KEY BLOCK", "PGP SIGNATURE", "SSH SIGNATURE",
		"CERTIFICATE", "TRUSTED CERTIFICATE", "X509 CRL", "CERTIFICATE REQUEST", "NEW CERTIFICATE REQUEST", "PUBLIC KEY",
		"RSA PUBLIC KEY", "DH PARAMETERS", "EC PARAMETERS", "OPENSSH ALLOWED SIGNERS", "SIGNED MESSAGE SIGNATURE")
)

func hasPlaintextPEM(s string) bool {
	labels := rePEMBegin.FindAllStringSubmatch(s, -1)
	for _, m := range labels {
		if !encryptedArmor[strings.TrimSpace(m[1])] {
			return true
		}
	}
	return len(labels) == 0 && strings.Contains(s, "-----BEGIN")
}

// urlPassword finds the first URL that carries a real password.
func urlPassword(s string) (at int, password string) {
	for pos := 0; pos < len(s); {
		m := reUserinfo.FindStringSubmatchIndex(s[pos:])
		if m == nil {
			break
		}
		for i := range m {
			m[i] += pos
		}
		pos = m[1]
		pw := s[m[4]:m[5]]
		bad := strings.LastIndexAny(s[m[2]:m[5]], "/?#[]")
		if bad < 0 && !isUserinfoPlaceholder(pw) {
			return m[0], pw
		}
		// The match ran over a path into a second URL: resume at that one.
		if bad += m[2]; bad-2 > m[0] && s[bad-2:bad+1] == "://" {
			pos = bad - 2
		}
	}
	return -1, ""
}

var reShellExpansion = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*|[0-9]|\{[^}]*\}|\([^)]*\))$`)

func isUserinfoPlaceholder(pw string) bool {
	if isPlaceholder(pw) || reShellExpansion.MatchString(pw) || strings.Trim(pw, "*.…") == "" ||
		slices.Contains([]string{"password", "passwd", "pass", "pw", "secret", "token"}, strings.ToLower(pw)) {
		return true
	}
	// A string concatenation in source code: "user:" + password + "@host".
	rest := strings.TrimPrefix(pw, `\`)
	return rest != "" && strings.IndexByte("\"'`", rest[0]) >= 0 && strings.HasPrefix(strings.TrimLeft(rest[1:], " "), "+")
}

func isPlaceholder(val string) bool {
	v := strings.TrimSpace(strings.Trim(strings.TrimSpace(val), `"'`))
	wrapped := func(open, end string) bool { return strings.HasPrefix(v, open) && strings.HasSuffix(v, end) }
	return wrapped("<", ">") || wrapped("${", "}") || wrapped("{{", "}}") || v == "REDACTED" || v == "PLACEHOLDER"
}

type span struct{ lo, hi int }

var (
	reGoSum      = regexp.MustCompile(`(?m)^[+\- ]?[ \t]*[^ \t\n]+[ \t]+v[^ \t\n]+[ \t]+h1:([A-Za-z0-9+/]{43}=)[ \t]*$`)
	reSRI        = regexp.MustCompile(`"?integrity"?[ \t]*:[ \t]*"?(sha256|sha384|sha512)-([A-Za-z0-9+/]+={0,2})"?`)
	sriDigestLen = map[string]int{"sha256": 44, "sha384": 64, "sha512": 88}
)

func goSumSpans(s string) (out []span) {
	for _, m := range reGoSum.FindAllStringSubmatchIndex(s, -1) {
		out = append(out, span{m[2], m[3]})
	}
	return out
}

func sriSpans(s string) (out []span) {
	for _, m := range reSRI.FindAllStringSubmatchIndex(s, -1) {
		if m[5]-m[4] == sriDigestLen[s[m[2]:m[3]]] {
			out = append(out, span{m[4], m[5]})
		}
	}
	return out
}

func decodes(s string) (n int, ok bool) {
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	return len(b), err == nil
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}
