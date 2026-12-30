package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/yaml"

	"github.com/medici-finance/assay/verifyctl/poll"
	"github.com/medici-finance/assay/verifyctl/publish"
	"github.com/medici-finance/assay/verifyctl/record"
)

func deployment(t *testing.T) corev1.PodSpec {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/tenant/controller.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range bytes.Split(raw, []byte("\n---\n")) {
		var d appsv1.Deployment
		if err := yaml.Unmarshal(doc, &d); err == nil && d.Kind == "Deployment" {
			return d.Spec.Template.Spec
		}
	}
	t.Fatal("no Deployment")
	panic("unreachable")
}

// The probes in the manifest get an answer from a controller that has no App.
func TestProbesAreAnsweredWithoutAnApp(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	mgr, err := ctrl.NewManager(&rest.Config{Host: "http://127.0.0.1:1"}, ctrl.Options{Scheme: scheme(),
		Metrics: metricsserver.Options{BindAddress: "0"}, HealthProbeBindAddress: addr})
	if err != nil {
		t.Fatal(err)
	}
	if err := healthChecks(mgr, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- mgr.Start(ctx) }()
	defer func() { cancel(); <-done }()

	c := deployment(t).Containers[0]
	for name, p := range map[string]*corev1.Probe{"liveness": c.LivenessProbe, "readiness": c.ReadinessProbe} {
		if p == nil || p.HTTPGet == nil {
			t.Errorf("the controller has no %s probe", name)
			continue
		}
		if p.HTTPGet.Port.String() != c.Ports[0].Name || c.Ports[0].ContainerPort != 8081 {
			t.Errorf("the %s probe asks another port than the controller's", name)
		}
		answer := ""
		for range 50 {
			r, err := http.Get("http://" + addr + p.HTTPGet.Path)
			if err == nil {
				answer = fmt.Sprint(r.StatusCode)
				_ = r.Body.Close()
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if answer != "200" {
			t.Errorf("%s %s answers %q", name, p.HTTPGet.Path, answer)
		}
	}
}

// The mirrors are watched, not metered, so the volume needs room above the limit.
func TestMirrorVolumeHasRoomAboveTheLimit(t *testing.T) {
	for _, v := range deployment(t).Volumes {
		if v.Name == "mirror" && v.EmptyDir.SizeLimit.Value() < 2*poll.MirrorLimit {
			t.Errorf("the volume holds %s", v.EmptyDir.SizeLimit)
		}
	}
}

func TestRecordsWaitForThePublisher(t *testing.T) {
	load := func() ([]record.Statement, error) { return []record.Statement{{}}, nil }
	if got, err := compared(nil, load)(); err != nil || len(got) != 1 {
		t.Errorf("without a records repository: %v", err)
	}
	if got, err := compared(&publish.Publisher{}, load)(); err == nil || got != nil {
		t.Error("records were used before they were compared with the repository")
	}
}
