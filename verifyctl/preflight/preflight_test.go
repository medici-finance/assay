package preflight

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	authv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/apimachinery/pkg/version"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const api = "10.0.0.1:443"

var now = time.Unix(1_800_000_000, 0)

// site is a cluster on which everything is in order. A test breaks one thing.
type site struct {
	gh       *forge
	objects  []client.Object
	minor    string
	kubelet  string
	accepts  bool     // the policies are not in force
	other    error    // something else refuses the dry runs
	may, not []string // rights added to and taken from the controller, "verb resource namespace"
	noRead   string   // kind that may not be read
	noUpdate bool
	kinds    map[string][]unstructured.Unstructured
}

func manifests(t *testing.T, dir string) []client.Object {
	t.Helper()
	files, err := filepath.Glob("../deploy/" + dir + "/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no manifests in %s: %v", dir, err)
	}
	var out []client.Object
	digest := strings.Repeat("a", 64)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if b := filepath.Base(f); b == "kustomization.yaml" || b == "controller-patch.yaml" {
			continue
		}
		s := strings.NewReplacer("kubernetes.default.svc.replace-with-its-ip:443", api, "registry.example", "registry.test", strings.Repeat("0", 64), digest).Replace(string(raw))
		for dec := yaml.NewYAMLOrJSONDecoder(strings.NewReader(s), 4096); ; {
			u := &unstructured.Unstructured{}
			var doc runtime.RawExtension
			if err := dec.Decode(&doc); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			if len(doc.Raw) == 0 || string(doc.Raw) == "null" {
				continue
			}
			if err := u.UnmarshalJSON(doc.Raw); err != nil {
				t.Fatal(err)
			}
			if o, err := clientgoscheme.Scheme.New(u.GroupVersionKind()); err == nil {
				if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, o); err != nil {
					t.Fatal(err)
				}
				out = append(out, o.(client.Object))
			} else {
				out = append(out, u)
			}
		}
	}
	return out
}

func find[T client.Object](t *testing.T, s *site, name string) T {
	t.Helper()
	for _, o := range s.objects {
		if x, ok := o.(T); ok && o.GetName() == name {
			return x
		}
	}
	t.Fatalf("no object %s", name)
	panic("unreachable")
}

func (s *site) drop(name string, kind client.Object) {
	s.objects = slices.DeleteFunc(s.objects, func(o client.Object) bool {
		return o.GetName() == name && o.GetObjectKind().GroupVersionKind().Kind == kind.GetObjectKind().GroupVersionKind().Kind
	})
}

func newSite(t *testing.T) *site {
	s := &site{gh: newForge(t), minor: "36", kubelet: `{"kubeletconfig":{"podPidsLimit":4096}}`, kinds: map[string][]unstructured.Unstructured{}}
	s.objects = slices.Concat(manifests(t, "admin"), manifests(t, "tenant"), manifests(t, "app"), manifests(t, "probe"))
	d := find[*appsv1.Deployment](t, s, "verifyctl")
	withApp(t, d)
	c := &d.Spec.Template.Spec.Containers[0]
	c.Args = append(c.Args, "-poll-repos=o/r", "-mirror=/mirror", "-images=runner=registry.test/verify/runner@sha256:"+strings.Repeat("a", 64), "-source-token-file=/run/signing-key/token", "-github-api="+s.gh.URL)
	find[*corev1.ConfigMap](t, s, "verify-policy").Data["forgeAPI"] = s.gh.URL
	deleted, bound := corev1.PersistentVolumeReclaimDelete, find[*corev1.PersistentVolumeClaim](t, s, "verify-records")
	bound.Status.Phase = corev1.ClaimBound
	for _, name := range []string{"closed", "open", "forge"} {
		p := find[*corev1.Pod](t, s, name)
		p.Status.Phase = corev1.PodSucceeded
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{FinishedAt: metav1.NewTime(now.Add(-time.Hour))}}}}
	}
	s.objects = append(s.objects,
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-control", Name: "verifyctl-signing-key"}, Data: map[string][]byte{"key.pem": []byte("never-print-this"), "token": []byte("never-print-this")}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-control", Name: "verifyctl-app-key"}, Data: map[string][]byte{"private-key.pem": appKeyPEM()}},
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "job-controller"}},
		&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "replicaset-controller"}},
		&storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: "fast", Annotations: map[string]string{"storageclass.kubernetes.io/is-default-class": "true"}}, ReclaimPolicy: &deleted},
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "n1"}, Status: corev1.NodeStatus{
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}},
			NodeInfo:   corev1.NodeSystemInfo{OperatingSystem: "linux", ContainerRuntimeVersion: "containerd://2.1.0"}}})
	return s
}

func (s *site) run(t *testing.T) []Line {
	t.Helper()
	sch := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(sch)
	crd := schema.GroupVersionKind{Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition"}
	sch.AddKnownTypeWithName(crd, &unstructured.Unstructured{})
	may := func(a *authv1.ResourceAttributes) bool {
		what := strings.TrimSuffix(a.Verb+" "+a.Resource+"/"+a.Subresource, "/") + " " + a.Namespace
		if slices.Contains(s.may, what) || slices.Contains(s.not, what) {
			return slices.Contains(s.may, what)
		}
		for _, o := range s.objects {
			if r, ok := o.(*rbacv1.Role); ok && r.Namespace == a.Namespace && r.Name != "extra" && grants(r.Rules, a.Verb, a.Group, strings.TrimSuffix(a.Resource+"/"+a.Subresource, "/")) {
				return true
			}
		}
		return false
	}
	noMatch := func(gvk schema.GroupVersionKind) error {
		return &meta.NoKindMatchError{GroupKind: gvk.GroupKind(), SearchedVersions: []string{gvk.Version}}
	}
	cl := fake.NewClientBuilder().WithScheme(sch).WithObjects(s.objects...).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			if s.noRead != "" && strings.HasSuffix(strings.TrimPrefix(typeName(o), "*"), s.noRead) {
				return errors.New("forbidden to you")
			}
			return c.Get(ctx, k, o, opts...)
		},
		List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
			if s.noRead != "" && strings.HasSuffix(typeName(l), s.noRead+"List") {
				return errors.New("forbidden to you")
			}
			if u, ok := l.(*unstructured.UnstructuredList); ok {
				if s.noRead+"List" == u.GetKind() {
					return errors.New("forbidden to you")
				}
				items, served := s.kinds[strings.TrimSuffix(u.GetKind(), "List")]
				if !served {
					return noMatch(u.GroupVersionKind())
				}
				u.Items = items
				return nil
			}
			return c.List(ctx, l, opts...)
		},
		Create: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.CreateOption) error {
			if r, ok := o.(*authv1.SubjectAccessReview); ok {
				if s.noRead == "SubjectAccessReview" {
					return errors.New("forbidden to you")
				}
				r.Status.Allowed = may(r.Spec.ResourceAttributes)
				return nil
			}
			co := (&client.CreateOptions{}).ApplyOptions(opts)
			if len(co.DryRun) == 0 {
				t.Errorf("created %T for real", o)
			}
			switch {
			case s.other != nil:
				return s.other
			case !s.accepts:
				return errors.New("ValidatingAdmissionPolicy 'x' with binding 'x' denied request: no")
			}
			return nil
		},
		Update: func(ctx context.Context, c client.WithWatch, o client.Object, opts ...client.UpdateOption) error {
			if uo := (&client.UpdateOptions{}).ApplyOptions(opts); len(uo.DryRun) == 0 {
				t.Errorf("updated %T for real", o)
			}
			if s.noUpdate {
				return errors.New("forbidden to you")
			}
			return c.Update(ctx, o, opts...)
		},
	}).Build()
	return Run(context.Background(), Cluster{Client: cl, Control: "verify-control", Deployment: "verifyctl", Probe: "verify-probe", Now: func() time.Time { return now },
		Version: func() (*version.Info, error) {
			if s.minor == "" {
				return nil, errors.New("no route")
			}
			return &version.Info{Major: "1", Minor: s.minor, GitVersion: "v1." + s.minor}, nil
		},
		Kubelet: func(context.Context, string) ([]byte, error) { return []byte(s.kubelet), nil }})
}

func typeName(o any) string {
	b := &strings.Builder{}
	if k, ok := o.(runtime.Object); ok {
		if gvks, _, err := clientgoscheme.Scheme.ObjectKinds(k); err == nil {
			b.WriteString(gvks[0].Kind)
		}
	}
	return b.String()
}

func report(lines []Line) (string, int) {
	b := &bytes.Buffer{}
	code := Print(b, lines)
	return b.String(), code
}

func TestAReadyClusterIsAllOK(t *testing.T) {
	out, code := report(newSite(t).run(t))
	if code != 0 {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if strings.Contains(out, "never-print-this") || strings.Contains(out, "PRIVATE KEY") || strings.Contains(out, "ghs_") {
		t.Error("a key was printed")
	}
	if !strings.Contains(out, "shadow mode") {
		t.Error("does not say that this is shadow mode")
	}
}

func netpol(name string, sel map[string]string, egress ...netv1.NetworkPolicyEgressRule) *netv1.NetworkPolicy {
	return &netv1.NetworkPolicy{TypeMeta: metav1.TypeMeta{Kind: "NetworkPolicy", APIVersion: "networking.k8s.io/v1"}, ObjectMeta: metav1.ObjectMeta{Namespace: "verify-checks", Name: name},
		Spec: netv1.NetworkPolicySpec{PodSelector: metav1.LabelSelector{MatchLabels: sel}, Egress: egress}}
}

func cilium(name string, spec map[string]any) unstructured.Unstructured {
	return unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"name": name}, "spec": spec}}
}

// Every line that is not OK in a broken cluster must be the one about what was broken,
// and it must say how to fix it.
func TestWhatIsWrongIsNamed(t *testing.T) {
	arg := func(t *testing.T, s *site, old, new string) {
		c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
		i := slices.IndexFunc(c.Args, func(a string) bool { return strings.HasPrefix(a, old) })
		if i < 0 {
			t.Fatalf("no argument %s", old)
		}
		if c.Args[i] = new; new == "" {
			c.Args = slices.Delete(c.Args, i, i+1)
		}
	}
	terminated := func(t *testing.T, s *site, pod string, phase corev1.PodPhase) {
		find[*corev1.Pod](t, s, pod).Status.Phase = phase
	}
	allowDNS := map[string]any{"endpointSelector": map[string]any{}, "egress": []any{map[string]any{"toEndpoints": []any{}}}}
	for _, c := range []struct {
		name  string
		edit  func(*testing.T, *site)
		level Level
		says  string
	}{
		{"old cluster", func(_ *testing.T, s *site) { s.minor = "29" }, NotOK, "v1.29"},
		{"odd version", func(_ *testing.T, s *site) { s.minor = "x" }, Unknown, "calls its version"},
		{"no answer", func(_ *testing.T, s *site) { s.minor = "" }, Unknown, "version: no route"},
		{"no Deployment", func(t *testing.T, s *site) {
			s.drop("verifyctl", &appsv1.Deployment{TypeMeta: metav1.TypeMeta{Kind: "Deployment"}})
		}, NotOK, "verify-control/verifyctl does not exist"},
		{"placeholder image", func(t *testing.T, s *site) {
			find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0].Image = "registry.test/verify/verifyctl@sha256:" + strings.Repeat("0", 64)
		}, NotOK, "not a real image"},
		{"writable controller", func(t *testing.T, s *site) {
			find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0].SecurityContext = nil
		}, NotOK, "write to its own image"},
		{"target by name", func(t *testing.T, s *site) { arg(t, s, "-probe-targets", "-probe-targets=kubernetes.default.svc:443") }, NotOK, "is not an address"},
		{"no target", func(t *testing.T, s *site) { arg(t, s, "-probe-targets", "") }, NotOK, "no probe targets"},
		{"two controllers", func(t *testing.T, s *site) { *find[*appsv1.Deployment](t, s, "verifyctl").Spec.Replicas = 2 }, NotOK, "2 controllers"},

		{"missing policy", func(t *testing.T, s *site) {
			s.drop("verify-pods", &admissionv1.ValidatingAdmissionPolicy{TypeMeta: metav1.TypeMeta{Kind: "ValidatingAdmissionPolicy"}})
		}, NotOK, "ValidatingAdmissionPolicy verify-pods does not exist"},
		{"weaker policy", func(t *testing.T, s *site) {
			p := find[*admissionv1.ValidatingAdmissionPolicy](t, s, "verify-pods")
			p.Spec.Validations = p.Spec.Validations[1:]
		}, NotOK, "ValidatingAdmissionPolicy verify-pods is not the one"},
		{"policy that does not fit", func(t *testing.T, s *site) {
			find[*admissionv1.ValidatingAdmissionPolicy](t, s, "verify-pods").Status.TypeChecking = &admissionv1.TypeChecking{ExpressionWarnings: []admissionv1.ExpressionWarning{{FieldRef: "f", Warning: "undefined field"}}}
		}, NotOK, "undefined field"},
		{"no definition", func(t *testing.T, s *site) {
			u := &unstructured.Unstructured{}
			u.SetKind("CustomResourceDefinition")
			s.drop("verifyruns.verify.assay.dev", u)
		}, NotOK, "CustomResourceDefinition verifyruns.verify.assay.dev does not exist"},
		{"no binding", func(t *testing.T, s *site) {
			s.drop("verify-jobs", &admissionv1.ValidatingAdmissionPolicyBinding{TypeMeta: metav1.TypeMeta{Kind: "ValidatingAdmissionPolicyBinding"}})
		}, NotOK, "the binding of policy verify-jobs does not exist"},
		{"binding that only audits", func(t *testing.T, s *site) {
			find[*admissionv1.ValidatingAdmissionPolicyBinding](t, s, "verify-jobs").Spec.ValidationActions = []admissionv1.ValidationAction{admissionv1.Audit}
		}, NotOK, "verify-jobs does not refuse"},
		{"binding for another namespace", func(t *testing.T, s *site) {
			find[*admissionv1.ValidatingAdmissionPolicyBinding](t, s, "verify-jobs").Spec.MatchResources.NamespaceSelector.MatchLabels = map[string]string{nameLabel: "other"}
		}, NotOK, "verify-jobs does not cover namespace verify-checks"},
		{"binding for one of two namespaces", func(t *testing.T, s *site) {
			find[*admissionv1.ValidatingAdmissionPolicyBinding](t, s, "verify-namespaces").Spec.MatchResources.NamespaceSelector.MatchExpressions[0].Values = []string{"verify-checks"}
		}, NotOK, "verify-namespaces does not cover namespace verify-control"},
		{"binding with a hole", func(t *testing.T, s *site) {
			find[*admissionv1.ValidatingAdmissionPolicyBinding](t, s, "verify-jobs").Spec.MatchResources.ExcludeResourceRules = []admissionv1.NamedRuleWithOperations{{}}
		}, NotOK, "verify-jobs leaves something out"},
		{"settings missing", func(t *testing.T, s *site) {
			s.drop("verify-policy", &corev1.ConfigMap{TypeMeta: metav1.TypeMeta{Kind: "ConfigMap"}})
		}, NotOK, "kube-system/verify-policy does not exist"},
		{"settings left as shipped", func(t *testing.T, s *site) {
			find[*corev1.ConfigMap](t, s, "verify-policy").Data["imagePrefix"] = "registry.example/verify/"
		}, NotOK, "imagePrefix has no value"},
		{"loose image prefix", func(t *testing.T, s *site) {
			find[*corev1.ConfigMap](t, s, "verify-policy").Data["imagePrefix"] = "registry.test/ver"
		}, NotOK, "also matches other repositories"},
		{"another controller", func(t *testing.T, s *site) {
			find[*corev1.ConfigMap](t, s, "verify-policy").Data["controller"] = "system:serviceaccount:x:y"
		}, NotOK, "expect the controller to be"},
		{"runner from elsewhere", func(t *testing.T, s *site) {
			arg(t, s, "-images", "-images=runner=docker.io/runner@sha256:"+strings.Repeat("a", 64))
		}, NotOK, "will refuse the image docker.io"},
		{"one identity for all controllers", func(t *testing.T, s *site) {
			s.objects = slices.DeleteFunc(s.objects, func(o client.Object) bool { return o.GetName() == "job-controller" })
		}, NotOK, "expect Pods to be made by system:serviceaccount:kube-system:job-controller"},

		{"relaxed namespace", func(t *testing.T, s *site) {
			find[*corev1.Namespace](t, s, "verify-checks").Labels[enforceLabel] = "baseline"
		}, NotOK, "verify-checks does not enforce"},
		{"policies not in force", func(_ *testing.T, s *site) { s.accepts = true }, NotOK, "accepts a Pod made by hand"},
		{"something else refuses", func(_ *testing.T, s *site) { s.other = errors.New("quota") }, Unknown, "something else did: quota"},

		{"open by default", func(t *testing.T, s *site) {
			s.drop("default-deny", netpol("", nil))
		}, NotOK, "verify-checks is not closed by default"},
		{"policy that opens the checks", func(_ *testing.T, s *site) {
			s.objects = append(s.objects, netpol("dns", nil, netv1.NetworkPolicyEgressRule{}))
		}, NotOK, "network policy dns opens"},
		{"cluster-wide allow", func(_ *testing.T, s *site) {
			s.kinds["CiliumClusterwideNetworkPolicy"] = []unstructured.Unstructured{cilium("dns-for-all", allowDNS)}
		}, NotOK, "CiliumClusterwideNetworkPolicy dns-for-all opens"},
		{"allow by Cilium label", func(_ *testing.T, s *site) {
			s.kinds["CiliumNetworkPolicy"] = []unstructured.Unstructured{cilium("w", map[string]any{"egress": allowDNS["egress"],
				"endpointSelector": map[string]any{"matchLabels": map[string]any{"k8s:app.kubernetes.io/component": "verify-witness"}}})}
		}, NotOK, "CiliumNetworkPolicy w opens"},
		{"admin policies", func(_ *testing.T, s *site) {
			s.kinds["AdminNetworkPolicy"] = []unstructured.Unstructured{cilium("x", nil)}
		}, Unknown, "1 AdminNetworkPolicy objects"},

		{"no probe", func(_ *testing.T, s *site) {
			s.objects = slices.DeleteFunc(s.objects, func(o client.Object) bool { return o.GetName() == "open" })
		}, Unknown, "no result from Pod verify-probe/open"},
		{"probe still running", func(t *testing.T, s *site) { terminated(t, s, "closed", corev1.PodRunning) }, Unknown, "closed has not finished"},
		{"old probe", func(t *testing.T, s *site) {
			find[*corev1.Pod](t, s, "closed").Status.ContainerStatuses[0].State.Terminated.FinishedAt = metav1.NewTime(now.Add(-30 * time.Hour))
		}, Unknown, "30 hours old"},
		{"targets down", func(t *testing.T, s *site) { terminated(t, s, "open", corev1.PodFailed) }, Unknown, "do not answer either"},
		{"policies not enforced", func(t *testing.T, s *site) { terminated(t, s, "closed", corev1.PodFailed) }, NotOK, "does not enforce policies"},
		{"probe of other targets", func(t *testing.T, s *site) { arg(t, s, "-probe-targets", "-probe-targets="+api+",10.0.0.9:80") }, Unknown, "asked something else"},
		{"probe that lies", func(t *testing.T, s *site) {
			find[*corev1.Pod](t, s, "closed").Spec.Containers[0].Command = []string{"true", "probe", "--want=closed", "--probe=" + api}
		}, Unknown, "closed asked something else"},
		{"forge closed", func(t *testing.T, s *site) { terminated(t, s, "forge", corev1.PodFailed) }, NotOK, "github.com does not answer"},
		{"another forge", func(t *testing.T, s *site) {
			c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
			c.Args = append(c.Args, "-source-base-url=https://forge.test", "-records-base-url=https://forge.test")
			find[*corev1.ConfigMap](t, s, "verify-policy").Data["forge"] = "https://forge.test"
		}, Unknown, "asked for another address"},

		{"no key", func(t *testing.T, s *site) {
			delete(find[*corev1.Secret](t, s, "verifyctl-signing-key").Data, "key.pem")
		}, NotOK, "has no key key.pem (for -signing-key)"},
		{"empty token", func(t *testing.T, s *site) {
			find[*corev1.Secret](t, s, "verifyctl-signing-key").Data["token"] = []byte("\n")
		}, NotOK, "has no key token (for -source-token-file)"},
		{"no Secret", func(_ *testing.T, s *site) {
			s.objects = slices.DeleteFunc(s.objects, func(o client.Object) bool { return o.GetName() == "verifyctl-signing-key" })
		}, NotOK, "Secret verify-control/verifyctl-signing-key does not exist"},
		{"token that is not mounted", func(t *testing.T, s *site) { arg(t, s, "-source-token-file", "-source-token-file=/token") }, NotOK, "nothing puts the file for -source-token-file"},
		{"no signing key", func(t *testing.T, s *site) { arg(t, s, "-signing-key", "") }, NotOK, "would not be signed"},

		{"nothing to poll", func(t *testing.T, s *site) { arg(t, s, "-poll-repos", "") }, NotOK, "will not find work"},
		{"no runner", func(t *testing.T, s *site) { arg(t, s, "-images", "") }, NotOK, "no runner image"},
		{"mirror on the image", func(t *testing.T, s *site) { arg(t, s, "-mirror", "-mirror=/elsewhere") }, NotOK, "no volume for the copy"},
		{"mirror without limit", func(t *testing.T, s *site) {
			for _, v := range find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Volumes {
				if v.Name == "mirror" {
					v.EmptyDir.SizeLimit = nil
				}
			}
		}, NotOK, "until the node is full"},
		{"mirror in a Secret", func(t *testing.T, s *site) { arg(t, s, "-mirror", "-mirror=/run/signing-key") }, NotOK, "cannot be written to volume signing-key"},
		{"no token", func(t *testing.T, s *site) {
			arg(t, s, "-source-token-file", "")
			arg(t, s, "-app-key", "")
			s.drop("verifyctl-source-tokens", &rbacv1.Role{TypeMeta: metav1.TypeMeta{Kind: "Role"}})
		}, Unknown, "without a source token"},

		{"records on nothing", func(t *testing.T, s *site) { arg(t, s, "-records", "-records=/tmp") }, NotOK, "records would be lost"},
		{"records claim pending", func(t *testing.T, s *site) {
			find[*corev1.PersistentVolumeClaim](t, s, "verify-records").Status.Phase = corev1.ClaimPending
		}, Unknown, "the claim is Pending"},
		{"records claim lost", func(t *testing.T, s *site) {
			find[*corev1.PersistentVolumeClaim](t, s, "verify-records").Status.Phase = corev1.ClaimLost
		}, NotOK, "the records volume is lost"},
		{"class that is not there", func(t *testing.T, s *site) {
			c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
			c.Args = append(c.Args, "-storage-class=slow")
		}, NotOK, "storage class slow does not exist"},
		{"size that is no size", func(t *testing.T, s *site) {
			c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
			c.Args = append(c.Args, "-storage-size=big")
		}, NotOK, "will not start with"},
		{"no default class", func(t *testing.T, s *site) { find[*storagev1.StorageClass](t, s, "fast").Annotations = nil }, NotOK, "no default storage class"},
		{"class that keeps", func(t *testing.T, s *site) {
			*find[*storagev1.StorageClass](t, s, "fast").ReclaimPolicy = corev1.PersistentVolumeReclaimRetain
		}, NotOK, "keeps the volume"},
		{"too many runs", func(t *testing.T, s *site) {
			c := &find[*appsv1.Deployment](t, s, "verifyctl").Spec.Template.Spec.Containers[0]
			c.Args = append(c.Args, "-max-active", "5")
		}, NotOK, "5 runs at once do not fit"},
		{"quota without CPU", func(t *testing.T, s *site) {
			delete(find[*corev1.ResourceQuota](t, s, "verify-checks").Spec.Hard, corev1.ResourceRequestsCPU)
		}, NotOK, "does not limit requests.cpu"},
		{"no disk limit", func(t *testing.T, s *site) {
			delete(find[*corev1.LimitRange](t, s, "verify-checks").Spec.Limits[0].Default, corev1.ResourceEphemeralStorage)
		}, NotOK, "use up a node"},

		{"no usable node", func(t *testing.T, s *site) { find[*corev1.Node](t, s, "n1").Spec.Unschedulable = true }, NotOK, "no node can run"},
		{"unknown runtime", func(t *testing.T, s *site) {
			find[*corev1.Node](t, s, "n1").Status.NodeInfo.ContainerRuntimeVersion = "other://1"
		}, Unknown, "work on other://1"},
		{"no process limit", func(_ *testing.T, s *site) { s.kubelet = `{"kubeletconfig":{"podPidsLimit":-1}}` }, NotOK, "processes without limit on n1"},
		{"silent kubelet", func(_ *testing.T, s *site) { s.kubelet = `{}` }, Unknown, "limited on n1"},

		{"missing right", func(_ *testing.T, s *site) { s.not = []string{"create jobs verify-checks"} }, NotOK, "may not create jobs"},
		{"right to read Secrets", func(_ *testing.T, s *site) { s.may = []string{"get secrets verify-checks"} }, NotOK, "may also get secrets"},
		{"someone else reads Secrets", func(_ *testing.T, s *site) {
			s.objects = append(s.objects,
				&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "admin"}, Rules: []rbacv1.PolicyRule{{Verbs: []string{"*"}, APIGroups: []string{""}, Resources: []string{"secrets"}}}},
				&rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-checks", Name: "owner"}, RoleRef: rbacv1.RoleRef{Kind: "ClusterRole", Name: "admin"}, Subjects: []rbacv1.Subject{{Kind: "User", Name: "someone"}}})
		}, NotOK, "User someone may get secrets, list secrets, watch secrets through binding owner"},
		{"someone reads one key", func(_ *testing.T, s *site) {
			s.objects = append(s.objects,
				&rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-control", Name: "extra"}, Rules: []rbacv1.PolicyRule{{Verbs: []string{"get"}, APIGroups: []string{""}, Resources: []string{"secrets"}, ResourceNames: []string{"verifyctl-app-key"}}}},
				&rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-control", Name: "helper"}, RoleRef: rbacv1.RoleRef{Kind: "Role", Name: "extra"}, Subjects: []rbacv1.Subject{{Kind: "User", Name: "someone"}}})
		}, NotOK, "User someone may get secrets through binding helper"},
		{"someone becomes the controller", func(_ *testing.T, s *site) {
			s.objects = append(s.objects,
				&rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-control", Name: "extra"}, Rules: []rbacv1.PolicyRule{{Verbs: []string{"create"}, APIGroups: []string{""}, Resources: []string{"serviceaccounts/token"}}}},
				&rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-control", Name: "helper"}, RoleRef: rbacv1.RoleRef{Kind: "Role", Name: "extra"}, Subjects: []rbacv1.Subject{{Kind: "User", Name: "someone"}}})
		}, NotOK, "User someone may create serviceaccounts/token through binding helper"},
		{"an operator reads every Secret", func(_ *testing.T, s *site) {
			s.objects = append(s.objects,
				&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "operator"}, Rules: []rbacv1.PolicyRule{{Verbs: []string{"list"}, APIGroups: []string{""}, Resources: []string{"secrets"}}}},
				&rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "operator"}, RoleRef: rbacv1.RoleRef{Kind: "ClusterRole", Name: "operator"}, Subjects: []rbacv1.Subject{{Kind: "ServiceAccount", Namespace: "ops", Name: "operator"}, {Kind: "Group", Name: "staff"}}})
		}, Unknown, "keys: Group staff, ServiceAccount ops/operator"},
		{"cluster-wide bindings hidden", func(_ *testing.T, s *site) { s.noRead = "ClusterRoleBinding" }, Unknown, "who has rights in every namespace"},
		{"a cluster-wide role hidden", func(_ *testing.T, s *site) {
			s.noRead = "ClusterRole"
			s.objects = append(s.objects, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "operator"}, RoleRef: rbacv1.RoleRef{Kind: "ClusterRole", Name: "operator"}})
		}, Unknown, "what cluster-wide binding operator gives"},

		{"policies that may not be compared", func(_ *testing.T, s *site) { s.noUpdate = true }, Unknown, "ValidatingAdmissionPolicy verify-pods, compared with this version's: forbidden"},
		{"accounts hidden", func(_ *testing.T, s *site) { s.noRead = "ServiceAccount" }, Unknown, "job-controller has: forbidden"},
		{"Cilium policies hidden", func(_ *testing.T, s *site) { s.noRead = "CiliumClusterwideNetworkPolicy" }, Unknown, "CiliumClusterwideNetworkPolicy objects: forbidden"},
		{"admin network policies hidden", func(_ *testing.T, s *site) { s.noRead = "ClusterNetworkPolicy" }, Unknown, "the ClusterNetworkPolicy objects: forbidden"},
		{"classes hidden", func(_ *testing.T, s *site) { s.noRead = "StorageClass" }, Unknown, "the storage classes: forbidden"},
		{"quota hidden", func(_ *testing.T, s *site) { s.noRead = "ResourceQuota" }, Unknown, "the quota of verify-checks: forbidden"},
		{"limits hidden", func(_ *testing.T, s *site) { s.noRead = "LimitRange" }, Unknown, "the container limits of verify-checks: forbidden"},
		{"rights hidden", func(_ *testing.T, s *site) { s.noRead = "SubjectAccessReview" }, Unknown, "what the controller may do: forbidden"},
		{"a binding's role hidden", func(_ *testing.T, s *site) {
			s.noRead = "ClusterRole"
			s.objects = append(s.objects, &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Namespace: "verify-checks", Name: "owner"},
				RoleRef: rbacv1.RoleRef{Kind: "ClusterRole", Name: "admin"}, Subjects: []rbacv1.Subject{{Kind: "User", Name: "someone"}}})
		}, Unknown, "what binding verify-checks/owner gives User someone: forbidden"},
		{"nodes hidden", func(_ *testing.T, s *site) { s.noRead = "Node" }, Unknown, "the nodes: forbidden"},
		{"Secrets hidden", func(_ *testing.T, s *site) { s.noRead = "Secret" }, Unknown, "forbidden to you"},
		{"policies hidden", func(_ *testing.T, s *site) { s.noRead = "NetworkPolicy" }, Unknown, "the network policies of verify-checks: forbidden"},
		{"bindings hidden", func(_ *testing.T, s *site) { s.noRead = "RoleBinding" }, Unknown, "who else has rights"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newSite(t)
			c.edit(t, s)
			lines := s.run(t)
			out, code := report(lines)
			if code != map[Level]int{NotOK: 1, Unknown: 3}[c.level] {
				t.Errorf("exit %d", code)
			}
			hit := false
			for _, l := range lines {
				if l.Level != OK && l.Fix == "" {
					t.Errorf("no fix for: %s", l.What)
				}
				hit = hit || l.Level == c.level && strings.Contains(l.What, c.says)
			}
			if !hit {
				t.Errorf("does not say %q:\n%s", c.says, out)
			}
		})
	}
}

// A deny rule in Cilium wins over an allow rule in any other policy.
func TestADenyRuleSealsTheChecks(t *testing.T) {
	s := newSite(t)
	allow := map[string]any{"endpointSelector": map[string]any{}, "egress": []any{map[string]any{"toEndpoints": []any{}}}}
	all := func(k string) []any { return []any{map[string]any{k: []any{"all"}}} }
	deny := map[string]any{"egressDeny": all("toEntities"), "ingressDeny": all("fromEntities"),
		"endpointSelector": map[string]any{"matchLabels": map[string]any{"app.kubernetes.io/component": "verify-witness"}}}
	s.kinds["CiliumClusterwideNetworkPolicy"] = []unstructured.Unstructured{cilium("dns-for-all", allow)}
	s.kinds["CiliumNetworkPolicy"] = []unstructured.Unstructured{cilium("sealed", deny)}
	if out, code := report(s.run(t)); code != 0 || !strings.Contains(out, "a deny rule covers them") {
		t.Errorf("exit %d:\n%s", code, out)
	}
}

// Settings that not every version of the admin layer has.
func TestSettingsMustFitTheDeployment(t *testing.T) {
	image := "registry.test/verifyctl@sha256:" + strings.Repeat("b", 64)
	for key, c := range map[string]struct{ right, says string }{
		"controllerImage": {image, "allow another controller image"},
		"serviceAccount":  {"verifyctl", "account to be other"},
	} {
		for _, v := range []string{c.right, "other"} {
			want := &unstructured.Unstructured{Object: map[string]any{"metadata": map[string]any{"namespace": "kube-system", "name": "x"}, "data": map[string]any{key: "shipped"}}}
			have := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "kube-system", Name: "x"}, Data: map[string]string{key: v}}
			d := &appsv1.Deployment{}
			d.Spec.Template.Spec = corev1.PodSpec{ServiceAccountName: "verifyctl", Containers: []corev1.Container{{Image: image}}}
			ch := &checker{Cluster: Cluster{Client: fake.NewClientBuilder().WithObjects(have).Build()}, deploy: d}
			ch.params(context.Background(), want)
			out, code := report(ch.lines)
			if v == c.right && code != 0 || v != c.right && (code != 1 || !strings.Contains(out, c.says)) {
				t.Errorf("%s=%s: exit %d: %s", key, v, code, out)
			}
		}
	}
}

func TestNothingAskedIsNotOK(t *testing.T) {
	if _, code := report(nil); code != 3 {
		t.Errorf("exit %d", code)
	}
}
