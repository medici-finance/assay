// Package deploy carries the admin manifests inside the binary, so that preflight can
// compare what a cluster has with what this version was built to run behind.
package deploy

import "embed"

// Admin holds the cluster-scoped layer.
//
//go:embed admin/*.yaml
var Admin embed.FS
