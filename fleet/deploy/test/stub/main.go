// Command stub stands in for `fleet controller` and `fleet-fakes` so the manifests, probes and network
// policies can be tried on a cluster without the real binaries (deploy/build.sh --stub).
package main

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"
)

func main() {
	addr := ":8080"
	for i, a := range os.Args {
		if a == "--addr" && i+1 < len(os.Args) {
			addr = os.Args[i+1]
		}
	}
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		// Ready only if everything the controller needs is reachable from its pod.
		for key, port := range map[string]string{"DATABASE_URL": "5432", "FORGE_URL": "443", "MODEL_URL": "443"} {
			u, err := url.Parse(os.Getenv(key))
			if err != nil || u.Host == "" {
				continue
			}
			if u.Port() != "" {
				port = u.Port()
			}
			c, err := net.DialTimeout("tcp", net.JoinHostPort(u.Hostname(), port), time.Second)
			if err != nil {
				log.Printf("%s unreachable: %v", key, err)
				http.Error(w, key+" unreachable", http.StatusServiceUnavailable)
				return
			}
			_ = c.Close()
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	http.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	log.Fatal(http.ListenAndServe(addr, nil))
}
