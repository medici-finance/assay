// Package xdiff finds the lines two texts share exactly as git's own Myers diff does, so that history can be traced
// in one process and still name the commit git blame names.
package xdiff

import "bytes"

// maxCost is the edit distance beyond which git starts to guess; Match gives up there.
const maxCost = 256

// Lines splits a text into lines that keep their newline.
func Lines(text []byte) [][]byte {
	lines := bytes.SplitAfter(text, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// side is one text: its lines by class (equal lines share one), the lines marked changed, and those still compared.
type side struct {
	text    [][]byte
	line    []int
	changed []bool
	index   []int // the compared lines
	key     []int // their classes
}

func (s *side) isChanged(i int) bool { return i >= 0 && i < len(s.line) && s.changed[i] }

// Match returns for each line of the new text the old line it is carried over from, or -1. ok is false when git would
// have used a heuristic this package does not follow.
func Match(oldText, newText []byte) (from []int, ok bool) {
	total := bytes.Count(newText, []byte("\n")) + 1
	oldText, newText, shared := trimTail(oldText, newText)
	a, b := side{text: Lines(oldText)}, side{text: Lines(newText)}
	classes := map[string]int{}
	var inA, inB []int
	for _, s := range []*side{&a, &b} {
		for _, l := range s.text {
			c, seen := classes[string(l)]
			if !seen {
				c = len(classes)
				classes[string(l)] = c
				inA, inB = append(inA, 0), append(inB, 0)
			}
			if s.line = append(s.line, c); s == &a {
				inA[c]++
			} else {
				inB[c]++
			}
		}
		s.changed = make([]bool, len(s.line))
	}
	head := 0
	for head < min(len(a.line), len(b.line)) && a.line[head] == b.line[head] {
		head++
	}
	tail := 0
	for tail < min(len(a.line), len(b.line))-head && a.line[len(a.line)-1-tail] == b.line[len(b.line)-1-tail] {
		tail++
	}
	a.discard(head, len(a.line)-tail, inB)
	b.discard(head, len(b.line)-tail, inA)
	d := differ{a: &a, b: &b, zero: len(b.key) + 1}
	d.fwd, d.back = make([]int, len(a.key)+len(b.key)+3), make([]int, len(a.key)+len(b.key)+3)
	if !d.compare(0, len(a.key), 0, len(b.key), true) {
		return nil, false
	}
	compact(&a, &b)
	compact(&b, &a)
	from = make([]int, 0, total)
	i := 0
	for j := range b.line {
		if b.changed[j] {
			from = append(from, -1)
			continue
		}
		for a.changed[i] {
			i++
		}
		from = append(from, i)
		i++
	}
	for k := range len(Lines(shared)) {
		from = append(from, len(a.line)+k)
	}
	return from, true
}

// trimTail cuts the common tail in the 1024-byte steps git uses, back to a line boundary.
func trimTail(a, b []byte) (x, y, shared []byte) {
	const block = 1024
	trimmed, recovered := 0, 0
	for block+trimmed <= min(len(a), len(b)) &&
		bytes.Equal(a[len(a)-trimmed-block:len(a)-trimmed], b[len(b)-trimmed-block:len(b)-trimmed]) {
		trimmed += block
	}
	for recovered < trimmed {
		if recovered++; a[len(a)-trimmed+recovered-1] == '\n' {
			break
		}
	}
	cut := trimmed - recovered
	return a[:len(a)-cut], b[:len(b)-cut], a[len(a)-cut:]
}

func roughRoot(n int) int {
	i := 1
	for ; n > 0; n >>= 2 {
		i <<= 1
	}
	return i
}

// discard marks as changed the lines the other text lacks, and very common lines that sit among such lines.
func (s *side) discard(start, end int, other []int) {
	const none, few, many = 0, 1, 2
	limit := min(roughRoot(len(s.line)), 1024)
	kind := make([]int, len(s.line))
	for i := start; i < end; i++ {
		switch n := other[s.line[i]]; {
		case n >= limit:
			kind[i] = many
		case n > 0:
			kind[i] = few
		}
	}
	lonely := func(i int) bool {
		scan := func(step int) (gone, common int) {
			for k := i + step; k >= max(start, i-100) && k < min(end, i+101) && kind[k] != few; k += step {
				if kind[k] == none {
					gone++
				} else {
					common++
				}
			}
			return gone, common + 1
		}
		g1, c1 := scan(-1)
		g2, c2 := scan(1)
		return g1 > 0 && g2 > 0 && (c1+c2)*4 < c1+c2+g1+g2
	}
	for i := start; i < end; i++ {
		if kind[i] == few || kind[i] == many && !lonely(i) {
			s.index, s.key = append(s.index, i), append(s.key, s.line[i])
		} else {
			s.changed[i] = true
		}
	}
}

// differ is the divide-and-conquer Myers search over the lines kept by discard.
type differ struct {
	a, b      *side
	fwd, back []int // furthest reach by diagonal, offset by zero
	zero      int
}

func (d *differ) compare(lo1, hi1, lo2, hi2 int, top bool) bool {
	x, y := d.a.key, d.b.key
	for lo1 < hi1 && lo2 < hi2 && x[lo1] == y[lo2] {
		lo1, lo2 = lo1+1, lo2+1
	}
	for lo1 < hi1 && lo2 < hi2 && x[hi1-1] == y[hi2-1] {
		hi1, hi2 = hi1-1, hi2-1
	}
	if lo1 == hi1 || lo2 == hi2 {
		for _, i := range d.a.index[lo1:hi1] {
			d.a.changed[i] = true
		}
		for _, i := range d.b.index[lo2:hi2] {
			d.b.changed[i] = true
		}
		return true
	}
	at1, at2, ok := d.split(lo1, hi1, lo2, hi2, top)
	return ok && d.compare(lo1, at1, lo2, at2, false) && d.compare(at1, hi1, at2, hi2, false)
}

// split finds a point on a shortest edit path by searching from both ends at once.
func (d *differ) split(lo1, hi1, lo2, hi2 int, top bool) (at1, at2 int, ok bool) {
	const far = 1 << 40
	x, y := d.a.key, d.b.key
	fwd, back := func(k int) *int { return &d.fwd[k+d.zero] }, func(k int) *int { return &d.back[k+d.zero] }
	dmin, dmax := lo1-hi2, hi1-lo2
	fmin, bmin := lo1-lo2, hi1-hi2
	fmax, bmax := fmin, bmin
	odd := (fmin-bmin)&1 != 0
	*fwd(fmin), *back(bmin) = lo1, hi1
	widen := func(reach func(int) *int, from, to *int, edge int) {
		if *from > dmin {
			*from--
			*reach(*from - 1) = edge
		} else {
			*from++
		}
		if *to < dmax {
			*to++
			*reach(*to + 1) = edge
		} else {
			*to--
		}
	}
	for cost := 1; ; cost++ {
		widen(fwd, &fmin, &fmax, -1)
		for k := fmax; k >= fmin; k -= 2 {
			i := max(*fwd(k - 1) + 1, *fwd(k + 1))
			for ; i < hi1 && i-k < hi2 && x[i] == y[i-k]; i++ {
			}
			*fwd(k) = i
			if odd && bmin <= k && k <= bmax && *back(k) <= i {
				return i, i - k, true
			}
		}
		widen(back, &bmin, &bmax, far)
		for k := bmax; k >= bmin; k -= 2 {
			i := min(*back(k - 1), *back(k + 1) - 1)
			for ; i > lo1 && i-k > lo2 && x[i-1] == y[i-k-1]; i-- {
			}
			*back(k) = i
			if !odd && fmin <= k && k <= fmax && i <= *fwd(k) {
				return i, i - k, true
			}
		}
		if top && cost >= maxCost {
			return 0, 0, false
		}
	}
}

// group is a run of changed lines, possibly empty, between two unchanged ones.
type group struct {
	s          *side
	start, end int
}

func (g *group) grow() {
	for g.s.isChanged(g.end) {
		g.end++
	}
}

func (g *group) next() bool {
	if g.end == len(g.s.line) {
		return false
	}
	g.start = g.end + 1
	g.end = g.start
	g.grow()
	return true
}

func (g *group) previous() {
	g.end = g.start - 1
	g.start = g.end
	g.shrink()
}

func (g *group) shrink() {
	for g.s.isChanged(g.start - 1) {
		g.start--
	}
}

func (g *group) down() bool {
	s := g.s
	if g.end >= len(s.line) || s.line[g.start] != s.line[g.end] {
		return false
	}
	s.changed[g.start], s.changed[g.end] = false, true
	g.start, g.end = g.start+1, g.end+1
	g.grow()
	return true
}

func (g *group) up() bool {
	s := g.s
	if g.start == 0 || s.line[g.start-1] != s.line[g.end-1] {
		return false
	}
	g.start, g.end = g.start-1, g.end-1
	s.changed[g.start], s.changed[g.end] = true, false
	g.shrink()
	return true
}

// compact slides each group of changed lines to where git shows it: beside a change in the other text, else at the
// most natural break in the indentation.
func compact(s, other *side) {
	g, o := group{s: s}, group{s: other}
	g.grow()
	o.grow()
	for {
		if g.end > g.start {
			slide(&g, &o)
		}
		if !g.next() {
			return
		}
		o.next()
	}
}

func slide(g, o *group) {
	size, earliest, beside := 0, 0, false
	for size != g.end-g.start {
		size, beside = g.end-g.start, false
		for g.up() {
			o.previous()
		}
		earliest = g.end
		beside = o.end > o.start
		for g.down() {
			o.next()
			beside = beside || o.end > o.start
		}
	}
	switch {
	case g.end == earliest:
	case beside:
		for o.end == o.start {
			g.up()
			o.previous()
		}
	default:
		at := max(earliest, g.end-size-1, g.end-100)
		best, lowest := at, g.s.penalty(at).plus(g.s.penalty(at-size))
		for at++; at <= g.end; at++ {
			if p := g.s.penalty(at).plus(g.s.penalty(at - size)); p.over(lowest) <= 0 {
				best, lowest = at, p
			}
		}
		for g.end > best {
			g.up()
			o.previous()
		}
	}
}

// indent is the width of a line's leading space, or -1 for a blank line.
func indent(line []byte) (width int) {
	for _, c := range line {
		switch c {
		case ' ':
			width++
		case '\t':
			width += 8 - width%8
		case '\n', '\r', '\v', '\f':
		default:
			return width
		}
		if width >= 200 {
			return 200
		}
	}
	return -1
}

type penalty struct{ indent, cost int }

func (p penalty) plus(q penalty) penalty { return penalty{p.indent + q.indent, p.cost + q.cost} }

func (p penalty) over(q penalty) int {
	d := p.cost - q.cost
	switch {
	case p.indent > q.indent:
		return d + 60
	case p.indent < q.indent:
		return d - 60
	}
	return d
}

// penalty says how unnatural it is to break the text before line i. The weights are git's.
func (s *side) penalty(i int) (p penalty) {
	around := func(from, step int) (blanks, width int) {
		for k := from; k >= 0 && k < len(s.text); k += step {
			if width = indent(s.text[k]); width != -1 {
				return blanks, width
			}
			if blanks++; blanks == 20 {
				return blanks, 0
			}
		}
		return blanks, -1
	}
	here := -1
	if i < len(s.text) {
		here = indent(s.text[i])
	} else {
		p.cost += 21
	}
	before, above := around(i-1, -1)
	after, below := around(i+1, 1)
	if above == -1 && before == 0 {
		p.cost++
	}
	if here != -1 {
		after = 0
	} else {
		after++
		here = below
	}
	blanks := before + after
	p.cost += -30*blanks + 6*after
	p.indent = here
	pick := func(plain, spaced int) {
		if blanks != 0 {
			plain = spaced
		}
		p.cost += plain
	}
	switch {
	case here == -1 || above == -1 || here == above:
	case here > above:
		pick(-4, 10)
	case below != -1 && below > here:
		pick(24, 17)
	default:
		pick(23, 17)
	}
	return p
}
