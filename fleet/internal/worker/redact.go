package worker

import secrets "github.com/medici-finance/assay/fleet/internal/redact"

func redact(b []byte) []byte { return secrets.Bytes(b) }
