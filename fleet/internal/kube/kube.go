// Package kube is the handful of Kubernetes calls the controller makes: create, list and delete worker pods.
package kube

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/medici-finance/assay/fleet/internal/bodycap"
	"github.com/medici-finance/assay/fleet/internal/redact"
)

// Pod is what the controller needs to know about a worker pod.
type Pod struct {
	Name    string
	Phase   string // Pending, Running, Succeeded, Failed, Unknown
	Created time.Time
	Leaving bool // deletion has been asked for
	Ready   bool // node reports the container running
	Reason  string
	Exit    int // exit code of a container that has ended
}

// Pods is the interface the controller uses, so tests can replace the cluster.
type Pods interface {
	Create(ctx context.Context, spec PodSpec) error // creating one that exists succeeds
	List(ctx context.Context) ([]Pod, error)
	Delete(ctx context.Context, name string) error // deleting one that is gone succeeds
	DeleteAll(ctx context.Context) error
}

// PodSpec describes one worker.
type PodSpec struct {
	Name, Image, CPU, Memory string
	MemoryLimit, Disk        string
	CPULimit, RuntimeClass   string            // "": not set
	NodeSelector             map[string]string // nil: any node
	Env                      map[string]string
	Labels                   map[string]string
	LimitSecs                int
	MemoryDir                string // a directory that is kept in memory only; "": none
}

// Client talks to the API server the pod runs in.
type Client struct {
	base, ns, tokenFile string
	http                *http.Client
}

const label = "app.kubernetes.io/managed-by=assay-fleet"

// InCluster uses the pod's own service account and manages pods in namespace ns.
func InCluster(ns string) (*Client, error) {
	return fromAccount("/var/run/secrets/kubernetes.io/serviceaccount/", ns)
}

// fromAccount reads the service account's files in dir. It trusts the cluster's own CA and no other.
func fromAccount(dir, ns string) (*Client, error) {
	ca, err := os.ReadFile(dir + "ca.crt")
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("cluster CA is unreadable")
	}
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return &Client{base: "https://" + host + ":" + port, ns: ns, tokenFile: dir + "token",
		http: &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}, MaxIdleConnsPerHost: 8}}}, nil
}

func (c *Client) do(ctx context.Context, method, path string, q url.Values, body, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	u := c.base + "/api/v1/namespaces/" + c.ns + "/pods" + path
	if q != nil {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return 0, err
	}
	tok, err := os.ReadFile(c.tokenFile) // re-read: the cluster rotates it
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := bodycap.ReadForgeBodyUpTo(resp.Body, "answer", 64<<20)
	switch {
	case resp.StatusCode >= 300: // a definite refusal, readable or not
		return resp.StatusCode, fmt.Errorf("kubernetes %s pods%s: %s: %.2000s", method, path, resp.Status, redact.Bytes(b)) // it may repeat the pod, with its token
	case out == nil: // the status is the answer
		return resp.StatusCode, nil
	case err != nil:
		return resp.StatusCode, fmt.Errorf("kubernetes %s pods%s: %w", method, path, err)
	}
	return resp.StatusCode, json.Unmarshal(b, out)
}

type m = map[string]any

// Create starts one worker pod: no service-account token, no privileges, never restarted in place.
func (c *Client) Create(ctx context.Context, s PodSpec) error {
	env := []m{{"name": "GODEBUG", "value": "multipathtcp=0"}} // also when the worker image does not set it
	for k, v := range s.Env {
		env = append(env, m{"name": k, "value": v})
	}
	labels := m{"app.kubernetes.io/managed-by": "assay-fleet", "app.kubernetes.io/name": "fleet-worker"}
	for k, v := range s.Labels {
		labels[k] = v
	}
	pod := m{"apiVersion": "v1", "kind": "Pod",
		"metadata": m{"name": s.Name, "labels": labels},
		"spec": m{
			"restartPolicy": "Never", "serviceAccountName": "worker", "automountServiceAccountToken": false, "enableServiceLinks": false,
			// Workers reach the controller by address and nothing else by name: a lookup could carry data out.
			"dnsPolicy": "None", "dnsConfig": m{"nameservers": []string{"127.0.0.1"}},
			"terminationGracePeriodSeconds": 1, "activeDeadlineSeconds": s.LimitSecs,
			"securityContext": m{"runAsNonRoot": true, "runAsUser": 65532, "runAsGroup": 65532, "fsGroup": 65532, "seccompProfile": m{"type": "RuntimeDefault"}},
			// A dead node must not hold its jobs for the default five minutes.
			"tolerations": []m{
				{"key": "node.kubernetes.io/not-ready", "operator": "Exists", "effect": "NoExecute", "tolerationSeconds": 20},
				{"key": "node.kubernetes.io/unreachable", "operator": "Exists", "effect": "NoExecute", "tolerationSeconds": 20}},
			"containers": []m{{
				"name": "worker", "image": s.Image, "imagePullPolicy": "IfNotPresent", "args": []string{"worker"}, "env": env,
				"resources":       m{"requests": m{"cpu": s.CPU, "memory": s.Memory}, "limits": m{"memory": s.MemoryLimit, "ephemeral-storage": s.Disk}},
				"securityContext": m{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": m{"drop": []string{"ALL"}}},
				"volumeMounts":    []m{{"name": "work", "mountPath": "/work"}, {"name": "tmp", "mountPath": "/tmp"}},
			}},
			"volumes": []m{{"name": "work", "emptyDir": m{"sizeLimit": s.Disk}}, {"name": "tmp", "emptyDir": m{"sizeLimit": s.Disk}}},
		}}
	spec := pod["spec"].(m)
	if s.MemoryDir != "" {
		one := spec["containers"].([]m)[0]
		one["volumeMounts"] = append(one["volumeMounts"].([]m), m{"name": "memory", "mountPath": s.MemoryDir})
		spec["volumes"] = append(spec["volumes"].([]m), m{"name": "memory", "emptyDir": m{"medium": "Memory", "sizeLimit": "256Mi"}})
	}
	if s.RuntimeClass != "" {
		spec["runtimeClassName"] = s.RuntimeClass
	}
	if len(s.NodeSelector) > 0 {
		spec["nodeSelector"] = s.NodeSelector
	}
	if s.CPULimit != "" {
		spec["containers"].([]m)[0]["resources"].(m)["limits"].(m)["cpu"] = s.CPULimit
	}
	code, err := c.do(ctx, "POST", "", nil, pod, nil)
	if code == http.StatusConflict && strings.Contains(err.Error(), "AlreadyExists") {
		return nil
	}
	return err
}

// List returns every worker pod.
func (c *Client) List(ctx context.Context) ([]Pod, error) {
	var l struct {
		Items []struct {
			Metadata struct {
				Name              string
				CreationTimestamp time.Time
				DeletionTimestamp *time.Time
			}
			Status struct {
				Phase, Reason     string
				ContainerStatuses []struct {
					State struct {
						Running    *struct{}
						Waiting    *struct{ Reason string }
						Terminated *struct {
							Reason   string
							ExitCode int
						}
					}
				}
			}
		}
	}
	if _, err := c.do(ctx, "GET", "", url.Values{"labelSelector": {label}}, nil, &l); err != nil {
		return nil, err
	}
	var out []Pod
	for _, it := range l.Items {
		p := Pod{Name: it.Metadata.Name, Phase: it.Status.Phase, Created: it.Metadata.CreationTimestamp, Leaving: it.Metadata.DeletionTimestamp != nil, Reason: it.Status.Reason}
		for _, cs := range it.Status.ContainerStatuses {
			switch {
			case cs.State.Running != nil:
				p.Ready = true
			case cs.State.Waiting != nil:
				p.Reason = cs.State.Waiting.Reason
			case cs.State.Terminated != nil:
				p.Exit = cs.State.Terminated.ExitCode
				p.Reason = fmt.Sprintf("%s (exit %d)", cs.State.Terminated.Reason, cs.State.Terminated.ExitCode)
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// Delete kills one pod at once.
func (c *Client) Delete(ctx context.Context, name string) error {
	code, err := c.do(ctx, "DELETE", "/"+url.PathEscape(name), url.Values{"gracePeriodSeconds": {"0"}}, nil, nil)
	if code == http.StatusNotFound {
		return nil
	}
	return err
}

// DeleteAll kills every worker pod at once.
func (c *Client) DeleteAll(ctx context.Context) error {
	_, err := c.do(ctx, "DELETE", "", url.Values{"gracePeriodSeconds": {"0"}, "labelSelector": {label}}, nil, nil)
	return err
}
