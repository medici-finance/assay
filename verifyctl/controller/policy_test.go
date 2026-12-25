package controller

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/cel-go/cel"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/yaml"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/deploy"
)

type obj = map[string]any

func toMap(t *testing.T, v any) obj {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	m := obj{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// at walks to a field, taking the first item of every list on the way.
func at(o obj, path ...string) obj {
	for _, p := range path {
		switch v := o[p].(type) {
		case obj:
			o = v
		case []any:
			o = v[0].(obj)
		}
	}
	return o
}

func policies(t *testing.T) (map[string]admissionv1.ValidatingAdmissionPolicy, map[string]admissionv1.ValidatingAdmissionPolicyBinding) {
	t.Helper()
	f, err := deploy.Admin.Open("admin/admission-policies.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ps, bs := map[string]admissionv1.ValidatingAdmissionPolicy{}, map[string]admissionv1.ValidatingAdmissionPolicyBinding{}
	for d := yaml.NewYAMLOrJSONDecoder(f, 4096); ; {
		var raw json.RawMessage
		if err := d.Decode(&raw); err == io.EOF {
			return ps, bs
		} else if err != nil {
			t.Fatal(err)
		}
		if len(raw) == 0 { // only comments
			continue
		}
		var p admissionv1.ValidatingAdmissionPolicy
		var b admissionv1.ValidatingAdmissionPolicyBinding
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		if p.Kind == "ValidatingAdmissionPolicyBinding" {
			if err := json.Unmarshal(raw, &b); err != nil {
				t.Fatal(err)
			}
			bs[b.Name] = b
		} else if p.Kind != "" {
			ps[p.Name] = p
		}
	}
}

// refusals evaluates a policy the way the API server does and returns the message of
// every rule that refuses. An expression that errors refuses too: the policies fail closed.
func refusals(t *testing.T, p admissionv1.ValidatingAdmissionPolicy, in map[string]any) (out []string) {
	t.Helper()
	env, err := cel.NewEnv(cel.Variable("object", cel.DynType), cel.Variable("oldObject", cel.DynType), cel.Variable("request", cel.DynType),
		cel.Variable("params", cel.DynType), cel.Variable("variables", cel.DynType))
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
	vars := obj{}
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

// Every rule must let the controller's own objects through, and must be the one that
// refuses at least one bad request here. A rule nobody trips is a rule nobody tested.
func TestAdmissionPolicies(t *testing.T) {
	const (
		ctl     = "system:serviceaccount:verify-control:verifyctl"
		jobs    = "system:serviceaccount:kube-system:job-controller"
		sets    = "system:serviceaccount:kube-system:replicaset-controller"
		admin   = "kubernetes-admin"
		pinned  = "@sha256:1111111111111111111111111111111111111111111111111111111111111111"
		ownImg  = "registry.test/verifyctl" + pinned
		runnerI = "registry.test/runner" + pinned
	)
	ps, bs := policies(t)
	g := newRig(t)
	run := newRun(t, credit.Postmerge, nil)
	run.Status.Try, run.Status.StagedDigest = 1, "sha256:staged"
	pod := func(j *batchv1.Job) func() obj {
		return func() obj {
			p := corev1.Pod{ObjectMeta: *j.Spec.Template.ObjectMeta.DeepCopy(), Spec: j.Spec.Template.Spec}
			p.OwnerReferences = []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: j.Name, UID: "u", Controller: new(true)}}
			return toMap(t, p)
		}
	}
	stageJob, witnessJob := g.r.Config.stageJob(run), g.r.Config.witnessJob(run)
	job := func() obj { return toMap(t, stageJob) }
	stage, witness := pod(stageJob), pod(witnessJob)
	// The fullest check there is: fixtures and a command to compare with.
	full := newRun(t, credit.Postmerge, func(s *v1alpha1.VerifyRunSpec) {
		c := &s.Check
		c.Fixtures = []v1alpha1.Fixture{{Name: "f", Ref: "git:docs/f"}}
		c.Expect.Output = &v1alpha1.OutputMatch{CompareTo: &v1alpha1.CompareTo{Argv: []string{"true"}}}
	})
	full.Status.Try, full.Status.StagedDigest = 1, "sha256:staged"
	fullStage, fullWitness, compare := pod(g.r.Config.stageJob(full)), pod(g.r.Config.witnessJob(full)), pod(g.r.Config.compareJob(full))
	claim := func() obj { return toMap(t, g.r.Config.pvc(run)) }
	runObj := func() obj { return toMap(t, run) }
	controller := func() obj {
		return obj{"spec": obj{"serviceAccountName": "verifyctl", "containers": []any{obj{"name": "verifyctl", "image": ownImg}},
			"volumes": []any{obj{"name": "k", "secret": obj{"secretName": "verifyctl-signing-key"}}, obj{"name": "r", "persistentVolumeClaim": obj{"claimName": "verify-records"}}}}}
	}
	reader := func() obj {
		return obj{"spec": obj{"serviceAccountName": "default", "containers": []any{obj{"name": "r", "image": runnerI}},
			"volumes": []any{obj{"name": "r", "persistentVolumeClaim": obj{"claimName": "verify-records", "readOnly": true}}}}}
	}
	namespace := func() obj {
		return obj{"metadata": obj{"labels": obj{"pod-security.kubernetes.io/enforce": "restricted"}}}
	}
	reported := func() obj {
		return obj{"status": obj{"containerStatuses": []any{obj{"name": "witness", "exitCode": 1}}, "initContainerStatuses": []any{obj{"name": "seed"}}}}
	}
	none := func() obj { return nil }

	const onlyForge = "a Pod with a key talks to this site's forge only"
	args := func(l ...any) func(o, _ obj) { return func(o, _ obj) { at(o, "spec", "containers")["args"] = l } }
	mount := func(p string) func(o, _ obj) {
		return func(o, _ obj) { at(o, "spec", "containers")["volumeMounts"] = []any{obj{"mountPath": p}} }
	}

	tripped := map[string]bool{}
	for _, c := range []struct {
		name, policy, op, user string
		base                   func() obj
		edit                   func(o, r obj) // o is the object; r is the request
		refuse                 string         // empty: admitted
	}{
		{"the controller's Job", "verify-jobs", "CREATE", ctl, job, nil, ""},
		{"an admin's Job", "verify-jobs", "CREATE", admin, job, nil, "only the verify controller may create Jobs here"},
		{"a longer deadline", "verify-jobs", "UPDATE", ctl, job, func(o, _ obj) { at(o, "spec")["activeDeadlineSeconds"] = 9e9 }, "a verify Job's spec and labels are fixed at creation"},
		{"a misnamed Job", "verify-jobs", "CREATE", ctl, job, func(o, _ obj) { at(o, "metadata")["name"] = "other" }, "a verify Job is named after the run it is labelled with"},

		{"a staging Pod", "verify-pods", "CREATE", jobs, stage, nil, ""},
		{"a witness Pod", "verify-pods", "CREATE", jobs, witness, nil, ""},
		{"a staging Pod with fixtures", "verify-pods", "CREATE", jobs, fullStage, nil, ""},
		{"a witness Pod with fixtures", "verify-pods", "CREATE", jobs, fullWitness, nil, ""},
		{"a compare Pod", "verify-pods", "CREATE", jobs, compare, nil, ""},
		{"a direct Pod", "verify-pods", "CREATE", ctl, witness, nil, "only the cluster's Job controller may create Pods here"},
		{"an orphan Pod", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "metadata")["ownerReferences"] = []any{} }, "a Pod must be owned by one verify Job"},
		{"a Pod of another run", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "metadata", "labels")[labelRun] = "vr-other" }, "a Pod carries its run's labels"},
		{"a swapped image", "verify-pods", "UPDATE", jobs, witness, func(o, _ obj) { at(o, "spec", "containers")["image"] = "registry.test/x" + pinned }, "a Pod's labels and images are fixed at creation"},
		{"a tagged image", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "spec", "containers")["image"] = "registry.test/runner:v1" }, "images must come from the allowed registry and be pinned by digest"},
		{"a foreign image", "verify-pods", "CREATE", jobs, stage, func(o, _ obj) { at(o, "spec", "initContainers")["image"] = "docker.io/runner" + pinned }, "images must come from the allowed registry and be pinned by digest"},
		{"a mounted token", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "spec")["automountServiceAccountToken"] = true }, "no verify Pod gets a service-account token"},
		{"a staging Pod posing as another account", "verify-pods", "CREATE", jobs, stage, func(o, _ obj) { at(o, "spec")["serviceAccountName"] = "default" }, "a Pod has the containers and the identity of its component"},
		{"a check in a staging Pod", "verify-pods", "CREATE", jobs, stage, func(o, _ obj) {
			s := at(o, "spec")
			s["containers"] = append(s["containers"].([]any), obj{"name": "witness", "image": runnerI, "command": []any{"sh"}})
		}, "a Pod has the containers and the identity of its component"},
		{"a witness that skips the probe", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "spec", "initContainers")["command"] = []any{"true"} }, "every container but the witness runs the helper in the mode it is named after"},
		{"a helper in another mode", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) {
			at(o, "spec", "initContainers")["command"] = []any{"/usr/local/bin/verifypod", "cache"}
		}, "every container but the witness runs the helper in the mode it is named after"},
		{"a staging Pod with another Secret", "verify-pods", "CREATE", jobs, stage, func(o, _ obj) {
			s := at(o, "spec")
			s["volumes"] = append(s["volumes"].([]any), obj{"name": "x", "secret": obj{"secretName": "any"}})
		}, "a staging Pod mounts only its volume, scratch space and the source credential"},
		{"another run's volume", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "spec", "volumes", "persistentVolumeClaim")["claimName"] = "vr-other-1" }, "a Pod mounts only the claim made for its own try"},
		{"a witness that can write to staging", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { delete(at(o, "spec", "volumes", "persistentVolumeClaim"), "readOnly") }, "a witness Pod mounts its staging volume read-only"},
		{"a witness with a Secret", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) {
			s := at(o, "spec")
			s["volumes"] = append(s["volumes"].([]any), obj{"name": "source-credential", "secret": obj{"secretName": "any"}})
		}, "a witness Pod mounts only its staging volume and scratch space"},
		{"a Secret in the environment", "verify-pods", "CREATE", jobs, stage, func(o, _ obj) { at(o, "spec", "containers")["envFrom"] = []any{obj{}} }, "no verify Pod reads a Secret or ConfigMap into its environment"},
		{"a witness with DNS", "verify-pods", "CREATE", jobs, witness, func(o, _ obj) { at(o, "spec")["dnsPolicy"] = "ClusterFirst" }, "a witness Pod has no DNS"},
		{"the credential in the cache container", "verify-pods", "CREATE", jobs, stage, func(o, _ obj) {
			c := at(o, "spec", "containers")
			c["volumeMounts"] = append(c["volumeMounts"].([]any), obj{"name": "source-credential"})
		}, "only the source container may mount the source credential"},

		{"exec into a check", "verify-pod-access", "CONNECT", admin, none, nil, "verify Pods cannot be entered or changed"},

		{"the kubelet's report", "verify-pod-status", "UPDATE", "system:node:n1", reported, func(o, r obj) {
			at(o, "status", "containerStatuses")["exitCode"] = 0
			at(r, "userInfo")["groups"] = []any{"system:nodes"}
		}, ""},
		{"a condition from elsewhere", "verify-pod-status", "UPDATE", admin, reported, func(o, _ obj) { at(o, "status")["phase"] = "Failed" }, ""},
		{"a forged exit code", "verify-pod-status", "UPDATE", admin, reported, func(o, _ obj) { at(o, "status", "containerStatuses")["exitCode"] = 0 }, "only a kubelet may report what a container did"},
		{"a forged seed result", "verify-pod-status", "UPDATE", admin, reported, func(o, _ obj) { delete(at(o, "status"), "initContainerStatuses") }, "only a kubelet may report what a container did"},

		{"the controller's claim", "verify-volumes", "CREATE", ctl, claim, nil, ""},
		{"a claim made early", "verify-volumes", "CREATE", admin, claim, nil, "only the verify controller may create volume claims here"},
		{"a claim with content", "verify-volumes", "CREATE", ctl, claim, func(o, _ obj) { at(o, "spec")["volumeName"] = "pv" }, "a volume claim starts empty"},

		{"the controller's run", "verify-runs", "CREATE", ctl, runObj, nil, ""},
		{"an admin's run", "verify-runs", "CREATE", admin, runObj, nil, "only the verify controller may create runs or write their status"},
		{"a forged status", "verify-runs", "UPDATE", admin, runObj, func(_, r obj) { r["subResource"] = "status" }, "only the verify controller may create runs or write their status"},
		{"a changed spec", "verify-runs", "UPDATE", ctl, runObj, func(o, _ obj) { at(o, "spec")["attempt"] = 7 }, "a run's spec is immutable"},

		{"the controller", "verify-control-pods", "CREATE", sets, controller, nil, ""},
		{"the controller's Pod made by hand", "verify-control-pods", "CREATE", admin, controller, nil, "only the controller's Deployment may run as the controller"},
		{"an update to the controller's Pod", "verify-control-pods", "UPDATE", jobs, controller, nil, ""},
		{"a reader of the records", "verify-control-pods", "CREATE", admin, reader, nil, ""},
		{"a Pod that takes the controller's token", "verify-control-pods", "CREATE", admin, reader, func(o, _ obj) { at(o, "spec")["serviceAccountName"] = "verifyctl" }, "only the controller's Deployment may run as the controller"},
		{"a Pod that mounts the signing key", "verify-control-pods", "CREATE", admin, reader, func(o, _ obj) {
			at(o, "spec")["volumes"] = []any{obj{"name": "k", "secret": obj{"secretName": "verifyctl-signing-key"}}}
		}, "only the controller's Deployment may mount a Secret or write to a volume here"},
		{"a foreign image in a Deployment", "verify-control-pods", "CREATE", sets, controller, func(o, _ obj) { at(o, "spec", "containers")["image"] = "docker.io/x" + pinned }, "only the controller's Deployment may mount a Secret or write to a volume here"},
		{"another program in the controller's image", "verify-control-pods", "CREATE", sets, controller, func(o, _ obj) {
			at(o, "spec", "containers")["command"] = []any{"git", "hash-object", "/run/signing-key/key.pem"}
		}, "only the controller's Deployment may mount a Secret or write to a volume here"},
		{"a Pod that writes to the records", "verify-control-pods", "CREATE", admin, reader, func(o, _ obj) { delete(at(o, "spec", "volumes", "persistentVolumeClaim"), "readOnly") }, "only the controller's Deployment may mount a Secret or write to a volume here"},
		{"this site's forge", "verify-control-pods", "CREATE", sets, controller, func(o, _ obj) {
			c := at(o, "spec", "containers")
			c["command"], c["args"] = []any{"/usr/local/bin/verifyctl", "controller"}, []any{"-github-api=https://api.github.com", "-records-base-url=https://github.com", "-source-base-url=https://github.com", "-namespace=x"}
			c["env"] = []any{obj{"name": "GODEBUG", "value": "multipathtcp=0"}}
			c["volumeMounts"] = []any{obj{"mountPath": "/run/signing-key"}, obj{"mountPath": "/records"}, obj{"mountPath": "/var/run/secrets/kubernetes.io/serviceaccount"}}
		}, ""},
		{"another API", "verify-control-pods", "CREATE", sets, controller, args("-github-api=https://api.github.com.example"), onlyForge},
		{"another API in two words", "verify-control-pods", "CREATE", sets, controller, args("--github-api", "https://x.example"), onlyForge},
		{"another records host", "verify-control-pods", "CREATE", sets, controller, args("--records-base-url=https://x.example"), onlyForge},
		{"another source host", "verify-control-pods", "CREATE", sets, controller, args("-source-base-url=https://x.example"), onlyForge},
		{"another API in the command", "verify-control-pods", "CREATE", sets, controller, func(o, _ obj) {
			at(o, "spec", "containers")["command"] = []any{"/usr/local/bin/verifyctl", "controller", "-github-api=https://x.example"}
		}, onlyForge},
		{"an argument from a variable", "verify-control-pods", "CREATE", sets, controller, args("$(GODEBUG)"), onlyForge},
		{"a proxy", "verify-control-pods", "CREATE", sets, controller, func(o, _ obj) {
			at(o, "spec", "containers")["env"] = []any{obj{"name": "HTTPS_PROXY", "value": "http://x.example"}}
		}, "a Pod with a key takes no environment but GODEBUG"},
		{"variables from a ConfigMap", "verify-control-pods", "CREATE", sets, controller, func(o, _ obj) {
			at(o, "spec", "containers")["envFrom"] = []any{obj{"configMapRef": obj{"name": "x"}}}
		}, "a Pod with a key takes no environment but GODEBUG"},
		{"other trusted certificates", "verify-control-pods", "CREATE", sets, controller, mount("/etc/ssl/certs"), "a Pod with a key hides none of its image's files"},
		{"other trusted certificates by a detour", "verify-control-pods", "CREATE", sets, controller, mount("/run/../etc/ssl/certs"), "a Pod with a key hides none of its image's files"},
		{"the signing key as a variable", "verify-control-pods", "CREATE", admin, reader, func(o, _ obj) {
			at(o, "spec", "containers")["env"] = []any{obj{"name": "K", "valueFrom": obj{"secretKeyRef": obj{"name": "verifyctl-signing-key"}}}}
		}, "no Pod here reads a Secret into its environment"},

		{"exec into a reader", "verify-control-access", "CONNECT", admin, none, func(_, r obj) { r["name"] = "reader" }, ""},
		{"exec into the controller", "verify-control-access", "CONNECT", admin, none, func(_, r obj) { r["name"] = "verifyctl-abc" }, "the controller's Pod cannot be entered or changed"},

		{"a restricted namespace", "verify-namespaces", "UPDATE", admin, namespace, nil, ""},
		{"a relaxed namespace", "verify-namespaces", "UPDATE", admin, namespace, func(o, _ obj) { at(o, "metadata", "labels")["pod-security.kubernetes.io/enforce"] = "privileged" }, "this namespace must enforce the restricted Pod setting"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, ok := ps[c.policy]
			if !ok {
				t.Fatalf("no policy %s", c.policy)
			}
			o := c.base()
			req := obj{"operation": c.op, "namespace": "verify-control", "name": "x", "userInfo": obj{"username": c.user}}
			if c.edit != nil {
				c.edit(o, req)
			}
			got := refusals(t, p, map[string]any{"object": o, "oldObject": c.base(), "request": req, "params": obj{"data": obj{
				"controller": ctl, "jobController": jobs, "replicaSetController": sets, "imagePrefix": "registry.test/runner@sha256:", "controllerImagePrefix": "registry.test/verifyctl@sha256:",
				"forge": "https://github.com", "forgeAPI": "https://api.github.com"}}})
			if c.refuse == "" && len(got) > 0 {
				t.Errorf("refused: %q", got)
			}
			if c.refuse != "" && !slices.Contains(got, c.refuse) {
				t.Errorf("got %q, want %q", got, c.refuse)
			}
			tripped[c.policy+": "+c.refuse] = true
		})
	}

	for _, name := range slices.Sorted(maps.Keys(ps)) {
		p, b := ps[name], bs[name]
		for _, v := range p.Spec.Validations {
			if !tripped[name+": "+v.Message] {
				t.Errorf("no case trips %s: %s", name, v.Message)
			}
		}
		if p.Spec.FailurePolicy == nil || *p.Spec.FailurePolicy != admissionv1.Fail {
			t.Errorf("%s does not fail closed", name)
		}
		if b.Spec.PolicyName != name || !slices.Equal(b.Spec.ValidationActions, []admissionv1.ValidationAction{admissionv1.Deny}) ||
			b.Spec.ParamRef == nil || *b.Spec.ParamRef.ParameterNotFoundAction != admissionv1.DenyAction || strings.TrimSpace(b.Spec.ParamRef.Name) == "" {
			t.Errorf("%s has no binding that denies", name)
		}
	}
}
