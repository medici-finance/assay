package main

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
)

var (
	wordRe       = regexp.MustCompile("(?:[^\\s'\"`;|&()<>\\\\]|\\\\.|'[^']*'|\"(?:\\\\.|[^\"\\\\])*\"|`[^`]*`)+")
	assignmentRe = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*|--?[A-Za-z0-9][A-Za-z0-9_-]*)=$`)
)

// rewriteWords replaces shell words. A text that is not all words and separators, such as one with an open quote, stays.
func rewriteWords(s string, word func(string) string) string {
	if strings.Trim(wordRe.ReplaceAllString(s, ""), " \t\r\n;|&()<>") != "" {
		return s
	}
	return wordRe.ReplaceAllStringFunc(s, word)
}

// renamed puts the new path where a whole word, or the value of an assignment, is the pinned one.
func (f facts) renamed(s string) string {
	if f.path == "" || f.movedTo == "" {
		return s
	}
	return rewriteWords(s, func(word string) string {
		prefix, value := "", word
		if i := strings.IndexByte(word, '='); i >= 0 && assignmentRe.MatchString(word[:i+1]) {
			prefix, value = word[:i+1], word[i+1:]
		}
		quote := ""
		if n := len(value); n >= 2 && strings.IndexByte("'\"`", value[0]) >= 0 && value[n-1] == value[0] {
			quote, value = value[:1], value[1:n-1]
		}
		if value != f.path {
			return word
		}
		return prefix + quote + f.movedTo + quote
	})
}

//go:embed retired-idioms.json
var retiredJSON []byte

// retired is a tool idiom that a recorded ruling replaced.
type retired struct{ Idiom, Replacement, Ruling string }

var (
	rulingRe    = regexp.MustCompile(`^(?:(?:[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+|https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/(?:issues|pull)/[0-9]+)$`)
	plainWordRe = regexp.MustCompile(`^[A-Za-z0-9_./:@+-]+$`)
)

// readRetired drops an entry without a ruling, with odd words, or whose idiom is listed twice.
func readRetired(raw []byte) (out []retired) {
	var doc struct{ Idioms []retired }
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	seen := map[string]int{}
	for i := range doc.Idioms {
		e := &doc.Idioms[i]
		e.Idiom, e.Replacement, e.Ruling = strings.TrimSpace(e.Idiom), strings.TrimSpace(e.Replacement), strings.TrimSpace(e.Ruling)
		seen[e.Idiom]++
	}
	for _, e := range doc.Idioms {
		if rulingRe.MatchString(e.Ruling) && plainWordRe.MatchString(e.Idiom) && plainWordRe.MatchString(e.Replacement) &&
			e.Idiom != e.Replacement && seen[e.Idiom] == 1 {
			out = append(out, e)
		}
	}
	return out
}

func (e retired) in(word string) bool { return word == e.Idiom || strings.HasPrefix(word, e.Idiom+"=") }

func (e retired) rewrite(command string) (string, bool) {
	out := rewriteWords(command, func(word string) string {
		if e.in(word) {
			return e.Replacement + word[len(e.Idiom):]
		}
		return word
	})
	return out, out != command
}

// retiredIn is the one retired idiom that a command uses, if it can be rewritten.
func retiredIn(command string) (hit retired, ok bool) {
	hits := 0
	for _, e := range readRetired(retiredJSON) {
		for _, word := range wordRe.FindAllString(command, -1) {
			if e.in(word) {
				hit, hits = e, hits+1
				break
			}
		}
	}
	if _, ok = hit.rewrite(command); hits != 1 || !ok {
		return retired{}, false
	}
	return hit, true
}
