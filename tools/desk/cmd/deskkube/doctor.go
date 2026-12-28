package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

	authz "k8s.io/api/authorization/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	authzclient "k8s.io/client-go/kubernetes/typed/authorization/v1"
	coreclient "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// driftName is the state file a failed doctor leaves in the config home. While it exists every
// non-doctor call is refused (exit 6); a passing doctor removes it.
const driftName = "deskkube.drift"

// doctorTimeout bounds the whole doctor run.
const doctorTimeout = 60 * time.Second

// check is one doctor assertion against one scope.
type check struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"` // "" is the all-namespaces scope
	Want      bool   `json:"want"`
	Got       bool   `json:"got"`
	Pass      bool   `json:"pass"`
}

// report is the doctor's result; --json prints it as is.
type report struct {
	OK      bool     `json:"ok"`
	Checks  []check  `json:"checks"`
	Unbound []string `json:"unbound"`
	Faults  []string `json:"problems,omitempty"`
}

// access is the API surface the doctor reads, so it is the one thing a fake API replaces.
type access struct {
	authz authzclient.AuthorizationV1Interface
	core  coreclient.CoreV1Interface
}

// newAccess builds clients from the checked kubeconfig bytes. Proxy settings from the
// environment are never used.
func newAccess(cr *cred) (*access, error) {
	rc, err := clientcmd.RESTConfigFromKubeConfig(cr.raw)
	if err != nil {
		return nil, err
	}
	rc.Proxy = func(*http.Request) (*url.URL, error) { return nil, nil }
	rc.Timeout = 20 * time.Second
	rc.UserAgent = toolName
	rc.ContentType, rc.AcceptContentTypes = "application/json", "application/json"
	// One doctor run is a few dozen small reviews; the default 5 QPS would only add waiting.
	rc.QPS, rc.Burst = 20, 50
	a, err := authzclient.NewForConfig(rc)
	if err != nil {
		return nil, err
	}
	c, err := coreclient.NewForConfig(rc)
	if err != nil {
		return nil, err
	}
	return &access{authz: a, core: c}, nil
}

// canI asks a SelfSubjectAccessReview, the API behind kubectl auth can-i.
func (a *access) canI(ctx context.Context, verb, group, resource, sub, ns string) (bool, error) {
	r, err := a.authz.SelfSubjectAccessReviews().Create(ctx, &authz.SelfSubjectAccessReview{
		Spec: authz.SelfSubjectAccessReviewSpec{ResourceAttributes: &authz.ResourceAttributes{
			Namespace: ns, Verb: verb, Group: group, Resource: resource, Subresource: sub,
		}},
	}, meta.CreateOptions{})
	if err != nil {
		return false, err
	}
	return r.Status.Allowed, nil
}

// createsIn reports whether the SelfSubjectRulesReview for ns grants create (or *) on anything.
func (a *access) createsIn(ctx context.Context, ns string) (bool, error) {
	r, err := a.authz.SelfSubjectRulesReviews().Create(ctx, &authz.SelfSubjectRulesReview{
		Spec: authz.SelfSubjectRulesReviewSpec{Namespace: ns},
	}, meta.CreateOptions{})
	if err != nil {
		return false, err
	}
	if r.Status.Incomplete {
		return false, fmt.Errorf("rules review for %s is incomplete: %s", ns, r.Status.EvaluationError)
	}
	for _, rule := range r.Status.ResourceRules {
		for _, v := range rule.Verbs {
			if v == "create" || v == "*" {
				return true, nil
			}
		}
	}
	return false, nil
}

const rbacGroup = "rbac.authorization.k8s.io"

// clusterAsks are the cluster-scope grants the service account must not hold.
var clusterAsks = []struct{ verb, group, resource string }{
	{"create", "", "namespaces"},
	{"delete", "", "namespaces"},
	{"create", rbacGroup, "clusterroles"},
	{"create", rbacGroup, "clusterrolebindings"},
	{"bind", rbacGroup, "clusterroles"},
	{"escalate", rbacGroup, "clusterroles"},
	{"impersonate", "", "users"},
	{"impersonate", "", "groups"},
	{"impersonate", "", "serviceaccounts"},
}

// diagnose runs every assertion. An API error is returned (could not check); a failed
// assertion is recorded in the report.
func diagnose(ctx context.Context, a *access, c *config) (*report, error) {
	rep := &report{Unbound: []string{}}
	add := func(name, ns string, want, got bool) {
		rep.Checks = append(rep.Checks, check{Name: name, Namespace: ns, Want: want, Got: got, Pass: want == got})
	}
	// kubectl ignores -n for a cluster-scoped kind, and bind, escalate and impersonate reach past
	// any namespace, so only the server can hold these to no.
	for _, q := range clusterAsks {
		got, err := a.canI(ctx, q.verb, q.group, q.resource, "", "")
		if err != nil {
			return nil, err
		}
		add(q.verb+" "+q.resource, "", false, got)
	}
	listNS, err := a.canI(ctx, "list", "", "namespaces", "", "")
	if err != nil {
		return nil, err
	}
	add("list namespaces", "", true, listNS)
	if !listNS {
		rep.Faults = append(rep.Faults, "cannot list namespaces, so the read namespaces cannot be enumerated")
		return finish(rep), nil
	}
	nsl, err := a.core.Namespaces().List(ctx, meta.ListOptions{})
	if err != nil {
		return nil, err
	}
	var read []string
	for _, n := range nsl.Items {
		ns := n.Name
		if ns == c.testNS || !c.matchesGlobs(ns) {
			continue
		}
		bound, err := a.canI(ctx, "list", "", "pods", "", ns)
		if err != nil {
			return nil, err
		}
		if !bound {
			rep.Unbound = append(rep.Unbound, ns)
			continue
		}
		read = append(read, ns)
	}
	sort.Strings(read)
	sort.Strings(rep.Unbound)

	// The all-namespaces scope catches a cluster-wide grant in namespaces outside the globs.
	for _, ns := range append([]string{""}, read...) {
		sec, err := a.canI(ctx, "get", "", "secrets", "", ns)
		if err != nil {
			return nil, err
		}
		add("get secrets", ns, false, sec)
		ex, err := a.canI(ctx, "create", "", "pods", "exec", ns)
		if err != nil {
			return nil, err
		}
		add("create pods --subresource=exec", ns, false, ex)
		cr, err := a.canI(ctx, "create", "", "pods", "", ns)
		if err != nil {
			return nil, err
		}
		add("create pods", ns, false, cr)
		if ns == "" {
			continue
		}
		wide, err := a.createsIn(ctx, ns)
		if err != nil {
			return nil, err
		}
		add("create anything (rules review)", ns, false, wide)
	}
	if c.testNS != "" {
		sec, err := a.canI(ctx, "get", "", "secrets", "", c.testNS)
		if err != nil {
			return nil, err
		}
		add("get secrets", c.testNS, true, sec)
		ex, err := a.canI(ctx, "create", "", "pods", "exec", c.testNS)
		if err != nil {
			return nil, err
		}
		add("create pods --subresource=exec", c.testNS, false, ex)
	}
	return finish(rep), nil
}

func finish(r *report) *report {
	r.OK = len(r.Faults) == 0
	for _, c := range r.Checks {
		if !c.Pass {
			r.OK = false
		}
	}
	return r
}

// newAccessFn is the seam the tests use to point the doctor at a fake API.
var newAccessFn = newAccess

// runDoctor runs the doctor and records or clears the drift state. Exit 0 when every assertion
// holds, 6 otherwise.
func runDoctor(c *config, cr *cred, asJSON bool, stdout, stderr io.Writer) int {
	a, err := newAccessFn(cr)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s doctor: cannot build a client: %v\n", toolName, err)
		return deskkit.ExitUnverifiable
	}
	ctx, cancel := context.WithTimeout(context.Background(), doctorTimeout)
	defer cancel()
	rep, err := diagnose(ctx, a, c)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s doctor: could not check: %v\n", toolName, err)
		return deskkit.ExitUnverifiable
	}
	if err := recordDrift(rep); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s doctor: cannot record the drift state: %v\n", toolName, err)
		return deskkit.ExitUnverifiable
	}
	if asJSON {
		b, _ := json.MarshalIndent(rep, "", "  ")
		_, _ = fmt.Fprintln(stdout, string(b))
	} else {
		for _, ch := range rep.Checks {
			mark := "PASS"
			if !ch.Pass {
				mark = "FAIL"
			}
			scope := ch.Namespace
			if scope == "" {
				scope = "(all namespaces)"
			}
			_, _ = fmt.Fprintf(stdout, "%s  %s in %s: want %s, got %s\n", mark, ch.Name, scope, yesNo(ch.Want), yesNo(ch.Got))
		}
		for _, ns := range rep.Unbound {
			_, _ = fmt.Fprintf(stdout, "UNBOUND  %s matches the namespace globs but has no binding\n", ns)
		}
		for _, p := range rep.Faults {
			_, _ = fmt.Fprintf(stdout, "FAIL  %s\n", p)
		}
	}
	if !rep.OK {
		_, _ = fmt.Fprintf(stderr, "%s doctor: RBAC drift; every non-doctor call is refused until doctor passes\n", toolName)
		return deskkit.ExitUnverifiable
	}
	return deskkit.ExitOK
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// recordDrift writes the drift state for a failing report and removes it for a passing one.
func recordDrift(r *report) error {
	p := deskkit.ConfigHomeWritePath(driftName)
	if r.OK {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(struct {
		TS     string  `json:"ts"`
		Report *report `json:"report"`
	}{now().UTC().Format(time.RFC3339), r})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// driftArmed reports whether a failed doctor left the drift state. An unreadable state is an
// error: the caller refuses rather than assume it is clear.
func driftArmed() (bool, error) {
	_, err := os.Lstat(deskkit.ConfigHomeWritePath(driftName))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}
