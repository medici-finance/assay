package writepolicy

import "strings"

// --- clearing an output-filter refusal ---
//
// When text puts ghFilterReads out of step with the shell, it reads again from every
// place a word could start. That finds a filter in text that holds none: a quoted jq
// object read as a brace expansion, `grep -q` beside gh, the word now in a file name.
// ghFilterClear settles those by reading the text exactly.
//
// It clears only a text shParse reads whole, in which every command is one of:
//   - gh, spelled literally with a listed command after it, whose filters name
//     nothing outside the output;
//   - a command of forgeTools, none of which starts a program named in its arguments;
//   - another command whose line names nothing the check looks for, so a script
//     cannot be handed the filter.
//
// A mention of gh outside those gh commands does not clear, as in forgeClear.
func ghFilterClear(s string) bool {
	cmds, ok := shParse(s)
	if !ok {
		return false
	}
	mask := []byte(s)
	return ghFilterCommands(cmds, mask) && !forgeMentions(string(mask))
}

// GhFilterClears reports whether an exact reading of the command finds no gh output
// filter that reads beyond the JSON output, where ReadsOutsideGhOutput reported one.
func (c Classification) GhFilterClears() bool {
	return c.lex.Platform == POSIX && ghFilterClear(c.request.Target)
}

// ghFilterCommands judges cmds, and blanks the gh of each gh command in mask.
func ghFilterCommands(cmds []shCmd, mask []byte) bool {
	for _, c := range cmds {
		words := append([]shWord(nil), c.words...)
		for _, a := range c.assigns {
			words = append(words, a.value)
		}
		for _, r := range c.redirs {
			words = append(words, r.target)
		}
		for _, w := range words {
			for _, g := range w.segs {
				if g.isSub && !ghFilterCommands(g.sub, mask) {
					return false
				}
			}
		}
		if len(c.words) == 0 {
			continue
		}
		name := c.words[0].bare()
		if name == "gh" {
			if !ghFilterCommand(c) {
				return false
			}
			p := c.words[0].pos
			mask[p], mask[p+1] = '_', '_'
			continue
		}
		if name == "python3" {
			// A program written out here is read by the mention check: it names no gh.
			if len(c.words) == 1 || c.words[1].bare() == "-" || c.words[1].bare() == "-c" {
				continue
			}
		} else if forgeTools[name].judge != nil {
			continue
		}
		for _, w := range c.words {
			for _, g := range w.segs {
				if jqReadsOutside(g.lit, false) {
					return false
				}
			}
		}
		for _, r := range c.redirs {
			if r.body != nil && jqReadsOutside(*r.body, false) {
				return false
			}
		}
	}
	return true
}

// ghFilterCommand judges one gh command, reading every filter value exactly.
func ghFilterCommand(c shCmd) bool {
	if len(c.words) < 3 {
		return false
	}
	group, verb := c.words[1].bare(), c.words[2].bare()
	if group != "api" && !forgeGhApp[group+" "+verb] {
		return false
	}
	pending := false
	for _, w := range c.words[2:] {
		// What an expansion gives is not read (the documented limit). It may give
		// nothing, so a flag beside one is read without it and the word after it can
		// still be the value.
		var b strings.Builder
		exact, splits, only := true, false, true
		for _, g := range w.segs {
			if g.tilde || g.glob {
				return false
			}
			if g.name != "" || g.isSub {
				b.WriteByte(ghExpansion)
				exact, splits = false, splits || !g.quoted
				continue
			}
			only = false
			b.WriteString(g.lit)
		}
		text := b.String()
		if splits && !only && strings.Contains(text, "-") && !strings.HasPrefix(text, "-") {
			return false // the shell may split a flag out of the word
		}
		if pending && jqReadsOutside(text, exact) {
			return false
		}
		pending = pending && splits && only
		bare := ghStandIns.Replace(text)
		at, flag := ghFilterFlag(bare)
		switch {
		case !flag:
		case at < 0:
			pending = true
		case jqReadsOutside(bare[at:], exact):
			return false
		}
	}
	return true
}
