package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

const (
	isOK         = "checked-ok"
	isWrong      = "checked-wrong"
	isUnknown    = "could-not-check"
	notAvailable = "not available"
)

type checker struct {
	repo  forge.Repo
	forge forge.Forge
}

// check gives a row's state and what was seen.
func (c checker) check(r row) (state, detail string) {
	switch {
	case r.notAvailable():
		return notAvailable, r.required
	case r.file != "":
		return c.checkFile(r)
	}
	return c.checkSetting(r)
}

func (r *row) hint() string {
	if r.admin() {
		return " — admin-gated row: re-run as a repository admin of " + r.repo
	}
	return ""
}

func (c checker) checkFile(r row) (state, detail string) {
	f, err := c.forge.ReadFile(c.repo, forge.ReadFileInput{File: r.file})
	switch {
	case forge.NotFound(err):
		return isWrong, fmt.Sprintf("file %s: not found — absent (want %s)", r.file, r.required)
	case err != nil:
		return isUnknown, fmt.Sprintf("file %s: %v%s", r.file, err, r.hint())
	case !f.Exists:
		return isWrong, fmt.Sprintf("file %s: absent (want %s)", r.file, r.required)
	}
	return isOK, fmt.Sprintf("file %s: present", r.file)
}

func (c checker) checkSetting(r row) (state, detail string) {
	if err := forge.CheckHardeningKind(r.kind); err != nil {
		return isUnknown, fmt.Sprintf("row %q (line %d): %v", r.id, r.line, err)
	}
	say := func(state, format string, a ...any) (string, string) {
		return state, "read " + r.kind + ": " + fmt.Sprintf(format, a...)
	}
	raw, err := c.forge.RepoHardeningRead(c.repo, r.kind)
	if forge.NotFound(err) && !r.admin() {
		return say(isWrong, "not found — absent (want %s)", r.required)
	}
	if err != nil {
		return say(isUnknown, "%v%s", err, r.hint())
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return say(isUnknown, "response is not JSON (%v)", err)
	}
	field := r.field
	if name, rest, ok := namedEntry(field); ok {
		list, isList := doc.([]any)
		if !isList {
			return say(isUnknown, "response is not a list — a [name=%s] selector cannot be judged against it", name)
		}
		doc, field = nil, rest
		for _, el := range list {
			if m, _ := el.(map[string]any); m != nil && m["name"] == name {
				doc = m
				break
			}
		}
		if doc == nil {
			return say(isWrong, "no entry named %q in the list (want %s)", name, r.required)
		}
	}
	v := at(doc, field)
	switch {
	case v == nil && r.admin():
		return say(isUnknown, "%s is null or absent — indistinguishable from a set value at this permission level%s", field, r.hint())
	case v == nil:
		return say(isWrong, "%s is absent (want %s)", field, r.required)
	}
	return compare(field, r.required, v)
}

// namedEntry splits "[name=X].path".
func namedEntry(field string) (name, rest string, ok bool) {
	body, ok := strings.CutPrefix(field, "[name=")
	name, rest, cut := strings.Cut(body, "]")
	rest = strings.TrimPrefix(rest, ".")
	return name, rest, ok && cut && name != "" && rest != ""
}

// at follows a dotted path; nil is null or absent.
func at(doc any, path string) any {
	if path == "" || path == "." {
		return doc
	}
	for seg := range strings.SplitSeq(path, ".") {
		switch t := doc.(type) {
		case map[string]any:
			doc = t[seg]
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(t) {
				return nil
			}
			doc = t[i]
		default:
			return nil
		}
	}
	return doc
}

func compare(field, required string, v any) (state, detail string) {
	judge := func(ok bool, shown string) (string, string) {
		if ok {
			return isOK, field + " = " + shown
		}
		return isWrong, field + " = " + shown + ", want " + required
	}
	want, contains := strings.CutPrefix(required, "contains:")
	if required != "[]" && !contains {
		return judge(render(v) == required, render(v))
	}
	list, isList := v.([]any)
	switch {
	case !isList && contains:
		return isUnknown, fmt.Sprintf("%s is %s, not a list — a contains: requirement cannot be judged against it", field, render(v))
	case !isList:
		return isUnknown, fmt.Sprintf("%s is %s, not a list — an empty-list requirement cannot be judged against it", field, render(v))
	case !contains && len(list) == 0:
		return judge(true, "[] (empty)")
	case !contains && len(list) == 1:
		return judge(false, "1 entry: "+render(v))
	case !contains:
		return judge(false, fmt.Sprintf("%d entries: %s", len(list), render(v)))
	}
	var tokens []string
	for _, el := range list {
		token, named := el.(string)
		if m, ok := el.(map[string]any); ok {
			token, named = m["type"].(string)
		}
		if named && token == want {
			return judge(true, want+" present")
		}
		if !named {
			token = render(el)
		}
		tokens = append(tokens, token)
	}
	return judge(false, "["+strings.Join(tokens, " ")+"]")
}

func render(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	b, _ := json.Marshal(v)
	return string(b)
}
