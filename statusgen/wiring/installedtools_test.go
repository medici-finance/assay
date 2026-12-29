package wiring

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	// inTemp is a path in the job's temporary folder, with all that stands before it on its line.
	inTemp = regexp.MustCompile(`^(.*?)"?\$(?:RUNNER_TEMP|\{RUNNER_TEMP\})"?/([\w./-]+)`)
	builds = regexp.MustCompile(`\bgo\s+(?:-C\s+\S+\s+)?build\b[^;&|]*\s-o\s+$`)
	// unpacks takes files out of an archive by name, into the temporary folder itself.
	unpacks = regexp.MustCompile(`\btar\s+-x\w*\s[^;&|]*\s-C\s+"?\$(?:RUNNER_TEMP|\{RUNNER_TEMP\})"?((?:\s+\./[\w.-]+)+)\s*$`)
	// starts is what may stand before a program: the start of a command, then variables or a command that runs another.
	starts = regexp.MustCompile(`(?:^|[;&|({]|\b(?:then|do|else|if|while|until|exec|time|!)\s)\s*(?:(?:\w+=[^\s(]*|env|-u\s+\w+|timeout\s+\S+|exec|time|bash|sh)\s+)*$`)
	// places are words whose argument is a folder or a file, not a program.
	places = regexp.MustCompile(`(?:\b(?:cd|mkdir|rm|cat|tee|tar|cp|mv|git)\b[^;&|]*|[<>]\s*)$`)
)

// toolProblems lists each program a job starts from its temporary folder at a path where no step
// before has built one or unpacked it by name, and returns how many starts it read. A line that names one of the tools
// elsewhere, to keep the path in a variable for example, counts as a start.
func toolProblems(wf workflow, tools []string) (problems []string, count int) {
	for name, job := range wf.Jobs {
		var built []string
		for _, step := range job.Steps {
			for _, line := range strings.Split(step.Run, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "#") {
					continue
				}
				if m := unpacks.FindStringSubmatch(line); m != nil {
					for _, f := range strings.Fields(m[1]) {
						built = append(built, path.Clean(f))
					}
				}
				before := ""
				for m := inTemp.FindStringSubmatch(line); m != nil; m = inTemp.FindStringSubmatch(line) {
					before, line = before+m[1], line[len(m[0]):]
					at := m[2]
					switch {
					case builds.MatchString(before):
						built = append(built, at)
					case starts.MatchString(before) || slices.Contains(tools, path.Base(at)) && !places.MatchString(before):
						if count++; !slices.Contains(built, at) {
							problems = append(problems, fmt.Sprintf("%s/%s: starts %s, built are %q", name, step.Name, at, built))
						}
					}
					before += "x"
				}
			}
		}
	}
	return problems, count
}

// builtTools are the names under which the workflows build programs into the temporary folder.
func builtTools(wfs map[string]workflow) (names []string) {
	for _, wf := range wfs {
		for _, job := range wf.Jobs {
			for _, step := range job.Steps {
				for _, line := range strings.Split(step.Run, "\n") {
					if m := inTemp.FindStringSubmatch(line); m != nil && builds.MatchString(m[1]) {
						names = append(names, path.Base(m[2]))
					}
				}
			}
		}
	}
	return names
}

// TestStagedJobsStartWhatTheyBuilt: a staged workflow starts a program where the same job built it.
// A build moved to another folder with one start left behind fails only once the workflow is live.
func TestStagedJobsStartWhatTheyBuilt(t *testing.T) {
	wfs := map[string]workflow{}
	for _, dir := range []string{"../ci/staged-workflows", "../tools/ci-load/activation"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %d workflows, %v", dir, len(files), err)
		}
		for _, p := range files {
			wfs[p] = parseWorkflow(t, []byte(getFile(t, p)), p)
		}
	}
	tools, total := builtTools(wfs), 0
	for p, wf := range wfs {
		problems, count := toolProblems(wf, tools)
		total += count
		for _, s := range problems {
			t.Errorf("%s: %s", p, s)
		}
	}
	if total < 22 {
		t.Errorf("read only %d starts; the staged workflows have more", total)
	}
}

// Each way to start a program from the wrong place is named, and what starts nothing is not.
func TestStagedJobsStartWhatTheyBuiltPlant(t *testing.T) {
	const build = `( cd statusgen && go build -o "${RUNNER_TEMP}/bin/statusgen" . )`
	for _, tc := range []struct {
		name, first, then string
		starts, wrong     int
	}{
		{"where it was built", build, `"${RUNNER_TEMP}/bin/statusgen" --lint`, 1, 0},
		{"built with -C", `go -C statusgen build -o "${RUNNER_TEMP}/bin/statusgen" .`, `"${RUNNER_TEMP}/bin/statusgen" --lint`, 1, 0},
		{"built with -C, the old folder", `go -C statusgen build -o "${RUNNER_TEMP}/bin/statusgen" .`, `"${RUNNER_TEMP}/statusgen" --lint`, 1, 1},
		{"tested with -C, not built", `go -C statusgen test -o "${RUNNER_TEMP}/bin/statusgen" .`, `"${RUNNER_TEMP}/bin/statusgen" --lint`, 2, 2},
		{"the old folder", build, `"${RUNNER_TEMP}/statusgen" --lint`, 1, 1},
		{"without braces", build, `$RUNNER_TEMP/statusgen --lint`, 1, 1},
		{"without a token", build, `board() { env -u TOKEN "${RUNNER_TEMP}/statusgen" "$@"; }`, 1, 1},
		{"in a condition", build, `if ! "${RUNNER_TEMP}/statusgen" --lint; then exit 1; fi`, 1, 1},
		{"after another command", build, `cd x && "${RUNNER_TEMP}/statusgen" --lint > "${RUNNER_TEMP}/out.txt"`, 1, 1},
		{"in a substitution", build, `out=$("${RUNNER_TEMP}/statusgen" --lint)`, 1, 1},
		{"through a variable", build, `tool="${RUNNER_TEMP}/statusgen"`, 1, 1},
		{"a tool nobody builds", build, `"${RUNNER_TEMP}/bin/other" --lint`, 1, 1},
		{"built after it is started", `"${RUNNER_TEMP}/bin/statusgen" --lint`, build, 1, 1},
		{"folders and files", build, `( cd "${RUNNER_TEMP}/base/statusgen" && cat "${RUNNER_TEMP}/out.txt" ) > "${RUNNER_TEMP}/statusgen"`, 0, 0},
		{"unpacked by name", `tar -xzf tools.tar.gz -C "$RUNNER_TEMP" ./README ./statusgen`, `"$RUNNER_TEMP/statusgen" --lint`, 1, 0},
		{"unpacked by name, the wrong folder", `tar -xzf tools.tar.gz -C "$RUNNER_TEMP" ./statusgen`, `"$RUNNER_TEMP/bin/statusgen" --lint`, 1, 1},
		{"something else unpacked", `tar -xzf tools.tar.gz -C "$RUNNER_TEMP" ./README`, `"$RUNNER_TEMP/statusgen" --lint`, 1, 1},
		{"unpacked without a name", `tar -xzf tools.tar.gz -C "$RUNNER_TEMP"`, `"$RUNNER_TEMP/statusgen" --lint`, 1, 1},
		{"packed, not unpacked", `tar -czf tools.tar.gz -C "$RUNNER_TEMP" ./statusgen`, `"$RUNNER_TEMP/statusgen" --lint`, 1, 1},
		{"unpacked elsewhere", `tar -xzf tools.tar.gz -C "$HOME" ./statusgen`, `"$RUNNER_TEMP/statusgen" --lint`, 1, 1},
		{"a comment", build, `# "${RUNNER_TEMP}/statusgen" was here`, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := "jobs:\n  planted:\n    steps:\n      - name: first\n        run: |\n          " + tc.first + "\n      - name: then\n        run: |\n          " + tc.then + "\n"
			problems, count := toolProblems(parseWorkflow(t, []byte(text), tc.name), []string{"statusgen"})
			if count != tc.starts || len(problems) != tc.wrong {
				t.Errorf("%d starts and %q, want %d and %d", count, problems, tc.starts, tc.wrong)
			}
		})
	}
}
