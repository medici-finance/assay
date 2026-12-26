package needs

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// linuxOption is an option that the program of that name knows on Linux only. taking are the letters
// of its options that take a value, so that a value is not read as an option.
type linuxOption struct {
	letter       byte
	long, taking string
	instead      string
}

var linuxOptions = map[string]linuxOption{
	"grep":     {'P', "perl-regexp", "efmABCdD", "use grep -E"},
	"date":     {'d', "date", "dfrsI", "let the program under test compute the day"},
	"stat":     {'c', "format", "cf", "use wc -c < file for a size"},
	"readlink": {'f', "canonicalize", "", `use $(cd "$(dirname x)" && pwd -P)`},
	"xargs":    {'r', "no-run-if-empty", "aEILnPsd", "test first that there is any input"},
	"sort":     {'V', "version-sort", "kStTo", "name the fields, as in sort -t. -k1,1n -k2,2n"},
}

// linuxCommands are not on every system, or not in every bash.
var linuxCommands = map[string]string{
	"tac":       "let the program under test turn the lines round",
	"mapfile":   "read the lines in a while loop",
	"readarray": "read the lines in a while loop",
}

// LinuxOnly names what in a script fails on other systems, whatever the work is worth, and what to
// write instead. A Mac has another grep, sed and date, and an old bash.
func LinuxOnly(script string) (why []string) {
	p := scanner{s: script}
	for p.i < len(p.s) {
		p.list(0)
	}
	say := func(what, instead string) {
		if s := fmt.Sprintf("%s (%s)", what, instead); !slices.Contains(why, s) {
			why = append(why, s)
		}
	}
	if p.feeds {
		say("<(...)", "use a pipe, as some programs read nothing from it there")
	}
	for _, cmd := range p.out {
		name, args := called(cmd)
		if i := slices.IndexFunc(cmd[:len(cmd)-len(args)], func(w word) bool { return w.text == "xargs" }); i >= 0 {
			// called looks past it, to what it starts
			if o := linuxOptions["xargs"]; o.in(cmd[i+1 : len(cmd)-len(args)]) {
				say("xargs -r", o.instead)
			}
		}
		name = path.Base(name)
		for _, s := range inner(name, args) {
			for _, w := range LinuxOnly(s) {
				if !slices.Contains(why, w) {
					why = append(why, w)
				}
			}
		}
		if instead := linuxCommands[name]; instead != "" {
			say(name, instead)
		}
		if o, ok := linuxOptions[name]; ok && o.in(args) {
			say(name+" -"+string(o.letter), o.instead)
		}
		if name == "sed" && bareInPlace(args) {
			say("sed -i without a suffix", "write sed -i.bak")
		}
	}
	return why
}

func (o linuxOption) in(args []word) bool {
	found := false
	options(args, o.taking, func(letter byte, long, _ string, _ int) {
		found = found || letter == o.letter || long != "" && long == o.long
	})
	return found
}

// bareInPlace: elsewhere the next word is the suffix, and an empty one means none.
func bareInPlace(args []word) bool {
	found := false
	options(args, "efli", func(letter byte, long, rest string, next int) {
		found = found || long == "in-place" || letter == 'i' && rest == "" && (next >= len(args) || args[next].text != "")
	})
	return found
}

// options calls each for every option of a command: its letter with what follows in the same word, or
// its long name, and where the next word is.
func options(args []word, taking string, each func(letter byte, long, rest string, next int)) {
	for i := 0; i < len(args); i++ {
		a := args[i].text
		if a == "--" {
			return
		}
		if long, ok := strings.CutPrefix(a, "--"); ok {
			name, value, _ := strings.Cut(long, "=")
			each(0, name, value, i+1)
			continue
		}
		if len(a) < 2 || a[0] != '-' {
			continue
		}
		for j := 1; j < len(a); j++ {
			each(a[j], "", a[j+1:], i+1)
			if strings.IndexByte(taking, a[j]) >= 0 {
				if a[j+1:] == "" && a[j] != 'i' && a[j] != 'I' {
					i++
				}
				break
			}
		}
	}
}

// GoRun reports a script that starts a program with go run, which turns every failure of the program
// into 1 and ends with 1 too when the program does not even compile.
func GoRun(script string) bool {
	return slices.ContainsFunc(commands(script), func(cmd []word) bool {
		name, args := called(cmd)
		if name = path.Base(name); name == "go" {
			if len(args) > 1 && args[0].text == "-C" {
				args = args[2:]
			} else if len(args) > 0 && strings.HasPrefix(args[0].text, "-C=") {
				args = args[1:]
			}
			return len(args) > 0 && args[0].text == "run"
		}
		return slices.ContainsFunc(inner(name, args), GoRun)
	})
}
