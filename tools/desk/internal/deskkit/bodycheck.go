package deskkit

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/medici-finance/assay/deskcore/secretshape"
)

// bodycheck is the shared secret scan. It lives in deskkit because
// deskpost, deskpr, and deskreply all run it over any text they would write to
// GitHub. It is a seatbelt plus friction against ACCIDENTAL credential paste,
// not a complete exfiltration defence — a deliberately encoding adversary can evade
// pattern filters. There is NO override flag anywhere.
var (
	reGitHubToken = regexp.MustCompile(`(ghp_|github_pat_|ghs_|gho_|ghu_|ghr_)[A-Za-z0-9_]+`)
	reAWSKeyID    = regexp.MustCompile(`AKIA[0-9A-Z]{16}`)
	// reGitLabToken is a GitLab personal/project/group access token: the `glpat-` prefix
	// and a 20+ char body (#1642). The body is under runThreshold, so the entropy loop
	// never saw one; this arm is a TIGHTENING, not part of #1642's loosening.
	reGitLabToken = regexp.MustCompile(`glpat-[0-9A-Za-z_-]{20,}`)
	reJWT         = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	reBase64ish   = regexp.MustCompile(`[A-Za-z0-9+/=]{32,}`)
	reLowerHex    = regexp.MustCompile(`^[0-9a-f]+$`)
	reUpperHex    = regexp.MustCompile(`^[0-9A-F]+$`)

	// rePGPFingerprintAnchor recognises a sops PGP-recipient field IMMEDIATELY before a
	// high-entropy run: a `pgp:` or `fp:` key (optionally JSON-quoted) followed only by the
	// scaffolding a YAML/JSON scalar or a comma-list of fingerprints puts between the key and
	// this fingerprint — whitespace and newlines, block-scalar `>`/`|`, quotes, brackets,
	// list dashes, commas, and any earlier 40-hex fingerprints. It is applied to the surface
	// text BEFORE the run (so it ends on `$`), and it is the anchor isPGPFingerprint (Rule 3)
	// requires. It exempts NOTHING on its own: a bare uppercase-hex run with no recipient key
	// in front of it never matches, and the run's own shape is still checked by
	// isPGPFingerprint (exactly 40 UPPERCASE hex) before the anchor is even consulted.
	rePGPFingerprintAnchor = regexp.MustCompile(`(?is)(?:^|[\s"'{,\[-])(?:pgp|fp)"?\s*:[\s>|"'\[\],-]*(?:[0-9A-F]{40}[\s,"']+)*$`)

	// rePGPFingerprintLineTag is the SAME-LINE annotation arm of Rule 3 (#1161): one of the
	// words `fingerprint`, `fpr`, `pgp` or `gpg`, case-insensitively, standing at the start
	// of the line or behind a non-alphanumeric — so `key_fingerprint`, `--gpg-sign`,
	// `(pgp key)` and gpg's own `fpr:` colon record all count, while a word glued to a
	// letter or digit on its left (`keyfpr`, `x9gpg`) does not. It is applied to the ONE
	// line the run sits on, never the surrounding surface, and it admits nothing on its
	// own: isPGPFingerprint has already required the run to be EXACTLY 40 UPPERCASE hex
	// before this is consulted.
	rePGPFingerprintLineTag = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:fingerprint|fpr|pgp|gpg)`)

	// rePGPFingerprintAssignment is the assignment-glued form of the same arm: `=` is in
	// reBase64ish's class, so `FPR=<fingerprint>` reaches the loop as ONE run of 44 chars
	// (`FPR=` plus the 40 hex) rather than the bare 40-hex isPGPFingerprint measures. The
	// run is admitted only when the WHOLE of it is exactly one annotation word, one `=`,
	// and exactly 40 uppercase hex — `keyfpr=<hex>` (a glued word) and `fpr=<39 hex>` both
	// fail the anchors and keep the loop's own verdict.
	rePGPFingerprintAssignment = regexp.MustCompile(`^(?i:fingerprint|fpr|pgp|gpg)=[0-9A-F]{40}$`)

	// reDocExtension matches a DOC-file extension immediately after a run — the ".md",
	// ".txt", ".json", ".yaml" or ".yml" a doc PATH ends on, bounded so ".md" matches but
	// ".mdx"/".markdown" do not. It is the forward half of isDocPathHexSegment (Rule 1's
	// doc-extension arm): a 32-hex filename STEM followed by one of these is a doc path
	// segment, not a bare MD5-shaped token.
	reDocExtension = regexp.MustCompile(`^\.(md|txt|json|yaml|yml)([^A-Za-z0-9]|$)`)

	// rePEMBegin captures the LABEL of a PEM / ASCII-armor BEGIN line so the scanner can
	// tell an UNENCRYPTED key block (which it must refuse) from an ENCRYPTED one (which is
	// ciphertext, safe to commit at rest — see encryptedArmorLabels).
	rePEMBegin = regexp.MustCompile(`-----BEGIN ([A-Z0-9 ]+?)-----`)

	// reK8sSecretKind identifies a Kubernetes Secret manifest and reK8sSecretData the
	// `data:`/`stringData:` mapping that carries its values. A Secret whose values are
	// NOT sops ciphertext is a DECRYPTED Secret — k8s `data:` is base64 ENCODING, not
	// encryption, so those values are plaintext — and committing one is exactly the leak
	// the sanctioned sops-encrypt-then-commit flow exists to prevent (#778). A short
	// base64'd password slips the 32-char high-entropy rule entirely, so this positive
	// detection catches what entropy alone misses.
	//
	// The optional leading `[+-]` is load-bearing, not cosmetic. The surface that
	// actually carries a committed Secret is deskpr's BRANCH DIFF, where every line is
	// prefixed `+`/`-`; an anchor of `^\s*` alone would make this rule fire only on a
	// manifest pasted into a body and never on the commit that #778 is about. It also
	// covers the YAML sequence form (`- kind: Secret`).
	//
	// The optional quoting, trailing comma and trailing `#` comment are load-bearing for
	// the same reason: they are what the manifest looks like on the surfaces it actually
	// arrives on. A `kind: Secret # app creds` line and the PRETTY-PRINTED JSON that
	// `kubectl get secret -o json` emits — `"kind": "Secret",` with `"data": {` below it —
	// are the two commonest accidental-paste shapes, and an anchor of `\s*$` against a
	// bare unquoted key silently missed BOTH. Measured before this tolerance was added:
	// the trailing-comment form and both JSON forms carrying the same plaintext value
	// were ADMITTED while the bare YAML form refused.
	reK8sSecretKind = regexp.MustCompile(`(?m)^[+-]?\s*"?kind"?\s*:\s*["']?Secret["']?\s*,?\s*(#.*)?$`)
	reK8sSecretData = regexp.MustCompile(`(?m)^[+-]?(\s*)"?(data|stringData)"?\s*:\s*\{?\s*$`)
	// reK8sSecretEntry matches one `key: value` entry of such a mapping; group 1 is the
	// indent (used to tell an entry from the dedented line that ends the mapping),
	// group 2 the key, group 3 the scalar value (empty for a block scalar). The optional
	// quotes on the key cover the JSON form of the same mapping.
	reK8sSecretEntry = regexp.MustCompile(`^[+-]?(\s*)"?([A-Za-z0-9_.\-]+)"?\s*:[ \t]*(.*)$`)

	// The sops-DOCUMENT signature. These no longer drive a refusal ARM of ScanSurface —
	// #778 removed the blanket "contains a sops block" refusal, because ciphertext
	// committed at rest is the sanctioned flow. They remain because structured.go still
	// needs them to RECOGNISE a sanctioned document (sanctionedSopsDocument) and to
	// neutralise its markers on the marker surface.
	//
	// reSopsKey and reSopsField together form that signature. A real sops file carries a
	// line-anchored `sops:` mapping key AND, nested under it, a sops-metadata field (mac /
	// lastmodified / unencrypted_suffix / kms / gcp_kms / azure_kv / pgp / age). Prose that
	// merely says the word "sops" has neither shape, so requiring BOTH drops the bare-word
	// false positive.
	//
	// reSopsEncVal matches the STRUCTURAL start of a sops encrypted VALUE — the AES256-GCM
	// marker followed by the envelope's mandatory first field, `data:` — NOT the bare marker
	// substring. sops writes every encrypted value as `ENC[…,data:…,iv:…,tag:…,type:…]`, so a
	// real lone value pasted outside a sanctioned document (still refused by design) always
	// carries `data:` right after the marker, while PROSE that merely NAMES the marker while
	// describing the scanner — "keys on an ENC[…] marker" — has no `data:` after it. Anchoring
	// on that field is what drops the fifth #781 false positive: the refusal arm below keys on
	// this marker, so it now refuses structural ciphertext rather than the substring — exactly
	// the lone-value shape it refused before, and no longer a description of it. The same
	// anchored marker drives neutraliseSopsMarkers (structured.go), a length-preserving rename
	// over an already-recognised sanctioned document; its replacement carries the `data:` tail
	// so the rename keeps the surface byte-for-byte the same length.
	reSopsEncVal = regexp.MustCompile(`ENC\[AES256_GCM,data:`)
	reSopsKey    = regexp.MustCompile(`(?m)^\s*"?sops"?\s*:`)
	reSopsField  = regexp.MustCompile(`(?m)^\s*"?(mac|lastmodified|unencrypted_suffix|kms|gcp_kms|azure_kv|pgp|age)"?\s*:`)
)

// encryptedArmorLabels are the ASCII-armor BEGIN labels whose body is CIPHERTEXT rather
// than a plaintext secret. The scan exists to catch UNENCRYPTED secrets pasted in the
// clear; encrypting a secret at rest and committing it is the sanctioned pattern, so
// these blocks are not refused and their armored base64 body is exempt from the
// high-entropy scan (#778).
//
// Every OTHER `-----BEGIN` block is still refused: RSA/EC/OPENSSH/DSA/bare PRIVATE KEY,
// CERTIFICATE — and, deliberately, `ENCRYPTED PRIVATE KEY` as well. A PKCS#8
// passphrase-encrypted key is NOT in this list even though it is technically ciphertext:
// its confidentiality rests entirely on a passphrase that offline cracking attacks, the
// scan cannot see how strong that passphrase is or whether it was committed alongside,
// and #778's actual requirement is sops-encrypted Secrets (age/pgp/sops) — admitting
// PKCS#8 buys that requirement nothing and widens what may be committed in exchange.
// Keep this list to formats whose ciphertext is bound to a KEY the repo does not hold.
var encryptedArmorLabels = map[string]bool{
	"AGE ENCRYPTED FILE": true,
	"PGP MESSAGE":        true,
}

const (
	// runThreshold mirrors reBase64ish's {32,}: the length at which a base64ish run is
	// long enough to hold a credential and is therefore scanned.
	runThreshold = 32
	// maxOpaqueInPath is how much NON-word-shaped material a path-like run may carry in
	// total before the exemption is denied. It is deliberately equal to runThreshold: if
	// the opaque segments of a run, concatenated, would themselves meet the run threshold,
	// the run could be a secret wearing slashes and must be scanned.
	maxOpaqueInPath = runThreshold
	// maxDigitRun bounds a digit group inside a word-shaped segment. Digits carry ~3.3
	// bits each, so short groups (ports, years, `python311`) are noise; a long unbroken
	// digit run is not name material (it could be an account or card number).
	maxDigitRun = 12
	// maxIssueDigits bounds a single group in an issue-number slash-list (isIssueNumberList,
	// Rule 2). Issue/PR numbers are 1–6 digits even in the largest tracked repos; a group of
	// 7+ digits is a numeric TOKEN wearing slashes (an account/card number, an id), not a
	// tracker reference, and stays refused — the paired positive's 8-digit groups prove it.
	maxIssueDigits = 6
	// minLowerWord is the shortest lowercase run that reads as a word rather than as
	// base64 debris. `tools`, `api`, `src` qualify; the `b` of `bPxRfi…` does not.
	minLowerWord = 3
	// maxWordSegment caps how long a PATH SEGMENT may be and still be treated as name
	// material at all, however word-shaped it looks. Real segments are short —
	// `Widget` is 6, `ConfigurationManager` is 20 — so 48 is far
	// above any legitimate name while keeping a degenerate run (a 200-character
	// lowercase stretch, which is word-SHAPED but is not a word) on the opaque budget
	// where the length gate can refuse it. It is enforced by looksLikeWords (the path-segment
	// caller); wordDecomposition itself no longer caps length, so isIdentifierLike can apply
	// its own, wider cap — see maxIdentifierRun.
	maxWordSegment = 48
	// maxIdentifierRun caps how long a BARE run may be and still be treated as a single
	// identifier by isIdentifierLike. Real Go identifiers are long but bounded — the longest
	// test names in this repo run into the 50s of characters
	// (`TestLeadingZeroTagsDoNotCollideWithTheirCanonicalForm` is 53) — so 100 sits well above
	// any legitimate name while still refusing a random base64 run that happens to decompose.
	//
	// Putting the cap HERE, on the bare-identifier caller, rather than in wordDecomposition
	// (where it used to sit at maxWordSegment and refused those legitimate long test names,
	// #781 class) is deliberate and SAFE: for a bare identifier the security bar is the
	// decomposition itself (words>=2 && camel), and a LONGER cap is strictly HARDER for random
	// base64 to clear, not easier — every extra character is another chance for a lone capital,
	// an ALL-CAPS stretch, or short lowercase debris to disqualify the whole run. The tight
	// maxWordSegment cap stays on looksLikeWords, where a path SEGMENT that overruns it should
	// spend opaque budget rather than be admitted.
	maxIdentifierRun = 100
	// maxBareAssignKey bounds the variable-name half of a `key=value` shell assignment
	// that is NOT itself word-shaped (see isAssignmentLike). Shell scratch variables in
	// Verify/Evidence command text are one or two characters — `f=`, `d=`, `p=` — and a
	// key this short can contribute at most two characters of opaque material, far under
	// runThreshold. A longer key must earn its exemption by being word-shaped.
	maxBareAssignKey = 2
	// maxCapsAssignKey bounds the ALL-CAPS key isCapsKeyAssign accepts in front of an
	// already-exempt value (`TEST=`, `PGDATA=`, `HEAD=`). Env-var name parts are short
	// words; a longer ALL-CAPS stretch is opaque material in its own right.
	maxCapsAssignKey = 16
	// maxLowerIdentValue bounds the all-lowercase value isLowerIdentAssign admits behind a
	// word-shaped key (#9406). Recorded field values are one or two short words; a longer
	// letters-only stretch is opaque material in its own right.
	maxLowerIdentValue = 24
	// maxLowerIdentReadBack bounds how far isLowerIdentAssign reads back through the token
	// in front of a run to check the whole key for a credential stem (#9406). A recorded
	// field's prefix is a flag dash, a quote or a short glued list; 256 bytes is room for
	// five maxWordSegment words with their joiners. Past it the run refuses (fail closed),
	// and the bound keeps each run's read-back, and so the scan, linear in the input.
	maxLowerIdentReadBack = 256
	// lowerIdentLead is the closed set of bytes that may stand before a run
	// isLowerIdentAssign admits; lowerIdentEnd the closed set that may end its value.
	lowerIdentLead = " \t\n\r`'\"([{,;-"
	lowerIdentEnd  = " \t\n\r`'\")]},;:"
	// minAcronym / maxAcronym bound the ALL-CAPS run that wordDecomposition will accept as
	// ONE word unit (see shortAcronymUnit). A 1-letter "acronym" is a lone capital — the
	// shape a truncated token ends on — and carries no acronym meaning; a 5+ letter ALL-CAPS
	// stretch is the shape that keeps an AWS key's `EXAMPLEKEY` and a webhook token's
	// `XXXXXXXX…` tail opaque, so it stays refused. Between those two bounds sit essentially
	// every acronym real code writes: `CI`, `ID`, `PR`, `OK`, `PDF`, `JSON`, `HTTP`, `CRLF`.
	minAcronym = 2
	maxAcronym = 4
	// maxAcronymUnits is how many short ALL-CAPS acronym units ONE run may spend. Real
	// identifiers carry one — `Test|CIRequired…Policy`, `Test|PDFIsByte…Renders` (elided;
	// see shortAcronymUnit for why this file spells long identifiers with a `|` and a `…`);
	// the handful in this repository that carry two do so at the cost of staying
	// refused, which is the price of the budget. Random base64, by contrast, needs several
	// lucky caps runs to decompose at all, so the budget is where most of the relaxation's
	// cost on token material is bought back — see TestShortAcronymCostsAlmostNothing.
	maxAcronymUnits = 1
	// maxVersionDigits bounds the digit group behind the `V` that versionUnit admits as one
	// word unit (`V1`, `V10`). Version tags in identifiers are one or two digits; a longer
	// group behind a capital is token material.
	maxVersionDigits = 2
)

// sopsCiteRemedy is appended to every sops-block refusal, on every surface (#2060). It is
// the one sanctioned way to refer to sops material in prose: cite where it is and say what
// is wrong with it. It is deliberately surface-agnostic — the same arm refuses a review
// body, a comment, a PR body and a branch diff, and the remedy reads correctly on each — so
// no caller has to classify its surface to get it. TestBodyCheckSopsCiteRemedy pins it on
// every surface and every outbound kind.
const sopsCiteRemedy = " — cite sops material by path:line and describe it in words; never " +
	"quote its sops: footer or an ENC[…] envelope (a quotation is refused inside a code fence " +
	"too). Committed sops content must be a complete encrypted document."

// SurfaceBody is the default surface name — the PR/issue/comment body most callers scan.
const SurfaceBody = "body"

// BodyCheck REFUSES (Refused → exit 5) any body that looks like it carries a
// credential, and returns nil for a clean body. It refuses on:
//   - GitHub token prefixes ghp_ / github_pat_ / ghs_ / gho_
//   - AWS access-key IDs (AKIA + 16 upper-alnum)
//   - an UNENCRYPTED PEM key block ("-----BEGIN … PRIVATE KEY-----", CERTIFICATE, …).
//     An age/pgp ASCII-armor block is ciphertext, not a plaintext secret, and is NOT
//     refused (see hasPlaintextPEM and encryptedArmorLabels, #778).
//   - eyJ-prefixed 3-segment JWT shapes
//   - a DECRYPTED Kubernetes Secret (see decryptedK8sSecret, #778): a `kind: Secret`
//     manifest with a data/stringData mapping in which ANY value is not sops
//     ciphertext. k8s `data:` is base64 ENCODING, not encryption, so such a value is
//     plaintext, and a short one clears no entropy threshold. A Secret every one of
//     whose values is ENC[AES256_GCM…] is sops-encrypted and passes. The rule is
//     PER-VALUE: one encrypted field elsewhere in the document does not license a
//     plaintext field beside it. A bare `sops:` metadata mapping is not itself a
//     secret and is no longer refused (#585).
//   - a URL whose userinfo carries a password (scheme://user:<password>@host, or
//     scheme://:<password>@host with no username) that is not a placeholder (see
//     urlUserinfoAt). It runs after every other arm, so a surface that
//     trips another arm too keeps that arm's rule id.
//   - any run of ≥32 base64ish chars, EXCEPT a run an entry of the benign-shape
//     registry admits (benignShapes in benignshapes.go). Each entry declares its context
//     (the run alone, its line, or a recognised artifact such as go.sum, an SRI integrity
//     field or a sanctioned sops document), the issue that admitted it, the corpus or
//     in-test examples it admits, and the refusals that bound it; the registry's tests
//     prove every entry is bounded and that no entry reaches a literal arm. The refusal
//     message and the tools README render their list of exempt shapes from the same
//     entries.
//
// Test vectors for BOTH directions (SHAs and paths pass, every credential pattern —
// including one wearing a path disguise — refuses) are exercised by this package's tests.
func BodyCheck(body []byte) error { return ScanSurface(SurfaceBody, body) }

// ScanSurface is BodyCheck with the SURFACE named in the refusal message.
//
// A tool that scans more than one surface before it writes — deskpr scans the PR title,
// the branch name and the branch diff, not just the body — used to report every refusal
// as a "body" problem whichever surface actually tripped. #328 is the cost:
// the trigger was in the branch diff, two full diagnostic rounds went into finding that
// out, and the first two attempts were spent rewriting a body that was never the problem.
// A refusal that misidentifies its own surface converts a one-line fix into an
// investigation, so surface is a required argument of the scan rather than a decoration
// callers may add afterwards.
//
// surface is a short noun phrase used verbatim ("PR body", "PR title", "branch name",
// "branch diff vs origin/main"). The DETECTION is identical on every surface; only the
// message differs.
func ScanSurface(surface string, content []byte) error {
	return scanSurface(surface, content, true, benignShapes)
}

// ScanSurfaceSecrets is ScanSurface WITHOUT the impersonated-human-ruling guard: every
// credential arm and the high-entropy loop run exactly as in ScanSurface, in the same
// order, with the same refusal messages; only the ruling-claim check is skipped.
//
// It exists for one caller shape: a DIFF surface, where the two checks need DIFFERENT
// line directions. The secret arms deliberately read every line of a diff — added,
// removed and context — because a credential on a removed or context line is still
// sitting in the repository's history and working tree, and #778's committed-Secret
// class arrives on exactly that surface. The ruling-claim guard must NOT read removed
// lines: a deletion cannot introduce a forged ruling (only ADDED text can claim a
// human's voice), so scanning the removal direction false-positives on every
// retirement/cleanup branch that deletes an old attribution line — and, because the
// impersonation guard is non-overridable BY DESIGN (see scanoverride.go), that false
// positive is a hard stop with no audited way through, on a branch whose whole point
// is to REMOVE the attributions. A diff-scanning caller therefore runs this over the
// full diff and ScanSurfaceRulingClaim over the added lines only.
//
// Do not reach for this on a NON-diff surface: a body, title or branch name has no
// removal direction, and ScanSurface (which includes the ruling-claim guard) is the
// correct scan there.
func ScanSurfaceSecrets(surface string, content []byte) error {
	return scanSurface(surface, content, false, benignShapes)
}

// ScanSurfaceRulingClaim runs ONLY the impersonated-human-ruling guard
// (impersonation.go) over content — the other half of the diff-surface split described
// on ScanSurfaceSecrets. It reads the same marker surface ScanSurface hands the guard,
// so a claim's verdict is identical whichever entry point evaluates it.
//
// The caller owns the direction narrowing: hand this the ADDED lines of a diff (never
// the removed ones), with the leading `+` markers stripped so line-start positioning
// (rulingClaimPrefixRe) and per-line citation checks (citedRelay) see the lines as they
// exist in the file.
func ScanSurfaceRulingClaim(surface string, content []byte) error {
	if surface == "" {
		surface = SurfaceBody
	}
	if name, found := ImpersonatedRulingClaim(markerSurface(string(content))); found {
		return impersonationRefusal(surface, name)
	}
	return nil
}

// scanSurface is the shared engine behind ScanSurface and ScanSurfaceSecrets.
// rulingClaim selects whether the impersonated-human-ruling guard runs; its position
// in the arm order — after the literal-marker arms, before the high-entropy loop — is
// unchanged from when it was inlined, so refusal precedence on a surface tripping more
// than one arm is exactly what it was.
//
// reg is the benign-shape registry the high-entropy loop walks. Production passes the one
// registry value, benignShapes; a test passes a modified copy to prove each entry is
// bounded (benignshapes_test.go).
// semantic: S-publication-scan
func scanSurface(surface string, content []byte, rulingClaim bool, reg []benignShape) error {
	return scanSourceSurface(surface, content, rulingClaim, reg, nil, nil)
}

func scanSourceSurface(surface string, content []byte, rulingClaim bool, reg []benignShape, pair sourcePair, refs []DiffLineRef) error {
	if surface == "" {
		surface = SurfaceBody
	}
	// TWO VIEWS OF THE SAME SURFACE.
	//
	//   raw  every byte, exactly as the caller handed it over. The high-entropy-run loop at
	//        the bottom reads this, minus whatever the registry's artifact entries account for.
	//   s    the MARKER SURFACE: raw with every marker that structured recognition has
	//        already accounted for neutralised. The literal-marker arms below read this.
	//
	// Normalising the SURFACE rather than editing the arms is deliberate, and it is what
	// makes this file maintainable through the tools it guards. Both markers below are
	// substrings of the detector's OWN SOURCE and of its own refusal messages, so any diff
	// touching them carries them on an added AND a removed line — and, because the scan reads
	// three lines of diff context, on lines the branch does not even change. That is
	// #380: four PRs went around deskpr rather than through it, and #328's
	// closing note is that a guard which fires on its own routine edit gets routed around
	// rather than fixed. Every arm below is therefore byte-for-byte what it was; what
	// changed is what they are handed. See markerSurface for what is neutralised and why
	// each neutralisation is safe.
	// The workpad marker line (workpad.go) is exempt from every arm
	// below by EXACT LINE match, applied before `raw` is even computed from `content` so
	// it is invisible to the high-entropy loop as well as the literal-marker arms. It is a
	// fixed, public, content-free string that will legitimately appear, quoted, in this
	// package's own tests and in a PR body describing the feature — the same #380
	// self-reference problem the two neutralisations below exist for, applied to a marker
	// this file did not carry when #380 was written.
	raw := StripWorkpadMarkerLine(string(content))
	if len(raw) != len(content) {
		refs = nil // A normalized surface cannot prove a complete file.
	}
	s := markerSurface(raw)
	switch {
	case reGitHubToken.MatchString(s):
		return RefusedFinding("refused: "+surface+" contains a GitHub token prefix (ghp_/github_pat_/gho_/ghu_/ghs_/ghr_)",
			regexFinding("github-token", s, reGitHubToken))
	case reGitLabToken.MatchString(s):
		return RefusedFinding("refused: "+surface+" contains a GitLab access-token prefix (glpat-)",
			regexFinding("gitlab-token", s, reGitLabToken))
	case reAWSKeyID.MatchString(s):
		return RefusedFinding("refused: "+surface+" contains an AWS access-key ID (AKIA…)",
			regexFinding("aws-key-id", s, reAWSKeyID))
	case hasPlaintextPEM(s):
		return RefusedFinding("refused: "+surface+" contains an unencrypted PEM key block (-----BEGIN …-----)",
			&ScanFinding{Rule: "pem-block", Line: lineOf(s, strings.Index(s, "-----BEGIN")), Shape: "pem (armor)"})
	case reJWT.MatchString(s):
		return RefusedFinding("refused: "+surface+" contains a JWT-shaped token (eyJ….….…)",
			regexFinding("jwt", s, reJWT))
	// decryptedK8sSecret reads `raw`, NOT the marker surface `s`, and it is the one arm
	// that must. Every other arm fires on a MARKER, so neutralising a marker that
	// structured recognition has already accounted for is exactly right for them. This arm
	// asks the opposite question — is this value ciphertext or is it plaintext? — and
	// neutraliseSopsMarkers rewrites `ENC[AES256_GCM` to lowercase on `s` for any
	// sanctioned document. Reading `s` therefore made a CORRECTLY sops-encrypted Secret
	// look decrypted and refused it: a false positive on the exact artifact #778 exists to
	// let through, caught by the corpus fixture neg-sops-encrypted-manifest.
	case k8sDiffLine(raw, refs) > 0:
		return RefusedFinding("refused: "+surface+" contains a DECRYPTED Kubernetes Secret "+
			"(kind: Secret with a data/stringData value that is not ENC[AES256_GCM…]) — "+
			"sops-encrypt every value before committing",
			&ScanFinding{Rule: "decrypted-k8s-secret", Line: k8sDiffLine(raw, refs), Shape: "k8s-plaintext-value"})
	// The sops arm STAYS, and #778 is still satisfied. An earlier draft of this branch
	// deleted it outright on the reasoning that ciphertext at rest is sanctioned. Deleting
	// it opens false negatives the entropy loop structurally cannot cover: a sops IMITATION
	// and a bare `sops:` footer carry no base64 run over the 32-char threshold, so the loop
	// never looks at them and the arm was the only thing refusing them.
	//
	// The narrowing #778 actually needs is already done, one layer down: markerSurface
	// neutralises these markers on `s` for a document sanctionedSopsDocument has RECOGNISED
	// (full envelope grammar plus the document signature plus encrypted content outside the
	// metadata block). A genuine encrypted-at-rest manifest therefore never reaches this
	// arm, and everything wearing the shape without earning it still does.
	//
	// The refusal NAMES ITS REMEDY (sopsCiteRemedy, #2060), and the remedy is a citation,
	// not a narrower rule. A reviewer whose verdict quotes sops material from the diff it
	// reviews trips this arm by design — a review body is prose, and a quotation is exactly
	// the pasted-envelope / bare-footer shape this arm exists to refuse — so the sanctioned
	// way through is to point at the material (`path:line`) and describe it, never to
	// reproduce it. No marker-only exemption was added for review surfaces: a footer quoted
	// without a payload is the pos-sops-imitation shape, which must keep refusing.
	case reSopsEncVal.MatchString(s) || (reSopsKey.MatchString(s) && reSopsField.MatchString(s)):
		return RefusedFinding("refused: "+surface+" contains a sops-encrypted secret block or ENC[ marker"+sopsCiteRemedy,
			&ScanFinding{Rule: "sops-block", Line: sopsLine(s), Shape: "sops-marker"})
	}
	// A sops-ENCRYPTED value (ENC[AES256_GCM,…]) is no longer refused on sight (#778):
	// this scan catches UNENCRYPTED secrets, and sops ciphertext committed at rest is
	// the sanctioned flow. What replaces the blanket refusal is NARROWER, not absent —
	// decryptedK8sSecret above refuses a Secret with any plaintext value, and the
	// high-entropy loop below exempts a run only when it lies WHOLLY INSIDE a span some
	// recogniser has anchored on a structural marker.
	//
	// WHAT THIS SCAN THEREFORE NO LONGER CATCHES, stated rather than capped silently:
	//   - a plaintext secret parked in a sops `unencrypted_suffix` field OUTSIDE a
	//     `kind: Secret` manifest has exactly the coverage any other plaintext has (the
	//     token / AWS-key / unencrypted-PEM / bare-base64 checks, all still active) and no
	//     more; a SHORT one, under the 32-char run threshold, is not caught. That is the
	//     same blind spot every short plaintext has, recorded here rather than claimed
	//     closed.
	//   - ciphertext-shaped material inside a complete ENC[…] bracket, a complete
	//     age/pgp armor block, or the marker-anchored digest fields of a recognised
	//     structured format is not inspected further. A secret smuggled INTO one of those
	//     exact grammars is out of scope by construction; each recogniser is anchored and
	//     length-exact so that "a marker somewhere nearby" never suffices.
	//   - decryptedK8sSecret is LINE-ORIENTED, so it sees a Secret only in the shapes a
	//     line-anchored regex can reach: block YAML and pretty-printed JSON, with or
	//     without diff markers, quoting, a trailing comma or a trailing comment. Two
	//     shapes are measured ADMITTED and are NOT covered: a Secret serialised as
	//     COMPACT single-line JSON (`{"kind":"Secret","data":{…}}`), and a YAML FLOW
	//     mapping (`data: {password: …}`). Both put the whole mapping on one line, which
	//     the entry/indent walk cannot decompose; covering them needs a real YAML/JSON
	//     parse rather than a wider regex, which is its own change. A LONG value in
	//     either shape still refuses on entropy; a SHORT one is admitted, which is the
	//     same blind spot recorded above for short plaintext generally.
	//   - A data/stringData mapping is judged against the kind of the DOCUMENT it sits in
	//     (k8sOwnerIndex, #7893): a mapping nested under a non-Secret object, such as a
	//     custom resource's `spec.configuration.data`, is that object's setting, not Secret
	//     data, and a Secret elsewhere in the same text no longer arms the rule for it. A
	//     plaintext credential placed in such a nested mapping therefore has exactly the
	//     coverage plaintext in any non-Secret document has (the prefix, AWS key ID, JWT,
	//     PEM and high-entropy arms) and no more: a SHORT one is admitted, the same blind
	//     spot recorded above. A document with no kind, an item of a bare List without its
	//     own kind, and anything under a Secret, a typed list or an unreadable kind are
	//     never narrowed.
	//   - The `kind:`/`data:` match is CASE-SENSITIVE, matching Kubernetes' own
	//     case-sensitivity. `kind: secret` or `Data:` is therefore admitted by this rule —
	//     measured — but such a manifest is not a Secret Kubernetes would accept either,
	//     and any plaintext in it has exactly the coverage plaintext in any other
	//     document has. This is a deliberate grammar match, not an oversight.

	// Impersonated human-ruling guard (impersonation.go). This write
	// path never posts as a human, so a body claiming a configured human's ruling BY
	// NAME — "Decision (Alex, ...)", "Ruling: ... — Alex", "I (Alex) have decided" — is
	// refused categorically, independent of whether the claim happens to be true.
	// Skipped when the caller scans a surface whose removal direction must not be read
	// (rulingClaim false — see ScanSurfaceSecrets); such a caller runs
	// ScanSurfaceRulingClaim over the added lines instead.
	if rulingClaim {
		if name, found := ImpersonatedRulingClaim(s); found {
			return impersonationRefusal(surface, name)
		}
	}
	// The high-entropy loop. A run is admitted only when an entry of the benign-shape
	// registry admits it (benignshapes.go); every other run of the class refuses. The
	// registry's artifact entries find their spans ONCE over the whole surface, before the
	// loop, so a recognised field is judged by its FORMAT rather than by the run's own shape.
	//
	// The ciphertext exemption is the sops-document entry's ALONE. An earlier draft of #778
	// also exempted anything inside a complete `ENC[AES256_GCM,…]` bracket or a complete
	// armor block (isEncryptedMaterial). That is too wide, and the corpus proves it: a
	// lone envelope pasted into prose, a sops footer whose only envelope is its own `mac:`,
	// and an armored blob outside any sops document were all ADMITTED. The pass has to be
	// earned by the FULL envelope grammar PLUS the document signature — see
	// sanctionedSopsDocument — never by a bracket or a BEGIN line in isolation.
	walk := newBenignWalk(reg, raw)
	for _, loc := range reBase64ish.FindAllStringIndex(raw, -1) {
		if _, ok := walk.admitting(raw, loc[0], loc[1], pair); ok {
			continue
		}
		run := raw[loc[0]:loc[1]]
		return RefusedFinding(fmt.Sprintf(
			"refused: %s contains a %d-char high-entropy run (possible secret); %s",
			surface, len(run), benignRefusalText(reg)),
			&ScanFinding{Rule: "high-entropy-run", Line: lineOf(raw, loc[0]), Length: len(run), Shape: redactShape(run)})
	}
	// The url-userinfo arm runs LAST, so every refusal above keeps its rule id and message;
	// it only refuses a surface that would otherwise have returned nil. A password carried
	// in a URL's userinfo (scheme://user:<password>@host) is a credential at any length,
	// so the 32-char run threshold above is no measure of it. See urlUserinfoAt.
	if at, pw := urlUserinfoAt(s); at >= 0 {
		return RefusedFinding("refused: "+surface+" contains a URL carrying a password in its "+
			"userinfo (scheme://user:<password>@host) — remove the credential; a placeholder "+
			"such as <token>, ${VAR}, $VAR or *** is accepted",
			&ScanFinding{Rule: "url-userinfo", Line: lineOf(s, at), Length: len(pw),
				Shape: "userinfo-password (" + runClass(pw) + ")"})
	}
	if name, line := issuedToken(s); name != "" {
		return RefusedFinding("refused: "+surface+" contains a "+name+" — remove the credential",
			&ScanFinding{Rule: "issued-token", Line: line, Shape: name})
	}
	return nil
}

// issuedToken finds a credential whose form only its issuer makes, in the list that every tool
// shares. The other entries of that list also match prose about a secret, or a marker that an arm
// above has judged with its context.
func issuedToken(s string) (name string, line int) {
	for l := range strings.Lines(s) {
		line++
		switch name = secretshape.Of(l); name {
		case "", "private key", "authorization header", "login in an address", "value of a secret name":
		default:
			return name, line
		}
	}
	return "", 0
}

// urlUserinfoAt returns the byte offset and password of the first URL in s whose userinfo
// carries a real password, or -1 when there is none. It matches with reURLUserinfo, the
// same pattern Scrub redacts with (scrub.go), so the two agree on what a userinfo
// credential is. A match is NOT a credential when:
//   - either half holds '/', '?', '#', '[' or ']': RFC 3986 never allows these in
//     userinfo, so the match ran past a URL's authority (a host:port followed by a path or
//     query that has an '@' in it) or is not a URL at all (a regular expression);
//   - its password half is a placeholder: isPlaceholderSecretValue's forms (<token>,
//     ${VAR}, {{…}}, REDACTED, PLACEHOLDER), a shell expansion ($VAR, $(cmd)), a mask or
//     elision made only of '*', '.' and '…', or the bare word naming the field
//     (password, passwd, pass, pw, secret, token: the user:password@host of a usage
//     line);
//   - is source concatenation: an optional backslash, a quote, then '+' (the shape a Go or
//     shell string building the URL around a variable leaves behind).
//
// The username half is never judged, and may be empty: a password-only userinfo
// (scheme://:<password>@host) is judged on its password like any other. A username-only
// form (user@host, x-access-token@…) has no ':' before the '@' and does not match at all.
//
// A skipped match does not end the search inside it: a URL nested in a longer one's path or
// query (https://host:8080/cb?next=scheme://user:<password>@host) is judged on its own
// userinfo. See userinfoResume.
func urlUserinfoAt(s string) (int, string) {
	for pos := 0; pos < len(s); {
		m := reURLUserinfo.FindStringSubmatchIndex(s[pos:])
		if m == nil {
			break
		}
		for i := range m {
			m[i] += pos // offsets into s, not into the searched tail
		}
		pw := s[m[4]:m[5]]
		bad := strings.LastIndexAny(s[m[2]:m[5]], "/?#[]")
		if bad >= 0 {
			bad += m[2] // an offset into s
		}
		if bad < 0 && !isUserinfoPlaceholder(pw) {
			return m[0], pw
		}
		pos = userinfoResume(s, m, bad)
	}
	return -1, ""
}

// userinfoResume returns where urlUserinfoAt searches next after skipping the match m
// (submatch offsets into s). bad is the offset of the last '/', '?', '#', '[' or ']' inside
// the match's user and password halves, or -1 when it has none.
//
// A skipped match can hold a further URL: a link whose own host:port is followed by a path
// or query that carries another scheme://user:<password>@host. Every userinfo match that
// begins inside the skipped one ends at the same '@', because the password half stops at the
// first '@' or whitespace. Such an inner match is a credential only when its own halves hold
// none of those characters, so it can only be the one whose "://" supplies the last of them:
// the search resumes at that "://" when it is there, and after the whole match otherwise.
// That reaches every match a rescan from each "://" in turn would, in one step and not one
// per "://", so a long run of repeated "://a:" fragments costs a single extra search.
func userinfoResume(s string, m []int, bad int) int {
	if bad >= 0 && bad-2 > m[0] && s[bad-2:bad+1] == "://" {
		return bad - 2
	}
	return m[1]
}

// reShellExpansion is a whole-value shell expansion: $NAME, $1, ${…} or $(…).
var reShellExpansion = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*|[0-9]|\{[^}]*\}|\([^)]*\))$`)

// isUserinfoPlaceholder reports whether a userinfo password is a stand-in rather than a
// secret (see urlUserinfoAt for the forms).
func isUserinfoPlaceholder(pw string) bool {
	if isPlaceholderSecretValue(pw) {
		return true
	}
	if reShellExpansion.MatchString(pw) {
		return true
	}
	if strings.Trim(pw, "*.…") == "" {
		return true
	}
	switch strings.ToLower(pw) {
	case "password", "passwd", "pass", "pw", "secret", "token":
		return true
	}
	rest := strings.TrimPrefix(pw, `\`)
	if rest != "" && strings.ContainsRune(`"'`+"`", rune(rest[0])) {
		return strings.HasPrefix(strings.TrimLeft(rest[1:], " "), "+")
	}
	return false
}

// isGitSHA reports whether run is an exactly-40 (sha1) or exactly-64 (sha256)
// lowercase-hex string — the one exemption to the high-entropy-run rule.
func isGitSHA(run string) bool {
	return (len(run) == 40 || len(run) == 64) && reLowerHex.MatchString(run)
}

// isPGPFingerprint is Rule 3, the PGP-key-fingerprint arm. It admits a run that is
// EXACTLY 40 UPPERCASE hex characters — the canonical OpenPGP v4 key-fingerprint shape —
// but ONLY when the surface NAMES it as one, in one of two ways:
//
//   - a `pgp:` or `fp:` recipient key precedes it in the surrounding surface, separated by
//     nothing but the scaffolding a YAML/JSON scalar or a comma-list of fingerprints puts
//     there (rePGPFingerprintAnchor). That is the shape a `.sops.yaml` creation-rules
//     `pgp:` recipient and a sops metadata `fp:` field both take;
//   - the SAME LINE carries one of the words `fingerprint`, `fpr`, `pgp` or `gpg`,
//     case-insensitively, as a standalone word (rePGPFingerprintLineTag) — before or after
//     the run. That is the shape a brief takes when it names a signing key in prose ("the
//     key fingerprint is …") and again inside a Verify-row command (`gpg --fingerprint …`),
//     neither of which wears a recipient field (#1161). The assignment-glued spelling
//     `FPR=<fingerprint>` reaches the loop as one 44-char run because `=` is in the base64
//     class; rePGPFingerprintAssignment admits exactly that spelling and nothing wider.
//
// Either way it is the shape isGitSHA structurally misses: isGitSHA requires LOWERCASE
// hex, so an uppercase fingerprint fell straight through to the high-entropy refusal.
//
// It is bounded HARD, the same way Rules 1 and 2 are:
//   - the run must be EXACTLY 40 UPPERCASE hex — a 40-char lowercase run is a git SHA and
//     already exempt; a mixed-case or non-hex 40-char run is not a fingerprint and keeps the
//     loop's own verdict (an AWS secret key is 40 mixed-case base64, so it never qualifies,
//     and no annotation word launders it); a 39/41-char run fails on length;
//   - a `pgp:`/`fp:` recipient key must PRECEDE it, or a fingerprint word must share ITS
//     line — a bare 40-uppercase-hex run with neither stays refused, since an uppercase
//     token in prose is exactly that shape, and a word on a NEIGHBOURING line does not
//     reach: the annotation is read from the one line the run sits on, never from the
//     surrounding surface.
//
// The anchor and the same-line word are what keep this from loosening the check: an
// uppercase-hex run is admitted only when it wears a name it did not earn, which is not a
// shape a pasted credential takes. TestPGPFingerprintExemption and
// TestBodyCheckPGPFingerprintAnnotatedLine pin both directions.
func isPGPFingerprint(raw string, start, end int) bool {
	run := raw[start:end]
	if rePGPFingerprintAssignment.MatchString(run) {
		return true
	}
	if len(run) != 40 || !reUpperHex.MatchString(run) {
		return false
	}
	if rePGPFingerprintAnchor.MatchString(raw[:start]) {
		return true
	}
	return rePGPFingerprintLineTag.MatchString(lineAround(raw, start, end))
}

// lineAround returns the ONE line of raw that the byte span [start, end) sits on — from the
// character after the previous newline (or the start of raw) to the character before the
// next one (or the end of raw). It is the surface Rule 3's same-line arm reads, and its
// bound IS the arm's bound: a neighbouring line's words are outside it by construction.
func lineAround(raw string, start, end int) string {
	ls := strings.LastIndexByte(raw[:start], '\n') + 1
	le := strings.IndexByte(raw[end:], '\n')
	if le < 0 {
		le = len(raw)
	} else {
		le += end
	}
	return raw[ls:le]
}

// isQuantifierGluedPath is Rule 4, the quantifier-glued-path arm. It admits a run that is
// ONE leading '+' followed by content that is ITSELF already exempt under Rule 1
// (isPathLike) — and nothing else.
//
// The false positive it clears: '+' is in the base64 alphabet, so it is in reBase64ish's
// character class, so a '+' written immediately in front of a path is read as the first
// character of that path's run. Two everyday shapes do exactly that and neither is base64:
//
//   - a REGEX QUANTIFIER. The Verify-row idiom `grep -cE -e '^FRESH +<path>'` — where ` +`
//     is "one or more spaces" — glues the quantifier onto the path behind it.
//   - a UNIFIED-DIFF add marker on a line whose content is a bare path. deskpr strips these
//     before scanning (#812), but deskevidence scans a whole merged BRIEF, where a quoted
//     diff is content, not transport syntax, and nothing strips it.
//
// Both then hit isPathLike's outright refusal of any run containing '+', so a path one
// character under the run threshold refused as soon as a '+' preceded it. The measured cost
// (#879) was that deskevidence scans the whole merged brief before appending its Evidence
// row, so a brief carrying such a Verify row could not receive an Evidence append through
// the sanctioned tool at all — the verifier correctly held rather than routing around the
// scan, and the brief's PR stalled behind it.
//
// It is bounded the same way Rules 1-3 are, and the bound is that the '+' is never itself
// the exemption:
//
//   - EXACTLY ONE '+' is stripped. A second one stays in the remainder, where isPathLike's
//     own '+'/'=' gate refuses it — so the arm cannot be walked forward one character at a
//     time into a general base64 exemption.
//   - the REMAINDER must satisfy isPathLike in full: it must contain '/', carry no '=', and
//     have its word-shaped segments outnumber its opaque ones. A '+' on a bare blob
//     (no '/') or on a #410 slash-layout draw (opaque segments dominate) stays refused.
//
// Because '+' carries no payload, this cannot admit any CONTENT that Rule 1 would not
// already admit with the '+' absent — it removes a one-character syntax artefact from the
// front of a run, and re-asks the existing question. TestQuantifierGluedPathExemption and
// the paired corpus artifacts (neg-regex-quantifier-glued-path,
// pos-token-wearing-a-leading-plus) pin both directions.
func isQuantifierGluedPath(run string) bool {
	rest, ok := strings.CutPrefix(run, "+")
	if !ok {
		return false
	}
	return isPathLike(rest)
}

// maxSubtestOpaque bounds the characters a Go subtest name may carry in tail segments
// that are NOT word-shaped: the same 2-4 letter budget a short acronym gets
// (maxAcronym). It is a TOTAL across every tail segment, not a per-segment allowance,
// so `…/ab/cd/ef/gh` cannot assemble a token out of short pieces.
const maxSubtestOpaque = maxAcronym

// maxSubtestTail caps the WHOLE subtest path after the first slash — every segment and
// the slashes between them — at half runThreshold. A tail that short is a fragment the
// scanner would never flag on its own, so gluing it behind an already-exempt head adds no
// run the scanner was holding back. Without it the word-shaped arm (looksLikeWords) has no
// cap below maxWordSegment, and a random all-lowercase run is one long "word": a 32-char
// lowercase tail behind a valid test name would pass (TestSubtestTailCostOnRandom). The
// longest tail the admitted fixtures need is 13 (`rejects/stale`).
const maxSubtestTail = runThreshold / 2

// isGoSubtestName reports whether run is a Go test name with a subtest path —
// `TestX/sub`, as `go test -run` and the test output print it — whose top-level name is
// itself an exempt identifier and whose subtest segments are words (Rule 7).
//
// Why it is needed: `/` is in the base64 alphabet, so the slash that joins a test name to
// its subtest makes ONE run of the two. A name like `TestSupersedeMarker…Rejects/no`
// (Verify Expect cells quote these verbatim) then reaches isPathLike, which reads the
// CamelCase head and the two-letter `no` as path segments — the head is too long, or
// carries an acronym, for looksLikeWords, and `no` is below minLowerWord — so the run has
// no more word segments than opaque ones and refuses. Without the `/no` the same head
// passes isIdentifierLike on its own.
//
// The exemption is earned by the parts, never by the slash:
//
//   - the head must open with a goTestPrefixes entry AND pass isIdentifierLike by itself,
//     i.e. it is already exempt as a bare run;
//   - the tail (everything after the first slash) is at most maxSubtestTail (16)
//     characters long;
//   - every tail segment must be non-empty and either word-shaped by the same test a
//     path segment gets (looksLikeWords) or a short lowercase-alphanumeric piece (`no`,
//     `go`, `v2`); the short pieces together may carry at most maxSubtestOpaque
//     characters.
//
// So the run can carry no more payload than an exempt identifier plus a 16-character
// tail — a sub-threshold fragment — of which at most four characters are not word-shaped.
// A credential glued behind a test name (`TestFoo/<token>`), a random head that merely
// starts with `Test`, and a tail split into many short pieces all still refuse
// (TestSubtestNameControls), and on uniformly random base64 runs the rule admits nothing
// (TestSubtestRuleCostOnRandom).
func isGoSubtestName(run string) bool {
	head, tail, ok := strings.Cut(run, "/")
	if !ok || len(tail) > maxSubtestTail || !hasGoTestPrefix(head) || !isIdentifierLike(head) {
		return false
	}
	opaque := 0
	for _, seg := range strings.Split(tail, "/") {
		switch {
		case seg == "":
			return false
		case looksLikeWords(seg):
		case len(seg) <= maxSubtestOpaque && isLowerAlnum(seg):
			opaque += len(seg)
		default:
			return false
		}
	}
	return opaque <= maxSubtestOpaque
}

// hasGoTestPrefix reports whether name opens with a goTestPrefixes entry followed by a
// non-lowercase character — the rule `go test` itself applies (`Testify` is not a test).
func hasGoTestPrefix(name string) bool {
	for _, p := range goTestPrefixes {
		if rest, ok := strings.CutPrefix(name, p); ok && rest != "" && !(rest[0] >= 'a' && rest[0] <= 'z') {
			return true
		}
	}
	return false
}

// isLowerAlnum reports whether s is non-empty and made only of lowercase ASCII letters
// and digits — the shape `go test` gives a short subtest name (`no`, `ok`, `v2`, `4xx`).
func isLowerAlnum(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// isDiffstatBar reports whether run is composed ENTIRELY of '+' — the change bar of a
// pasted `git diff --stat` line (`docs/x.md | 108 ++++…`), which reaches the run
// threshold on any change of roughly fifty lines (Rule 8). It is the twin of isAllEquals
// and safe for the same reason: a run of one repeated character carries no information,
// so it cannot encode a credential of any length. Only '+' is admitted — the reported
// shape — and a bar's '-' half is outside reBase64ish's charset already. A run of one
// repeated LETTER or DIGIT (`AAAA…`, `XXXX…`) is NOT admitted: those stay placeholder-
// or test-token-shaped material the scanner keeps refusing (TestDiffstatBarControls).
func isDiffstatBar(run string) bool {
	return run != "" && strings.Trim(run, "+") == ""
}

const (
	// maxGoDebugName is one past the longest setting name Go registers (27 characters
	// in go1.27's internal/godebugs table). A longer name stays refused.
	maxGoDebugName = 28
	// maxGoDebugNameDigits is the most digits Go puts in one setting name (6).
	maxGoDebugNameDigits = 6
	// maxGoDebugValue caps a setting's value at four digits. The build-info defaults
	// are all 0 or 1; the runtime also takes small sizes such as 8192.
	maxGoDebugValue = 4
)

// isGoDebugList reports whether the run at raw[start:] heads a Go GODEBUG settings
// list: `DefaultGODEBUG=` or `GODEBUG=`, then comma-joined `name=<digits>` settings
// (Rule 9, #6821). A committed build-info dump carries the list as a `build` row,
// `DefaultGODEBUG=<name>=1,<name>=0,…`. The comma is outside reBase64ish, so
// the list splits per setting, and only the head glued to the first setting can reach
// the threshold: that is 33 characters in the reported row. No other rule reads it. The
// key is mixed case, and the value carries a second '='.
//
// The exemption is bounded by the list's own grammar, never by the head alone:
//
//   - the head is a godebugHeads entry and the whole env name: a `_` or name byte in
//     front of it (`TOKEN_GODEBUG=`, `MYGODEBUG=`) refuses;
//   - the token is read on past the run through every name, base64 and comma byte, and
//     each comma-separated item must be one setting, so a glued `/`, `+`, third '=' or
//     non-setting item refuses;
//   - a setting name is lowercase letters and digits, opens with a letter, is at most
//     maxGoDebugName long, carries at most maxGoDebugNameDigits digits and at least one
//     letter outside a-f, so a mixed-case or hex run in the name position refuses;
//   - the value is 1 to maxGoDebugValue digits.
//
// A token written as the value (`DefaultGODEBUG=<base64>`, pos-godebug-token-value)
// has no `=<digits>` tail and refuses (TestBodycheckGoDebugControls). A random base64 run
// admits nothing, behind the head or not (TestBodycheckGoDebugOnRandom).
func isGoDebugList(raw string, start int) bool {
	end := start
	for end < len(raw) && (isEnvNameByte(raw[end]) || strings.IndexByte("+/=,", raw[end]) >= 0) {
		end++
	}
	head, list, ok := strings.Cut(raw[start:end], "=")
	if !ok || !slices.Contains(godebugHeads, head) || envNameAt(raw, start, head) != head {
		return false
	}
	for _, item := range strings.Split(strings.TrimSuffix(list, ","), ",") {
		if !isGoDebugSetting(item) {
			return false
		}
	}
	return true
}

// isGoDebugSetting reports whether item is one `name=<digits>` setting within
// Rule 9's bounds (see isGoDebugList).
func isGoDebugSetting(item string) bool {
	name, value, ok := strings.Cut(item, "=")
	if !ok || name == "" || len(name) > maxGoDebugName || name[0] < 'a' || name[0] > 'z' ||
		value == "" || len(value) > maxGoDebugValue || strings.Trim(value, "0123456789") != "" ||
		!isLowerAlnum(name) || !strings.ContainsAny(name, "ghijklmnopqrstuvwxyz") {
		return false
	}
	digits := 0
	for i := 0; i < len(name); i++ {
		if name[i] >= '0' && name[i] <= '9' {
			digits++
		}
	}
	return digits <= maxGoDebugNameDigits
}

// cnpgWaitArg is the one kubectl wait argument Rule 10 admits, without its leading
// dashes: CloudNativePG's ContinuousArchiving condition, as its v1.30.2 docs spell it.
const cnpgWaitArg = "for=condition=" + "ContinuousArchiving"

// isCNPGWaitArg reports whether the run raw[start:end] is the complete kubectl wait
// argument `--for=condition=` then `ContinuousArchiving` (Rule 10, #4284,
// DR-scan-admission). The argument is a fixed public string of 33 characters, one past
// runThreshold, and no other rule reads it: the value carries a second '='.
//
// The run must be exactly cnpgWaitArg, so no other condition name, glued token or case
// change is admitted. It must sit behind `--`, that behind the start of the surface or an
// argument delimiter (blank or quote), and end at the end of the surface or a delimiter.
// Every other run on the line, including the command's other operands, is still scanned
// on its own (TestBodycheckCNPGWaitPaired, TestBodycheckCNPGWaitOthers).
func isCNPGWaitArg(raw string, start, end int) bool {
	if raw[start:end] != cnpgWaitArg || start < 2 || raw[start-2:start] != "--" {
		return false
	}
	if start > 2 && !isArgDelim(raw[start-3]) {
		return false
	}
	return end == len(raw) || isArgDelim(raw[end])
}

// isArgDelim reports whether c ends a shell or markdown argument: a blank, a line break
// or a quote.
func isArgDelim(c byte) bool {
	return strings.IndexByte(" \t\r\n\"'`", c) >= 0
}

// regexFinding builds the explain ScanFinding for a literal-marker arm: the rule id, the
// 1-based line of the first match, its length and a redacted shape. It never carries the
// matched bytes — redactShape keeps only the two ends and the character class.
func regexFinding(rule, s string, re *regexp.Regexp) *ScanFinding {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return &ScanFinding{Rule: rule}
	}
	m := s[loc[0]:loc[1]]
	return &ScanFinding{Rule: rule, Line: lineOf(s, loc[0]), Length: len(m), Shape: redactShape(m)}
}

// sopsLine is the 1-based line of the first sops marker, for the sops arm's finding.
func sopsLine(s string) int {
	if loc := reSopsEncVal.FindStringIndex(s); loc != nil {
		return lineOf(s, loc[0])
	}
	if loc := reSopsKey.FindStringIndex(s); loc != nil {
		return lineOf(s, loc[0])
	}
	return 1
}

// isDocHashSegment reports whether seg is EXACTLY 32 lowercase-hex characters — a finding
// or date-hash directory/filename segment, the shape a 32-char MD5-style path component
// takes. It is the segment predicate behind Rule 1's slash arm in isPathLike; a bare
// 32-hex run (no path context) is NOT admitted by it, since isPathLike is only consulted
// on a run that already carries a '/'.
func isDocHashSegment(seg string) bool {
	return len(seg) == 32 && reLowerHex.MatchString(seg)
}

// isDocPathHexSegment is Rule 1's DOC-EXTENSION arm. It admits a run that
// is EXACTLY 32 lowercase hex characters when, in the surrounding surface, it is a filename
// STEM immediately followed by a doc extension (.md/.txt/.json/.yaml/.yml) AND it sits
// inside a real path — the maximal surrounding run of path characters contains a '/'. That
// is the shape `…/docs/streams/<stream>/2026-08-30-<32hex>.md` takes, where the '-'/'.'
// join the hex stem to its date and extension so reBase64ish reports the hex alone with no
// '/' of its own (the slash case keeps its '/' and is handled in isPathLike).
//
// It is bounded HARD by the paired positive pos-hex-token-wearing-a-doc-path: the run must
// be EXACTLY 32 hex (a 31/33/48-char run fails on length — an MD5-shaped token in prose is
// exactly that shape), the following characters must be a doc extension (a bare 32-hex run
// with nothing after it stays refused), and the surrounding token must be a real path (a
// 32-hex "hash" with no '/' around it is prose, and stays refused).
func isDocPathHexSegment(raw string, start, end int) bool {
	run := raw[start:end]
	if len(run) != 32 || !reLowerHex.MatchString(run) {
		return false
	}
	if !reDocExtension.MatchString(raw[end:]) {
		return false
	}
	lo, hi := pathTokenBounds(raw, start, end)
	return strings.ContainsRune(raw[lo:hi], '/')
}

// pathTokenBounds expands [start,end) over the maximal surrounding run of path characters
// [A-Za-z0-9._/-] and returns the resulting bounds — the whole path token the run sits in.
func pathTokenBounds(raw string, start, end int) (int, int) {
	lo, hi := start, end
	for lo > 0 && isPathTokenByte(raw[lo-1]) {
		lo--
	}
	for hi < len(raw) && isPathTokenByte(raw[hi]) {
		hi++
	}
	return lo, hi
}

// isPathTokenByte reports whether c is a filesystem/module PATH-token character: the
// base64ish alphanumerics plus the '.', '-', '_' and '/' that join a path's segments,
// stems, dates and extensions — but never '+' or '=', which no real path carries.
func isPathTokenByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
		c == '.' || c == '-' || c == '_' || c == '/'
}

// isIssueNumberList is Rule 2. It admits a run that is ONLY short numeric
// groups joined by '/', every group 1–maxIssueDigits digits — a slash-list of issue
// numbers (`#101/102/104/…`, whose leading '#' is outside the base64ish charset so the run
// starts at the first digit). A group longer than maxIssueDigits, or ANY non-digit
// character in the run, denies the exemption: that is a numeric TOKEN wearing slashes (the
// AWS-example lesson isPathLike is written around), bounded by the paired positive
// pos-digit-token-wearing-slashes (8-digit groups and bare numeric runs stay refused).
func isIssueNumberList(run string) bool {
	segs := strings.Split(run, "/")
	if len(segs) < 2 {
		return false // a single group is not a slash-LIST; a bare numeric run stays refused
	}
	sawGroup := false
	for _, seg := range segs {
		if seg == "" {
			continue // a leading/trailing/`//` slash carries no group
		}
		if len(seg) > maxIssueDigits {
			return false
		}
		for i := 0; i < len(seg); i++ {
			if seg[i] < '0' || seg[i] > '9' {
				return false
			}
		}
		sawGroup = true
	}
	return sawGroup
}

// minEnumWordLen / maxEnumWordLen bound one unit of an ALL-CAPS slash-list
// (isEnumSlashList, Rule 5, #966). A stream/status enum word is a handful of letters —
// `CANCELLED` (9) is about the longest this repo's own vocabulary uses — so a unit
// outside these bounds is opaque material wearing slashes, not an enum list. The floor
// keeps a lone letter (the shape a truncated or randomly-cased token leaves behind) off
// the exemption; every real enum/status word is at least two letters.
const (
	minEnumWordLen = 2
	maxEnumWordLen = 20
)

// isEnumSlashList is Rule 5 (#966). It admits a run that is ONLY short ALL-UPPERCASE
// words joined by '/' — a stream/status enum list (`PENDING/RUNNING/BLOCKED/DONE`, a
// Verify row citing a set of stream states) — mirroring isIssueNumberList's shape for
// NUMERIC groups (Rule 2) but for LETTER groups. The false positive it clears: a run of
// several 5+ letter ALL-CAPS words has no lowercase and no '/'-adjacent word-shape
// isPathLike or looksLikeWords will admit (an ALL-CAPS stretch is deliberately opaque
// everywhere else in this file, since it is exactly a webhook token's tail shape), so an
// enum list joined by '/' fell straight through to the high-entropy refusal with no other
// exemption able to reach it.
//
// It is bounded HARD, the same way Rule 2 is:
//   - every group must be [minEnumWordLen, maxEnumWordLen] characters, A-Z ONLY — no
//     digits, no lowercase, no punctuation beyond the '/' separators. A group outside the
//     length bounds, or carrying anything but an uppercase letter, denies the exemption
//     entirely — a real secret's mixed-case/digit material never qualifies;
//   - there must be at least two groups (a single ALL-CAPS word is not a LIST; a bare one
//     is already refused correctly by every other rule in this file, since a lone
//     acronym-shaped token in prose is exactly credential-tail shaped and must stay that
//     way — this rule only relaxes the SLASH-LIST shape, never a bare run).
func isEnumSlashList(run string) bool {
	segs := strings.Split(run, "/")
	if len(segs) < 2 {
		return false // a single group is not a slash-LIST; a bare ALL-CAPS run stays refused
	}
	sawGroup := false
	for _, seg := range segs {
		if seg == "" {
			continue // a leading/trailing/`//` slash carries no group
		}
		if len(seg) < minEnumWordLen || len(seg) > maxEnumWordLen {
			return false
		}
		for i := 0; i < len(seg); i++ {
			if seg[i] < 'A' || seg[i] > 'Z' {
				return false
			}
		}
		sawGroup = true
	}
	return sawGroup
}

// reK8sNamePrefix anchors isK8sUIDHexSegment's lookbehind: a lowercase-alnum word,
// starting with a letter, immediately at the end of the surface preceding a hyphen a hex
// segment sits behind. It is applied to the surface BEFORE the run (so it ends on `$`),
// the same anchoring shape rePGPFingerprintAnchor uses for Rule 3.
var reK8sNamePrefix = regexp.MustCompile(`([a-z][a-z0-9]*)-$`)

// isK8sUIDHexSegment is Rule 6 (#966). It admits a run that is EXACTLY 32 lowercase hex
// characters when it is immediately preceded, in the surrounding surface, by a hyphen and
// a NAME in k8sUIDPrefixes — the shape Kubernetes' own name generator builds for a
// PersistentVolumeClaim's bound PersistentVolume (`pvc-<uid>`) and for the other object
// kinds that suffix a UID or a template hash onto a base name the same way. A
// PersistentVolumeClaim UID quoted in a Verify/Evidence row is #966's own repro: it is
// already reviewed and merged, but every one of its 32-hex segments (the UUID with its
// dashes stripped, as Kubernetes itself renders a PV's bound name) reads as opaque
// high-entropy material with no other exemption able to reach it.
//
// It is bounded the same way Rules 1-5 are:
//   - the run must be EXACTLY 32 lowercase hex — the length isDocPathHexSegment already
//     uses for the doc-path class, so a 31/33-char run (an MD5-shaped token that merely
//     happens to sit near a hyphen) stays refused;
//   - the hyphen must sit DIRECTLY against the run — a bare 32-hex run with unrelated
//     text before it does not qualify;
//   - the NAME behind that hyphen must be a MEMBER of k8sUIDPrefixes, not merely
//     word-shaped: a real secret pasted as `token-<32hex>` or `key-<32hex>` stays
//     refused, since neither prefix is a Kubernetes object kind.
func isK8sUIDHexSegment(raw string, start, end int) bool {
	run := raw[start:end]
	if len(run) != 32 || !reLowerHex.MatchString(run) {
		return false
	}
	m := reK8sNamePrefix.FindStringSubmatch(raw[:start])
	if m == nil {
		return false
	}
	return k8sUIDPrefixes[m[1]]
}

// isPlaceholderSecretValue is Rule 3's per-value test: a data/stringData
// value that is a PLACEHOLDER, not a decrypted secret. An angle-bracket token `<…>`, a
// `${…}` or `{{…}}` template expression, or the literal word REDACTED/PLACEHOLDER is a
// template's stand-in for a value that will be filled at deploy time. Surrounding quotes
// are tolerated. One NON-placeholder value among placeholders still refuses (the loop in
// decryptedK8sSecretLine returns on it), which is what the paired positive
// pos-k8s-secret-literal-in-fence proves.
func isPlaceholderSecretValue(val string) bool {
	v := strings.TrimSpace(strings.Trim(strings.TrimSpace(val), `"'`))
	if v == "" {
		return false
	}
	switch {
	case strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">"):
		return true
	case strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}"):
		return true
	case strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}"):
		return true
	case v == "REDACTED" || v == "PLACEHOLDER":
		return true
	}
	return false
}

// isAllEquals reports whether run is composed ENTIRELY of '=' — the FOURTH exemption to
// the high-entropy-run rule (#781). '=' is in reBase64ish's
// charset (it is base64 padding), so a console-banner separator line —
// `echo "=================================="`, a 34-char run of '=' — clears the 32-char
// run threshold and, having no '/' and failing word-decomposition on its first character,
// is exempted by nothing above and refuses on ordinary shell scripts. deskpr scans deleted
// diff lines too, so a banner already on origin cannot be edited out of the
// refusal — only the scanner can distinguish it.
//
// This is safe because a run of only '=' carries ZERO data bytes: base64 '=' is padding,
// not payload, so an all-'=' run cannot encode a credential of any length. It is NOT the
// `VAR=secret` shell-assignment laundering shape (the AWS-secret-key guard in the tests):
// that run carries the secret's own base64 AFTER the '=', so it is never all-'='. The
// discriminator here is "the run has no non-padding character at all", which no real
// credential — and no assignment carrying one — can satisfy.
func isAllEquals(run string) bool {
	if run == "" {
		return false
	}
	for i := 0; i < len(run); i++ {
		if run[i] != '=' {
			return false
		}
	}
	return true
}

// hasPlaintextPEM reports whether s carries an UNENCRYPTED PEM / armor block — the only
// PEM material the scan refuses (#778). An age/pgp ASCII-armor block
// (encryptedArmorLabels) is ciphertext, not a plaintext secret, so it is allowed; every
// other WELL-FORMED `-----BEGIN …-----` naming private-key material — RSA/EC/OPENSSH/DSA/
// bare PRIVATE KEY, and PKCS#8 ENCRYPTED PRIVATE KEY — is refused by THIS arm.
//
// Two limits of this arm are stated rather than assumed, because both were measured and
// neither is what an earlier draft of this comment claimed:
//
//   - The truncated-header clause is WHOLE-SURFACE, not per-occurrence: it fires only
//     when the surface carries a `-----BEGIN` AND no well-formed header anywhere on it.
//     What that actually admits and refuses was measured rather than assumed, because an
//     earlier draft of this comment claimed a flat "a truncated paste always refuses"
//     that is not what the code does:
//     `-----BEGIN` alone, no label            ADMITTED (neutralised as a benign
//     delimiter by stripBenignArmorDelimiters,
//     which is what keeps the detector's own
//     prose and quoted markers from tripping
//     it, #380)
//     `-----BEGIN RSA PRIVATE KEY`, no
//     closing dashes                          REFUSED
//     `-----BEGIN …-----` (prose ellipsis)    ADMITTED
//     The whole-surface shape was probed for the laundering it suggests — pairing a
//     truncated key paste with a well-formed benign block to suppress the clause — and
//     it does NOT launder: both orderings still refuse, because a non-allow-listed
//     well-formed label refuses on clause (a) in its own right.
//   - A public/ciphertext label (CERTIFICATE, PUBLIC KEY, and the rest of
//     armorCiphertextOrPublicLabels) is likewise not refused HERE. A realistic one still
//     refuses — measured — via the high-entropy loop on its payload, with an entropy
//     message rather than a PEM one.
func hasPlaintextPEM(s string) bool {
	for _, m := range rePEMBegin.FindAllStringSubmatch(s, -1) {
		if !encryptedArmorLabels[strings.TrimSpace(m[1])] {
			return true
		}
	}
	return strings.Contains(s, "-----BEGIN") && !rePEMBegin.MatchString(s)
}

// decryptedK8sSecret reports whether s carries a Kubernetes Secret manifest with at
// least one data/stringData value that is NOT sops ciphertext — a DECRYPTED Secret,
// which is the leak #778 is about. k8s `data:` is base64 ENCODING, not encryption, so
// such a value is plaintext to anyone who can read the file, and a short one (a
// base64'd password of a dozen characters) never reaches the 32-char high-entropy rule.
// That is why this is a POSITIVE detection rather than something entropy could cover.
//
// The test is PER VALUE. The first version of this rule asked only whether the marker
// `ENC[AES256_GCM` occurred anywhere in the whole document, which meant a single
// encrypted field switched the rule off for every other field beside it: a `kind:
// Secret` carrying one ENC[…] value and one SHORT plaintext value — precisely the
// sops `unencrypted_suffix` shape — passed clean, with the short value under the
// entropy threshold as well. Partial encryption now protects only the fields that are
// actually encrypted.
//
// It errs toward refusal in both directions where it cannot be sure. A Secret whose
// data mapping yields no readable entries (values elided, a comment, an unusual layout)
// is refused rather than passed: an unreadable mapping is a could-not-check, and a
// could-not-check must never report clean. Diff markers are tolerated on every line
// because the surface that carries a committed Secret is deskpr's branch diff.
//
// Rule 3 adds a TEMPLATE carve-out at the VALUE level, never a
// "skip fenced blocks" rule (a fence is where a real manifest gets pasted): a value that
// is a PLACEHOLDER (isPlaceholderSecretValue — `<…>`, `${…}`, `{{…}}`, REDACTED,
// PLACEHOLDER) is a template's stand-in, not a decrypted value, and is passed like an
// ENC[…] value. The test stays PER VALUE, so ONE literal value among placeholders keeps
// the refusal — the paired positive pos-k8s-secret-literal-in-fence proves it.
func decryptedK8sSecret(s string) bool {
	return k8sLine(s) > 0
}

// k8sLine is decryptedK8sSecret's line-returning form: it returns the 1-based line of the
// first DECRYPTED value (or of the unreadable data mapping), or 0 when the Secret is clean
// / absent. The switch arm reads it so the explain finding can name WHERE the plaintext
// value is; decryptedK8sSecret is the boolean wrapper the tests exercise directly.
func k8sLine(s string) int {
	return k8sDiffLine(s, nil)
}

// k8sDiffLine is k8sLine with optional DiffLineIndex refs. With nil refs (PR bodies,
// comments, the outbound push check) it reads only the whole-text owner index. With
// refs that align one-to-one with s, a data mapping the whole-text readings cannot place
// may still be proven by indexedK8sFiles, which honours only complete new files carrying
// Git new-file provenance. The refs can only narrow the refusal, never widen it.
func k8sDiffLine(s string, refs []DiffLineRef) int {
	if !reK8sSecretKind.MatchString(s) {
		return 0
	}
	lines := strings.Split(s, "\n")
	var owners, files *k8sOwnerIndex // built on first use: most texts never reach a data mapping
	for i, line := range lines {
		m := reK8sSecretData.FindStringSubmatch(strings.TrimRight(line, " \t\r"))
		if m == nil {
			continue
		}
		mapIndent, sawEntry := len(m[1]), false
		if owners == nil {
			owners = newK8sOwnerIndex(lines)
		}
		if owners.ownedByOtherKind(i, m[2]) {
			continue // a YAML parse proves this mapping's owning object is not a Secret
		}
		if files == nil && len(refs) != 0 {
			files = indexedK8sFiles(lines, refs)
		}
		if files != nil && files.ownedByOtherKind(i, m[2]) {
			continue // the complete new file's own YAML proves a non-Secret owner
		}
		for j := i + 1; j < len(lines); j++ {
			body := strings.TrimRight(lines[j], " \t\r")
			if strings.TrimSpace(strings.TrimLeft(body, "+- ")) == "" {
				continue // a blank (or bare-marker) line does not end the mapping
			}
			e := reK8sSecretEntry.FindStringSubmatch(body)
			if e == nil || len(e[1]) <= mapIndent {
				break // not an entry, or dedented back out of the mapping
			}
			sawEntry = true
			val := strings.TrimSpace(e[3])
			if strings.Contains(val, "ENC[AES256_GCM") {
				continue
			}
			if isPlaceholderSecretValue(val) {
				continue // Rule 3: a placeholder is a template stand-in, not a decrypted value
			}
			if isBlockScalarIndicator(val) && blockScalarEncrypted(lines, j+1, len(e[1])) {
				continue
			}
			return j + 1 // 1-based line of the first decrypted value
		}
		if !sawEntry {
			return i + 1 // could-not-check: a Secret data mapping we could not read
		}
	}
	return 0
}

// isBlockScalarIndicator reports whether a YAML scalar value is empty or one of the
// block-scalar introducers, i.e. the value lives on the following indented lines.
func isBlockScalarIndicator(val string) bool {
	switch val {
	case "", "|", "|-", "|+", ">", ">-", ">+":
		return true
	}
	return false
}

// blockScalarEncrypted reports whether the block-scalar body starting at lines[from],
// indented deeper than keyIndent, is ciphertext — a sops ENC[…] value or an age/pgp
// armor block. Anything else counts as plaintext and refuses.
func blockScalarEncrypted(lines []string, from, keyIndent int) bool {
	encrypted := false
	for j := from; j < len(lines); j++ {
		body := strings.TrimRight(lines[j], " \t\r")
		if strings.TrimSpace(strings.TrimLeft(body, "+- ")) == "" {
			continue
		}
		indent := len(body) - len(strings.TrimLeft(strings.TrimLeft(body, "+-"), " \t"))
		if strings.HasPrefix(body, "+") || strings.HasPrefix(body, "-") {
			indent--
		}
		if indent <= keyIndent {
			break
		}
		if strings.Contains(body, "ENC[AES256_GCM") {
			encrypted = true
			continue
		}
		if m := rePEMBegin.FindStringSubmatch(body); m != nil && encryptedArmorLabels[strings.TrimSpace(m[1])] {
			encrypted = true
			continue
		}
		if !encrypted {
			return false
		}
	}
	return encrypted
}

// isPathLike reports whether run is a path rather than a credential — the SECOND
// exemption to the high-entropy-run rule. `/`, letters and digits are all valid base64
// characters, so `/Users/operator/work/example/slides`,
// `tools/desk/internal/deskkit/bodycheck` and a base64 blob are indistinguishable by
// charset alone. A run is exempted when ALL of:
//
//  1. it contains at least one `/`. A credential is normally one unbroken token, so a
//     40-char GitHub/hex/base64 secret with no slash is refused by this alone.
//  2. it contains no `+` or `=` — the base64 special and padding characters, which a
//     genuine path segment never carries.
//  3. the slash-separated segments that are NOT word-shaped (see looksLikeWords), taken
//     together, total fewer than maxOpaqueInPath characters. A git-SHA segment counts as
//     non-opaque, since a bare SHA is already exempt above.
//
// (3) is the security-bearing rule and it is what makes this narrower than a length-only
// segment gate. HISTORY, because both previous versions were wrong in opposite
// directions and the next maintainer needs to see the shape of the trap:
//
//   - The ORIGINAL rule required the run to be anchored at `^/(Users|home|private|tmp|opt)/`
//     and every segment to be <32 chars. The anchor refused every repo-relative
//     `file:line` reference — which is the finding format desk review bodies are REQUIRED
//     to use — and every Go module path. Review bodies dense with evidence could not
//     post; the refusals then consumed the outward-write budget, starving the queue
//     (#209, #1255). It also refused this repo's own `go test` output,
//     which the methodology mandates as Evidence.
//   - The FIRST fix (#1261) dropped the anchor and kept only "every segment <32
//     chars". That is too wide: it no longer requires anything path-SHAPED, so a token
//     whose slashes merely fall in convenient places is exempted. Its reviewer
//     demonstrated five regressions against the anchored rule, the sharpest being an AWS
//     **secret access key** — 40 base64 chars that routinely contain `/`, whose segments
//     are all under 32. `AKIA…` (the access key ID) is caught by reAWSKeyID above; the
//     secret access key is a different string and was NOT caught. That reviewer also
//     showed the structural discriminators it had considered — case-transition density,
//     mean segment length — genuinely cannot separate `Documentation/Backend/ConfigurationPanel`
//     from that key: both are 40 chars, 3 segments, mean segment 12.7, mixed case.
//
// Rule (3) separates them on a different axis, and that is the point: not "how random do
// these characters look" (they look identical) but "are the segments built out of
// WORDS". `Documentation`, `Backend` and `ConfigurationPanel` decompose into word units;
// `wJalrXUtnFEMI`, `K7MDENG` and `bPxRfiCYEXAMPLEKEY` do not, and their lengths sum past
// the run threshold.
//
// Empty segments (`//` in a URL run, a trailing `/` on a directory reference) are skipped
// rather than rejected: they carry no material, and rejecting them was an early draft of
// the #1261 fix that re-created the bug on `//localhost/api/v2/state/deployments`
// and on `pkg/service/internal/api/handlers/`. Both are pass cases below.
//
// RESIDUAL GAP — MEASURED, NOT ASSERTED. This paragraph used to end "…which no real
// credential format does". #410 measured that clause and it is false: under
// rule (3) alone, 3.07% of runs in the published AWS example key's own slash layout were
// admitted. Rule (4) below is the response. The residual that remains after it is stated
// with its sample size by TestPathRuleDifferential, and is a number in this file's tests
// rather than a sentence in its comments — precisely because a maintainer reasons from
// what a comment like the old one asserts.
//  4. once ANY opaque material is present, the word-shaped segments must OUTNUMBER the
//     opaque ones. This is the #410 rule and it closes the residual the
//     paragraph above used to call closed.
//
// RULE (4), and why the paragraph above was wrong. #410 measured the residual instead of
// asserting it: over 2,000,000 runs forced into the published AWS example key's own 13/7/18
// slash layout, rule (3) alone ADMITTED 3.07% — one in thirty-three — because a random
// seven-character segment reads as word-shaped often enough to drop the opaque total to 31,
// one under the budget. The claim "which no real credential format does" was false of the
// single credential format this rule names.
//
// The mechanism is a LONE lucky segment rescuing a run that is otherwise wholly opaque, so
// rule (4) is written against that mechanism rather than against the layout: a genuine path
// is mostly words with the occasional `v2` or hash directory among them, while a credential
// wearing slashes is mostly opaque with the occasional lucky draw among them. Counting
// segments — not characters — separates the two without touching the character budget that
// rule (3) already spends on real paths.
//
// It is deliberately the SEGMENT-COUNT axis and not a character RATIO. A ratio
// (`opaque*2 < len(run)`) also closes the #410 class, but it newly refuses ordinary paths
// that carry one long opaque component — a build-output directory named after a content
// hash, a cache path — and the false-positive direction is the expensive one here (#209,
// #1255: refusing `file:line` references starved the desk's write budget). The differential
// behind both statements, in both directions with its sample sizes, is
// TestPathRuleDifferential.
func isPathLike(run string) bool {
	if !strings.Contains(run, "/") {
		return false
	}
	if strings.ContainsAny(run, "+=") {
		return false
	}
	opaque, wordSegs, opaqueSegs, hexSegs := 0, 0, 0, 0
	segs := strings.Split(run, "/")
	for i, seg := range segs {
		if seg == "" || isGitSHA(seg) {
			continue
		}
		// Rule 1 (SLASH arm). An EXACTLY-32-lowercase-hex segment that is FOLLOWED BY '/'
		// (a non-final segment, or one before a trailing slash) is a finding/date HASH
		// DIRECTORY (`…/findings/<32hex>/README`), not opaque token material — the same way
		// a git SHA segment is skipped above. Two bounds, both load-bearing:
		//   (a) DIRECTORY position only. The brief's statement is "followed by `/` and a
		//       further word-shaped segment", so a run ENDING in `<32hex>` (before whatever
		//       non-`/word` follows it, e.g. a `.bin`) is NOT admitted here; the final-segment
		//       DOC-extension case is isDocPathHexSegment's, checked in the loop.
		//   (b) counted separately so the exemption is CONDITIONAL on a word-shaped neighbour
		//       (below): a run of hex segments with no word around it stays refused — the
		//       paired positive pos-hex-token-wearing-a-doc-path's `<32hex>/<32hex>.md`
		//       exercises both bounds.
		if isDocHashSegment(seg) && i < len(segs)-1 {
			hexSegs++
			continue
		}
		if looksLikeWords(seg) {
			wordSegs++
			continue
		}
		opaque += len(seg)
		if opaque >= maxOpaqueInPath {
			return false
		}
		// A short all-DIGIT segment counts toward the character budget but not toward the
		// segment COUNT. `docs/reports/2026/07/30/…` is three such segments in a row, and
		// counting them as opaque made rule (4) refuse every dated report path in this
		// repo's own docs tree — measured, in the false-positive half of
		// TestPathRuleDifferential, which is why this carve-out exists at all. Digits are
		// path STRUCTURE (dates, versions, ports, ids), they are bounded by maxDigitRun,
		// and a credential's opaque spans are not all-digit: over the #410 population the
		// chance a rescuing segment is pure digits is (10/62)^7, which is noise.
		if !isShortDigitRun(seg) {
			opaqueSegs++
		}
	}
	// A 32-hex segment earns its path exemption only WITH a word-shaped neighbour: a run of
	// hex segments alone (or hex among only opaque segments) is a token wearing slashes, not
	// a doc path, and stays refused. This is the SLASH-arm bound the doc-extension arm gets
	// from length-exactness and the surrounding '/'.
	if hexSegs > 0 && wordSegs == 0 {
		return false
	}
	if opaqueSegs > 0 && wordSegs <= opaqueSegs {
		return false
	}
	return true
}

// isShortDigitRun reports whether seg is entirely digits and short enough to be path
// structure rather than payload — see isPathLike's rule (4) for why the distinction is
// counted rather than budgeted.
func isShortDigitRun(seg string) bool {
	if seg == "" || len(seg) > maxDigitRun {
		return false
	}
	for i := 0; i < len(seg); i++ {
		if seg[i] < '0' || seg[i] > '9' {
			return false
		}
	}
	return true
}

// isIdentifierLike reports whether run reads as a single bare identifier built entirely
// out of words — the THIRD exemption to the high-entropy-run rule (#253).
//
// Go test names routinely clear the 32-char run threshold in CamelCase —
// `HonoredFilterLeavesTripwireSilent` is 33 — with no `/` anywhere to trigger
// isPathLike's exemption above; a review body naming the tests it exercises trips the
// high-entropy refusal on ordinary prose. This reuses wordDecomposition — the same
// word-decomposition that already separates a path segment like `Widget`
// from an AWS secret access key's `bPxRfiCYEXAMPLEKEY` does the identical job on a whole
// run instead of a slash-delimited piece of one, for the same structural reason —
// the scan rejects on the FIRST lone capital, ALL-CAPS stretch, or 1-2 char lowercase
// debris (a capital plus ONE lowercase is debris too, unless the pair is one of the
// two-letter English words in twoLetterWords), which is what uniformly random MIXED-case
// base64 material produces almost immediately. (LOWERCASE random material does not
// produce those shapes — that is the hole the capital-led requirement below closes.)
// A genuine identifier decomposes cleanly into CamelCase word units.
//
// UNLIKE looksLikeWords (one word unit is enough for a path SEGMENT — `tools`,
// `internal` — because a path supplies its own word boundaries via `/`), this requires
// AT LEAST TWO word units. A bare run has no such external boundary, and without this a
// single unbroken lowercase span of up to maxWordSegment characters — exactly the shape
// of a lowercased hex/hash string, e.g. a 32-char run one character short of the git-SHA
// exemption — decomposes as ONE long "word" and would be wrongly exempted. Requiring two
// units is also true to the actual bug report: every real CamelCase Go test name is a
// compound of several words, never one.
//
// It ALSO requires at least one word unit to be capital-led (a CamelCase word, not an
// all-lowercase run). The two-word floor alone stops only an UNBROKEN lowercase span:
// realistic lowercase token material — a hex hash, a base36 token — carries short digit
// groups, and every digit group ends one letter-word unit and starts another, so a
// 32-char lowercase md5-shaped value decomposes into FIVE word units and slipped the
// floor (demonstrated end-to-end through BodyCheck in the #582 review:
// both a bare lowercase hex value and a lowercase base36 token in prose were admitted).
// The pre-existing refuse case "32-char lowercase hex is too short to be an exempt sha"
// did not catch this because its fixture is one repeated letter pair — an unbroken span,
// ONE word — while real hex always carries digits. The capital-led requirement keeps the
// exemption on its actual bug class: every #253 repro identifier is CamelCase. No
// legitimate name shape is lost: a genuine multi-word lowercase name carries `_`/`-`
// separators, which are outside the base64 charset, so it never forms one 32+ char run
// in the first place — a separator-free lowercase run of that length is token-shaped,
// not name-shaped, and refusing it is the seatbelt doing its job.
//
// This does not widen the path exemption: a run containing `/`, `+` or `=` already fails
// the decomposition in its default case, so isIdentifierLike never overlaps with — or
// substitutes a weaker test for — isPathLike's slash-aware opaque-budget accounting.
//
// A short ALL-CAPS acronym is admitted as ONE word unit — the `OK` of `…SilenceAsNotOK`,
// the `HTTP` of `…RequestSpeaksHTTP`, the `CI` of `Test|CIRequired…Policy`,
// the `PDF` of `Test|PDFIsByte…Renders` — when it is 2-4 letters long and it
// either CLOSES the run or is followed immediately by a capital-led CamelCase word (see
// shortAcronymUnit). The run then rides on the strength of its word-shaped body and the
// maxIdentifierRun cap governs its length.
//
// #203 widened this from CLOSING-position-only, and the paragraph it replaced — which
// called the mid-run case an acceptable residual — was measured and is not: ~120 of this
// repository's OWN Go test identifiers were refused on an acronym that happens to sit in
// the middle (`…CIRequired…`, `…IDFormat…`, `…HTTPClient…`, `…CRLFBody…`). A shipped test
// name cannot be reworded without renaming the test, so that was a hard stop on ordinary
// prose about ordinary code. See shortAcronymUnit for the survey, the four bounds that keep
// the widening off token material, and why #203's alternative — requiring a secret-shaped
// prefix before entropy may refuse — was rejected as a loss of existing detection.
//
// KNOWN RESIDUAL GAPS, documented rather than claimed closed. All still refuse once the run
// clears 32 characters:
//   - a 5+ letter ALL-CAPS stretch anywhere (`…HTTPSProxy…`, `…CORRECTNESSLane`, an AWS
//     key's `EXAMPLEKEY`) — this is exactly the bound that keeps a webhook token's
//     `XXXXXXXX…` tail opaque, so widening it is the one direction that would cost real
//     detection;
//   - a short acronym adjacent to DIGITS rather than to a word (`abcdEFGH1234…`) — the
//     anchoring requirement, and the reason random material does not ride this exemption.
//     The one digit-adjacent unit admitted is a lone `V` plus 1-2 digits between words
//     (`…Test|V1|Desks…`, see versionUnit); any other capital before digits (`S3`) still
//     refuses;
//   - a short acronym that OPENS the run (`PS|Native…`, `CI|Required…`) — the backward
//     anchor and after-a-word bound, pinned by identLeadAcr and a committed mutation entry.
//     Admitting it removes that bound, which is a control change for a recorded ruling, not
//     a fix (#1642);
//   - a capital followed by exactly one lowercase that is not an English word (`…NoOp…`,
//     `…HumanStampRe…`) — twoLetterWords' closed-list rule, deliberately not widened to
//     general abbreviations (see its comment for the measured cost of doing so).
//
// A name that hits one of these must be reworded or broken across the line, which — unlike
// a recorded Evidence command (#775) or a shipped test identifier (#663) — is available to
// the author of prose ABOUT the name even when renaming the symbol is not.
func isIdentifierLike(run string) bool {
	if len(run) > maxIdentifierRun {
		return false
	}
	ok, words, camel := wordDecomposition(run, true /* allowShortAcronym */)
	return ok && words >= 2 && camel
}

// isAssignmentLike reports whether run is a `key=value` shell assignment whose VALUE is
// itself already exempt — the FOURTH exemption to the high-entropy-run rule (#775).
//
// The Verify/Evidence rows this methodology mandates quote the exact command that was
// run, and the recurring idiom is a scratch variable holding a path:
//
//	f=docs/streams/…/version-scheme.md; test -f "$f" && …
//
// The base64ish run there is `f=docs/streams/…/version` — 35 characters in full, over
// the threshold. (Long spans are elided with `…` throughout this comment so the comment
// itself does not trip the PRE-fix scanner on the diff that introduces the fix. It is the
// same bootstrap the split fixtures in this package's tests work around, recorded at
// scanSecret40 there.) isPathLike refuses it at its `+=` gate, because `=` is base64 padding
// and a genuine path segment never carries one; isIdentifierLike refuses it in the
// default case for the same character. So the row could not be posted at all, and it
// could not be reworded either: rewriting a recorded Evidence command after the fact to
// dodge the scanner desyncs the audit trail from what was actually run (#775).
//
// SECURITY SHAPE — this is a prefix STRIP, not a new exemption. The value half must
// independently satisfy isGitSHA, isPathLike or isIdentifierLike — exactly the bar it
// would have to clear standing alone, no weaker and no stronger; all this function adds
// is permission to ignore a short or word-shaped `key=` in front of it. The git-SHA arm
// is there for that "no stronger" half: a bare SHA is exempt, and the methodology quotes
// SHAs constantly, so `base=<sha>` must not refuse what `<sha>` alone permits.
// The concrete guard-strength case is an AWS secret
// access key wearing the same idiom — `f=wJalrXUtnFEMI/…/bPxRfiCYEXAMPLEKEY`. The
// key half is fine, but the value is the bare AWS key, which isPathLike already refuses
// on opaque budget, so the run still refuses. That row is in the tests by name, because
// #1261's table once asserted a shell-assigned AWS key was "still caught" when in truth
// only the stray `=` was catching it.
//
// Three narrow conditions, each load-bearing:
//
//  1. The split is at the FIRST `=`, and the value may not contain another. This is what
//     keeps base64 PADDING out: `data=ZGVhZGJlZWZkZWFkYmVlZg==` has `=` in its value and
//     is refused, as is any `a=b=<secret>` nesting.
//  2. The key is either at most maxBareAssignKey characters (`f`, `d`, `p` — real shell
//     scratch variables, and at most two characters of opaque material) or word-shaped
//     under looksLikeWords (`file`, `manifest` — name material, not credential material).
//     `AWS_SECRET_ACCESS_KEY=<key>` reduces to a run keyed `KEY`, which is three
//     characters of ALL-CAPS: too long to be bare, not word-shaped, so refused here too.
//     ALL-CAPS keys are isCapsKeyAssign's, which reads the full name back from the line.
//  3. The value carries no `+` either. isPathLike and isIdentifierLike both already
//     refuse `+`; the check is restated here on purpose, so that a future loosening of
//     either predicate cannot quietly open a padding-bearing route through this one.
func isAssignmentLike(run string) bool {
	eq := strings.IndexByte(run, '=')
	if eq <= 0 || eq == len(run)-1 {
		return false // no `=`, nothing before it, or nothing after it
	}
	key, val := run[:eq], run[eq+1:]
	if len(key) > maxBareAssignKey && !looksLikeWords(key) {
		return false
	}
	if strings.ContainsAny(val, "+=") {
		return false
	}
	return isGitSHA(val) || isPathLike(val) || isIdentifierLike(val)
}

// isDigestKeyAssign reports whether run, starting at offset start in raw, is the tail of
// an ALL-CAPS digest assignment — `ARG BASE_DIGEST_HEX=<sha256>` reaches the loop as
// `HEX=<sha256>`, because `_` is outside the run class (#1642). It is narrower than
// isAssignmentLike on every axis, and each condition is load-bearing (#1643 review):
//
//  1. The VALUE must be a git SHA (40/64 lowercase hex) — never a path or an identifier.
//  2. The key tail is on the closed digestKeys list, or is `HEX` directly behind one.
//  3. The FULL env-var name, read back from raw across `_`, contains no credentialStems
//     entry, so a credential-named variable is refused whatever its tail.
func isDigestKeyAssign(raw string, start int, run string) bool {
	eq := strings.IndexByte(run, '=')
	if eq <= 0 || !isGitSHA(run[eq+1:]) {
		return false
	}
	name := envNameAt(raw, start, run[:eq])
	if hasCredentialStem(name) {
		return false
	}
	segs := strings.Split(name, "_")
	tail := segs[len(segs)-1]
	if tail == "HEX" && len(segs) >= 2 {
		tail = segs[len(segs)-2]
	}
	for _, k := range digestKeys {
		if tail == k {
			return true
		}
	}
	return false
}

// reArchPinHead is everything an arch-pinned digest line may carry in front of its `=`:
// optional indentation, an optional Dockerfile ARG or ENV, then the key TOOL_SHA256_ARCH.
// TOOL is one or more ALL-CAPS words joined by `_`; ARCH is one of archPinArches. Anything
// else on the line before the `=` fails the match, a diff's `+` or `-` included: the diff
// readers (DiffLineIndex, AddedLinesByFile) strip that marker before they scan.
var reArchPinHead = regexp.MustCompile(
	`^[ \t]*(?:(?:ARG|ENV)[ \t]+)?([A-Z][A-Z0-9]*(?:_[A-Z][A-Z0-9]*)*)_SHA256_(` +
		strings.Join(archPinArches, "|") + `)$`)

// isArchDigestPin reports whether the run raw[start:end] is the tail of a per-architecture
// SHA-256 pin line, `ARG GH_SHA256_AMD64=<64 hex>` (#9265). The key's ARCH suffix sits after
// the digest word, so the run reaches the loop as `AMD64=<64 hex>` (70 characters) and
// isDigestKeyAssign, which reads only the tail behind the last `_`, never sees SHA256. The
// maintainer's ruling on #9243 exempts exactly this one shape. Every condition is
// load-bearing:
//
//  1. The VALUE after the one `=` is exactly 64 lowercase hex: no other length, no
//     uppercase, nothing glued on.
//  2. The run ends the line: only blanks (and a CR) may follow it before the newline or the
//     end of the surface. A pin followed by any other text is refused.
//  3. The line up to the `=` matches reArchPinHead in full: optional indentation,
//     ARG or ENV, then TOOL_SHA256_ARCH with ARCH on the closed archPinArches list. Text in
//     front of the key, a lowercase key or any other suffix is refused.
//  4. TOOL carries no credentialStems entry, the same fence isDigestKeyAssign keeps.
func isArchDigestPin(raw string, start, end int) bool {
	run := raw[start:end]
	eq := strings.IndexByte(run, '=')
	if eq <= 0 || len(run)-eq-1 != 64 || !reLowerHex.MatchString(run[eq+1:]) {
		return false
	}
	for i := end; i < len(raw) && raw[i] != '\n'; i++ {
		if raw[i] != ' ' && raw[i] != '\t' && raw[i] != '\r' {
			return false
		}
	}
	ls := strings.LastIndexByte(raw[:start], '\n') + 1
	m := reArchPinHead.FindStringSubmatch(raw[ls : start+eq])
	return m != nil && !hasCredentialStem(m[1])
}

// isCapsKeyAssign reports whether run, starting at offset start in raw, is an ALL-CAPS
// `KEY=<value>` assignment whose value is already exempt on its own: the
// `make test TEST=<GoTestName>` selector a brief's Verify row carries (#1642), an
// env-var data directory `PGDATA=/var/lib/…` (#5825), or a recorded input
// `DELIVERY_HEAD=<git sha>` (#5974). isAssignmentLike already strips a short or
// word-shaped key, but looksLikeWords never reads an ALL-CAPS key of 5+ letters (or one
// with no lowercase behind its capitals) as word-shaped, so the key turned an exempt value
// into a refusal. This rule is narrower than isAssignmentLike on every axis, and each
// condition is load-bearing:
//
//  1. The VALUE must pass isGitSHA, isPathLike or isIdentifierLike standing alone (none
//     of which admits an `=` or a `+`). The rule adds no admission for the value: a name
//     opening with a short acronym, a CamelCase head on an entropy tail, 48 hex or a path
//     with an opaque segment refuses here exactly as it refuses bare.
//  2. The key is 1 to maxCapsAssignKey letters, every one A-Z: no digit, no lowercase.
//  3. The FULL env-var name, read back from raw across `_`, contains no credentialStems
//     entry, so `PASSWORD=<CamelCase passphrase>`, `WEBHOOK_SECRET=<40 hex>` and
//     `API_KEY_TEST=<identifier>` keep refusing (the #1643 review's SR-1643-1 case: the
//     key is the only context that tells `openssl rand -hex 20` output from a digest).
//  4. No part of that name is a digestKeys entry or HEX. A digest-named variable is
//     isDigestKeyAssign's alone, so `ARG BASE_DIGEST_HEX=<passphrase>` and
//     `MASTER_HEX=<64 hex>` keep the 1643-F1 refusals.
func isCapsKeyAssign(raw string, start int, run string) bool {
	eq := strings.IndexByte(run, '=')
	if eq <= 0 || eq > maxCapsAssignKey {
		return false
	}
	key, val := run[:eq], run[eq+1:]
	for i := 0; i < len(key); i++ {
		if key[i] < 'A' || key[i] > 'Z' {
			return false
		}
	}
	if !isGitSHA(val) && !isPathLike(val) && !isIdentifierLike(val) {
		return false
	}
	name := envNameAt(raw, start, key)
	if hasCredentialStem(name) {
		return false
	}
	for _, seg := range strings.Split(name, "_") {
		if seg == "HEX" || slices.Contains(digestKeys, seg) {
			return false
		}
	}
	return true
}

// isLowerIdentAssign reports whether the run raw[start:end] is a word-shaped key followed by
// `=` and a lowercase Go identifier, optionally then one `.Ident` (#9406), such as the
// recorded field `queueContractVersion=verifyqueue`. looksLikeWords strips the key for
// isAssignmentLike, but a lowercase value with no CamelCase or `-`/`_` split is not
// identifier-like on its own, so the 32-char run refused. The driver's ruling (option A on
// medici-finance/assay#1642) admits exactly this shape and nothing beyond it:
//
//  1. The key passes looksLikeWords, and the whole token carries no credentialStems entry,
//     so `databasePassword=<letters>` keeps refusing. The token is read back from raw to
//     the start of the text or whitespace by lowerIdentFullKey, and only its letters and
//     digits are checked, so a stem anywhere earlier in the token counts too, whatever
//     bytes split it. A prefix past maxLowerIdentReadBack bytes refuses.
//  2. The value is 1 to maxLowerIdentValue bytes, every one a-z: no digit, no capital.
//  3. The run stands alone: it starts the text or follows one of lowerIdentLead, so a key
//     glued behind `_` or `.` refuses. A leading `+` is stripped only at a line start (a
//     diff marker).
//  4. The value ends the token: the next byte is a lowerIdentEnd boundary, or `.` plus one
//     identifier that then ends the token. A second `.Ident`, or a `-`, `_`, `/` or `\`
//     after the value, refuses.
func isLowerIdentAssign(raw string, start, end int) bool {
	if raw[start] == '+' && (start == 0 || raw[start-1] == '\n') {
		start++
	} else if start > 0 && !strings.ContainsRune(lowerIdentLead, rune(raw[start-1])) {
		return false
	}
	run := raw[start:end]
	eq := strings.IndexByte(run, '=')
	if eq <= 0 {
		return false
	}
	key, val := run[:eq], run[eq+1:]
	full, ok := lowerIdentFullKey(raw, start, key)
	if !ok || !looksLikeWords(key) || hasCredentialStem(full) {
		return false
	}
	if len(val) == 0 || len(val) > maxLowerIdentValue {
		return false
	}
	for i := 0; i < len(val); i++ {
		if val[i] < 'a' || val[i] > 'z' {
			return false
		}
	}
	if end+1 < len(raw) && raw[end] == '.' && isIdentStart(raw[end+1]) {
		j := end + 1
		for j < len(raw) && isIdentByte(raw[j]) {
			j++
		}
		return lowerIdentEnds(raw, j)
	}
	return lowerIdentEnds(raw, end)
}

// lowerIdentFullKey returns the whole token whose run-visible tail is key, reading back from
// start in raw to the start of the text or to whitespace: `--client-name=` reaches the loop
// as `name=` and is read back as `--client-name`, and any other byte inside the token is
// read across the same way. Only the ASCII letters and digits are kept, so a word split by
// any other byte is checked whole (`--client.na-me=` is checked as `clientname`).
//
// The read-back stops after maxLowerIdentReadBack bytes and then reports ok=false, so the
// caller refuses the run: a token prefix that long is not a recorded field, and the bound
// keeps the scan linear on a long line with no whitespace.
func lowerIdentFullKey(raw string, start int, key string) (full string, ok bool) {
	i := start
	for i > 0 && !isLowerIdentSpace(raw[i-1]) {
		if start-i >= maxLowerIdentReadBack {
			return "", false
		}
		i--
	}
	return alnumOnly(raw[i:start] + key), true
}

// isLowerIdentSpace reports whether c ends a token for lowerIdentFullKey.
func isLowerIdentSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// alnumOnly returns s with every byte other than an ASCII letter or digit dropped.
func alnumOnly(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			b = append(b, c)
		}
	}
	return string(b)
}

// lowerIdentEnds reports whether the token ends at raw[i]: the text ends, a lowerIdentEnd
// byte follows, or a `.` follows that itself ends the text or meets whitespace or a closer.
func lowerIdentEnds(raw string, i int) bool {
	if i >= len(raw) {
		return true
	}
	if strings.ContainsRune(lowerIdentEnd, rune(raw[i])) {
		return true
	}
	if raw[i] != '.' {
		return false
	}
	return i+1 == len(raw) || strings.ContainsRune(lowerIdentEnd, rune(raw[i+1]))
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentByte(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

// envNameAt returns the full environment-variable name whose run-visible tail is key,
// reading back from start in raw across the `_`-joined parts the run class excludes:
// `ARG BASE_DIGEST_HEX=` reaches the loop as `HEX=` and is read back as BASE_DIGEST_HEX.
func envNameAt(raw string, start int, key string) string {
	i := start
	for i > 0 && isEnvNameByte(raw[i-1]) {
		i--
	}
	return raw[i:start] + key
}

// hasCredentialStem reports whether any credentialStems entry appears anywhere in name,
// case-insensitively.
func hasCredentialStem(name string) bool {
	up := strings.ToUpper(name)
	for _, stem := range credentialStems {
		if strings.Contains(up, stem) {
			return true
		}
	}
	return false
}

// isEnvNameByte reports whether c can appear in an environment-variable name.
func isEnvNameByte(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

// looksLikeWords reports whether seg reads as human-written name material — what real
// path, package and file-name segments are made of — rather than as opaque token
// material. seg qualifies when it decomposes ENTIRELY into:
//
//   - lowercase runs of at least minLowerWord letters (`tools`, `internal`, `deskkit`);
//   - CamelCase words: one uppercase letter followed by at least two lowercase
//     (`Registry`, `Cache`, `Container`, the `Users` of `/Users/…`), or one of the
//     two-letter English words in twoLetterWords (`Is`, `On`, `Vs`, `An`);
//   - digit groups of at most maxDigitRun (`python311`, `v2` — note `v2` fails on the
//     one-letter `v`, which is fine: it contributes 2 characters of opaque budget);
//
// …and contains at least one word unit (so a bare number is not "words") and is at most
// maxWordSegment long (so a degenerate 200-character lowercase stretch is not either).
//
// Base64 material fails this almost immediately and for a reason that is structural
// rather than tuned: uniformly random characters produce one- and two-letter lowercase
// runs, lone capitals, and ALL-CAPS stretches constantly, and any ONE of those
// disqualifies the segment. An acronym-heavy real name (`HTTPSProxy`) also fails — that
// is acceptable, because failing only spends opaque budget; it does not refuse the body
// unless the run carries 32+ characters of such material.
//
// A single word unit is enough HERE because a path segment inherits its boundary from the
// `/` around it. isIdentifierLike, which has no such boundary, requires two — and that at
// least one be capital-led. The capital-led requirement is deliberately NOT applied here:
// a path segment like `tools` or `deployments` is legitimately all-lowercase and must
// stay name material (it spends no opaque budget), while a bare lowercase run carrying
// digit groups is exactly the token shape isIdentifierLike exists to refuse.
func looksLikeWords(seg string) bool {
	// The maxWordSegment cap lives HERE, on the path-segment caller, since
	// wordDecomposition no longer applies it (isIdentifierLike wants the wider
	// maxIdentifierRun cap instead). A path segment past this length is a degenerate
	// run — a 200-char lowercase stretch is word-SHAPED but is not a word — and belongs
	// on the opaque budget, where isPathLike's length gate can refuse it.
	if len(seg) > maxWordSegment {
		return false
	}
	// allowShortAcronym is left OFF here: the acronym relaxation exists to keep a bare
	// IDENTIFIER (words>=2 && camel) from the high-entropy refusal, and admitting it for a
	// path SEGMENT would loosen the opaque-budget accounting isPathLike/isAssignmentLike rest
	// on. A path segment carrying an acronym still fails here and spends opaque budget,
	// exactly as before — this predicate's verdict is unchanged by the relaxation.
	ok, words, _ := wordDecomposition(seg, false /* allowShortAcronym */)
	return ok && words > 0
}

// wordDecomposition is the scan looksLikeWords and isIdentifierLike are both built on: it
// reports whether seg decomposes ENTIRELY into word/digit units (ok) and, if so, how many
// word units (letter runs, not digit groups) it contains and whether any of them is
// capital-led — a CamelCase word rather than an all-lowercase run (camel). Split out so
// isIdentifierLike can require MORE than one word unit, at least one of them capital-led,
// without hand-duplicating this loop — see its doc comment for why the two callers need
// different thresholds, and looksLikeWords' for why the capital-led flag is ignored there.
//
// It applies NO length cap of its own: each caller caps length for its own security bar —
// looksLikeWords at maxWordSegment (a path segment), isIdentifierLike at the wider
// maxIdentifierRun (a bare identifier). See those two functions.
//
// allowShortAcronym lets ONE word unit be a short (2-4 letter) ALL-CAPS acronym that either
// closes the segment or is followed by a capital-led CamelCase word (see shortAcronymUnit).
// isIdentifierLike passes true so a real identifier carrying an acronym
// (`…SilenceAsNotOK`, `Test|CIRequiredMatches…`) is admitted rather than refused as a
// high-entropy run; looksLikeWords passes false so the path-segment opaque-budget accounting
// it feeds is left exactly as it was. The relaxation is bounded to 2-4 letters with a word
// on at least one side, so the run is still admitted on the strength of its word-shaped body.
func wordDecomposition(seg string, allowShortAcronym bool) (ok bool, words int, camel bool) {
	acronyms, versioned := 0, false
	for i := 0; i < len(seg); {
		c := seg[i]
		switch {
		case c >= 'a' && c <= 'z':
			j := i
			for j < len(seg) && seg[j] >= 'a' && seg[j] <= 'z' {
				j++
			}
			if j-i < minLowerWord {
				return false, 0, false // `b`, `zz` — base64 debris, not a word
			}
			i, words = j, words+1
		case c >= 'A' && c <= 'Z':
			// A closed-list numeronym (`K8s`, `I18n`) is one CamelCase word — identifier
			// callers only, so path-segment accounting is unchanged (#1642).
			if allowShortAcronym {
				if l := numeronymAt(seg, i); l > 0 {
					i, words, camel = i+l, words+1, true
					continue
				}
			}
			j := i + 1
			for j < len(seg) && seg[j] >= 'a' && seg[j] <= 'z' {
				j++
			}
			// A capital normally needs two lowercase letters behind it to read as a
			// CamelCase word. Three exceptions, in decreasing looseness:
			//
			//   n == 1 and the pair is a two-letter English word from twoLetterWords
			//   (`…IsOn…`, `…OnDemandVsScheduled…`, `…HandlesAnEmpty…`). Without it a single
			//   `Is` anywhere in a 32+ char Go test name sent the whole identifier to the
			//   high-entropy refusal (#781); `Is` alone blocks 124 real identifiers here.
			//
			//   n == 0 and the capital is the one-letter English word `A` or `I`, AND the
			//   NEXT unit is itself a capital-led CamelCase word (see startsCapitalLedWord):
			//   the `A` of `…WithoutAWrite`, the `I` of `…WhenIReturn`. It counts as a word
			//   but does NOT set camel — a lone capital is not itself CamelCase; the word that
			//   follows supplies that. The capital-led-FOLLOWER requirement is load-bearing:
			//   it is what keeps `AAAA…`, ALL-CAPS stretches (`K7MDENG`) and `XXXX…` refusing,
			//   because their lone capital is followed by another bare capital, never a word.
			//
			//   n == 0, allowShortAcronym is set, and this capital opens a run of 2-4 uppercase
			//   letters that either CLOSES the segment or is followed by a capital-led
			//   CamelCase word (see shortAcronymUnit): the `OK` of `…SilenceAsNotOK`, the
			//   `HTTP` of `…RequestSpeaksHTTP`, the `CI` of `…CIRequiredMatches…`. It counts
			//   as a capital-led word (camel), consuming exactly the acronym. This is the ONLY
			//   place a capital with no lowercase behind it is admitted for its own sake, and
			//   it is bounded to 2-4 letters with a word on at least one side precisely so it
			//   does NOT admit a longer ALL-CAPS stretch (`…HTTPSProxy…`, an AWS key's
			//   EXAMPLEKEY) or an acronym adrift among digits — those still refuse below.
			//
			// A capital with ZERO lowercase behind it and no qualifying follower or short
			// acronym — a lone capital or an ALL-CAPS stretch — is still refused outright.
			n := j - (i + 1)
			var acrEnd int
			var acrOK bool
			if n == 0 && allowShortAcronym {
				acrEnd, acrOK = shortAcronymUnit(seg, i, words, acronyms, versioned)
			}
			switch {
			case n >= 2:
				i, words, camel = j, words+1, true
			case n == 1 && twoLetterWords[seg[i:j]]:
				i, words, camel = j, words+1, true
			case n == 0 && (c == 'A' || c == 'I') && startsCapitalLedWord(seg, j):
				i, words = j, words+1 // a one-letter word; camel comes from the follower
			case acrOK:
				// a short acronym is one word unit; acronyms is the per-run budget. A unit
				// ending in a digit is a version unit (an acronym unit ends in a letter);
				// versioned withdraws the closing-acronym exemption for the rest of the run.
				versioned = versioned || (seg[acrEnd-1] >= '0' && seg[acrEnd-1] <= '9')
				i, words, camel, acronyms = acrEnd, words+1, true, acronyms+1
			default:
				return false, 0, false
			}
		case c >= '0' && c <= '9':
			j := i
			for j < len(seg) && seg[j] >= '0' && seg[j] <= '9' {
				j++
			}
			if j-i > maxDigitRun {
				return false, 0, false
			}
			i = j
		default:
			return false, 0, false // '+', '=' and anything else non-alphanumeric
		}
	}
	return true, words, camel
}

// startsCapitalLedWord reports whether the unit beginning at index k is a capital-led
// CamelCase word — a capital followed by at least two lowercase letters. It is the lookahead
// the lone-`A`/`I` one-letter-word rule uses in wordDecomposition's capital branch: `A`/`I`
// count as an English word only when a real word follows them (`…WithoutAWrite`), never when
// the next character is itself a lone capital (the ALL-CAPS / random-base64 shape that must
// keep refusing). Two lowercase are required, not one, so the follower is a genuine word and
// not a second piece of two-letter debris.
func startsCapitalLedWord(seg string, k int) bool {
	return k+2 < len(seg) &&
		seg[k] >= 'A' && seg[k] <= 'Z' &&
		seg[k+1] >= 'a' && seg[k+1] <= 'z' &&
		seg[k+2] >= 'a' && seg[k+2] <= 'z'
}

// shortAcronymUnit reports the end index of a SHORT ALL-CAPS acronym unit starting at i —
// minAcronym to maxAcronym uppercase letters — and whether it qualifies as one word unit.
// It is the lookahead wordDecomposition's capital branch uses (only when its caller opts in
// via allowShortAcronym) to admit an acronym inside an otherwise word-shaped identifier:
// the `OK` of `…SilenceAsNotOK`, the `HTTP` of `…RequestSpeaksHTTP`, and — since #203 — the
// `CI` of `Test|CIRequired…Policy` and the `PDF` of `Test|PDFIsByte…Renders`. (Long spans
// are elided throughout this comment, and the `|` is a reading aid, so the comment does not
// itself trip the PRE-fix scanner on the diff that introduces the fix — the same bootstrap
// the split fixtures in this package's tests work around.)
//
// WHY THE MID-RUN POSITION WAS ADDED (#203). The rule shipped TRAILING-ONLY, and
// isIdentifierLike's doc comment called the mid-run case an acceptable residual. It is not:
// surveyed over every bare 32+ char alphanumeric run in this repository's own .go and .md
// files, 134 distinct runs were refused, and ~120 of them are the repo's OWN Go test
// identifiers — refused on an acronym that happens to sit in the middle rather than at the
// end (`…CIRequired…`, `…IDFormat…`, `…HTTPClient…`, `…JSONArrays…`, `…CRLFBody…`,
// `…PRComment…`). Only 14 were genuine token fixtures. That is the #203 report exactly: the
// author cannot reword a shipped test name without renaming the test, so the refusal is a
// hard stop on ordinary prose about ordinary code, and it trains workers to fight the
// scanner — which is how a scan gets routed around instead of fixed (#328, #380).
//
// The considered ALTERNATIVE, and why it was rejected: #203 also offered "require a
// secret-shaped prefix/charset (ghp_, glpat-, base64 with `=` padding, hex ≥40) before
// entropy alone can refuse". That inverts the rule from deny-by-shape to allow-by-shape and
// would drop every prefix-less credential the loop currently catches — an AWS **secret**
// access key carries no prefix and is not 40 hex, and it is the one credential this file's
// own history (#1261, #410) is written around. Keeping the deny rule and widening the
// IDENTIFIER exemption preserves every existing positive detection; the prefix route would
// not, and the brief's own boundary is "keep every existing positive detection".
//
// SECURITY SHAPE — six bounds keep this from opening a route for real token material, and
// each is load-bearing. The last three were added AFTER measuring: the rule without them
// exempted 27 of 2,000,000 uniformly random 32-char base64 runs, which is the same order as
// the blanket capital-plus-one-lowercase relaxation twoLetterWords was deliberately written
// to stay an order of magnitude under. With all six the number is 7; #1642's plural `s`,
// closing-unit budget and numeronym list move it to 8.
//
//   - SHORT: minAcronym to maxAcronym letters. A lone capital stays debris, and a 5+ letter
//     ALL-CAPS stretch (a Slack webhook's `XXXX…`, an AWS key's 10-char `EXAMPLEKEY`, the
//     `HTTPS` of `…HTTPSProxy…`) still refuses at the capital branch's default case.
//   - ALL-CAPS: every byte of the unit is A-Z. The run STOPS before a capital that opens a
//     CamelCase word (startsCapitalLedWord), so `HTTPSProxy` yields the 5-letter `HTTPS`
//     and is refused rather than being cut into a 4-letter `HTTP` plus `SProxy`.
//   - ANCHORED FORWARD: the unit must either CLOSE the segment or be followed immediately by
//     a capital-led CamelCase word. `abcdEFGH1234`×3 (see identMidDigit) has a clean
//     4-letter caps run at index 4, but it is followed by digits, so it still refuses. An
//     acronym in a real identifier is a word among words and is always adjacent to one.
//   - ANCHORED BACKWARD: the character immediately before the unit must be a LOWERCASE
//     letter — the tail of the word the acronym follows (`Test|CI…`, `…Not|OK`). An acronym
//     opening a run, or one sitting after a digit group or another capital, is not the shape
//     this exists for.
//   - AFTER A WORD: at least one word unit must already have been decomposed. Combined with
//     the backward anchor this says the acronym is never the run's opening move, which is
//     where random material's lucky caps runs most often fall.
//   - BUDGETED: at most maxAcronymUnits MID-RUN units per run, plus at most one unit that
//     closes the run (#1642 — a run has one end, so that adds at most one; and the closing
//     unit is budget-free only in a run with no version unit, see versionUnit). Random base64
//     needs several lucky caps runs to decompose at all; a real identifier needs one or
//     two. This bound is where most of the measured cost above is bought back.
//
// And, unchanged: everything outside the acronym must still decompose into word units under
// the normal rules, and isIdentifierLike still requires words>=2 and a capital-led word — so
// a bare `OK` (one word, whole run) is still refused.
//
// The measured cost of the widening on random token material is pinned by
// TestShortAcronymCostsAlmostNothing, which runs the same 2,000,000-trial fixed-seed
// comparison TestTwoLetterWordsCostAlmostNothing uses for the two-letter-word list.
//
// versioned reports that a version unit (versionUnit) has already been decomposed in this
// run; it withdraws the CLOSING exemption, so the closing unit is held to the budget.
func shortAcronymUnit(seg string, i, wordsSoFar, acronymsSoFar int, versioned bool) (int, bool) {
	if wordsSoFar < 1 || i < 1 || seg[i-1] < 'a' || seg[i-1] > 'z' {
		return 0, false
	}
	if i >= len(seg) || seg[i] < 'A' || seg[i] > 'Z' {
		return 0, false
	}
	k := i + 1
	for k < len(seg) && seg[k] >= 'A' && seg[k] <= 'Z' && !startsCamelWord(seg, k) {
		k++
	}
	if k-i == 1 {
		return versionUnit(seg, k, acronymsSoFar)
	}
	if n := k - i; n < minAcronym || n > maxAcronym {
		return 0, false
	}
	// PLURAL (#1642): one lowercase `s` directly behind the acronym (`PRs`, `IDs`) is part
	// of the unit, held to the same forward anchor as the acronym itself.
	if k < len(seg) && seg[k] == 's' && (k+1 == len(seg) || startsCamelWord(seg, k+1)) {
		k++
	}
	if k == len(seg) && !versioned {
		// CLOSING (#1642): an acronym that ends the run spends no budget (`…PRs|By…Every|PR`).
		// Everything before it has already decomposed, and a run has exactly one end, so
		// the per-run total is at most maxAcronymUnits mid-run units plus this one. NOT in a
		// run that already carries a version unit (versioned): there the closing acronym
		// falls through to the budget check below, which the version has spent, so a
		// version and an acronym never share one run (`…Every|V2|…Handler|OK` refuses).
		return k, true
	}
	if acronymsSoFar >= maxAcronymUnits {
		return 0, false
	}
	if startsCamelWord(seg, k) {
		return k, true
	}
	return 0, false
}

// versionUnit finishes shortAcronymUnit's scan for a LONE capital: the unit is admitted only
// as a version segment, a `V` directly followed by 1 to maxVersionDigits digits
// (`…Test|V1|Desks…`, `…The|V10|Schema…`). k is the index just past the capital. This is
// the same acronym unit with a digit group in place of further capitals, not a new
// exemption: shortAcronymUnit's backward anchor and after-a-word rule have already held
// before this is reached, and every other bound is applied here (#1642).
//
//   - `V` ONLY: the letter is a closed list of one, for the reason numeronyms is a closed
//     list. Measured on the 2,000,000-run fixed seed TestTwoLetterWordsCostAlmostNothing
//     uses, ANY capital plus digits before a word admitted 2 more random 32-char base64
//     runs (8 -> 10), enough to fail that test's order-of-magnitude bar; `V` alone adds 0.
//     `S3`, `P2` and the like stay refused.
//   - DIGITS: one or two. A longer group is not a version tag, and a lone capital with no
//     digit behind it stays debris exactly as before.
//   - ANCHORED FORWARD: the digits close the run or a CamelCase word follows them, so
//     `…V2x…` and capital-digit-capital chains in random base62 stay refused.
//   - BUDGETED: the unit always spends the per-run acronym budget, closing or not, and once
//     it is decomposed the closing-acronym exemption is withdrawn for the rest of the run
//     (wordDecomposition's versioned), so a version segment and an acronym never share one
//     run — mid-run or closing, plain or plural (`…Every|V2|…Open|PRs` refuses). A
//     numeronym is a word, not an acronym, and still rides beside a version.
//
// A 2-4 letter acronym followed by digits (`…HTTP2…`) is NOT admitted: that shape is pinned
// refused by identAcrDigit and stays the documented residual it was.
func versionUnit(seg string, k, acronymsSoFar int) (int, bool) {
	if seg[k-1] != 'V' {
		return 0, false
	}
	d := k
	for d < len(seg) && seg[d] >= '0' && seg[d] <= '9' {
		d++
	}
	if d == k || d-k > maxVersionDigits || acronymsSoFar >= maxAcronymUnits {
		return 0, false
	}
	if d == len(seg) || startsCamelWord(seg, d) {
		return d, true
	}
	return 0, false
}

// closedListUnits is numeronyms followed by mixedCaseWords: every closed-list unit
// numeronymAt may consume.
var closedListUnits = append(append([]string{}, numeronyms...), mixedCaseWords...)

// numeronymAt returns the length of the closed-list numeronym (or mixedCaseWords entry)
// starting at i, or 0. The unit must end the run or be followed by a capital, so `K8s` is
// a word while `K8sx` and `K8s9` are not — the unit never ends mid-token.
func numeronymAt(seg string, i int) int {
	for _, w := range closedListUnits {
		if strings.HasPrefix(seg[i:], w) {
			e := i + len(w)
			if e == len(seg) || (seg[e] >= 'A' && seg[e] <= 'Z') {
				return len(w)
			}
		}
	}
	return 0
}

// startsCamelWord reports whether a CamelCase WORD UNIT begins at k — either a capital-led
// word (startsCapitalLedWord) or one of the two-letter English words wordDecomposition's
// capital branch already accepts (twoLetterWords).
//
// It is the boundary shortAcronymUnit uses on BOTH sides of its scan: where the ALL-CAPS run
// must stop, and what must follow it. Including the two-letter form is not a loosening for
// its own sake — it is what makes the two rules agree about where a word starts. Without it
// the greedy caps run swallows the leading capital of a two-letter word (`…PDF|Is|Byte…`
// reads as a 4-letter `PDFI` followed by lowercase debris) and the whole identifier refuses,
// which is the #203 class arriving through a different door.
func startsCamelWord(seg string, k int) bool {
	if startsCapitalLedWord(seg, k) {
		return true
	}
	return k+1 < len(seg) &&
		seg[k] >= 'A' && seg[k] <= 'Z' &&
		seg[k+1] >= 'a' && seg[k+1] <= 'z' &&
		(k+2 >= len(seg) || seg[k+2] < 'a' || seg[k+2] > 'z') &&
		twoLetterWords[seg[k:k+2]]
}
