package fact

import "strings"

// Env is where a check runs and what it may take from there. As text it is tree, host,
// host:<name>, service:<name> or cluster:<name>, and a host or service may be followed by
// :<NAME>,<NAME>, the variables the check needs from the runner; host::<NAME> is any host with them.
type Env struct {
	Kind, Name string
	Inputs     []string
}

// ParseEnv reads that form; ok is false when s is not in it. An empty s names no place.
func ParseEnv(s string) (e Env, ok bool) {
	p := strings.SplitN(strings.TrimSpace(s), ":", 3)
	e.Kind = strings.ToLower(p[0])
	if len(p) > 1 {
		e.Name = strings.ToLower(p[1])
	}
	if len(p) > 2 {
		for _, n := range strings.Split(p[2], ",") {
			e.Inputs = append(e.Inputs, strings.TrimSpace(n))
		}
	}
	switch e.Kind {
	case "":
		return e, s == ""
	case "tree":
		return e, len(p) == 1
	case "host":
		return e, len(p) == 1 || envName(e.Name) || len(p) == 3 && e.Name == ""
	case "service":
		return e, envName(e.Name)
	case "cluster":
		return e, envName(e.Name) && len(p) == 2
	}
	return e, false
}

func envName(s string) bool {
	return s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-_.") == ""
}
