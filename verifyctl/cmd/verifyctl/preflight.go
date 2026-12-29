package main

import (
	"context"
	"flag"
	"os"
	"time"

	"k8s.io/client-go/kubernetes"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/medici-finance/assay/verifyctl/preflight"
)

// runPreflight is for an admin's own kubeconfig, before the controller is switched on.
func runPreflight(args []string) error {
	var c preflight.Cluster
	fl := flag.NewFlagSet("preflight", flag.ExitOnError)
	fl.StringVar(&c.Control, "namespace", "verify-control", "namespace of the controller")
	fl.StringVar(&c.Deployment, "deployment", "verifyctl", "the controller's Deployment")
	fl.StringVar(&c.Probe, "probe-namespace", "verify-probe", "namespace deploy/probe was applied to")
	timeout := fl.Duration("timeout", 2*time.Minute, "give up after this long")
	_ = fl.Parse(args)
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	if c.Client, err = client.New(cfg, client.Options{Scheme: scheme()}); err != nil {
		return err
	}
	set, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	c.Version, c.Now = set.Discovery().ServerVersion, time.Now
	c.Kubelet = func(ctx context.Context, node string) ([]byte, error) {
		return set.CoreV1().RESTClient().Get().Resource("nodes").Name(node).SubResource("proxy").Suffix("configz").DoRaw(ctx)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	os.Exit(preflight.Print(os.Stdout, preflight.Run(ctx, c)))
	return nil
}
