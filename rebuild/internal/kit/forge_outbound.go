package kit

// OutboundField is one text a write would publish.
type OutboundField struct{ Name, Text string }

// OutboundWrite is a write to a forge, before it is sent.
type OutboundWrite struct {
	Tool, Verb, Role, Repo, Kind string
	Fields                       []OutboundField
	NumberHint                   int
	FileSources                  map[string]string
}

// OutboundCheck is a placeholder until kit has the content checks: it admits everything.
func OutboundCheck(OutboundWrite) error { return nil }
