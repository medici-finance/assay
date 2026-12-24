package verifier

// NpmStaging records the npm packages that were installed into a home before its run, and their digests.
type NpmStaging struct {
	Package string
	Lock    string // blob id of the package-lock.json
	Built   bool   `json:",omitempty"`
	Digest  string
	Cache   string
}
