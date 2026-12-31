package server

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A model request is passed on only as far as it is understood. The provider runs some tools itself (web search, web fetch, code
// execution, remote MCP servers) and fetches URLs named in content; each of those would let a worker send data out of its sandbox.
//
// The body is walked as a stream and forwarded from where it lies, field by field, in its own bytes: the conversation must come
// out exactly as the agent wrote it, or prompt caching and thinking blocks stop working.

// badRequest is told to the agent as an invalid_request_error.
type badRequest string

func (e badRequest) Error() string { return string(e) }

func refuse(format string, a ...any) error { return badRequest(fmt.Sprintf(format, a...)) }

type field struct {
	name     string
	from, to int64 // the ":" and the value
}

type modelReq struct {
	size      int64
	fields    []field
	model     string
	maxTokens int64 // -1: not given
	images    int64
	encoded   int64 // bytes of base64 files
	pdf       bool
	cache1h   bool
}

const (
	contextTokens = 1_000_000 // no model reads more
	imageTokens   = 5_000     // the most one image costs
	extraTokens   = 2_000     // what the provider adds for tools
)

// maxInput is never less than what the request costs in input tokens: a token is at least one byte of text.
func (q *modelReq) maxInput() int64 {
	if q.pdf {
		return contextTokens // pages do not show in the size
	}
	return min(contextTokens, q.size-q.encoded+q.images*imageTokens+extraTokens)
}

// body is the request as it is sent on, with the model replaced.
func (q *modelReq) body(f io.ReaderAt, model string) (func() io.ReadCloser, int64) {
	name, _ := json.Marshal(model)
	type piece struct {
		text string
		field
	}
	pieces := []piece{{text: `{"model":` + string(name)}}
	n := int64(len(pieces[0].text)) + 1
	for _, p := range q.fields {
		// Settings that belong to the model that was asked for, and that another may refuse.
		if q.model != model && slices.Contains([]string{"thinking", "temperature", "top_p", "top_k"}, p.name) {
			continue
		}
		pc := piece{`,"` + p.name + `"`, p}
		pieces = append(pieces, pc)
		n += int64(len(pc.text)) + p.to - p.from
	}
	return func() io.ReadCloser {
		var rs []io.Reader
		for _, p := range pieces {
			rs = append(rs, strings.NewReader(p.text), io.NewSectionReader(f, p.from, p.to-p.from))
		}
		return io.NopCloser(io.MultiReader(append(rs, strings.NewReader("}"))...))
	}, n
}

const (
	maxDepth = 100
	maxKeys  = 4096
)

type walker struct {
	d     *json.Decoder
	depth int
	q     *modelReq
}

// inspect reads one request and refuses what must not leave.
func inspect(r io.Reader, size int64) (*modelReq, error) {
	w := &walker{d: json.NewDecoder(r), q: &modelReq{size: size, maxTokens: -1}}
	w.d.UseNumber()
	err := w.object(true, func(k string) error {
		from := w.d.InputOffset()
		keep, err := w.top(k)
		if err == nil && keep {
			w.q.fields = append(w.q.fields, field{k, from, w.d.InputOffset()})
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if _, err := w.d.Token(); err != io.EOF {
		return nil, refuse("one JSON object is expected")
	}
	return w.q, nil
}

func (w *walker) top(k string) (keep bool, err error) {
	switch k {
	case "model":
		w.q.model, err = w.str()
		return false, err
	case "max_tokens":
		t, err := w.token()
		n, _ := t.(json.Number)
		v, nerr := strconv.ParseInt(string(n), 10, 64)
		if err == nil && (nerr != nil || v < 0) {
			err = refuse("max_tokens must be a whole number")
		}
		w.q.maxTokens = v
		return true, err
	case "system":
		return true, w.content()
	case "messages":
		return true, w.array(func() error {
			return w.object(true, func(k string) error {
				if k == "content" {
					return w.content()
				}
				return w.plain(k)
			})
		})
	case "tools":
		return true, w.array(w.tool)
	case "context_management":
		return true, w.object(true, func(k string) error {
			if k != "edits" {
				return w.plain(k)
			}
			return w.array(func() error {
				var kind string
				err := w.object(true, func(k string) (err error) {
					if k == "type" {
						kind, err = w.str()
						return err
					}
					return w.plain(k)
				})
				if err == nil && !strings.HasPrefix(kind, "clear_") { // compaction is a second, uncounted model run
					err = refuse("context edit %q is not allowed here", kind)
				}
				return err
			})
		})
	case "output_config":
		return true, w.object(true, func(k string) error {
			if k == "format" {
				return w.skip()
			}
			return w.plain(k)
		})
	case "cache_control", "metadata", "stop_sequences", "stream", "temperature", "thinking", "tool_choice", "top_k", "top_p":
		return true, w.plain(k)
	case "diagnostics", "fallbacks", "inference_geo", "service_tier", "speed":
		return false, w.skip() // change the model or the price, or are of no use here; the request works without
	}
	return false, refuse("field %q is not allowed here", k)
}

// clientTools are run by the agent itself, inside the sandbox.
var clientTools = regexp.MustCompile(`^(custom|(bash|text_editor|memory)_[0-9]{8})?$`)

func (w *walker) tool() error {
	var kind string
	err := w.object(true, func(k string) (err error) {
		switch k {
		case "type":
			kind, err = w.str()
			return err
		case "input_schema", "input_examples":
			return w.skip()
		}
		return w.plain(k)
	})
	if err == nil && !clientTools.MatchString(kind) {
		err = refuse("tool type %q is not allowed here: it does not run in the sandbox", kind)
	}
	return err
}

var blockTypes = map[string]bool{"text": true, "image": true, "document": true, "search_result": true, "tool_use": true, "tool_result": true,
	"thinking": true, "redacted_thinking": true, "tool_reference": true, "tool_addition": true, "tool_removal": true}

// content is a string or blocks.
func (w *walker) content() error {
	t, err := w.token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('['):
		return w.items(func() error { return w.object(true, nil) })
	case json.Delim('{'):
		return refuse("content must be a string or a list")
	}
	return nil
}

func (w *walker) block() error {
	var kind, src string
	var data int64
	err := w.members(true, func(k string) (err error) {
		switch k {
		case "type":
			kind, err = w.str()
			return err
		case "content":
			return w.content()
		case "input":
			return w.skip()
		case "source":
			t, err := w.token()
			if err != nil {
				return err
			}
			if _, ok := t.(string); ok { // of a search result: a label
				return nil
			}
			if t != json.Delim('{') {
				return refuse("source must be an object")
			}
			src = "?"
			return w.members(true, func(k string) (err error) {
				switch k {
				case "type":
					src, err = w.str()
					return err
				case "content":
					return w.content()
				case "data":
					s, err := w.str()
					data = int64(len(s))
					return err
				}
				return w.plain(k)
			})
		case "tool":
			return w.object(true, func(k string) error {
				if k == "definition" {
					return w.tool()
				}
				return w.plain(k)
			})
		}
		return w.plain(k)
	})
	switch {
	case err != nil:
		return err
	case !blockTypes[kind]:
		return refuse("content of type %q is not allowed here", kind)
	case src == "base64":
		w.q.encoded += data
		if kind == "document" {
			w.q.pdf = true
		}
	case src != "" && src != "text" && src != "content":
		return refuse("content from a source of type %q is not allowed here", src)
	}
	if kind == "image" {
		w.q.images++
	}
	return nil
}

// plain passes over the value of a field that needs no more than this look.
func (w *walker) plain(k string) error {
	switch k {
	case "url", "file_id":
		return refuse("%q is not allowed here: content must be in the request itself", k)
	case "ttl":
		t, err := w.token()
		if s, ok := t.(string); err == nil && !ok {
			err = refuse("ttl must be a string")
		} else if s == "1h" {
			w.q.cache1h = true
		}
		return err
	}
	t, err := w.token()
	if err != nil {
		return err
	}
	return w.rest(t, true)
}

// skip passes over a value that is only data to the provider: a schema, or a tool's input.
func (w *walker) skip() error {
	t, err := w.token()
	if err != nil {
		return err
	}
	return w.rest(t, false)
}

func (w *walker) rest(t json.Token, look bool) error {
	switch t {
	case json.Delim('{'):
		return w.members(look, func(k string) error {
			if look {
				return w.plain(k)
			}
			return w.skip()
		})
	case json.Delim('['):
		return w.items(func() error {
			t, err := w.token()
			if err != nil {
				return err
			}
			return w.rest(t, look)
		})
	}
	return nil
}

func (w *walker) token() (json.Token, error) {
	t, err := w.d.Token()
	if err != nil {
		return nil, refuse("the request is not valid JSON")
	}
	return t, nil
}

func (w *walker) str() (string, error) {
	t, err := w.token()
	s, ok := t.(string)
	if err == nil && !ok {
		err = refuse("a string is expected")
	}
	return s, err
}

// object reads one object; without each it is a content block.
func (w *walker) object(once bool, each func(string) error) error {
	t, err := w.token()
	if err != nil {
		return err
	}
	if t != json.Delim('{') {
		return refuse("an object is expected")
	}
	if each == nil {
		return w.block()
	}
	return w.members(once, each)
}

// members reads an object whose "{" is gone. With once, a repeated name is refused: which of the two counts is anyone's guess.
func (w *walker) members(once bool, each func(string) error) error {
	if w.depth++; w.depth > maxDepth {
		return refuse("the request is nested too deeply")
	}
	defer func() { w.depth-- }()
	var seen map[string]bool
	if once {
		seen = map[string]bool{}
	}
	for w.d.More() {
		k, err := w.str()
		if err != nil {
			return err
		}
		if once {
			if seen[k] || len(seen) >= maxKeys {
				return refuse("%.100q appears twice, or there are too many names", k)
			}
			seen[k] = true
		}
		if err := each(k); err != nil {
			return err
		}
	}
	_, err := w.token()
	return err
}

func (w *walker) array(each func() error) error {
	t, err := w.token()
	if err != nil {
		return err
	}
	if t != json.Delim('[') {
		return refuse("a list is expected")
	}
	return w.items(each)
}

func (w *walker) items(each func() error) error {
	if w.depth++; w.depth > maxDepth {
		return refuse("the request is nested too deeply")
	}
	defer func() { w.depth-- }()
	for w.d.More() {
		if err := each(); err != nil {
			return err
		}
	}
	_, err := w.token()
	return err
}
