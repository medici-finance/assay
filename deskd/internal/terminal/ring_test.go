package terminal

import (
	"bytes"
	"testing"
)

// ringLines is n newline-terminated lines of width bytes each (newline included).
func ringLines(n, width int, fill byte) []byte {
	line := append(bytes.Repeat([]byte{fill}, width-1), '\n')
	return bytes.Repeat(line, n)
}

// evictOneLineAtATime is the earlier eviction, kept as the behavioural
// reference: drop whole oldest lines while the byte cap is exceeded (or a raw
// prefix when no newline is left), then drop whole oldest lines while the line
// cap is exceeded. The one-pass evict must retain exactly what this retains.
func evictOneLineAtATime(buf []byte, maxBytes, maxLines int) []byte {
	drop := func() bool {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			return false
		}
		buf = append([]byte(nil), buf[i+1:]...)
		return true
	}
	for len(buf) > maxBytes {
		if !drop() {
			buf = append([]byte(nil), buf[len(buf)-maxBytes:]...)
		}
	}
	for bytes.Count(buf, []byte{'\n'}) > maxLines {
		if !drop() {
			break
		}
	}
	return buf
}

// TestRingEvictCopiesOnce — eviction cost must not scale with the number of
// lines one write pushes out. The old evict copied the whole retained window
// into a fresh array once per dropped line, and recounted the window's
// newlines once per dropped line under the line cap, so one write that
// evicted k lines cost k full-window copies. Allocation count is the
// deterministic measure: it does not depend on host load, and the per-line
// copy is exactly one allocation per dropped line.
//
// regression: #8892
func TestRingEvictCopiesOnce(t *testing.T) {
	// A write appends (at most one growth) and evicts (one fresh window copy);
	// anything above that is per-line work.
	const maxAllocs = 3

	t.Run("ByteCap", func(t *testing.T) {
		r := newRing(DefaultRingBytes, DefaultRingLines)
		r.Write(ringLines(DefaultRingBytes/200, 200, 'a'))
		chunk := ringLines(64<<10/200, 200, 'b') // ~327 lines evicted per write
		allocs := testing.AllocsPerRun(20, func() { r.Write(chunk) })
		if allocs > maxAllocs {
			t.Fatalf("one 64 KiB write into a full ring allocated %.0f times, want <= %d — eviction is copying the window once per dropped line", allocs, maxAllocs)
		}
		if len(r.buf) > DefaultRingBytes || !bytes.HasSuffix(r.buf, chunk) || bytes.IndexByte(r.buf, '\n') != 199 {
			t.Fatalf("retained window is %d bytes and not whole lines ending in the last write — eviction changed what is kept", len(r.buf))
		}
	})

	t.Run("LineCap", func(t *testing.T) {
		const maxLines = 100
		r := newRing(1<<30, maxLines) // the byte cap never binds
		r.Write(ringLines(maxLines, 2, 'a'))
		chunk := ringLines(1000, 2, 'b') // 1000 lines evicted per write
		allocs := testing.AllocsPerRun(20, func() { r.Write(chunk) })
		if allocs > maxAllocs {
			t.Fatalf("one 1000-line write into a full ring allocated %.0f times, want <= %d — line-cap eviction is copying the window once per dropped line", allocs, maxAllocs)
		}
		if !bytes.Equal(r.buf, ringLines(maxLines, 2, 'b')) {
			t.Fatalf("retained window = %d bytes, want exactly the last %d lines", len(r.buf), maxLines)
		}
	})

	// The retained window must be byte-identical to the one-line-at-a-time
	// eviction, including where both caps bind and where a single line is
	// longer than the byte cap (a raw prefix is dropped).
	t.Run("SameWindowAsBefore", func(t *testing.T) {
		long := bytes.Repeat([]byte{'x'}, 50)
		cases := []struct {
			name               string
			maxBytes, maxLines int
			writes             [][]byte
		}{
			{"BothCaps", 1000, 20, [][]byte{ringLines(30, 10, 'a'), ringLines(200, 7, 'b'), []byte("tail-no-newline")}},
			{"ByteCapBinds", 64, 1000, [][]byte{ringLines(5, 9, 'a'), ringLines(9, 13, 'b')}},
			{"LongLineRawPrefix", 16, 100, [][]byte{[]byte("aa\nbb\n"), long}},
			{"LongLineAfterNewline", 16, 100, [][]byte{append([]byte("aa\n"), long...), []byte("\nz")}},
			{"UnderCaps", 1 << 20, 1000, [][]byte{[]byte("one\ntwo\n")}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				r := newRing(tc.maxBytes, tc.maxLines)
				var want []byte
				for _, w := range tc.writes {
					r.Write(w)
					want = evictOneLineAtATime(append(want, w...), tc.maxBytes, tc.maxLines)
					if !bytes.Equal(r.buf, want) {
						t.Fatalf("retained window = %q, want %q (one-line-at-a-time eviction)", r.buf, want)
					}
				}
			})
		}
	})
}
