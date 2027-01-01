# Desk transport settings

Install `/etc/assay/transport.json` on Linux or `/private/etc/assay/transport.json`
on macOS. Use a regular file owned by root. All path components must be
root-owned, free of symbolic links and protected against group or other writes.
The same rules apply to a custom CA file. Omit unused keys and keep all
credentials out of this file.

```json
{
  "github_origin": "https://github.com",
  "gitlab_origin": "https://gitlab.example.invalid:8443",
  "fetch_ca": "/etc/assay/team-ca.pem",
  "fetch_proxy": "https://proxy.example.invalid:8443"
}
```

On Windows the loader treats operator settings as absent. GitHub claims
continue to use github.com. GitLab operations that require an installed
origin, authenticated pushes and networked role fetches require a Linux
or macOS installation. Use one of those hosts for these commands.

## Configure forge destinations

Each installation has one origin per forge. Use an HTTPS origin with no
userinfo, path, query or fragment. An explicit port 443 is equivalent to
the default. Use a separate installation for another instance.

- Set `ASSAY_REPO_FORGES` in the trusted roster for every repository that uses
  `deskclaim-ref`, for example `ASSAY_REPO_FORGES=team/project=gitlab`.
  The selected repository can differ from the current checkout on the same
  instance. The checkout host must match the instance, including after SSH
  alias resolution. SSH origins use the operator's HTTPS port for claims.
  HTTPS origins must match that port. GitHub claims default to github.com. GitLab requires
  `gitlab_origin`. Supply the selected instance's 0600 token file or set
  `GH_TOKEN` or `GITHUB_TOKEN` for GitHub and `GITLAB_TOKEN` for GitLab.
- Before provisioning GitLab accounts or using GitLab role custody through
  the forge resolver, set `gitlab_origin` even for gitlab.com. Provision the
  group-owner and role tokens for that instance alone. A live
  `deskgitlab create --gitlab-url` must agree with the installation. Omit
  the flag to use the installed origin. The dry run reads no owner token.
- Existing launchers can keep exporting `GITLAB_API_BASE` for consumers that
  require it. For the forge resolver it must match the installed instance,
  optionally followed by `/api/v4`. The GitLab client adds its API path.
  For live GitLab operations in `deskfleet` and rotations in `desktoken`,
  set `GITLAB_API_BASE` to the approved HTTPS REST URL ending in `/api/v4`.
  Both tools check the host and port against `gitlab_origin`.

## Refresh and push

Move any HTTPS proxy or custom CA for `deskwt role-init` into the installation
file. Remove matching trust and proxy overrides from repository and user
Git settings and from the invoking environment. Role fetch uses an isolated
home, a fixed executable path, a short environment and TLS verification.
It still sends a gateway header set for the forge's host in the global Git
configuration, but never a header that carries an identity.

`deskgit push --as` runs the configured file-based pre-push hook before
requesting a token. Git must support `git hook run --to-stdin`. The guard gets
the local tracking tip as its remote value, or zeros if absent. A refusal
stops the push. The authenticated Git child disables file hooks. Move
config-based hook events to files before using this command. Hook output
stays out of the audit log.

Install the current `deskpushguard` and `gh` on the hook's fixed search path
(`/opt/desk-tools/bin`, `/usr/bin`, `/bin`). The hook inherits HOME without
the calling session's token variables. Its PR lookup must succeed or
positively report that the branch has no PR. If `gh` is unavailable or
cannot read PR state, the authenticated push stops before token resolution.

## Prepare the signing key

Run `deskverdict keygen` on a Linux or macOS signing host. Windows hosts
cannot verify mode 0600 and refuse key generation. Choose a new filename in a
private directory for `--priv` and a different new filename for the optional
`--pub`. The command refuses existing output paths, including symbolic links.
It checks that the private file is a regular file with mode 0600 before
writing the key. The public key also goes to standard output.

For rotation, use a new pair of filenames and update the verification
configuration before retiring the previous pair.

## Compose and sign verdicts separately

Use a dedicated unprivileged account on a runner with a credential-free
checkout and roster. Give it no access to the signing host, signing keys
or other credentials. Linux requires `/usr/bin/bwrap` and working namespaces.
macOS requires `/usr/bin/sandbox-exec`. Both check classes run offline and
the command stops if the sandbox is unavailable.

For Go checks, install the release toolchain and populate a dedicated module
cache from the reviewed dependency locks before starting the offline runner.
Pass both `--go-root <toolchain>` and `--module-cache <cache>` to
`verifyloop verdict`. Use absolute physical paths to credential-free directories
outside the checkout. The runner mounts these inputs read-only, disables
downloads and gives each check a fresh temporary home and build cache.
Use neither option for a run that only needs the system tools.

1. On the host, record the repository, commit and dispatch time independently.
2. Run `verifyloop verdict --root <checkout> --repo <owner/name> --sha <commit> --unsigned-out <new-file>`
   on the runner. Retire any use of `--dry-run`, `--pem` and `--window` here.
3. Wait for successful runner exit and teardown of every row process. Require
   exactly one SHA-256 digest and a complete unsigned payload. Record the end
   time. An empty queue produces no payload to sign.
4. Transfer only the payload to a private directory on the separate signing
   host. Run `deskverdict sign --payload <file> --expect-sha256 <digest> --expect-repo <owner/name> --expect-head <commit> --not-before <dispatch> --not-after <exit>`
   using the host's dispatch record and RFC3339 timestamps.

The deployment owns account separation, runner teardown and the transfer.
The signer checks the payload against the supplied bindings.
