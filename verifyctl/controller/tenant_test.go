package controller

import (
	"bytes"
	"os"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	netv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
)

// tenant finds one object in a manifest of the tenant layer.
func tenant[T any](t *testing.T, file, kind, name string) T {
	t.Helper()
	raw, err := os.ReadFile("../deploy/tenant/" + file)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range bytes.Split(raw, []byte("\n---\n")) {
		var m struct {
			Kind     string
			Metadata struct{ Name string }
		}
		var out T
		if err := yaml.Unmarshal(doc, &m); err != nil {
			t.Fatal(err)
		}
		if m.Kind == kind && m.Metadata.Name == name {
			if err := yaml.UnmarshalStrict(doc, &out); err != nil {
				t.Fatal(err)
			}
			return out
		}
	}
	t.Fatalf("%s has no %s %s", file, kind, name)
	panic("unreachable")
}

// A bound that is missing lets a check fill the node; one that is too tight kills every run.
func TestTenantLimitsFitThePods(t *testing.T) {
	limits := tenant[corev1.LimitRange](t, "limits.yaml", "LimitRange", "verify-checks").Spec.Limits[0]
	quota := tenant[corev1.ResourceQuota](t, "limits.yaml", "ResourceQuota", "verify-checks").Spec.Hard
	for _, r := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory, corev1.ResourceEphemeralStorage} {
		if limits.Max[r] == (resource.Quantity{}) || limits.Default[r] == (resource.Quantity{}) {
			t.Errorf("a container has no bound on %s", r)
		}
	}
	for name, most := range check.MaxResources {
		if q := limits.Max[corev1.ResourceName(name)]; most.Cmp(q) != 0 {
			t.Errorf("a check may ask for %s of %s and a container may have %s", &most, name, &q)
		}
	}
	g := newRig(t)
	run := newRun(t, credit.Postmerge, nil)
	disk := limits.Default[corev1.ResourceEphemeralStorage]
	for _, j := range []*batchv1.Job{g.r.Config.stageJob(run), g.r.Config.witnessJob(run)} {
		p := j.Spec.Template.Spec
		scratch := resource.Quantity{}
		for _, v := range p.Volumes {
			if v.EmptyDir != nil && v.EmptyDir.Medium != corev1.StorageMediumMemory {
				scratch.Add(*v.EmptyDir.SizeLimit)
			}
		}
		if scratch.Cmp(disk) >= 0 {
			t.Errorf("%s: scratch volumes of %s do not fit in %s with a log", j.Name, &scratch, &disk)
		}
		for _, c := range append(p.InitContainers, p.Containers...) {
			for _, r := range []corev1.ResourceName{corev1.ResourceCPU, corev1.ResourceMemory} {
				if most, q := limits.Max[r], c.Resources.Limits[r]; q.Cmp(most) > 0 || c.Resources.Requests.Name(r, resource.DecimalSI).Cmp(most) > 0 {
					t.Errorf("%s/%s asks for more %s than the limit", j.Name, c.Name, r)
				}
			}
		}
		if _, ok := quota[corev1.ResourceRequestsCPU]; !ok {
			t.Error("the checks together have no bound on CPU")
		}
	}

	spec := tenant[appsv1.Deployment](t, "controller.yaml", "Deployment", "verifyctl").Spec
	if spec.Replicas == nil || *spec.Replicas != 0 {
		t.Error("the controller is not delivered switched off")
	}
	c := spec.Template.Spec.Containers[0]
	for _, v := range spec.Template.Spec.Volumes {
		if v.EmptyDir != nil && (v.EmptyDir.SizeLimit == nil || v.EmptyDir.SizeLimit.Cmp(c.Resources.Limits[corev1.ResourceEphemeralStorage]) >= 0) {
			t.Errorf("volume %s does not fit in the controller's disk limit", v.Name)
		}
	}
}

func TestTenantNetworkIsClosed(t *testing.T) {
	deny := tenant[netv1.NetworkPolicy](t, "network.yaml", "NetworkPolicy", "default-deny").Spec
	if len(deny.PodSelector.MatchLabels)+len(deny.PodSelector.MatchExpressions)+len(deny.Egress)+len(deny.Ingress) > 0 || len(deny.PolicyTypes) != 2 {
		t.Error("the checks namespace is not closed by default")
	}
	stage := tenant[netv1.NetworkPolicy](t, "network.yaml", "NetworkPolicy", "stage-egress").Spec
	if stage.PodSelector.MatchLabels[labelComponent] != componentStage {
		t.Error("the staging policy selects other Pods")
	}
	ctl := tenant[netv1.NetworkPolicy](t, "network.yaml", "NetworkPolicy", "controller").Spec
	if len(ctl.PodSelector.MatchLabels)+len(ctl.PodSelector.MatchExpressions)+len(ctl.Ingress) > 0 || len(ctl.PolicyTypes) != 2 {
		t.Error("the controller's namespace is not closed by default")
	}
	for _, e := range append(stage.Egress, ctl.Egress...) {
		if len(e.Ports) == 0 {
			t.Error("an egress rule opens every port")
		}
	}
}
