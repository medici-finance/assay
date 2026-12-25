package preflight

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	authv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/medici-finance/assay/verifyctl/deploy"
)

const (
	nameLabel    = "kubernetes.io/metadata.name"
	enforceLabel = "pod-security.kubernetes.io/enforce"
	probeAge     = 24 * time.Hour // how old a network probe may be
)

var (
	pinnedRE = regexp.MustCompile(`^[^@]+@sha256:[0-9a-f]{64}$`)
	witness  = labels.Set{"app.kubernetes.io/component": "verify-witness", "app.kubernetes.io/name": "verify-runner"}
)

// placeholder finds the values that ship in the manifests only to be replaced.
func placeholder(s string) bool {
	return strings.Contains(s, "registry.example/") || strings.Contains(s, "replace-with") || strings.Contains(s, "@sha256:"+strings.Repeat("0", 64))
}

func pinned(image string) bool { return pinnedRE.MatchString(image) && !placeholder(image) }

func (c *checker) version() {
	v, err := c.Version()
	if err != nil {
		c.unknown("check the kubeconfig and the network, then run this again", "the cluster's version: %v", err)
		return
	}
	major, err1 := strconv.Atoi(v.Major)
	minor, err2 := strconv.Atoi(strings.TrimRight(v.Minor, "+"))
	switch {
	case err1 != nil || err2 != nil:
		c.unknown("see that it is 1.30 or later", "the cluster calls its version %q", v.GitVersion)
	case major == 1 && minor < 30:
		c.bad("upgrade the cluster to 1.30 or later; the admission policies do not exist before that", "the cluster is %s", v.GitVersion)
	default:
		c.ok("the cluster is %s", v.GitVersion)
	}
}

// controller looks at the Deployment itself: images, probe targets and the switch.
func (c *checker) controller(context.Context) {
	p := c.deploy.Spec.Template.Spec
	if image := p.Containers[0].Image; !pinned(image) {
		c.bad("set the digest of the released controller image", "the controller image %s is not a real image pinned by digest", image)
	} else {
		c.ok("the controller image is pinned")
	}
	if sc := p.Containers[0].SecurityContext; sc == nil || sc.ReadOnlyRootFilesystem == nil || !*sc.ReadOnlyRootFilesystem {
		c.bad("set readOnlyRootFilesystem: true", "the controller can write to its own image")
	}
	targets := list(c.args["probe-targets"])
	for _, t := range targets {
		if host, _, err := net.SplitHostPort(t); err != nil || net.ParseIP(host) == nil {
			c.bad("use the IP address and port of something that is up, the API server first; a check has no DNS, so a name always looks closed", "the probe target %s is not an address", t)
			targets = nil
		}
	}
	if len(targets) > 0 {
		c.ok("every check first proves that it cannot reach %s", strings.Join(targets, ", "))
	} else if c.args["probe-targets"] == "" {
		c.bad("give the controller -probe-targets", "no probe targets are set")
	}
	if n := c.deploy.Spec.Replicas; n != nil && *n == 0 {
		c.ok("the controller is switched off (0 replicas)")
	} else if n == nil || *n == 1 {
		c.ok("the controller is switched on, %d ready", c.deploy.Status.ReadyReplicas)
	} else {
		c.bad("set replicas to 1", "%d controllers are asked for", *n)
	}
	if repos := c.args["check-run-repos"]; repos != "" {
		c.ok("results are shown on commits of %s", repos)
	} else {
		c.ok("shadow mode: no result is shown on any commit")
	}
}

// shipped decodes the admin layer that is built into this binary.
func shipped() ([]*unstructured.Unstructured, error) {
	var out []*unstructured.Unstructured
	err := fs.WalkDir(deploy.Admin, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(p) == "kustomization.yaml" {
			return err
		}
		f, err := deploy.Admin.Open(p)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		for dec := yaml.NewYAMLOrJSONDecoder(f, 4096); ; {
			var raw json.RawMessage
			if err := dec.Decode(&raw); err == io.EOF {
				return nil
			} else if err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			if len(raw) == 0 || string(raw) == "null" { // only comments
				continue
			}
			o := &unstructured.Unstructured{}
			if err := o.UnmarshalJSON(raw); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			out = append(out, o)
		}
	})
	return out, err
}

// admin compares the cluster with the shipped admin layer. The server fills in defaults,
// so the shipped spec goes through a dry run before it is compared.
func (c *checker) admin(ctx context.Context) {
	objects, err := shipped()
	if err != nil {
		c.unknown("report this", "the built-in manifests: %v", err)
		return
	}
	var same []string
	for _, want := range objects {
		what := want.GetKind() + " " + want.GetName()
		switch want.GetKind() {
		case "CustomResourceDefinition", "ValidatingAdmissionPolicy", "PriorityClass":
			have := &unstructured.Unstructured{}
			have.SetGroupVersionKind(want.GroupVersionKind())
			if !c.get(ctx, what, applyAdmin, "", want.GetName(), have) {
				continue
			}
			next := have.DeepCopy()
			for _, k := range []string{"spec", "value", "preemptionPolicy", "globalDefault"} {
				if v, ok := want.Object[k]; ok {
					next.Object[k] = runtime.DeepCopyJSONValue(v)
				}
			}
			if err := c.Client.Update(ctx, next, client.DryRunAll); err != nil {
				c.unknown(tellAccess, "%s, compared with this version's: %v", what, err)
			} else if !reflect.DeepEqual(next.Object["spec"], have.Object["spec"]) || !reflect.DeepEqual(next.Object["value"], have.Object["value"]) {
				c.bad(applyAdmin, "%s is not the one this version needs", what)
			} else {
				same = append(same, want.GetName())
			}
			if want.GetKind() == "ValidatingAdmissionPolicy" {
				c.typeCheck(have)
			}
		case "ValidatingAdmissionPolicyBinding":
			c.binding(ctx, want)
		case "ConfigMap":
			c.params(ctx, want)
		}
	}
	if len(same) > 0 {
		c.ok("installed as this version ships them: %s", strings.Join(same, ", "))
	}
}

func (c *checker) typeCheck(have *unstructured.Unstructured) {
	p := &admissionv1.ValidatingAdmissionPolicy{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(have.Object, p); err != nil {
		c.unknown("report this", "policy %s: %v", have.GetName(), err)
	} else if p.Status.TypeChecking != nil && len(p.Status.TypeChecking.ExpressionWarnings) > 0 {
		w := p.Status.TypeChecking.ExpressionWarnings[0]
		c.bad("report this with the cluster's version; until then the policy may refuse everything", "policy %s does not fit this cluster's types: %s: %s", p.Name, w.FieldRef, w.Warning)
	}
}

// site is the namespace on this cluster that a shipped namespace name stands for.
func (c *checker) site(name string) string {
	return map[string]string{"verify-checks": c.checks, "verify-control": c.Control}[name]
}

func (c *checker) binding(ctx context.Context, want *unstructured.Unstructured) {
	var ship admissionv1.ValidatingAdmissionPolicyBinding
	have := &admissionv1.ValidatingAdmissionPolicyBinding{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(want.Object, &ship); err != nil {
		c.unknown("report this", "the built-in binding %s: %v", want.GetName(), err)
		return
	}
	if !c.get(ctx, "the binding of policy "+want.GetName(), applyAdmin, "", want.GetName(), have) {
		return
	}
	s, m := have.Spec, have.Spec.MatchResources
	if s.PolicyName != ship.Spec.PolicyName || !slices.Contains(s.ValidationActions, admissionv1.Deny) ||
		s.ParamRef == nil || s.ParamRef.Name != ship.Spec.ParamRef.Name || s.ParamRef.Namespace != ship.Spec.ParamRef.Namespace ||
		s.ParamRef.ParameterNotFoundAction == nil || *s.ParamRef.ParameterNotFoundAction != admissionv1.DenyAction {
		c.bad(applyAdmin, "the binding of policy %s does not refuse anything", have.Name)
		return
	}
	if m == nil || len(m.ExcludeResourceRules) > 0 || len(m.ResourceRules) > 0 || !everything(m.ObjectSelector) {
		c.bad(applyAdmin, "the binding of policy %s leaves something out", have.Name)
		return
	}
	for _, shipName := range []string{"verify-checks", "verify-control"} {
		if ns := c.site(shipName); selects(ship.Spec.MatchResources.NamespaceSelector, labels.Set{nameLabel: shipName}) &&
			!selects(m.NamespaceSelector, labels.Set{nameLabel: ns}) {
			c.bad("make the binding select "+nameLabel+": "+ns, "policy %s does not cover namespace %s", have.Name, ns)
			return
		}
	}
	c.ok("policy %s is switched on for its namespace", have.Name)
}

func everything(s *metav1.LabelSelector) bool {
	return s == nil || len(s.MatchLabels)+len(s.MatchExpressions) == 0
}

func selects(s *metav1.LabelSelector, l labels.Set) bool {
	sel, err := metav1.LabelSelectorAsSelector(s)
	return err == nil && sel.Matches(l)
}

// params looks at the site values the policies compare with.
func (c *checker) params(ctx context.Context, want *unstructured.Unstructured) {
	have := &corev1.ConfigMap{}
	name := want.GetNamespace() + "/" + want.GetName()
	if !c.get(ctx, "the policy settings "+name, applyAdmin, want.GetNamespace(), want.GetName(), have) {
		return
	}
	keys, _, _ := unstructured.NestedStringMap(want.Object, "data")
	controller, pod := "system:serviceaccount:"+c.Control+":"+c.deploy.Spec.Template.Spec.ServiceAccountName, c.deploy.Spec.Template.Spec
	before := len(c.lines)
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		v := have.Data[k]
		switch {
		case v == "" || placeholder(v):
			c.bad("set "+k+" in ConfigMap "+name, "the policy setting %s has no value for this site", k)
		case k == "controller" && v != controller:
			c.bad("set "+k+" in ConfigMap "+name+" to "+controller, "the policies expect the controller to be %s", v)
		case k == "serviceAccount" && v != pod.ServiceAccountName:
			c.bad("set "+k+" in ConfigMap "+name+" to "+pod.ServiceAccountName, "the policies expect the controller's account to be %s", v)
		case k == "controllerImage" && v != pod.Containers[0].Image:
			c.bad("set "+k+" in ConfigMap "+name+" to the Deployment's image", "the policies allow another controller image, so the controller's Pod will be refused")
		case k == "forge" || k == "forgeAPI":
			for _, flag := range map[string][]string{"forge": {"source-base-url", "records-base-url"}, "forgeAPI": {"github-api"}}[k] {
				if flag == "records-base-url" && c.args["records-repo"] == "" {
					continue // nothing is pushed, so nothing is sent there
				}
				if at := c.address(flag); at != v {
					c.bad("find out who changed it; only "+k+" in ConfigMap "+name+" may name another host", "the controller would send its credentials to %s by -%s, not to %s", at, flag, v)
				}
			}
		case strings.HasSuffix(strings.ToLower(k), "imageprefix"):
			if !strings.HasSuffix(v, "/") && !strings.HasSuffix(v, "@sha256:") {
				c.bad("end "+k+" in ConfigMap "+name+" with / or @sha256:", "the image prefix %s also matches other repositories that begin like it", v)
			}
			images := []string{pod.Containers[0].Image}
			if k == "imagePrefix" {
				images = nil
				for _, i := range list(c.args["images"]) {
					_, ref, _ := strings.Cut(i, "=")
					images = append(images, ref)
				}
			}
			for _, i := range images {
				if !strings.HasPrefix(i, v) || !pinned(i) {
					c.bad("use an image that begins with "+v+" and is pinned by digest", "the policies will refuse the image %s", i)
				}
			}
		case strings.HasSuffix(k, "Controller"):
			c.systemController(ctx, name, k, v)
		}
	}
	if len(c.lines) == before {
		c.ok("the policy settings in %s fit this site", name)
	}
}

// systemController finds which identity the cluster's own controllers use. The account
// exists only where the controller manager runs with one account per controller.
func (c *checker) systemController(ctx context.Context, params, key, have string) {
	account := map[string]string{"jobController": "job-controller", "replicaSetController": "replicaset-controller"}[key]
	if account == "" {
		return
	}
	want := "system:serviceaccount:kube-system:" + account
	switch err := c.Client.Get(ctx, client.ObjectKey{Namespace: "kube-system", Name: account}, &corev1.ServiceAccount{}); {
	case apierrors.IsNotFound(err):
		want = "system:kube-controller-manager"
	case err != nil:
		c.unknown(tellAccess, "which identity the cluster's %s has: %v", account, err)
		return
	}
	if have != want {
		c.bad("set "+key+" in ConfigMap "+params+" to "+want, "the policies expect Pods to be made by %s, so every Pod will be refused", have)
	}
}

func (c *checker) namespaces(ctx context.Context) {
	for _, name := range []string{c.checks, c.Control} {
		ns := &corev1.Namespace{}
		if !c.get(ctx, "namespace "+name, applyTenant, "", name, ns) {
			continue
		}
		if ns.Labels[enforceLabel] != "restricted" {
			c.bad("label it "+enforceLabel+"=restricted", "namespace %s does not enforce the restricted Pod setting", name)
			continue
		}
		c.ok("namespace %s allows restricted Pods only", name)
	}
}

// refusals asks the live cluster for things it must refuse. A dry run goes through
// admission and is then thrown away.
func (c *checker) refusals(ctx context.Context) {
	pod := func(ns string, volumes ...corev1.Volume) *corev1.Pod {
		yes, no, uid := true, false, int64(1000)
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "verifyctl-preflight"}, Spec: corev1.PodSpec{
			SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: &yes, RunAsUser: &uid, SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
			Volumes:         volumes,
			Containers: []corev1.Container{{Name: "x", Image: "registry.invalid/preflight", SecurityContext: &corev1.SecurityContext{
				AllowPrivilegeEscalation: &no, Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}}}}
	}
	type try struct {
		what string
		o    client.Object
	}
	tries := []try{
		{"a Pod made by hand among the checks", pod(c.checks)},
		{"a volume claim made by hand among the checks", &corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: c.checks, Name: "verifyctl-preflight"},
			Spec: corev1.PersistentVolumeClaimSpec{AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Mi")}}}}},
	}
	for _, v := range c.deploy.Spec.Template.Spec.Volumes {
		if v.Secret != nil {
			tries = append(tries, try{"a Pod made by hand that mounts the controller's Secret " + v.Secret.SecretName,
				pod(c.Control, corev1.Volume{Name: "x", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: v.Secret.SecretName}}})})
		}
	}
	for _, try := range tries {
		switch err := c.Client.Create(ctx, try.o, client.DryRunAll); {
		case err == nil:
			c.bad(applyAdmin+", then wait a minute for the API servers to load it", "the cluster accepts %s", try.what)
		case strings.Contains(err.Error(), "ValidatingAdmissionPolicy"):
			c.ok("the cluster refuses %s", try.what)
		default:
			c.unknown("fix that first, then run this again", "whether the policies refuse %s; something else did: %v", try.what, err)
		}
	}
}

// policies reads the network policies. Whether anything enforces them is probe's question.
func (c *checker) policies(ctx context.Context) {
	for _, ns := range []string{c.checks, c.Control} {
		l := &netv1.NetworkPolicyList{}
		if err := c.Client.List(ctx, l, client.InNamespace(ns)); err != nil {
			c.unknown(tellAccess, "the network policies of %s: %v", ns, err)
			continue
		}
		closed := map[netv1.PolicyType]bool{}
		for _, p := range l.Items {
			if !everything(&p.Spec.PodSelector) {
				continue
			}
			for _, t := range p.Spec.PolicyTypes {
				closed[t] = true
			}
		}
		if !closed[netv1.PolicyTypeIngress] || !closed[netv1.PolicyTypeEgress] {
			c.bad(applyTenant, "namespace %s is not closed by default in both directions", ns)
		} else {
			c.ok("namespace %s is closed by default in both directions", ns)
		}
		if ns != c.checks {
			continue
		}
		opened := false
		for _, p := range l.Items {
			if selects(&p.Spec.PodSelector, witness) && (len(p.Spec.Egress) > 0 || len(p.Spec.Ingress) > 0) {
				opened = true
				c.bad("remove it, or make it select app.kubernetes.io/component: verify-stage only", "network policy %s opens the network of the checks", p.Name)
			}
		}
		c.pluginPolicies(ctx, opened)
	}
}

// pluginPolicies looks at the policy kinds that a plain NetworkPolicy does not show and
// that can open what it closes.
func (c *checker) pluginPolicies(ctx context.Context, opened bool) {
	found, sealed := 0, false
	var opens []string
	for _, kind := range []string{"CiliumNetworkPolicy", "CiliumClusterwideNetworkPolicy"} {
		l := &unstructured.UnstructuredList{}
		l.SetAPIVersion("cilium.io/v2")
		l.SetKind(kind + "List")
		var opt []client.ListOption
		if kind == "CiliumNetworkPolicy" {
			opt = append(opt, client.InNamespace(c.checks))
		}
		if err := c.Client.List(ctx, l, opt...); meta.IsNoMatchError(err) || apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			c.unknown(tellAccess, "the %s objects: %v", kind, err)
			continue
		}
		for _, o := range l.Items {
			found++
			specs, _, _ := unstructured.NestedSlice(o.Object, "specs")
			if s, ok, _ := unstructured.NestedMap(o.Object, "spec"); ok {
				specs = append(specs, s)
			}
			for _, s := range specs {
				spec, _ := s.(map[string]any)
				if !c.ciliumSelects(spec) {
					continue
				}
				if deniesAll(spec["egressDeny"], "toEntities") && deniesAll(spec["ingressDeny"], "fromEntities") {
					sealed = true
				}
				for _, dir := range []string{"egress", "ingress"} {
					if rules, _ := spec[dir].([]any); slices.ContainsFunc(rules, func(r any) bool { m, _ := r.(map[string]any); return len(m) > 0 }) {
						opens = append(opens, kind+" "+o.GetName())
					}
				}
			}
		}
	}
	// In Cilium a deny rule wins over every allow rule, wherever that one is.
	switch {
	case len(opens) > 0 && !sealed:
		c.bad("make it leave out app.kubernetes.io/component: verify-witness, or add a policy that denies all to those Pods", "%s opens the network of the checks", strings.Join(slices.Compact(opens), ", "))
	case !opened && found > 0 && sealed:
		c.ok("nothing can open the network of the checks: a deny rule covers them")
	case !opened:
		c.ok("no network policy opens the network of the checks")
	}
	for _, k := range [][2]string{{"v1alpha1", "AdminNetworkPolicy"}, {"v1alpha2", "ClusterNetworkPolicy"}} {
		l := &unstructured.UnstructuredList{}
		l.SetAPIVersion("policy.networking.k8s.io/" + k[0])
		l.SetKind(k[1] + "List")
		if err := c.Client.List(ctx, l); err == nil && len(l.Items) > 0 {
			c.unknown("read them: one that allows egress for namespace "+c.checks+" wins over its own policies", "whether the cluster's %d %s objects open the network of the checks", len(l.Items), k[1])
		} else if err != nil && !meta.IsNoMatchError(err) && !apierrors.IsNotFound(err) {
			c.unknown(tellAccess, "the %s objects: %v", k[1], err)
		}
	}
}

// ciliumSelects reports whether an endpoint selector covers the witness Pods. Cilium puts
// the source of a label before it, and namespaces are labels too. What cannot be read
// counts as covered.
func (c *checker) ciliumSelects(spec map[string]any) bool {
	raw, ok := spec["endpointSelector"].(map[string]any)
	if !ok {
		return spec["nodeSelector"] == nil
	}
	data, _ := json.Marshal(raw)
	data = regexp.MustCompile(`"(k8s|any)[:.]`).ReplaceAll(data, []byte(`"`))
	sel := &metav1.LabelSelector{}
	if json.Unmarshal(data, sel) != nil {
		return true
	}
	s, err := metav1.LabelSelectorAsSelector(sel)
	all := labels.Set{"io.kubernetes.pod.namespace": c.checks, "io.cilium.k8s.namespace.labels." + nameLabel: c.checks, "io.cilium.k8s.policy.serviceaccount": "verify-witness"}
	return err != nil || s.Matches(labels.Merge(all, witness))
}

func deniesAll(rules any, field string) bool {
	l, _ := rules.([]any)
	return slices.ContainsFunc(l, func(r any) bool {
		m, _ := r.(map[string]any)
		to, _ := m[field].([]any)
		return len(m) == 1 && slices.Contains(to, any("all"))
	})
}

// probe reads the result of deploy/probe: the same image and the same targets with a
// policy and without one. Only the two together show that the policy did it.
func (c *checker) probe(ctx context.Context) {
	const run = "run deploy/probe (its first lines say how), wait a minute, then run this again"
	targets := list(c.args["probe-targets"])
	pods := map[string]*corev1.Pod{}
	for _, name := range []string{"closed", "open", "forge"} {
		p := &corev1.Pod{}
		if err := c.Client.Get(ctx, client.ObjectKey{Namespace: c.Probe, Name: name}, p); err != nil {
			c.unknown(run, "whether the network plugin does what the policies say: no result from Pod %s/%s: %v", c.Probe, name, err)
			return
		}
		pods[name] = p
	}
	for name, p := range pods {
		if len(p.Spec.Containers) != 1 || p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed || len(p.Status.ContainerStatuses) != 1 || p.Status.ContainerStatuses[0].State.Terminated == nil {
			c.unknown(run, "whether the network plugin does what the policies say: Pod %s/%s has not finished", c.Probe, name)
			return
		}
		if age := c.Now().Sub(p.Status.ContainerStatuses[0].State.Terminated.FinishedAt.Time); age > probeAge {
			c.unknown(run, "whether the network plugin does what the policies say today: the probe is %d hours old", int(age.Hours()))
			return
		}
	}
	want := func(name, answer string) bool {
		p, asked := pods[name], []string{}
		cmd := append(slices.Clone(p.Spec.Containers[0].Command), p.Spec.Containers[0].Args...)
		for _, a := range cmd {
			if t, ok := strings.CutPrefix(a, "--probe="); ok {
				asked = append(asked, t)
			}
		}
		missing := slices.ContainsFunc(targets, func(t string) bool { return !slices.Contains(asked, t) })
		if len(cmd) < 2 || cmd[0] != "/usr/local/bin/verifypod" || cmd[1] != "probe" || !slices.Contains(cmd, "--want="+answer) || len(asked) == 0 || name != "forge" && missing {
			c.unknown("give the probe Pods the controller's -probe-targets, then run it again", "whether the network plugin does what the policies say: Pod %s/%s asked something else", c.Probe, name)
			return false
		}
		return true
	}
	if !want("closed", "closed") || !want("open", "open") {
		return
	}
	failed := func(name string) bool { return pods[name].Status.Phase == corev1.PodFailed }
	switch {
	case failed("open"):
		c.unknown("choose -probe-targets that are up, then run the probe again", "whether the network plugin enforces policies: without any policy the targets do not answer either")
	case failed("closed"):
		c.bad("install a network plugin that enforces NetworkPolicy; until then every check can use the network", "the network plugin does not enforce policies: a Pod that may reach nothing reached a target")
	default:
		c.ok("the network plugin enforces policies: the same Pod reached every target without one and none with one")
	}
	host, port := strings.TrimPrefix(c.address("source-base-url"), "https://"), "443"
	if h, p, err := net.SplitHostPort(host); err == nil {
		host, port = h, p
	}
	if !want("forge", "open") {
		return
	}
	target := "--probe=" + net.JoinHostPort(strings.TrimSuffix(host, "/"), port)
	switch {
	case !slices.Contains(append(slices.Clone(pods["forge"].Spec.Containers[0].Command), pods["forge"].Spec.Containers[0].Args...), target):
		c.unknown("give Pod "+c.Probe+"/forge "+target, "whether the controller can reach the forge: the probe asked for another address")
	case failed("forge"):
		c.bad("allow the controller DNS and port "+port+" to "+host, "under the controller's network policy %s does not answer", host)
	default:
		c.ok("the forge answers under the controller's network policy")
	}
}

func cut(s, otherwise string) string {
	if s == "" {
		return otherwise
	}
	return s
}

// secrets checks that every file the controller is told to read is there. It never
// prints what is in one.
func (c *checker) secrets(ctx context.Context) {
	pod := c.deploy.Spec.Template.Spec
	mounts := map[string]string{}
	for _, m := range pod.Containers[0].VolumeMounts {
		mounts[m.Name] = m.MountPath
	}
	for _, v := range pod.Volumes {
		if v.Secret == nil || mounts[v.Name] == "" {
			continue
		}
		s := &corev1.Secret{}
		if !c.get(ctx, "Secret "+c.Control+"/"+v.Secret.SecretName, "create it, or wait for whatever creates it", c.Control, v.Secret.SecretName, s) {
			continue
		}
		var missing []string
		for flag, value := range c.args {
			file, ok := strings.CutPrefix(value, strings.TrimSuffix(mounts[v.Name], "/")+"/")
			if !ok {
				continue
			}
			for _, i := range v.Secret.Items {
				if i.Path == file {
					file = i.Key
				}
			}
			if len(bytes.TrimSpace(s.Data[file])) == 0 {
				missing = append(missing, file+" (for -"+flag+")")
			}
		}
		if len(missing) > 0 {
			slices.Sort(missing)
			c.bad("add it", "Secret %s/%s has no key %s", c.Control, s.Name, strings.Join(missing, " or "))
		} else {
			c.ok("Secret %s/%s holds what the controller reads", c.Control, s.Name)
		}
	}
	for _, flag := range []string{"signing-key", "app-key", "source-token-file"} {
		file := c.args[flag]
		if file == "" && flag == "signing-key" {
			c.bad("give the controller -signing-key", "records would not be signed")
		} else if v := c.volume(file); file != "" && (v == nil || v.Secret == nil && v.Projected == nil && v.CSI == nil) {
			c.bad("mount it from a Secret", "nothing puts the file for -%s in place", flag)
		}
	}
}

// file reads what the controller would find at a path that is mounted from a Secret.
func (c *checker) file(ctx context.Context, at string) []byte {
	v, s := c.volume(at), &corev1.Secret{}
	if v == nil || v.Secret == nil || c.Client.Get(ctx, client.ObjectKey{Namespace: c.Control, Name: v.Secret.SecretName}, s) != nil {
		return nil
	}
	name := path.Base(at)
	for _, i := range v.Secret.Items {
		if i.Path == name {
			name = i.Key
		}
	}
	return s.Data[name]
}

// volume finds the volume that a path in the controller's container is on.
func (c *checker) volume(file string) *corev1.Volume {
	pod := c.deploy.Spec.Template.Spec
	best, name := "", ""
	for _, m := range pod.Containers[0].VolumeMounts {
		if at := path.Clean(m.MountPath); (file == at || strings.HasPrefix(file, at+"/")) && len(at) > len(best) {
			best, name = at, m.Name
		}
	}
	for i, v := range pod.Volumes {
		if name != "" && v.Name == name {
			return &pod.Volumes[i]
		}
	}
	return nil
}

// source checks what the controller needs to find work by itself.
func (c *checker) source(context.Context) {
	repos := list(c.args["poll-repos"])
	if len(repos) == 0 {
		c.bad("give the controller -poll-repos, -mirror and -images", "the controller will not find work by itself")
		return
	}
	if len(list(c.args["images"])) == 0 {
		c.bad("give the controller -images=<name>=<reference>@sha256:<digest>", "no runner image is named, so no check can run")
	}
	switch v := c.volume(c.args["mirror"]); {
	case c.args["mirror"] == "" || v == nil:
		c.bad("mount a volume and give its path as -mirror", "there is no volume for the copy of %s", strings.Join(repos, ", "))
	case v.EmptyDir != nil && v.EmptyDir.SizeLimit == nil:
		c.bad("give volume "+v.Name+" a sizeLimit", "the copy of %s can grow until the node is full", strings.Join(repos, ", "))
	case v.EmptyDir == nil && v.PersistentVolumeClaim == nil:
		c.bad("use an emptyDir or a volume claim", "the copy of %s cannot be written to volume %s", strings.Join(repos, ", "), v.Name)
	default:
		c.ok("the copy of %s has a volume with a limit", strings.Join(repos, ", "))
	}
	if c.args["app-key"] == "" && c.args["source-token-file"] == "" {
		c.unknown("nothing if they are all public; otherwise give the controller -app-key or -source-token-file", "whether %s can be read without a source token", strings.Join(repos, ", "))
	} else {
		c.ok("the controller has a credential to read %s", strings.Join(repos, ", "))
	}
}

func (c *checker) storage(ctx context.Context) {
	v := c.volume(c.args["records"])
	if v == nil || v.PersistentVolumeClaim == nil {
		c.bad("put -records on a volume claim", "records would be lost with the controller's Pod")
	} else {
		claim := &corev1.PersistentVolumeClaim{}
		if c.get(ctx, "the volume claim for the records", applyTenant, c.Control, v.PersistentVolumeClaim.ClaimName, claim) {
			switch claim.Status.Phase {
			case corev1.ClaimBound:
				c.ok("the records have a volume")
			case corev1.ClaimLost:
				c.bad("find the lost volume before anything else; it holds signed records", "the records volume is lost")
			default:
				c.unknown("look again after the first start; many storage classes wait for that", "whether the records get a volume: the claim is %s", claim.Status.Phase)
			}
		}
	}
	classes := &storagev1.StorageClassList{}
	if err := c.Client.List(ctx, classes); err != nil {
		c.unknown(tellAccess, "the storage classes: %v", err)
		return
	}
	name := c.args["storage-class"]
	i := slices.IndexFunc(classes.Items, func(s storagev1.StorageClass) bool {
		return s.Name == name || name == "" && s.Annotations["storageclass.kubernetes.io/is-default-class"] == "true"
	})
	switch {
	case i < 0 && name == "":
		c.bad("name one with -storage-class", "the cluster has no default storage class for the checks' volumes")
	case i < 0:
		c.bad("name one that exists with -storage-class", "the storage class %s does not exist", name)
	case classes.Items[i].ReclaimPolicy != nil && *classes.Items[i].ReclaimPolicy != corev1.PersistentVolumeReclaimDelete:
		c.bad("use a class that deletes", "the storage class %s keeps the volume of every finished check", classes.Items[i].Name)
	default:
		c.ok("the checks' volumes come from storage class %s", classes.Items[i].Name)
	}
}

// bounds checks that a runaway check stops at its own limits, and that the wanted
// number of runs fits.
func (c *checker) bounds(ctx context.Context) {
	quotas, limits := &corev1.ResourceQuotaList{}, &corev1.LimitRangeList{}
	if err := c.Client.List(ctx, quotas, client.InNamespace(c.checks)); err != nil {
		c.unknown(tellAccess, "the quota of %s: %v", c.checks, err)
	} else {
		hard := corev1.ResourceList{}
		for _, q := range quotas.Items {
			for k, v := range q.Spec.Hard {
				if have, ok := hard[k]; !ok || v.Cmp(have) < 0 {
					hard[k] = v
				}
			}
		}
		active, err1 := strconv.Atoi(cut(c.args["max-active"], "2"))
		size, err2 := resource.ParseQuantity(cut(c.args["storage-size"], "10Gi"))
		size.Mul(int64(active))
		var none []string
		for _, k := range []corev1.ResourceName{corev1.ResourcePods, corev1.ResourceRequestsStorage, corev1.ResourceLimitsMemory, corev1.ResourceRequestsCPU} {
			if _, ok := hard[k]; !ok {
				none = append(none, string(k))
			}
		}
		storage, pods := hard[corev1.ResourceRequestsStorage], hard[corev1.ResourcePods]
		switch {
		case err1 != nil || err2 != nil:
			c.bad("correct -max-active and -storage-size", "the controller will not start with -max-active=%s -storage-size=%s", c.args["max-active"], c.args["storage-size"])
		case len(none) > 0:
			c.bad(applyTenant, "the quota of %s does not limit %s", c.checks, strings.Join(none, ", "))
		case size.Cmp(storage) > 0 || pods.Value() < int64(active):
			c.bad("raise the quota or lower -max-active", "%d runs at once do not fit in the quota of %s", active, c.checks)
		default:
			c.ok("%d runs at once fit in the quota of %s", active, c.checks)
		}
	}
	if err := c.Client.List(ctx, limits, client.InNamespace(c.checks)); err != nil {
		c.unknown(tellAccess, "the container limits of %s: %v", c.checks, err)
		return
	}
	bounded := map[corev1.ResourceName]bool{}
	for _, l := range limits.Items {
		for _, i := range l.Spec.Limits {
			for r := range i.Default {
				bounded[r] = bounded[r] || i.Type == corev1.LimitTypeContainer
			}
		}
	}
	if bounded[corev1.ResourceCPU] && bounded[corev1.ResourceMemory] && bounded[corev1.ResourceEphemeralStorage] {
		c.ok("one check cannot use up a node's CPU, memory or disk")
	} else {
		c.bad(applyTenant, "one check can use up a node: namespace %s needs default limits for cpu, memory and ephemeral-storage", c.checks)
	}
}

func (c *checker) nodes(ctx context.Context) {
	l := &corev1.NodeList{}
	if err := c.Client.List(ctx, l); err != nil {
		c.unknown(tellAccess, "the nodes: %v", err)
		return
	}
	runtimes := map[string]bool{}
	var usable, noLimit, silent []string
	for _, n := range l.Items {
		ready := slices.ContainsFunc(n.Status.Conditions, func(x corev1.NodeCondition) bool {
			return x.Type == corev1.NodeReady && x.Status == corev1.ConditionTrue
		})
		tainted := slices.ContainsFunc(n.Spec.Taints, func(t corev1.Taint) bool { return t.Effect != corev1.TaintEffectPreferNoSchedule })
		if !ready || n.Spec.Unschedulable || tainted || n.Status.NodeInfo.OperatingSystem != "linux" {
			continue
		}
		usable = append(usable, n.Name)
		runtimes[n.Status.NodeInfo.ContainerRuntimeVersion] = true
		var cfg struct {
			KubeletConfig struct {
				PodPidsLimit *int64 `json:"podPidsLimit"`
			} `json:"kubeletconfig"`
		}
		raw, err := c.Kubelet(ctx, n.Name)
		if err == nil {
			err = json.Unmarshal(raw, &cfg)
		}
		if err != nil || cfg.KubeletConfig.PodPidsLimit == nil {
			silent = append(silent, n.Name)
		} else if *cfg.KubeletConfig.PodPidsLimit <= 0 {
			noLimit = append(noLimit, n.Name)
		}
	}
	if len(usable) == 0 {
		c.bad("make a Linux node ready and free of taints", "no node can run a check")
		return
	}
	names := slices.Sorted(maps.Keys(runtimes))
	if odd := slices.DeleteFunc(slices.Clone(names), func(s string) bool {
		return strings.HasPrefix(s, "containerd://") || strings.HasPrefix(s, "cri-o://")
	}); len(odd) > 0 {
		c.unknown("run one check by hand there first", "whether checks work on %s; only containerd and cri-o are known to", strings.Join(odd, ", "))
	} else {
		c.ok("%d nodes can run checks, on %s", len(usable), strings.Join(names, ", "))
	}
	if len(noLimit) > 0 {
		c.bad("set podPidsLimit in the kubelet configuration, for example 4096", "a check can start processes without limit on %s", strings.Join(noLimit, ", "))
	}
	if len(silent) > 0 {
		c.unknown("look at podPidsLimit in the kubelet configuration; it must not be -1", "whether the number of processes is limited on %s", strings.Join(silent, ", "))
	}
	if len(noLimit)+len(silent) == 0 {
		c.ok("the number of processes in a Pod is limited on every node")
	}
}

// rights asks what the controller may do, and reads who else may do what.
func (c *checker) rights(ctx context.Context) {
	user := "system:serviceaccount:" + c.Control + ":" + c.deploy.Spec.Template.Spec.ServiceAccountName
	groups := []string{"system:serviceaccounts", "system:serviceaccounts:" + c.Control, "system:authenticated"}
	may := func(verb, ns, group, res, sub string) (bool, error) {
		r := &authv1.SubjectAccessReview{Spec: authv1.SubjectAccessReviewSpec{User: user, Groups: groups,
			ResourceAttributes: &authv1.ResourceAttributes{Verb: verb, Namespace: ns, Group: group, Resource: res, Subresource: sub}}}
		err := c.Client.Create(ctx, r)
		return r.Status.Allowed, err
	}
	var lacks, excess []string
	for _, r := range []struct {
		verb, ns, group, res, sub string
		want                      bool
	}{
		{"create", c.checks, "", "secrets", "", c.args["app-key"] != ""}, // one token for each staging Job
		{"delete", c.checks, "", "secrets", "", c.args["app-key"] != ""},
		{"create", c.checks, "verify.assay.dev", "verifyruns", "", true},
		{"update", c.checks, "verify.assay.dev", "verifyruns", "status", true},
		{"create", c.checks, "batch", "jobs", "", true},
		{"delete", c.checks, "batch", "jobs", "", true},
		{"create", c.checks, "", "persistentvolumeclaims", "", true},
		{"delete", c.checks, "", "persistentvolumeclaims", "", true},
		{"list", c.checks, "", "pods", "", true},
		{"get", c.checks, "", "pods", "log", true},
		{"create", c.Control, "coordination.k8s.io", "leases", "", true},
		{"create", c.checks, "", "pods", "", false},
		{"create", c.checks, "", "pods", "exec", false},
		{"get", c.checks, "", "secrets", "", false},
		{"get", c.Control, "", "secrets", "", false},
		{"get", "", "", "secrets", "", false},
		{"create", "", "", "pods", "", false},
	} {
		got, err := may(r.verb, r.ns, r.group, r.res, r.sub)
		if err != nil {
			c.unknown(tellAccess, "what the controller may do: %v", err)
			return
		}
		what := strings.TrimSuffix(r.verb+" "+r.res+"/"+r.sub, "/") + " in " + cut(r.ns, "every namespace")
		if r.want && !got {
			lacks = append(lacks, what)
		} else if !r.want && got {
			excess = append(excess, what)
		}
	}
	if len(lacks) > 0 {
		c.bad(applyTenant, "the controller may not %s", strings.Join(lacks, ", "))
	}
	if len(excess) > 0 {
		c.bad("remove the binding that gives it that", "the controller may also %s", strings.Join(excess, ", "))
	}
	if len(lacks)+len(excess) == 0 {
		c.ok("the controller may do what it needs, and may not read Secrets or make Pods")
	}
	c.others(ctx, user)
}

// others names whoever else can make Pods, act as the controller or read Secrets in the
// two namespaces. Nothing but these bindings keeps a Secret from being read through the
// API: admission never sees a read.
func (c *checker) others(ctx context.Context, controller string) {
	var keys []string // the controller's own Secrets
	for _, v := range c.deploy.Spec.Template.Spec.Volumes {
		if v.Secret != nil {
			keys = append(keys, v.Secret.SecretName)
		}
	}
	powers := func(ns string, ref rbacv1.RoleRef) (what []string, err error) {
		var rules []rbacv1.PolicyRule
		if ref.Kind == "ClusterRole" {
			r := &rbacv1.ClusterRole{}
			err, rules = c.Client.Get(ctx, client.ObjectKey{Name: ref.Name}, r), r.Rules
		} else {
			r := &rbacv1.Role{}
			err, rules = c.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: ref.Name}, r), r.Rules
		}
		if apierrors.IsNotFound(err) {
			return nil, nil // a binding to nothing gives nothing
		}
		for _, r := range []struct{ verb, group, res string }{{"create", "", "pods"}, {"create", "", "pods/exec"}, {"create", "batch", "jobs"},
			{"create", "", "serviceaccounts/token"}, {"get", "", "secrets"}, {"list", "", "secrets"}, {"watch", "", "secrets"}} {
			names := keys
			if r.res != "secrets" {
				names = nil
			}
			if grants(rules, r.verb, r.group, r.res, names...) {
				what = append(what, r.verb+" "+r.res)
			}
		}
		return what, err
	}
	clean := true
	for _, ns := range []string{c.checks, c.Control} {
		l := &rbacv1.RoleBindingList{}
		if err := c.Client.List(ctx, l, client.InNamespace(ns)); err != nil {
			c.unknown(tellAccess, "who else has rights in %s: %v", ns, err)
			return
		}
		for _, b := range l.Items {
			var who []string
			for _, s := range b.Subjects {
				if name := s.Kind + " " + s.Name; "system:serviceaccount:"+cut(s.Namespace, ns)+":"+s.Name != controller {
					who = append(who, name)
				}
			}
			if len(who) == 0 {
				continue
			}
			if what, err := powers(ns, b.RoleRef); err != nil {
				c.unknown(tellAccess, "what binding %s/%s gives %s: %v", ns, b.Name, strings.Join(who, ", "), err)
				clean = false
			} else if len(what) > 0 {
				clean = false
				c.bad("remove the binding, or accept in writing that they can", "in %s, %s may %s through binding %s", ns, strings.Join(who, ", "), strings.Join(what, ", "), b.Name)
			}
		}
	}
	if clean {
		c.ok("no binding in the two namespaces lets anyone else make Pods, act as the controller or read Secrets")
	}
	l := &rbacv1.ClusterRoleBindingList{}
	if err := c.Client.List(ctx, l); err != nil {
		c.unknown(tellAccess, "who has rights in every namespace: %v", err)
		return
	}
	var wide []string
	for _, b := range l.Items {
		if strings.HasPrefix(b.Name, "system:") || b.Name == "cluster-admin" {
			continue // the cluster's own
		}
		what, err := powers("", b.RoleRef)
		if err != nil {
			c.unknown(tellAccess, "what cluster-wide binding %s gives: %v", b.Name, err)
			continue
		}
		if len(what) > 0 {
			for _, s := range b.Subjects {
				wide = append(wide, strings.Replace(s.Kind+" "+s.Namespace+"/"+s.Name, " /", " ", 1))
			}
		}
	}
	if len(wide) > 0 {
		slices.Sort(wide)
		c.unknown("read the list; each of them can read the keys or make Pods in every namespace, so each has to be trusted as much as the controller", "whether these may be trusted with the controller's keys: %s", strings.Join(slices.Compact(wide), ", "))
	}
}

// grants reports whether rules allow the verb. A rule for named objects counts when it
// names one of names.
func grants(rules []rbacv1.PolicyRule, verb, group, res string, names ...string) bool {
	has := func(l []string, s string) bool { return slices.Contains(l, s) || slices.Contains(l, "*") }
	return slices.ContainsFunc(rules, func(r rbacv1.PolicyRule) bool {
		return has(r.Verbs, verb) && has(r.APIGroups, group) && has(r.Resources, res) &&
			(len(r.ResourceNames) == 0 || slices.ContainsFunc(names, func(n string) bool { return slices.Contains(r.ResourceNames, n) }))
	})
}
