package preflight

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// A cell runs each desk verb through a generated script that points HOME at the cell.
const (
	ShimTemplate = `#!/usr/bin/env bash
# cellctl shim (__CELL__): run this desk verb with the CELL config-home; the session keeps the
# real HOME. the ambient gh credential is keyed to the real HOME, so it is resolved HERE (before
# HOME is swapped below) and handed over as CELLCTL_GH_AMBIENT — never as GH_TOKEN, which desk
# verbs read as an explicit operator override (assay#1631). Only the cell's gh wrapper, first on
# the verb's PATH, turns it back into GH_TOKEN, for a ` + "`gh`" + ` child with none of its own (assay#1145).
gh_token="${CELLCTL_GH_AMBIENT:-}"
if [[ -z "$gh_token" && -z "${GH_TOKEN:-}" && -z "${GH_ENTERPRISE_TOKEN:-}" ]] && command -v gh >/dev/null 2>&1; then
  gh_token="$(gh auth token 2>/dev/null || true)"
fi
if [[ -n "$gh_token" ]]; then
  # exported, never an env(1) argument: argv is readable by other local users for as long as
  # env runs, the environment is not.
  export CELLCTL_GH_AMBIENT="$gh_token"
  exec env HOME="__CELL_HOME__" PATH="__GH_WRAP__:$PATH" "__BIN__" "$@"
else
  exec env HOME="__CELL_HOME__" "__BIN__" "$@"
fi
`
	// PeerShimTemplate is for a cell whose desks never act as the operator.
	PeerShimTemplate = `#!/usr/bin/env bash
# cellctl shim (__CELL__): run this desk verb with the CELL config-home. a peer cell's desks act as
# the cell's own Apps: the operator's gh login is never read here and CELLCTL_GH_AMBIENT is never
# set, so a ` + "`gh`" + ` child with no role credential fails rather than act as the operator.
exec env -u CELLCTL_GH_AMBIENT HOME="__CELL_HOME__" "__BIN__" "$@"
`
	ShimMarker = "# cellctl shim ("
)

var shimSlot = regexp.MustCompile(`__(?:CELL_HOME|CELL|GH_WRAP|BIN)__`)

// RenderShim fills a template in. ghWrap is only used by ShimTemplate.
func RenderShim(template, cell, home, ghWrap, bin string) string {
	return strings.NewReplacer("__CELL__", cell, "__CELL_HOME__", home, "__GH_WRAP__", ghWrap, "__BIN__", bin).Replace(template)
}

type shimForm struct {
	template string
	shape    *regexp.Regexp
	slots    []string
}

var shimForms = []shimForm{shimFormOf(ShimTemplate), shimFormOf(PeerShimTemplate)}

func shimFormOf(template string) shimForm {
	texts := shimSlot.Split(template, -1)
	for i, t := range texts {
		texts[i] = regexp.QuoteMeta(t)
	}
	return shimForm{template, regexp.MustCompile(`\A` + strings.Join(texts, `([^"\n]*)`) + `\z`), shimSlot.FindAllString(template, -1)}
}

// ShimTarget names the program a cell shim runs. A shim that differs at all from a generated one is an error.
func ShimTarget(script string) (target string, isShim bool, err error) {
	const altered = "not byte-for-byte a generated cellctl shim"
	if !strings.HasPrefix(script, "#!") || !strings.Contains(script, "\n"+ShimMarker) {
		return "", false, nil
	}
	for _, form := range shimForms {
		m := form.shape.FindStringSubmatch(script)
		if m == nil {
			continue
		}
		fields := map[string]string{}
		for i, slot := range form.slots {
			v := m[i+1]
			if prev, seen := fields[slot]; seen && prev != v {
				return "", true, errors.New(altered + ": " + slot + " differs between its uses")
			}
			if v == "" || strings.ContainsAny(v, "\"$`\\\n\r\x00") {
				return "", true, errors.New("cellctl shim field " + slot + " is not a plain literal")
			}
			fields[slot] = v
		}
		bin := fields["__BIN__"]
		if !filepath.IsAbs(bin) || strings.Contains(bin, "=") {
			return "", true, errors.New("cellctl shim binary " + bin + " is not an absolute path env(1) runs as a program")
		}
		if RenderShim(form.template, fields["__CELL__"], fields["__CELL_HOME__"], fields["__GH_WRAP__"], bin) != script {
			return "", true, errors.New(altered)
		}
		return bin, true, nil
	}
	return "", true, errors.New(altered)
}
