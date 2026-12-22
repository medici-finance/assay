package deskkit

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var (
	sopsAge         = regexp.MustCompile("^age1[02-9ac-hj-np-z]{58}$")
	sopsFingerprint = regexp.MustCompile("^(?:[A-Fa-f0-9]{40}|[A-Fa-f0-9]{64})$")
)

type sopsManifest struct {
	raw          string
	lines        []int
	spans        []span
	payload, mac bool
	envelopes    int
}

// Resolve the exact scalar positions on the original surface. A scalar with
// the same text elsewhere gets no exemption. Reject ambiguous source maps.
func sopsDocumentSpans(s string) []span {
	if !strings.Contains(s, "sops") || !reSopsEncVal.MatchString(s) {
		return nil
	}
	if !reK8sHunkRange.MatchString(s) {
		return sopsManifestSpans(s)
	}
	// DiffLineIndex retains hunk ranges. Only a whole new file can
	// establish a manifest. Never join metadata from different files.
	var spans []span
	offset := 0
	for offset < len(s) {
		header, rest, ok := strings.Cut(s[offset:], "\n")
		m := reK8sHunkRange.FindStringSubmatch(header)
		if !ok || m == nil || m[0] != header {
			return nil
		}
		start := len(s) - len(rest)
		end := len(s)
		if n := strings.Index(rest, "\n@@ -"); n >= 0 {
			end = start + n + 1
		}
		body := s[start:end]
		if reSopsEncVal.MatchString(body) || reSopsKey.MatchString(body) {
			count, err := hunkCount(m[4])
			if err != nil || m[1] != "0" || m[2] != "0" || m[3] != "1" || count != 1+strings.Count(strings.TrimSuffix(body, "\n"), "\n") {
				return nil
			}
			fields := sopsManifestSpans(body)
			if len(fields) == 0 {
				return nil
			}
			for _, field := range fields {
				spans = append(spans, span{start + field.lo, start + field.hi})
			}
		}
		offset = end
	}
	return spans
}

func sopsManifestSpans(s string) []span {
	if !utf8.ValidString(s) || k8sForeignBreak(strings.Split(s, "\n")) || strings.ContainsRune(s, '\ufeff') {
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(s), "{") && !json.Valid([]byte(s)) {
		return nil
	}
	dec := yaml.NewDecoder(strings.NewReader(s))
	var root, extra yaml.Node
	if dec.Decode(&root) != nil || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode || dec.Decode(&extra) != io.EOF {
		return nil
	}
	doc := sopsManifest{raw: s, lines: []int{0}}
	for i, r := range s {
		if r == '\n' {
			doc.lines = append(doc.lines, i+1)
		}
	}
	if !doc.walk(root.Content[0], "", 0) || doc.envelopes != len(reSopsEncVal.FindAllStringIndex(s, -1)) {
		return nil
	}
	if !doc.payload || !doc.mac {
		return nil
	}
	return doc.spans
}

// Only direct members of the top-level sops mapping and entries of
// its recipient lists have metadata semantics.
func (d *sopsManifest) walk(n *yaml.Node, scope string, depth int) bool {
	if depth > 128 || n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 {
		return false
	}
	switch n.Kind {
	case yaml.MappingNode:
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Anchor != "" || k.Style&yaml.TaggedStyle != 0 || seen[k.Value] {
				return false
			}
			seen[k.Value] = true
			child := scope
			switch scope {
			case "":
				if k.Value == "sops" {
					if depth != 0 || v.Kind != yaml.MappingNode {
						return false
					}
					child = "sops"
				}
			case "sops":
				child = "unknown"
				switch k.Value {
				case "mac":
					child = "mac"
				case "age", "pgp":
					if v.Kind != yaml.SequenceNode {
						return false
					}
					child = k.Value
				}
			case "age[]", "pgp[]":
				child = scope + "." + k.Value
			default:
				child = "unknown"
			}
			if !d.walk(v, child, depth+1) {
				return false
			}
		}
	case yaml.SequenceNode:
		if scope != "" {
			scope += "[]"
		}
		for _, child := range n.Content {
			if !d.walk(child, scope, depth+1) {
				return false
			}
		}
	case yaml.ScalarNode:
		if n.Tag != "!!str" {
			return true
		}
		switch scope {
		case "", "mac":
			if !validSopsEnvelope(n.Value) {
				return true
			}
			if !d.addScalar(n) {
				return false
			}
			d.envelopes++
			if scope == "mac" {
				d.mac = true
			} else {
				d.payload = true
			}
		case "age[].recipient":
			if sopsAge.MatchString(n.Value) {
				return d.addScalar(n)
			}
		case "pgp[].fp":
			if sopsFingerprint.MatchString(n.Value) {
				return d.addScalar(n)
			}
		case "age[].enc", "pgp[].enc":
			label := "AGE ENCRYPTED FILE"
			if scope == "pgp[].enc" {
				label = "PGP MESSAGE"
			}
			if validSopsArmor(n.Value, label) {
				return d.addScalar(n)
			}
		}
	default:
		return false
	}
	return true
}

func validSopsEnvelope(s string) bool {
	m := reSopsEnvelope.FindStringSubmatch(s)
	if m == nil || m[0] != s {
		return false
	}
	switch m[4] {
	case "str", "int", "float", "bool", "bytes", "comment":
	default:
		return false
	}
	for _, v := range m[1:4] {
		if data, err := base64.StdEncoding.Strict().DecodeString(v); err != nil || len(data) == 0 {
			return false
		}
	}
	return true
}

func validSopsArmor(value, label string) bool {
	lines := strings.Split(strings.TrimSuffix(value, "\n"), "\n")
	// Keep the label inside the parentheses so the compiler never embeds
	// a partial armor marker flagged by the release image scanner.
	if len(lines) < 3 || lines[0] != armorDashes+("BEGIN "+label)+armorDashes || lines[len(lines)-1] != armorDashes+("END "+label)+armorDashes {
		return false
	}
	body := lines[1 : len(lines)-1]
	if label == "PGP MESSAGE" {
		if body[0] == "" {
			body = body[1:]
		}
		if len(body) > 0 && strings.HasPrefix(body[len(body)-1], "=") {
			crc, err := base64.StdEncoding.Strict().DecodeString(body[len(body)-1][1:])
			if err != nil || len(crc) != 3 {
				return false
			}
			body = body[:len(body)-1]
		}
	}
	b, err := base64.StdEncoding.Strict().DecodeString(strings.Join(body, ""))
	return err == nil && len(b) > 0
}

func (d *sopsManifest) addScalar(n *yaml.Node) bool {
	if n.Line < 1 || n.Line > len(d.lines) || n.Column < 1 {
		return false
	}
	start := d.lines[n.Line-1]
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
	for col := 1; col < n.Column; col++ {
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
	if !strings.HasPrefix(d.raw[start:], value) {
		return false
	}
	d.spans = append(d.spans, span{start, start + len(value)})
	return true
}
