package deskkit

import (
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// node and npm in the verify-runner image (#9193).
//
// The npm staging step (#7572) runs `npm ci --offline --ignore-scripts` and
// needs Node 22 or later; the image carried bookworm's Debian nodejs, Node 18,
// and no npm. images/verify-runner/Dockerfile now fetches the fleet's pinned
// upstream Node release in a `nodefetch` stage, from the same version and
// per-arch sha256 as containers/base/Dockerfile, checks the archive before it
// is unpacked, and copies only the node binary, an npm wrapper and the npm
// package into the final stage. The image is built only on release and the PR
// runners have no Docker daemon, so this static check is what makes dropping
// the pin, the check, the version gates or the probes go red on a PR.

const (
	nodeStageFrom   = "FROM ${RUNNER_BASE} AS nodefetch"
	nodeStageCopy   = "COPY --from=nodefetch --chown=0:0 /out/ /usr/local/"
	nodeDownload    = "/tmp/node.txz"
	nodeCheckCmd    = `echo "${node_sha} /tmp/node.txz" | sha256sum -c -`
	nodeUnpackCmd   = "tar -C /tmp/node --no-same-owner --strip-components=1 -xJf /tmp/node.txz"
	nodeInstallCmd  = "install -m 0755 /tmp/node/bin/node /out/bin/node"
	nodeNpmCopyCmd  = "cp -R /tmp/node/lib/node_modules/npm /out/lib/nodejs/npm"
	nodeStageGate   = `test "$(/out/bin/node --version)" = "v${NODE_VERSION}"`
	nodeNodejsRoot  = "/usr/local/lib/nodejs"
	nodeAmdArm      = `amd64) node_arch=x64 node_sha="${NODE_AMD64_SHA256}"`
	nodeArmArm      = `arm64) node_arch=arm64 node_sha="${NODE_ARM64_SHA256}"`
	nodeCheckPyNode = "    'node': (['--version'], b'', f'v{NODE_VERSION}\\n'.encode(), ['--version']),\n"
	nodeCheckPyNpm  = "    'npm': (['--version'], b'', None, ['--version']),\n"
)

// nodeCurlRe is the one download shape allowed: https only, redirects
// included, one output file, and the pinned release's URL for the platform.
var nodeCurlRe = regexp.MustCompile(`^curl -fsSL ` + regexp.QuoteMeta(gitCurlFlags) +
	` --tlsv1\.2 -o /tmp/node\.txz "https://nodejs\.org/dist/v\$\{NODE_VERSION\}/node-v\$\{NODE_VERSION\}-linux-\$\{node_arch\}\.tar\.xz"$`)

// namesNodeExtra finds a Node tool the image must not carry: corepack, npx,
// or a global npm install.
var namesNodeExtra = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])(?:corepack|npx)(?:$|[^A-Za-z0-9_-])|\bnpm\s+(?:install|i|add)\b[^;&|]*\s(?:-g|--global)\b|\bnpm\s+(?:-g|--global)\b`)

// nodeAbsentGate is a build gate that fails when corepack or npx is present.
var nodeAbsentGate = regexp.MustCompile(`^test ! -e /usr/local/bin/(?:corepack|npx)$`)

// debianNodePkg matches a Debian package that is Node or part of it.
var debianNodePkg = regexp.MustCompile(`^(?:nodejs|npm|libnode[0-9]*|node-[a-z0-9.+-]+)(?:=.*)?$`)

// dockerfileArg returns the value of the one `ARG <name>=` line, or "".
func dockerfileArg(dockerfile, name string) string {
	m := regexp.MustCompile(`(?m)^ARG `+regexp.QuoteMeta(name)+`=(\S+)$`).FindAllStringSubmatch(dockerfile, -1)
	if len(m) != 1 {
		return ""
	}
	return m[0][1]
}

// verifyRunnerNodeProblem returns why the verify-runner Dockerfile and
// check.py do not install and probe the fleet's checked Node, or "". It
// requires that:
//   - no RUN in any stage apt-installs nodejs, npm, libnode or a node-*
//     package, and nothing names corepack, npx or a global npm install
//     except a `test ! -e` gate that refuses them;
//   - NODE_VERSION and its two sha256 ARGs equal containers/base/Dockerfile's
//     and are a reviewed row of knownToolTarballs;
//   - exactly one earlier stage is `nodefetch`, with exactly one RUN that is
//     fail-closed, maps amd64 and arm64 to the pinned sha256 ARGs and exits 1
//     on any other platform, downloads once with the nodeCurlRe shape, runs
//     the bare check, unpacks only after it, installs the node binary and the
//     npm package, and ends with the bare version gate; it redefines none of
//     the commands it runs and never changes PATH;
//   - the final stage takes the stage's output only with nodeStageCopy, once,
//     and nothing else names nodefetch;
//   - the final stage's last RUN gates node's version and includes
//     /usr/local/lib/nodejs in the install-mode gate;
//   - check.py pins NODE_VERSION to the same version, requires node to print
//     exactly it, and probes npm.
func verifyRunnerNodeProblem(dockerfile, base, checkPy string) string {
	ins := parseDockerfile(dockerfile)
	lastFrom, stage := -1, -1
	for i, in := range ins {
		if in.op != "FROM" {
			continue
		}
		lastFrom = i
		if strings.Join(append([]string{in.op}, in.args...), " ") == nodeStageFrom {
			if stage >= 0 {
				return "more than one stage is named nodefetch"
			}
			stage = i
		}
	}
	if lastFrom < 0 {
		return "no FROM"
	}
	for _, in := range ins {
		joined := strings.Join(in.args, " ")
		if in.op == "RUN" {
			for _, w := range aptInstallWords(in.args) {
				if debianNodePkg.MatchString(w) {
					return "a RUN apt-installs the Debian " + w + "; node and npm come only from the pinned nodefetch stage"
				}
			}
		}
		parts := []string{joined}
		if in.op == "RUN" {
			parts = in.segs
		}
		for _, sg := range parts {
			// A `test ! -e` gate that refuses the tool is the one allowed naming.
			if namesNodeExtra.MatchString(sg) && !nodeAbsentGate.MatchString(sg) {
				return in.op + " `" + sg + "` installs or names corepack, npx or a global npm package, which the image must not carry"
			}
		}
	}
	ver := dockerfileToolVersion(dockerfile, "NODE")
	amd, arm := dockerfileArg(dockerfile, "NODE_AMD64_SHA256"), dockerfileArg(dockerfile, "NODE_ARM64_SHA256")
	rec, ok := knownToolTarballs["NODE"][ver]
	switch {
	case ver == "" || amd == "" || arm == "":
		return "the Dockerfile does not pin NODE_VERSION, NODE_AMD64_SHA256 and NODE_ARM64_SHA256 once each"
	case !ok || amd != rec.amd64 || arm != rec.arm64:
		return "the Dockerfile pins NODE_VERSION=" + ver + " NODE_AMD64_SHA256=" + amd + " NODE_ARM64_SHA256=" + arm + ", which is not a reviewed row in knownToolTarballs"
	case dockerfileToolVersion(base, "NODE") != ver || dockerfileArg(base, "NODE_SHA256_AMD64") != amd || dockerfileArg(base, "NODE_SHA256_ARM64") != arm:
		return "the Dockerfile's NODE pins differ from containers/base/Dockerfile's; one Node for the fleet, bumped in one change"
	}
	if stage < 0 || stage == lastFrom {
		return "the Dockerfile has no `" + nodeStageFrom + "` build stage, so node and npm are not the checked upstream release"
	}
	stageEnd := len(ins)
	for i := stage + 1; i < len(ins); i++ {
		if ins[i].op == "FROM" {
			stageEnd = i
			break
		}
	}
	run := -1
	for i := stage + 1; i < stageEnd; i++ {
		if ins[i].op == "RUN" && strings.Contains(strings.Join(ins[i].args, " "), nodeDownload) {
			if run >= 0 {
				return "more than one nodefetch RUN names " + nodeDownload + ", so the file unpacked need not be the file checked"
			}
			run = i
		}
	}
	if run < 0 {
		return "the nodefetch stage has no RUN that downloads, checks and unpacks node"
	}
	in := ins[run]
	if p := failClosedProblem(in.args); p != "" {
		return "the node RUN " + p
	}
	curl, amdArm, armArm, other, check, unpack, inst, npm := -1, -1, -1, -1, -1, -1, -1, -1
	for i, sg := range in.segs {
		if m := redefinesCheckCommand.FindStringSubmatch(sg); m != nil {
			return "the node RUN redefines `" + m[1] + m[2] + "` (`" + sg + "`), which would mask the check"
		}
		if changesCommandLookup.MatchString(sg) {
			return "the node RUN changes command lookup (`" + sg + "`), so the check need not run the system's command"
		}
		arm0 := strings.TrimPrefix(sg, `case "${TARGETARCH:-}" in `)
		switch {
		case fetchWords(sg) > 0:
			if !nodeCurlRe.MatchString(sg) || fetchWords(sg) != 1 {
				return "the node RUN fetches with something other than the one allowed curl shape (`" + sg + "`)"
			}
			if curl >= 0 {
				return "the node RUN downloads more than once, so the file unpacked need not be the file checked"
			}
			curl = i
		case arm0 == nodeAmdArm:
			amdArm = i
		case arm0 == nodeArmArm:
			armArm = i
		case strings.HasPrefix(arm0, "*) "):
			if i+1 >= len(in.segs) || in.segs[i+1] != "exit 1" {
				return "the node RUN's other-platform arm does not exit 1, so an unpinned platform need not fail"
			}
			other = i
		case strings.Contains(sg, "node_sha="):
			return "the node RUN sets node_sha outside the amd64 and arm64 arms (`" + sg + "`), so the check need not use the pinned ARG"
		case sg == nodeCheckCmd:
			check = i
		case sg == nodeUnpackCmd:
			if unpack >= 0 {
				return "the node RUN unpacks more than once, so the tree installed need not come from the file checked"
			}
			unpack = i
		case hasWord(strings.Fields(sg), "tar"):
			return "the node RUN unpacks with something other than `" + nodeUnpackCmd + "` (`" + sg + "`)"
		case sg == nodeInstallCmd:
			inst = i
		case sg == nodeNpmCopyCmd:
			npm = i
		}
	}
	last := in.segs[len(in.segs)-1]
	switch {
	case curl < 0:
		return "the node RUN has no download"
	case amdArm < 0 || armArm < 0 || other < 0:
		return "the node RUN does not map amd64 and arm64 to the pinned sha256 ARGs and fail every other platform"
	case check < 0:
		return "the node RUN has no bare `" + nodeCheckCmd + "` command"
	case unpack < 0 || inst < 0 || npm < 0:
		return "the node RUN does not unpack with `" + nodeUnpackCmd + "` and install the node binary and the npm package"
	case amdArm >= curl || armArm >= curl || other >= curl || curl >= check || check >= unpack || unpack >= inst || unpack >= npm:
		return "the node RUN does not choose the pinned sha256 and download, then check, then unpack"
	case unpack != check+2 || in.segs[check+1] != "mkdir /tmp/node":
		return "the node RUN runs `" + in.segs[check+1] + "` between the check and the unpack, so the file unpacked need not be the file checked"
	case last != nodeStageGate:
		return "the node RUN does not end with the bare `" + nodeStageGate + "` (its last command is `" + last + "`)"
	}
	copies := 0
	for i, in := range ins {
		joined := strings.Join(append([]string{in.op}, in.args...), " ")
		if i == stage || !strings.Contains(joined, "nodefetch") {
			continue
		}
		if joined != nodeStageCopy || i < lastFrom {
			return "`" + joined + "` takes from the nodefetch stage other than by the one final-stage `" + nodeStageCopy + "`"
		}
		copies++
	}
	if copies != 1 {
		return "the final stage does not take node and npm with `" + nodeStageCopy + "`"
	}
	lastRun := -1
	for i := lastFrom + 1; i < len(ins); i++ {
		if ins[i].op == "RUN" {
			lastRun = i
		}
	}
	if lastRun < 0 || segAt(ins[lastRun].segs, `test "$(/usr/local/bin/node --version)" = v`+ver) < 0 {
		return "the final stage's last RUN does not gate `/usr/local/bin/node --version` on v" + ver
	}
	gated := false
	for _, sg := range ins[lastRun].segs {
		gated = gated || (strings.HasPrefix(sg, "if find ") && strings.Contains(sg, " "+nodeNodejsRoot+" ") && strings.Contains(sg, "-perm /6022"))
	}
	if !gated {
		return "the install-mode gate does not read " + nodeNodejsRoot + ", so a writable or symlinked npm file would ship"
	}
	switch {
	case !strings.Contains(checkPy, "\nNODE_VERSION = '"+ver+"'\n"):
		return "check.py does not pin NODE_VERSION = '" + ver + "', the version the Dockerfile installs"
	case !strings.Contains(checkPy, nodeCheckPyNode):
		return "check.py does not require node to print exactly v{NODE_VERSION}"
	case !strings.Contains(checkPy, nodeCheckPyNpm):
		return "check.py does not probe npm, so a release whose runner lacks it would not stop"
	}
	return ""
}

// regression: #9193
func TestVerifyRunnerImageInstallsNode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Dockerfile is a Linux build input; its mutant anchors assume an LF checkout")
	}
	skipIfFixtureAbsent(t, verifyRunnerDockerfilePath, "images/ is not part of this repository's published file set")
	skipIfFixtureAbsent(t, baseDockerfilePath, "containers/ is not part of this repository's published file set")
	df := readVerifyRunnerFixture(t, verifyRunnerDockerfilePath)
	base := readVerifyRunnerFixture(t, baseDockerfilePath)
	py := readVerifyRunnerFixture(t, verifyRunnerCheckPyPath)
	if p := verifyRunnerNodeProblem(df, base, py); p != "" {
		t.Fatalf("images/verify-runner: %s", p)
	}

	rec := knownToolTarballs["NODE"]["22.11.0"]
	verArg := "ARG NODE_VERSION=22.11.0\n"
	amdArg := "ARG NODE_AMD64_SHA256=" + rec.amd64 + "\n"
	armArg := "ARG NODE_ARM64_SHA256=" + rec.arm64 + "\n"
	amdLine := "      amd64) node_arch=x64 node_sha=\"${NODE_AMD64_SHA256}\" ;; \\\n"
	armLine := "      arm64) node_arch=arm64 node_sha=\"${NODE_ARM64_SHA256}\" ;; \\\n"
	otherLine := "      *) echo \"verify-runner: no pinned node checksum for '${TARGETARCH:-}'\" >&2; exit 1 ;; \\\n"
	curlLine := "    curl -fsSL --proto '=https' --proto-redir '=https' --retry 5 --retry-all-errors --connect-timeout 30 --speed-limit 1024 --speed-time 60 --tlsv1.2 -o /tmp/node.txz \\\n"
	checkLine := "    echo \"${node_sha}  /tmp/node.txz\" | sha256sum -c -; \\\n"
	mkdirLine := "    mkdir /tmp/node; \\\n"
	npmLine := "    cp -R /tmp/node/lib/node_modules/npm /out/lib/nodejs/npm; \\\n"
	stageGate := "    " + nodeStageGate + "\n"
	copyLine := nodeStageCopy + "\n"
	finalGate := "    test \"$(/usr/local/bin/node --version)\" = v22.11.0; \\\n"
	modeRoots := "/usr/local/share/verify-runner /usr/local/lib/nodejs -xdev"
	popplerPin := "      poppler-utils=22.12.0-2+deb12u3 \\\n"
	requireAnchors(t, df, "the Dockerfile", verArg, amdArg, armArg, amdLine, armLine, otherLine, curlLine,
		checkLine, mkdirLine, npmLine, stageGate, copyLine, finalGate, modeRoots, popplerPin, nodeStageFrom+"\n")
	baseAmdArg := "ARG NODE_SHA256_AMD64=" + rec.amd64 + "\n"
	requireAnchors(t, base, "containers/base/Dockerfile", verArg, baseAmdArg)
	pyVer := "\nNODE_VERSION = '22.11.0'\n"
	requireAnchors(t, py, "check.py", pyVer, nodeCheckPyNode, nodeCheckPyNpm)

	swap := func(old, repl string) string { return strings.Replace(df, old, repl, 1) }
	zero := strings.Repeat("0", 64)
	type mutant struct{ df, base, py, rule string }
	mutants := map[string]mutant{
		// The reported instance: the recipe before this change, Debian Node 18
		// from apt and no nodefetch stage.
		"Debian nodejs 18 (old recipe)": {swap(popplerPin, "      nodejs=18.20.4+dfsg-1~deb12u3 \\\n"+popplerPin), base, py, "Debian nodejs"},
		"Debian npm":                    {swap(popplerPin, "      npm \\\n"+popplerPin), base, py, "Debian npm"},
		"Debian libnode":                {swap(popplerPin, "      libnode108=18.20.4+dfsg-1~deb12u3 \\\n"+popplerPin), base, py, "Debian libnode108"},
		"stage dropped":                 {swap(nodeStageFrom+"\n", ""), base, py, "nodefetch"},
		"version bumped alone":          {swap(verArg, "ARG NODE_VERSION=22.12.0\n"), base, py, "not a reviewed row"},
		"amd64 sha256 wrong":            {swap(amdArg, "ARG NODE_AMD64_SHA256="+zero+"\n"), base, py, "not a reviewed row"},
		"arm64 sha256 wrong":            {swap(armArg, "ARG NODE_ARM64_SHA256="+zero+"\n"), base, py, "not a reviewed row"},
		"base drifts":                   {df, strings.Replace(base, verArg, "ARG NODE_VERSION=22.12.0\n", 1), py, "differ from containers/base"},
		"amd64 arm uses arm64 sha":      {swap(amdLine, strings.Replace(amdLine, "AMD64", "ARM64", 1)), base, py, "outside the amd64 and arm64 arms"},
		"other arch arm dropped":        {swap(otherLine, ""), base, py, "does not map amd64 and arm64"},
		"other arch exits 0":            {swap(otherLine, strings.Replace(otherLine, "exit 1", "exit 0", 1)), base, py, "exit"},
		"sha set after the case":        {swap(curlLine, "    node_sha="+zero+"; \\\n"+curlLine), base, py, "outside the amd64 and arm64 arms"},
		"https-only dropped":            {swap(curlLine, "    curl -fsSL --tlsv1.2 -o /tmp/node.txz \\\n"), base, py, "allowed curl shape"},
		"sha256 check dropped":          {swap(checkLine, ""), base, py, "no bare"},
		"sha256 check masked":           {swap(checkLine, strings.Replace(checkLine, "sha256sum -c -;", "sha256sum -c - || true;", 1)), base, py, "||"},
		"sha256 check piped":            {swap(checkLine, strings.Replace(checkLine, "sha256sum -c -;", "sha256sum -c - | cat;", 1)), base, py, "no bare"},
		"file replaced after check":     {swap(mkdirLine, "    cp /etc/hostname /tmp/node.txz; \\\n"+mkdirLine), base, py, "between the check and the unpack"},
		"unpack before check":           {swap(checkLine, mkdirLine+"    "+nodeUnpackCmd+"; \\\n"+checkLine), base, py, "more than"},
		"sha256sum redefined":           {swap(checkLine, "    sha256sum() { return 0; }; \\\n"+checkLine), base, py, "redefines `sha256sum`"},
		"PATH shim before check":        {swap(checkLine, "    PATH=/tmp/shim:$PATH; \\\n"+checkLine), base, py, "changes command lookup"},
		"npm package not installed":     {swap(npmLine, ""), base, py, "install the node binary and the npm package"},
		"stage version gate dropped":    {swap(stageGate, "    true\n"), base, py, "does not end with"},
		"copy dropped":                  {swap(copyLine, ""), base, py, "does not take node and npm"},
		"copy keeps build owner":        {swap(copyLine, "COPY --from=nodefetch /out/ /usr/local/\n"), base, py, "other than by the one"},
		"copy whole tree":               {swap(copyLine, "COPY --from=nodefetch --chown=0:0 /tmp/node/ /usr/local/\n"), base, py, "other than by the one"},
		"final version gate dropped":    {swap(finalGate, ""), base, py, "does not gate"},
		"mode gate skips nodejs":        {swap(modeRoots, "/usr/local/share/verify-runner -xdev"), base, py, "install-mode gate does not read"},
		"check.py version drifts":       {df, base, strings.Replace(py, pyVer, "\nNODE_VERSION = '22.12.0'\n", 1), "does not pin NODE_VERSION"},
		"check.py node unchecked":       {df, base, strings.Replace(py, nodeCheckPyNode, "    'node': (['--version'], b'', None, ['--version']),\n", 1), "print exactly"},
		"check.py npm probe dropped":    {df, base, strings.Replace(py, nodeCheckPyNpm, "", 1), "does not probe npm"},
		// The class: a second Node tool or a global package, at a site this
		// change does not touch, must go red too.
		"plant: corepack copied":    {swap(npmLine, npmLine+"    cp -R /tmp/node/lib/node_modules/corepack /out/lib/nodejs/corepack; \\\n"), base, py, "corepack"},
		"plant: npx linked":         {df + "RUN set -eu; printf x > /usr/local/bin/npx\n", base, py, "npx"},
		"plant: global npm install": {df + "RUN set -eu; npm install -g typescript\n", base, py, "global npm"},
		"plant: npm i --global":     {df + "RUN set -eu; npm i --global yarn\n", base, py, "global npm"},
	}
	for name, m := range mutants {
		if m.df == df && m.base == base && m.py == py {
			t.Fatalf("mutant %q changed nothing", name)
		}
		p := verifyRunnerNodeProblem(m.df, m.base, m.py)
		if p == "" {
			t.Errorf("mutant %q: the broken node install was not caught", name)
			continue
		}
		t.Logf("mutant %q caught: %s", name, p)
		if !strings.Contains(p, m.rule) {
			t.Errorf("mutant %q: caught, but not by its own rule (want %q in %q)", name, m.rule, p)
		}
	}
}
