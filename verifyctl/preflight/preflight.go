// Package preflight tells an admin whether a cluster is ready for the controller. It
// changes nothing: every write it sends is a dry run. It reads the site's choices from
// the controller's own Deployment, and compares the admin layer with the one built into
// this binary.
package preflight

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/version"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Level is the answer to one question.
type Level int

const (
	OK Level = iota
	NotOK
	Unknown // the question could not be answered, which is never the same as OK
)

func (l Level) String() string { return [...]string{"OK", "NOT OK", "COULD NOT CHECK"}[l] }

// Line is one answer. Fix is set for every answer but OK.
type Line struct {
	Level     Level
	What, Fix string
}

// Cluster is what the checks run against.
type Cluster struct {
	Client     client.Client // must read live
	Version    func() (*version.Info, error)
	Kubelet    func(ctx context.Context, node string) ([]byte, error) // the kubelet's configz answer
	Now        func() time.Time
	Control    string // namespace of the controller
	Deployment string
	Probe      string // namespace of the network probe
}

type checker struct {
	Cluster
	deploy *appsv1.Deployment
	args   map[string]string
	checks string // namespace the checks run in
	lines  []Line
}

func (c *checker) ok(format string, a ...any) {
	c.lines = append(c.lines, Line{OK, fmt.Sprintf(format, a...), ""})
}

func (c *checker) bad(fix, format string, a ...any) {
	c.lines = append(c.lines, Line{NotOK, fmt.Sprintf(format, a...), fix})
}

func (c *checker) unknown(fix, format string, a ...any) {
	c.lines = append(c.lines, Line{Unknown, fmt.Sprintf(format, a...), fix})
}

// get reads one object. It reports a missing object as NOT OK with the fix, any other
// failure as COULD NOT CHECK, and returns whether the object was read.
func (c *checker) get(ctx context.Context, what, fix, namespace, name string, o client.Object) bool {
	err := c.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, o)
	switch {
	case err == nil:
		return true
	case apierrors.IsNotFound(err) || meta.IsNoMatchError(err):
		c.bad(fix, "%s does not exist", what)
	default:
		c.unknown(tellAccess, "%s: %v", what, err)
	}
	return false
}

const (
	applyAdmin  = "apply the admin layer of this version (deploy/admin) as a cluster admin"
	applyTenant = "apply the tenant layer (deploy/tenant, or deploy/app for a site with a GitHub App)"
	tellAccess  = "run this as an admin who may read it, then look again"
)

// Run answers every question it can. The order is the order in which to fix things.
func Run(ctx context.Context, cl Cluster) []Line {
	c := &checker{Cluster: cl}
	c.version()
	c.deploy = &appsv1.Deployment{}
	if !c.get(ctx, "Deployment "+c.Control+"/"+c.Deployment, applyTenant, c.Control, c.Deployment, c.deploy) || len(c.deploy.Spec.Template.Spec.Containers) != 1 {
		c.deploy = nil
		c.unknown(applyTenant, "everything else, because the site's settings are read from the controller's Deployment")
		return c.lines
	}
	c.args = flags(append(slices.Clone(c.deploy.Spec.Template.Spec.Containers[0].Command), c.deploy.Spec.Template.Spec.Containers[0].Args...))
	c.checks = c.args["namespace"]
	if c.checks == "" || c.checks == c.Control {
		c.bad("give the controller -namespace, a namespace that holds nothing but checks", "the controller does not say where checks run")
		return c.lines
	}
	c.controller(ctx)
	c.admin(ctx)
	c.namespaces(ctx)
	c.refusals(ctx)
	c.policies(ctx)
	c.probe(ctx)
	c.secrets(ctx)
	c.app(ctx)
	c.source(ctx)
	c.storage(ctx)
	c.bounds(ctx)
	c.nodes(ctx)
	c.rights(ctx)
	return c.lines
}

// flags reads -name=value and -name value, the two forms the flag package takes.
func flags(args []string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		name, isFlag := strings.CutPrefix(args[i], "-")
		if !isFlag {
			continue
		}
		name = strings.TrimPrefix(name, "-")
		if k, v, ok := strings.Cut(name, "="); ok {
			out[k] = v
		} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			out[name] = args[i+1]
			i++
		} else {
			out[name] = "true"
		}
	}
	return out
}

func list(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
}

// Print writes the answers and returns the exit code: 0 all OK, 1 something is NOT OK,
// 3 nothing is known to be wrong but something could not be checked.
func Print(w io.Writer, lines []Line) int {
	n := map[Level]int{}
	for _, l := range lines {
		n[l.Level]++
		text := l.What
		if l.Fix != "" {
			text += ". Fix: " + l.Fix
		}
		_, _ = fmt.Fprintf(w, "%-15s  %s\n", l.Level, strings.ReplaceAll(text, "\n", " "))
	}
	_, _ = fmt.Fprintf(w, "\n%d OK, %d NOT OK, %d COULD NOT CHECK\n", n[OK], n[NotOK], n[Unknown])
	switch {
	case n[NotOK] > 0:
		return 1
	case n[Unknown] > 0 || len(lines) == 0:
		return 3
	}
	return 0
}
