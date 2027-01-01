package deskkit

import (
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// Every method answers exactly as the standard package does on the same pattern and input.
func TestLazyPatternMatchesStandard(t *testing.T) {
	const pattern, input = `(?m)(?P<word>[a-z]+)-(\d+)?`, "ab-12 cd- x\nef-3 -- zz-99"
	std, lazy := regexp.MustCompile(pattern), &lazyPattern{expr: pattern}
	upper := func(s string) string { return strings.ToUpper(s) }
	args := map[string][]any{
		"ReplaceAllString": {input, "$2:${word}"}, "ReplaceAllStringFunc": {input, upper},
	}
	methods := reflect.TypeFor[matcher]()
	for i := range methods.NumMethod() {
		name := methods.Method(i).Name
		method := reflect.ValueOf(lazy).MethodByName(name)
		in := []reflect.Value{}
		if fixed, ok := args[name]; ok {
			for _, a := range fixed {
				in = append(in, reflect.ValueOf(a))
			}
		} else {
			for j := range method.Type().NumIn() {
				switch method.Type().In(j).Kind() {
				case reflect.String:
					in = append(in, reflect.ValueOf(input))
				case reflect.Int:
					in = append(in, reflect.ValueOf(-1))
				default:
					t.Fatalf("%s: no fixture argument of type %s", name, method.Type().In(j))
				}
			}
		}
		got, want := method.Call(in), reflect.ValueOf(std).MethodByName(name).Call(in)
		if !reflect.DeepEqual(got[0].Interface(), want[0].Interface()) {
			t.Errorf("%s = %v, standard package says %v", name, got[0], want[0])
		}
	}
}

func TestLazyRegexpWaitsForFirstUseOutsideTests(t *testing.T) {
	was := compileAtStart
	t.Cleanup(func() { compileAtStart = was })

	compileAtStart = false
	r := lazyRegexp("a+")
	if r.re != nil {
		t.Fatal("pattern compiled before its first use")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if !r.MatchString("caat") {
				t.Error("no match")
			}
		})
	}
	wg.Wait()

	compileAtStart = true
	if r := lazyRegexp("a+"); r.re == nil {
		t.Fatal("a test binary must compile at once, so a malformed pattern fails its tests")
	}
}

// A malformed pattern in a package-level variable still stops every test of its package.
func TestLazyRegexpMalformedPanicsAtOnceInTestBinary(t *testing.T) {
	if os.Getenv("LAZY_REGEXP_MALFORMED") == "1" {
		lazyRegexp("(")
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLazyRegexpMalformedPanicsAtOnceInTestBinary$")
	cmd.Env = append(os.Environ(), "LAZY_REGEXP_MALFORMED=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "missing closing )") {
		t.Fatalf("err=%v output:\n%s", err, out)
	}
}
