package scan

import (
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var (
	reAgeRecipient = regexp.MustCompile("^age1[02-9ac-hj-np-z]{58}$")
	rePGPKey       = regexp.MustCompile("^(?:[A-Fa-f0-9]{40}|[A-Fa-f0-9]{64})$")
	reSopsEnvelope = regexp.MustCompile(
		`^ENC\[AES256_GCM,data:([A-Za-z0-9+/=]*),iv:([A-Za-z0-9+/=]*),tag:([A-Za-z0-9+/=]*),type:(?:str|int|float|bool|bytes|comment)\]$`)
)

// sopsDocumentSpans returns the ciphertext, recipients and armour of s when s is one whole encrypted sops document,
// or a diff in which every hunk that shows sops material adds one.
func sopsDocumentSpans(s string) (spans []span) {
	if !strings.Contains(s, "sops") || !reSopsEncVal.MatchString(s) {
		return nil
	}
	if !reHunkRange.MatchString(s) {
		return sopsManifestSpans(s)
	}
	for offset := 0; offset < len(s); {
		header, rest, ok := strings.Cut(s[offset:], "\n")
		m := reHunkRange.FindStringSubmatch(header)
		if !ok || m == nil || m[0] != header {
			return nil
		}
		start, end := len(s)-len(rest), len(s)
		if n := strings.Index(rest, "\n@@ -"); n >= 0 {
			end = start + n + 1
		}
		if body := s[start:end]; reSopsEncVal.MatchString(body) || reSopsKey.MatchString(body) {
			lines := 1 + strings.Count(strings.TrimSuffix(body, "\n"), "\n")
			fields := sopsManifestSpans(body)
			if m[1] != "0" || m[2] != "0" || m[3] != "1" || hunkCount(m[4]) != lines || len(fields) == 0 {
				return nil
			}
			for _, f := range fields {
				spans = append(spans, span{start + f.lo, start + f.hi})
			}
		}
		offset = end
	}
	return spans
}

type sopsManifest struct {
	raw          string
	lines        []int // offset of each line
	spans        []span
	payload, mac bool
	envelopes    int
}

func sopsManifestSpans(s string) []span {
	if foreignBreaks(s) || strings.HasPrefix(strings.TrimSpace(s), "{") && !json.Valid([]byte(s)) {
		return nil
	}
	dec := yaml.NewDecoder(strings.NewReader(s))
	var root, extra yaml.Node
	if dec.Decode(&root) != nil || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode || dec.Decode(&extra) != io.EOF {
		return nil
	}
	d := sopsManifest{raw: s, lines: []int{0}}
	for i := range len(s) {
		if s[i] == '\n' {
			d.lines = append(d.lines, i+1)
		}
	}
	if !d.walk(root.Content[0], "", 0) || d.envelopes != len(reSopsEncVal.FindAllStringIndex(s, -1)) || !d.payload || !d.mac {
		return nil
	}
	return d.spans
}

func foreignBreaks(s string) bool {
	return !utf8.ValidString(s) || strings.ContainsRune(s, '\ufeff') ||
		slices.ContainsFunc(strings.Split(s, "\n"), func(l string) bool {
			return strings.ContainsAny(strings.TrimSuffix(l, "\r"), "\r\u0085\u2028\u2029")
		})
}

// walk follows the document. scope is "" in the payload and a path such as "age[].enc" below the sops: key.
func (d *sopsManifest) walk(n *yaml.Node, scope string, depth int) bool {
	if depth > 128 || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 {
		return false
	}
	switch n.Kind {
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if !isString(k) || k.Anchor != "" || k.Style&yaml.TaggedStyle != 0 || seen[k.Value] {
				return false
			}
			seen[k.Value] = true
			child := "unknown"
			switch {
			case scope == "" && k.Value == "sops":
				if depth != 0 || v.Kind != yaml.MappingNode {
					return false
				}
				child = "sops"
			case scope == "":
				child = ""
			case scope == "sops" && k.Value == "mac":
				child = "mac"
			case scope == "sops" && (k.Value == "age" || k.Value == "pgp"):
				if v.Kind != yaml.SequenceNode {
					return false
				}
				child = k.Value
			case scope == "age[]" || scope == "pgp[]":
				child = scope + "." + k.Value
			}
			if !d.walk(v, child, depth+1) {
				return false
			}
		}
		return true
	case yaml.SequenceNode:
		if scope != "" {
			scope += "[]"
		}
		return !slices.ContainsFunc(n.Content, func(child *yaml.Node) bool { return !d.walk(child, scope, depth+1) })
	case yaml.ScalarNode:
		return n.Tag != "!!str" || d.scalar(n, scope)
	}
	return false
}

func (d *sopsManifest) scalar(n *yaml.Node, scope string) bool {
	known := false
	switch scope {
	case "", "mac":
		if known = isSopsEnvelope(n.Value); known {
			d.envelopes++
			d.mac = d.mac || scope == "mac"
			d.payload = d.payload || scope == ""
		}
	case "age[].recipient":
		known = reAgeRecipient.MatchString(n.Value)
	case "pgp[].fp":
		known = rePGPKey.MatchString(n.Value)
	case "age[].enc":
		known = isArmor(n.Value, "AGE ENCRYPTED FILE")
	case "pgp[].enc":
		known = isArmor(n.Value, "PGP MESSAGE")
	}
	return !known || d.locate(n)
}

func isSopsEnvelope(s string) bool {
	m := reSopsEnvelope.FindStringSubmatch(s)
	return m != nil && !slices.ContainsFunc(m[1:], func(v string) bool { n, ok := decodes(v); return !ok || n == 0 })
}

func isArmor(value, label string) bool {
	lines := strings.Split(strings.TrimSuffix(value, "\n"), "\n")
	if len(lines) < 3 || lines[0] != "-----"+"BEGIN "+label+"-----" || lines[len(lines)-1] != "-----"+"END "+label+"-----" {
		return false
	}
	body := lines[1 : len(lines)-1]
	if label == "PGP MESSAGE" {
		if body[0] == "" {
			body = body[1:]
		}
		if len(body) > 0 && strings.HasPrefix(body[len(body)-1], "=") {
			if n, ok := decodes(body[len(body)-1][1:]); !ok || n != 3 {
				return false
			}
			body = body[:len(body)-1]
		}
	}
	n, ok := decodes(strings.Join(body, ""))
	return ok && n > 0
}

// locate records where the scalar stands in the text, and fails when the text spells it in another way.
func (d *sopsManifest) locate(n *yaml.Node) bool {
	if n.Line < 1 || n.Line > len(d.lines) || n.Column < 1 {
		return false
	}
	if n.Style == yaml.LiteralStyle {
		for i, line := range strings.Split(strings.TrimSuffix(n.Value, "\n"), "\n") {
			if n.Line+i >= len(d.lines) {
				return false
			}
			offset := d.lines[n.Line+i]
			raw, _, _ := strings.Cut(d.raw[offset:], "\n")
			raw = strings.TrimSuffix(raw, "\r")
			if strings.TrimLeft(raw, " ") != line {
				return false
			}
			d.spans = append(d.spans, span{offset + len(raw) - len(line), offset + len(raw)})
		}
		return true
	}
	start := d.lines[n.Line-1]
	for range n.Column - 1 {
		if start >= len(d.raw) || d.raw[start] == '\n' {
			return false
		}
		_, size := utf8.DecodeRuneInString(d.raw[start:])
		start += size
	}
	value := n.Value
	switch n.Style {
	case yaml.DoubleQuotedStyle:
		value = strconv.Quote(value)
	case yaml.SingleQuotedStyle:
		value = "'" + value + "'"
	case 0:
	default:
		return false
	}
	d.spans = append(d.spans, span{start, start + len(value)})
	return strings.HasPrefix(d.raw[start:], value)
}
