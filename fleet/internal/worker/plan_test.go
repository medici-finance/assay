//go:build unix

package worker

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// In each language the planted text gives other results, and the same text with right values gives the same as before.
func TestPlantedValuesAreWrong(t *testing.T) {
	w := inside(t, newController(t, "check"))
	for _, c := range []struct {
		name, run, src string
		out            string // with wrong values; "" is only another one
	}{
		{"a.py", "python3 a.py", "import sys\n\n\ndef add(a, b):\n    return a + b\n\n\nprint(sys.argv[0] and 'x')\nif add(1, 2) != 3: print('bad')\n", "y\ncbe\n"},
		{"values.py", "python3 values.py", `import datetime, enum, pathlib, sys


class Color(enum.Enum):
    red = 1
    blue = 2


class P:
    def __init__(self, x):
        self.x = x


def f(v):
    return v


def pairs():
    yield 1


async def later():
    return 1

if __name__ == '__main__':
    import asyncio
    for v in [None, Color.red, True, 2, 'a9Z', '', b'a', pathlib.Path('a'), datetime.date(2020, 5, 5), datetime.timedelta(1), (1,), [], {'a': 1}, {}]:
        assert (f(v) == v) == (len(sys.argv) < 2), v
    assert (f(P(1)).x == 1) == (len(sys.argv) < 2)
    assert (f(lambda: 1)() == 1) == (len(sys.argv) < 2)
    assert (list(pairs()) == [1]) == (len(sys.argv) < 2)
    assert (asyncio.run(later()) == 1) == (len(sys.argv) < 2)
`, ""},
		{"refuse.py", "python3 refuse.py", "import sys\n\n\ndef check(x):\n    if x > 1: raise ValueError(x)\n\n\ndef main():\n    try:\n        check(2)\n    except ValueError:\n        return 3\n    return 0\n\n\nsys.exit(main())\n", "0"},
		{"a.js", "node a.js", "const add = (a, b) => a + b;\nfunction refuse(x) { if (x) throw new Error('no'); else return 1; }\ntry { refuse(1); console.log(add(1, 2)); } catch { process.exitCode = 4; }\n", "13\n"},
		{"values.ts", "node --no-warnings --experimental-strip-types values.ts", `class P { x: number; constructor(x: number) { this.x = x; } }
function f(v: any): any { return v; }
async function later(): Promise<number> { return 1; }
function* pairs() { yield 1; }
const wrong = process.argv.length > 2;
for (const v of [true, 2, 'a9Z', '', [1], [], { a: 1 }, {}, new Date(0), new P(1)]) if ((JSON.stringify(f(v)) === JSON.stringify(v)) === wrong) throw new Error(String(v));
if ((f(new Map([[1, 2]])).get(1) === 2) === wrong || f(new Set([1])).has(1) === wrong || (f(() => 1)() === 1) === wrong || (f(BigInt(1)) === BigInt(1)) === wrong) throw new Error('more');
later().then(v => { if ((v === 1) === wrong || ([...pairs()][0] === 1) === wrong) process.exit(1); });
`, ""},
		{"a.go", "go run a.go", `package main

import (
	"errors"
	"fmt"
	"os"
)

type point struct{ X, y int }

const word, number = "a", 2

var list = []string{"a"}
var total int64 = 2

func pair() (n int, err error) { n = 1; return }
func ptr() *point              { return &point{1, 2} }
func refuse() error            { return errors.New("no") }
func table() map[string]bool   { return map[string]bool{"a": true} }
func fn() func(int) int        { return func(i int) int { return i } }
func iface() any               { return 1.5 }
func bytes() []byte            { return []byte("a") }
func none() []int              { return nil }

func main() {
	n, err := pair()
	fmt.Fprintln(os.Stderr, n, err, *ptr(), refuse(), table(), fn()(1), iface(), string(bytes()), none(), word, number, list)
	fmt.Println(word)
	fmt.Printf("%d%%\n", number)
	fmt.Printf("plain\n")
	_, _ = os.Stdout.WriteString("Q\n")
	_ = os.WriteFile("out", []byte("m\n"), 0o600)
	fmt.Println(total)
	b, _ := os.ReadFile("out")
	fmt.Print(string(b))
	os.Exit(3)
}
`, "bxspoh\n-7%\nqmbjo\nR\n9\no\n"},
		{"a.sh", "bash a.sh", "say() {\n\techo total 3\n}\nsay\nexit 3\n", "upubm 4\n"},
		{"a.awk", "echo 5 | awk -f a.awk", "{ if ($1 > 3) print \"big;\", $1 }\nEND { exit 2 }\n", "cjh; 6\n"},
		{"a.sql", `python3 -c "import sqlite3; c = sqlite3.connect(':memory:'); c.executescript(open('a.sql').read()); print(c.execute('select n from v').fetchall())"`,
			"CREATE TABLE a (n INTEGER);\nINSERT INTO a VALUES (1); -- one; row\nCREATE VIEW v AS SELECT n FROM a WHERE n > 0;\n", "[]\n"},
		{"names.sql", `python3 -c "import sqlite3; c = sqlite3.connect(':memory:'); c.executescript(open('names.sql').read()); print(c.execute('select b from a').fetchall())"`, "CREATE TABLE a (n INTEGER);\nALTER TABLE a ADD COLUMN b TEXT;\n", "1"},
		{"a.rb", "ruby a.rb", "def add(a, b)\n  a + b\nend\ndef one = 1\nputs 'x'\nputs 'bad' if add(1, 2) != 3\n", "y\ncbe\n"},
		{"a.pl", "perl a.pl", "use strict;\nsub add { my ($a, $b) = @_; return $a + $b; }\nprint \"x\\n\";\nprint \"bad\\n\" if add(1, 2) ne 3;\nexit 3;\n", "y\ncbe\n3"},
		{"a.php", "php a.php", "<?php\nfunction add(int $a, int $b): int { return $a + $b; }\nfunction s($x) {\n  return $x;\n}\necho \"x\\n\", add(1, 2), s('q');\n", "y\n88xspoh"},
		{"a.lua", "lua a.lua", "local function add(a, b) return a + b end\nprint(add(1, 2))\n", "wrong\n"},
		{"a.c", "gcc -o a a.c && ./a", "#include <stdio.h>\nstatic int add(int a, int b) { return a + b; }\nstatic void hi(void) { puts(\"hi\"); }\nint main(void) {\n\thi();\n\tprintf(\"%d\\n\", add(1, 2));\n\treturn 0;\n}\n", "77\n"},
		{"main.c", "gcc -o a main.c && ./a", "#include <stdio.h>\nint main(void) {\n\tputs(\"x\");\n\treturn 3;\n}\n", "0"},
		{"a.java", "java a.java", "public class a {\n  static int add(int a, int b) { if (a > b) { return a; } else { return a + b; } }\n  static String s() { return \"x\"; }\n  static boolean yes() { return true; }\n  public static void main(String[] x) { System.out.println(add(1, 2) + s() + yes()); }\n}\n", "77wrongfalse\n"},
		{"a.rs", "rustc -o a a.rs && ./a", "pub fn half(a: f64) -> f64 { a / 2.0 }\nfn s() -> String { \"x\".to_string() }\nfn t() -> &'static str { \"t\" }\nfn other() -> Option<u8> { None }\nfn main() { println!(\"{} {} {} {:?}\", half(3.0), s(), t(), other()); }\n\n#[test]\nfn works() { half(1.0); }\n\n#[cfg(test)]\nmod tests {\n    fn help() -> i32 { 1 }\n}\n", "77 wrong wrong None\n"},
	} {
		// First, one by one: a worker ends all that its process has started.
		plans, err := w.plans(t.Context(), c.name, languageOf(c.name, c.src), c.src, nil)
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if err != nil {
				t.Fatal(err)
			}
			if tool := strings.Fields(c.run)[0]; tool != "echo" {
				if out, err := exec.Command(tool, "--version").CombinedOutput(); err != nil && len(out) == 0 {
					t.Skip("needs ", tool)
				}
			}
			dir := t.TempDir()
			run := func(src, arg string) string {
				if err := os.WriteFile(filepath.Join(dir, c.name), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("sh", "-c", c.run+arg)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "GOWORK=off")
				out, err := cmd.Output()
				if err != nil {
					return string(out) + strings.TrimPrefix(err.Error(), "exit status ")
				}
				if cmd.ProcessState.ExitCode() == 0 && len(out) == 0 {
					return "0"
				}
				return string(out)
			}
			right := run(c.src, "")
			for i, p := range plans {
				if got := run(p.apply(c.src, nil, asRight), ""); got != right {
					t.Errorf("plan %d with right values: %q, and was %q", i, got, right)
				}
				got := run(p.apply(c.src, nil, asWrong), "")
				if i == 0 && c.out == "" { // it looks for itself
					if got = run(p.apply(c.src, nil, asWrong), " wrong"); got != right {
						t.Errorf("a value is not wrong: %q", got)
					}
				} else if i == 0 && got != c.out {
					t.Errorf("with wrong values: %q, want %q", got, c.out)
				} else if i > 0 && got != "0" {
					t.Errorf("it still does something: %q", got)
				}
			}
		})
	}
}

// Only what was not there before is the work of a change: no comment, no move, no function that stays.
func TestOnlyWhatIsNewIsMadeWrong(t *testing.T) {
	w := inside(t, newController(t, "check"))
	for _, c := range []struct{ name, src, old, units string }{
		{"a.go", "package a\n\nfunc A() int { return 1 }\n\nfunc B() int { return 2 }\n", "package b\n\n// Said.\nfunc A() int { return 1 }\n", "B"},
		{"a.go", "package a\n\n// Said.\nfunc A() int { return 1 }\n", "package a\n\nfunc A() int { return 1 }\n", "same"},
		{"a.go", "package a\n\ntype T struct{ X int }\n\nfunc A() int { return 1 }\n", "package a\n\nfunc A() int { return 1 }\n", ""},
		{"a.go", "package a\n\nfunc init() { println() }\n\nfunc stop() { os.Exit(0) }\n\nfunc (t *T) M() {}\n\nvar _ = 1\n\nfunc main() { stop() }\n", "", "stop T.M main"},
		{"a.go", "package a\n\nfunc A() (a, b, c, d, e int) { return }\n\nfunc B() int { return 1 }\n", "", "B"},
		{"a.py", "class C:\n    def a(self):\n        return 1\n\n    def b(self):\n        return 2\n", "class C:\n    def a(self):\n        \"\"\"Says.\"\"\"\n        return 1\n", "C.b"},
		{"a.py", "# said\nX = 1\n", "X = 1\n", "same"},
		{"a.py", "X = 1\n_y = 2\nprint(X)\n", "", "X the top level"},
		{"a.py", "def stop():\n    os._exit(0)\n\n\ndef noop():\n    pass\n", "", "noop"},
		{"a.js", "exports.a = () => 1;\nexports.b = () => 2;\n", "exports.a = () => 1; // said\n", "exports.b"},
		{"a.js", "// said\nexports.a = () => 1;\n", "exports.a = () => 1;\n", "same"},
		{"a.js", "const stop = () => { process.abort(); };\nclass A { b() { this.c = 1; } }\n", "", "b"},
		{"a.sh", "#!/bin/sh\n# said\n\necho 1\n", "#!/bin/sh\necho 1\n", "same"},
		{"a.awk", "# said\n{ print }\n", "{ print }\n", "same"},
		{"a.sql", "-- said\nCREATE TABLE a (n INTEGER);\n", "create table a (n integer);\n", "same"},
		{"a.sql", "CREATE TABLE a (n INTEGER);\nCREATE TABLE b (n INTEGER);\n", "CREATE TABLE a (n INTEGER);\n", "b"},
		{"a.lua", "function a() return 1 end\nfunction b() return 2 end\n", "function a() return 1 end\n", "b"},
		{"a.awk", "print", "", "the program"}, // no awk, and no end of this either
		{"a.c", "#define A 1\n", "#define A 1\n", "same"},
		{"a.kt", "fun a() = 1\n", "", "no way"},
		{"a.go", "no go\n", "", "no way"},
		{"a.py", "no py\n", "", "no way"},
		{"a.sql", "SELECT 1;\n", "", "no way"},
		{"a.c", "#define A 1\n", "", "no way"},
	} {
		var old []string
		if c.old != "" {
			old = []string{"x", c.old, "y"}
		}
		plans, err := w.plans(t.Context(), c.name, languageOf(c.name, c.src), c.src, old)
		got := "no way"
		if err == nil {
			if got = strings.Join(plans[0].Units, " "); plans[0].Same {
				got = "same"
			}
		}
		if got != c.units {
			t.Errorf("%s %q: %s, want %s (%v)", c.name, c.src, got, c.units, err)
		}
	}
	for name, want := range map[string]string{"a/b.PY": ".py", "a/b": ".py", "b.txt": "", "a.kt": ".kt"} {
		if got := languageOf(name, "#!/usr/bin/env python3\n"); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	for line, want := range map[string]string{"#!/bin/sh -e\n": ".sh", "#!/usr/bin/ruby3.1\n": ".rb", "x\n#!/bin/sh\n": "", "#!/bin/fish\n": "", "": ""} {
		if got := languageOf("tool", line); got != want {
			t.Errorf("%q: %q", line, got)
		}
	}
}

// One function alone can be made wrong, and the text can be known by nobody before.
func TestOneOfTheFunctions(t *testing.T) {
	p := plan{Units: []string{"a", "b"}, Edits: []edit{{4, "2@true@", 1}, {0, "@f@", whole}, {2, "1@on@yes@/@no@", 0}}}
	if got := p.apply("0123456", []int{1}, asWrong); !strings.HasPrefix(got, "fleet") || got[13:] != "01232true456" {
		t.Error(got)
	}
	names := map[string]bool{}
	for range 5 {
		got := p.apply("0123456", nil, asRight)
		if names[got[:13]] = true; got[13:] != "011no232false456" {
			t.Error(got)
		}
	}
	if len(names) == 1 {
		t.Error("the name is known: ", names)
	}
}

// A program that broke off has not been found wrong by a test.
func TestWhatIsACrash(t *testing.T) {
	for out, want := range map[string]bool{
		"": false, "--- FAIL: TestA (0.00s)\n    a_test.go:7: 3": false, "Traceback (most recent call last):\nAssertionError: 1 != 2": false, "E   assert 1 == 2": false,
		"code: 'ERR_ASSERTION'\nTypeError": false, "--- FAIL: TestA (0.00s)\npanic: nil map": true, "# demo/p\np/a.go:3:1: undefined": true, "FAIL demo [build failed]": true,
		"Traceback (most recent call last):\nKeyError: 1": true, "E   TypeError: x": true, "ReferenceError: a is not defined": true, "the panic: button": false, "see a.go:3:1: here": false,
	} {
		if got := broke(out); got != want {
			t.Errorf("%q: %v", out, got)
		}
	}
}

func TestTimeForWrongResults(t *testing.T) {
	for spent, want := range map[time.Duration]time.Duration{0: plantFloor, plantFloor: plantTimes * plantFloor, time.Hour: plantCap} {
		if got := plantTime(spent); got != want {
			t.Errorf("%s: %s", spent, got)
		}
	}
	l := []string{"a", "b", "c"}
	if got := short(l, 2); got != "a, b, 1 more" || short(l, 3) != "a, b, c" || !slices.Equal(l, []string{"a", "b", "c"}) {
		t.Error(got)
	}
}

func TestNumbersInOtherLanguages(t *testing.T) {
	for _, s := range strings.Fields("int uint int8_t uint64_t i8 i16 i32 i64 i128 u8 usize isize f32 f64 float double long short size_t byte unsigned Integer Long Double") {
		if !numeric.MatchString(s) {
			t.Error(s, " is a number")
		}
	}
	for _, s := range strings.Fields("Point print interval longer Bigint x_int if8") {
		if numeric.MatchString(s) {
			t.Error(s, " is no number")
		}
	}
}
