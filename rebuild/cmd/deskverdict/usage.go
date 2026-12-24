package main

const usage = `deskverdict — sign & verify role-keyed verdict payloads (verdict-by-issue and
cross-repo scan-delta lanes).

USAGE:
  deskverdict sign   --payload <f.json> [--key verifier|issue-loop] [--pem <path>] [--expect-sha256 <hex>] [--expect-repo <owner/name>] [--expect-head <sha>] [--not-before <RFC3339>] [--not-after <RFC3339>]
  deskverdict verify --body <f.md> [--key verifier|issue-loop] [--pubkey <path>]
  deskverdict keygen --priv <path> [--pub <path>] [--b64]
  deskverdict pubkey --pem <path>
  deskverdict --version

sign     Canonicalise the payload JSON, sign it (RS256) with the LOCAL private
         key for the --key role (--pem, else that role's env override
         [VERIFIER_PEM | ISSUE_LOOP_PEM], else <config-home>/<role>-app.pem),
         and print the issue-body block (fenced canonical payload + base64
         signature trailer, DECLARING the signing role) on stdout. --key
         defaults to "verifier". An unrecognized --key role is refused (exit 5)
         and never falls back to verifier.

verify   Extract the payload + signature from a signed issue body, re-canonicalise
         the payload, and check the signature with the PUBLIC key for the --key
         role. THREE states:
           exit 0  VERIFIED       — the block declares --key's role AND the
                                     signature matches the canonical payload
           exit 1  REFUSED        — signature does NOT match (tamper), OR the
                                     block declares a DIFFERENT role than --key
                                     (checked BEFORE any signature arithmetic)
           exit 6  COULD NOT CHECK — no payload block / no signature / bad JSON /
                                     unrecognized --key role / no pubkey
                                     configured for that role
         The public key resolves from --pubkey <file>, else the --key role's
         variable (ASSAY_VERIFIER_PUBKEY | ASSAY_ISSUE_LOOP_PUBKEY; a PEM
         string OR base64-of-PEM). --key defaults to "verifier", so every
         invocation predating role-keying is unaffected. Verify takes the
         PUBLIC key only; it never reads a private key, and it never silently
         passes when no key is configured for the selected role.

keygen   Generate a fresh RSA keypair for a LOCAL adopter — role-agnostic; the
         operator decides which role's variable the public half goes into.
         Writes the private key (0600) to --priv and prints the public key PEM
         on stdout — store that in the matching role's repo/Actions variable
         (ASSAY_VERIFIER_PUBKEY or ASSAY_ISSUE_LOOP_PUBKEY). --b64 also prints
         the base64-of-PEM form (newline-safe for an Actions variable).

pubkey   Derive the PKIX public-key PEM from a private-key PEM and print it on
         stdout — PUBLIC material, role-agnostic, for whichever role's variable
         the caller is provisioning.

Exit (sign/keygen/pubkey): 0 ok · 5 refused · 6 unverifiable.`
