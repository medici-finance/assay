package controller

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/cel-go/cel"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/credit"
)

// keyPolicies reads the policies and the parameters that ship with them.
func keyPolicies(t *testing.T) (map[string]admissionv1.ValidatingAdmissionPolicy, map[string]string) {
	t.Helper()
	raw, err := os.ReadFile("../deploy/admin/key-policy.yaml")
	if err != nil {
		t.Fatal(err)
	}
	policies, params := map[string]admissionv1.ValidatingAdmissionPolicy{}, map[string]string{}
	bound := map[string]bool{}
	for doc := range strings.SplitSeq(string(raw), "\n---\n") {
		var p admissionv1.ValidatingAdmissionPolicy
		var b admissionv1.ValidatingAdmissionPolicyBinding
		var c corev1.ConfigMap
		if err := yaml.Unmarshal([]byte(doc), &p); err != nil {
			t.Fatal(err)
		}
		switch p.Kind {
		case "ValidatingAdmissionPolicy":
			if *p.Spec.FailurePolicy != admissionv1.Fail {
				t.Errorf("%s fails open", p.Name)
			}
			policies[p.Name] = p
		case "ValidatingAdmissionPolicyBinding":
			err = yaml.Unmarshal([]byte(doc), &b)
			if !slices.Equal(b.Spec.ValidationActions, []admissionv1.ValidationAction{admissionv1.Deny}) || *b.Spec.ParamRef.ParameterNotFoundAction != admissionv1.DenyAction {
				t.Errorf("binding %s does not refuse", b.Name)
			}
			bound[b.Spec.PolicyName] = true
		case "ConfigMap":
			err = yaml.Unmarshal([]byte(doc), &c)
			params = c.Data
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for name := range policies {
		if !bound[name] {
			t.Errorf("%s is not bound", name)
		}
	}
	return policies, params
}

// refusedBy evaluates a policy and returns the messages of the rules that refuse. A rule
// or variable that cannot be evaluated refuses, as in the API server.
func refusedBy(t *testing.T, p admissionv1.ValidatingAdmissionPolicy, in map[string]any) (out []string) {
	t.Helper()
	var opts []cel.EnvOption
	for _, v := range []string{"object", "oldObject", "request", "params", "variables"} {
		opts = append(opts, cel.Variable(v, cel.DynType))
	}
	env, err := cel.NewEnv(opts...)
	if err != nil {
		t.Fatal(err)
	}
	eval := func(expr string) (any, error) {
		ast, iss := env.Compile(expr)
		if iss.Err() != nil {
			t.Fatalf("%s: %v", p.Name, iss.Err())
		}
		prg, err := env.Program(ast)
		if err != nil {
			t.Fatal(err)
		}
		v, _, err := prg.Eval(in)
		if err != nil {
			return nil, err
		}
		return v.Value(), nil
	}
	vars := map[string]any{}
	in["variables"] = vars
	for _, v := range p.Spec.Variables {
		if got, err := eval(v.Expression); err == nil {
			vars[v.Name] = got
		}
	}
	for _, v := range p.Spec.Validations {
		if got, err := eval(v.Expression); err != nil || got != true {
			out = append(out, v.Message)
		}
	}
	return out
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestKeyPolicies(t *testing.T) {
	const (
		ctl  = "system:serviceaccount:verify-control:verifyctl"
		jobs = "system:serviceaccount:kube-system:job-controller"
	)
	policies, params := keyPolicies(t)
	sets := params["replicaSetController"]

	secretEnv := []corev1.EnvVar{{Name: "K", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: params["appKey"]}, Key: "key.pem"}}}}
	secretEnvFrom := []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: params["signingKey"]}}}}
	secretVolume := func(name, secret string) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: secret}}}
	}
	// The Deployment that ships, with the App key mounted next to the signing key.
	controller := func() *corev1.Pod {
		return &corev1.Pod{Spec: corev1.PodSpec{ServiceAccountName: "verifyctl",
			Containers: []corev1.Container{{Name: "verifyctl", Image: params["controllerImage"], Command: []string{"/usr/local/bin/verifyctl", "controller"},
				VolumeMounts: []corev1.VolumeMount{{Name: "signing-key", MountPath: "/run/signing-key", ReadOnly: true}, {Name: "app-key", MountPath: "/run/app-key", ReadOnly: true}, {Name: "records", MountPath: "/records"}}}},
			Volumes: []corev1.Volume{secretVolume("signing-key", params["signingKey"]), secretVolume("app-key", params["appKey"]), {Name: "records"}}}}
	}
	// A Pod that has nothing to do with the keys, as an admin would use to look at records.
	reader := func() *corev1.Pod {
		return &corev1.Pod{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "r", Image: "any", VolumeMounts: []corev1.VolumeMount{{Name: "r", MountPath: "/r"}}}},
			Volumes: []corev1.Volume{{Name: "r"}, secretVolume("other", "other")}}}
	}
	g := newRig(t)
	run := newRun(t, credit.Postmerge, nil)
	run.Status.Try = 1
	stage := func() *corev1.Pod {
		j := g.r.Config.stageJob(run)
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: j.Spec.Template.Labels, OwnerReferences: []metav1.OwnerReference{{Kind: "Job", Name: j.Name}}}, Spec: j.Spec.Template.Spec}
	}
	witness := func() *corev1.Pod {
		j := g.r.Config.witnessJob(run)
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: j.Spec.Template.Labels, OwnerReferences: []metav1.OwnerReference{{Kind: "Job", Name: j.Name}}}, Spec: j.Spec.Template.Spec}
	}
	tokenName := g.r.Config.tokenSecret(run, nil).Name

	const (
		asFile   = "a controller key is only ever mounted as a file"
		onlyCtl  = "only the controller's Deployment may mount a controller key"
		account  = "a Pod with a controller key runs as the controller"
		image    = "a Pod with a controller key runs the approved controller image and nothing else"
		command  = "a Pod with a controller key runs the controller's own command"
		readOnly = "a controller key is mounted read-only"
		ownToken = "a Pod mounts only the source token made for its own staging Job"
		source   = "only the source container mounts the source token"
	)
	tripped := map[string]bool{}
	check := func(name, policy, op, user string, object, old any, want string) {
		t.Helper()
		in := map[string]any{"params": map[string]any{"data": map[string]any{}}, "request": map[string]any{"operation": op, "userInfo": map[string]any{"username": user}}, "object": nil, "oldObject": nil}
		data := in["params"].(map[string]any)["data"].(map[string]any)
		for k, v := range params {
			data[k] = v
		}
		data["controller"] = ctl // from verify-policy
		if object != nil {
			in["object"] = asMap(t, object)
		}
		if old != nil {
			in["oldObject"] = asMap(t, old)
		}
		got := refusedBy(t, policies[policy], in)
		if want == "" && len(got) != 0 {
			t.Errorf("%s is refused: %v", name, got)
		}
		if want != "" && !slices.Contains(got, want) {
			t.Errorf("%s: refused by %v, want %q", name, got, want)
		}
		if len(got) == 1 {
			tripped[got[0]] = true
		}
	}
	for _, c := range []struct {
		name, op, user string
		pod            func() *corev1.Pod
		edit           func(*corev1.Pod)
		want           string
	}{
		{"the controller", "CREATE", sets, controller, nil, ""},
		{"a label on the running controller", "UPDATE", "admin", controller, func(p *corev1.Pod) { p.Labels = map[string]string{"a": "b"} }, ""},
		{"a Pod without a key", "CREATE", "admin", reader, nil, ""},
		{"the controller's Pod, made by hand", "CREATE", "admin", controller, nil, onlyCtl},
		{"the same by the controller itself", "CREATE", ctl, controller, nil, onlyCtl},
		{"the signing key in another Pod", "CREATE", sets, reader, func(p *corev1.Pod) { p.Spec.Volumes[1] = secretVolume("k", params["signingKey"]) }, account},
		{"the App key in another Pod", "CREATE", sets, reader, func(p *corev1.Pod) { p.Spec.Volumes[1] = secretVolume("k", params["appKey"]) }, account},
		{"another account", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.ServiceAccountName = "default" }, account},
		{"another image", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.Containers[0].Image = "registry.example/verify/other@sha256:1" }, image},
		{"the image changed later", "UPDATE", "admin", controller, func(p *corev1.Pod) { p.Spec.Containers[0].Image = "other" }, image},
		{"a second container", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.Containers = append(p.Spec.Containers, p.Spec.Containers[0]) }, image},
		{"an init container", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.InitContainers = p.Spec.Containers }, image},
		{"a debug container", "UPDATE", "admin", controller, func(p *corev1.Pod) { p.Spec.EphemeralContainers = make([]corev1.EphemeralContainer, 1) }, image},
		{"another program of the image", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.Containers[0].Command = []string{"git", "hash-object"} }, command},
		{"the image's default program", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.Containers[0].Command = nil }, command},
		{"a hook", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.Containers[0].Lifecycle = &corev1.Lifecycle{} }, command},
		{"a writable mount", "CREATE", sets, controller, func(p *corev1.Pod) { p.Spec.Containers[0].VolumeMounts[1].ReadOnly = false }, readOnly},
		{"a projected key", "CREATE", sets, reader, func(p *corev1.Pod) {
			p.Spec.Volumes[1] = corev1.Volume{Name: "k", VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
				{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{}}, {Secret: &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{Name: params["appKey"]}}}}}}}
		}, asFile},
		{"a key for a storage driver", "CREATE", sets, reader, func(p *corev1.Pod) {
			p.Spec.Volumes[1] = corev1.Volume{Name: "k", VolumeSource: corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{NodePublishSecretRef: &corev1.LocalObjectReference{Name: params["appKey"]}}}}
		}, asFile},
		{"a key as pull secret", "CREATE", sets, reader, func(p *corev1.Pod) { p.Spec.ImagePullSecrets = []corev1.LocalObjectReference{{Name: params["appKey"]}} }, asFile},
		{"a key in the environment", "CREATE", sets, reader, func(p *corev1.Pod) { p.Spec.Containers[0].Env = secretEnv }, asFile},
		{"a whole key Secret in the environment", "CREATE", sets, reader, func(p *corev1.Pod) { p.Spec.Containers[0].EnvFrom = secretEnvFrom }, asFile},
		{"the same in an init container", "CREATE", sets, reader, func(p *corev1.Pod) { p.Spec.InitContainers = []corev1.Container{{Name: "i", Env: secretEnv}} }, asFile},
		{"a key in a debug container", "UPDATE", "admin", reader, func(p *corev1.Pod) {
			p.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{Name: "d", Env: secretEnv}}}
		}, asFile},
		{"a whole key Secret in a debug container", "UPDATE", "admin", reader, func(p *corev1.Pod) {
			p.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{Name: "d", EnvFrom: secretEnvFrom}}}
		}, asFile},
	} {
		p := c.pod()
		var old any
		if c.op == "UPDATE" {
			old = c.pod()
		}
		if c.edit != nil {
			c.edit(p)
		}
		check(c.name, "verify-keys", c.op, c.user, p, old, c.want)
	}

	for _, c := range []struct {
		name string
		pod  func() *corev1.Pod
		edit func(*corev1.Pod)
		want string
	}{
		{"a staging Pod", stage, nil, ""},
		{"a witness Pod", witness, nil, ""},
		{"another try's token", stage, func(p *corev1.Pod) { p.OwnerReferences[0].Name = "vr-x-2-stage" }, ownToken},
		{"any other Secret", stage, func(p *corev1.Pod) { p.Spec.Volumes = append(p.Spec.Volumes, secretVolume("x", "pull")) }, ownToken},
		{"another Secret under the token's name", stage, func(p *corev1.Pod) { p.Spec.Volumes[2] = secretVolume("source-credential", "pull") }, ownToken},
		{"the token in the witness", witness, func(p *corev1.Pod) {
			p.Spec.Volumes = append(p.Spec.Volumes, secretVolume("source-credential", tokenName))
		}, ownToken},
		{"the token in cache", stage, func(p *corev1.Pod) {
			p.Spec.Containers[0].VolumeMounts = append(p.Spec.Containers[0].VolumeMounts, corev1.VolumeMount{Name: "source-credential"})
		}, source},
		{"the token in a second init container", stage, func(p *corev1.Pod) {
			p.Spec.InitContainers = append(p.Spec.InitContainers, corev1.Container{Name: "x", VolumeMounts: []corev1.VolumeMount{{Name: "source-credential"}}})
		}, source},
	} {
		p := c.pod()
		if c.edit != nil {
			c.edit(p)
		}
		check(c.name, "verify-source-tokens", "CREATE", jobs, p, nil, c.want)
	}

	const (
		forge = "only the verify controller may make a source token, and nobody edits one"
		wide  = "the verify controller may create and delete source tokens only"
	)
	tok, pull := g.r.Config.tokenSecret(run, map[string]string{"r": "t"}), &corev1.Secret{Type: corev1.SecretTypeDockerConfigJson}
	check("the controller's token", "verify-source-secrets", "CREATE", ctl, tok, nil, "")
	check("the controller drops it", "verify-source-secrets", "DELETE", ctl, nil, tok, "")
	check("the cluster collects it", "verify-source-secrets", "DELETE", "gc", nil, tok, "")
	check("an admin's pull secret", "verify-source-secrets", "CREATE", "admin", pull, nil, "")
	check("a forged token", "verify-source-secrets", "CREATE", "admin", tok, nil, forge)
	check("an edited token", "verify-source-secrets", "UPDATE", ctl, tok, tok, forge)
	check("another Secret made by the controller", "verify-source-secrets", "CREATE", ctl, pull, nil, wide)
	check("the pull secret deleted by the controller", "verify-source-secrets", "DELETE", ctl, nil, pull, wide)

	// A rule that no request here trips by itself is a rule nobody tested.
	for name, p := range policies {
		for _, v := range p.Spec.Validations {
			if !tripped[v.Message] {
				t.Errorf("%s: no request is refused by %q alone", name, v.Message)
			}
		}
	}
}

// The Deployment that ships has to pass the policy that ships.
func TestShippedControllerPassesTheKeyPolicy(t *testing.T) {
	policies, params := keyPolicies(t)
	raw, err := os.ReadFile("../deploy/tenant/controller.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for doc := range strings.SplitSeq(string(raw), "\n---\n") {
		var d struct {
			Kind string
			Spec struct{ Template map[string]any }
		}
		if err := yaml.Unmarshal([]byte(doc), &d); err != nil || d.Kind != "Deployment" {
			continue
		}
		data := map[string]any{}
		for k, v := range params {
			data[k] = v
		}
		in := map[string]any{"object": d.Spec.Template, "oldObject": nil, "params": map[string]any{"data": data},
			"request": map[string]any{"operation": "CREATE", "userInfo": map[string]any{"username": params["replicaSetController"]}}}
		if got := refusedBy(t, policies["verify-keys"], in); len(got) != 0 {
			t.Errorf("refused: %v", got)
		}
		return
	}
	t.Fatal("no Deployment found")
}
