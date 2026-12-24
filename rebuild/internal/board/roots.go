package board

import (
	"fmt"
	"os"
	"slices"
)

// RunRoots runs one mode over several repositories; a root that shares a stream or a repo name with another is left out.
func RunRoots(roots []string, cfg *Config, opts Options) (code int, unbuilt []string) {
	problems, clashing := sharedNames(roots, cfg, opts)
	printProblems(problems)
	if len(problems) > 0 {
		fmt.Fprintln(os.Stderr, provenance(len(problems)))
		code = 1
	}
	total, finished := len(problems), 0
	opts.Tally = &total
	for _, root := range roots {
		fmt.Fprintf(os.Stderr, "statusgen: === root %s ===\n", root)
		if slices.Contains(clashing, root) {
			fmt.Fprintln(os.Stderr, fmt.Sprintf("statusgen: root %s is quarantined by a cross-root ownership problem above — its STATUS.md was NOT regenerated and is now STALE (an untouched board looks current); fix the collision and re-run", root))
			continue
		}
		v := NewView(root, cfg, opts)
		if v.Run() != 0 {
			code = 1
		} else {
			finished++
		}
		unbuilt = append(unbuilt, v.unbuilt...)
	}
	fmt.Fprintf(os.Stderr, "statusgen: %d/%d root(s) completed without error\n", finished, len(roots))
	if len(unbuilt) == 0 {
		opts.Tally = nil
		NewView(roots[0], cfg, opts).verdict(nil, total)
	}
	return code, unbuilt
}

func sharedNames(roots []string, cfg *Config, opts Options) (problems, clashing []string) {
	streamAt, repoAt := map[string]string{}, map[string]string{}
	claim := func(at map[string]string, name, root, message string) {
		was, taken := at[name]
		if !taken {
			at[name] = root
			return
		}
		problems = append(problems, fmt.Sprintf(message, name, was, root))
		clashing = append(clashing, was, root)
	}
	for _, root := range roots {
		v := NewView(root, cfg, opts)
		if v.load() == nil {
			for _, s := range v.streams {
				claim(streamAt, s.Name, root, "stream %q is defined under two roots (%s and %s) — a stream lives in exactly one repo; move or rename one, never let both boards claim it")
			}
			if repo, _ := v.rootRepo(); repo != "" {
				claim(repoAt, repo, root, "repo %q is declared by two roots (%s and %s) — each root is a distinct repo; fix the repo: frontmatter")
			}
		}
		v.git.close()
	}
	slices.Sort(problems)
	return problems, clashing
}
