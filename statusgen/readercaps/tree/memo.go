package tree

import (
	"bytes"
	"crypto/sha256"
	"io"
	"os"

	"github.com/medici-finance/assay/statusgen/briefdoc"
	"github.com/medici-finance/assay/statusgen/fact"
)

// memo.go — skipping the YAML parse of a frontmatter block that was already proved harmless.
//
// The preflight has one common answer (this record declares no requirement) and it costs a
// full YAML parse per record to reach. That answer depends on the block's bytes and the parser
// alone, never on the reader asking, so it can be kept by content. Only that answer is ever
// kept: an unsupported requirement, an unreadable file and malformed YAML are established by
// the full read on every call, so no refusal is ever produced from, or lost to, a memo.

// MemoKey names one proved fact about one exact frontmatter block.
type MemoKey [sha256.Size]byte

// Memo is the host's store of proved facts. The host owns where it is kept and MUST NOT carry
// facts from one parser build to another: a different parser may read the same bytes
// differently.
type Memo interface {
	Known(MemoKey) bool
	Learn(MemoKey)
}

// The two facts. They are separate keys: a register page can parse as YAML and still not read
// as the stream shape.
const (
	factLegacy = "no-requirements\x00"
	factStream = "stream-frontmatter\x00"
)

func memoKey(fact string, block []byte) MemoKey {
	h := sha256.New()
	h.Write([]byte(fact))
	h.Write(block)
	return MemoKey(h.Sum(nil))
}

// prover asks one walk's questions of a memo. buf is reused from file to file.
type prover struct {
	memo Memo // nil: nothing is kept and every file takes the full read
	buf  []byte
}

// frontChunk is the first read of a record; the read doubles until the frontmatter closes.
const frontChunk = 16 << 10

// frontmatter returns the block briefdoc.Split would return for the whole file, reading no
// further than the line that closes it. The block is valid until the next call. fenced is false
// when the file opens without a fence, which is a record with no frontmatter at all. ok is
// false for anything else the start of the file does not settle, including any read error: the
// caller then does the full read, which reports it.
func (p *prover) frontmatter(path string) (block []byte, fenced, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, false
	}
	defer func() { _ = f.Close() }() // opened to read
	if p.buf == nil {
		p.buf = make([]byte, frontChunk)
	}
	buf := p.buf
	body := 0          // where the block starts: after the opening fence
	have, seen := 0, 0 // bytes read; bytes of whole lines already looked at
	for {
		n, err := io.ReadFull(f, buf[have:])
		have += n
		atEnd := err == io.EOF || err == io.ErrUnexpectedEOF
		if err != nil && !atEnd {
			return nil, false, false
		}
		for seen < have {
			end := bytes.IndexByte(buf[seen:have], '\n')
			if end < 0 && !atEnd {
				break // a line cut by the read's end is not evidence yet
			}
			next := seen + end + 1
			if end < 0 {
				next = have
			}
			line := bytes.TrimSuffix(buf[seen:next], []byte("\n"))
			switch {
			case seen == 0 && string(bytes.TrimSpace(line)) != "---":
				return nil, false, true
			case seen > 0 && bytes.HasPrefix(line, []byte("---")) && fact.FrontEnds(string(line)):
				if bytes.Contains(buf[:next], []byte("\r\n")) {
					split, _, serr := briefdoc.Split(string(buf[:next]))
					return []byte(split), true, serr == nil
				}
				return buf[body:max(body, seen-1)], true, true // the block's last newline is not in it
			case seen == 0:
				body = next
			}
			seen = next
		}
		if atEnd {
			return nil, false, false
		}
		buf = append(buf, make([]byte, len(buf))...)
		p.buf = buf
	}
}

// knownLegacy reports that the record at path declares no requirement: it has no frontmatter,
// or its block was proved so before.
func (p *prover) knownLegacy(path string) bool {
	if p.memo == nil {
		return false
	}
	block, fenced, ok := p.frontmatter(path)
	return ok && (!fenced || p.memo.Known(memoKey(factLegacy, block)))
}

// learnLegacy keeps the block of a record that declares no requirement.
func (p *prover) learnLegacy(raw []byte) {
	if p.memo == nil {
		return
	}
	if block, _, err := briefdoc.Split(string(raw)); err == nil {
		p.memo.Learn(memoKey(factLegacy, []byte(block)))
	}
}

// knownStream reports that the index at path carries stream frontmatter, so it is not a
// register index whatever its prose says.
func (p *prover) knownStream(path string) bool {
	if p.memo == nil {
		return false
	}
	block, fenced, ok := p.frontmatter(path)
	return ok && fenced && p.memo.Known(memoKey(factStream, block))
}

func (p *prover) learnStream(raw []byte) {
	if p.memo == nil {
		return
	}
	if block, _, err := briefdoc.Split(string(raw)); err == nil && briefdoc.StreamFrontmatter(block) {
		p.memo.Learn(memoKey(factStream, []byte(block)))
	}
}
