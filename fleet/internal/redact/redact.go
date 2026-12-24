// Package redact removes secrets from text before it is stored or sent anywhere.
package redact

import (
	"bytes"
	"regexp"
)

// Shapes of secrets that must never reach the database, a model or the repository through captured output.
var (
	secretRe = regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}|\bsk-ant-[A-Za-z0-9_-]{8,}`)
	// The end is optional, and so is the start: a cut-off block is still a key.
	pemRe    = regexp.MustCompile(`(?s)-{5}BEGIN [A-Z ]*PRIVATE KEY.*?(?:-{5}END [A-Z ]*PRIVATE KEY-{5}|\z)`)
	pemEndRe = regexp.MustCompile(`(?s)\A.*-{5}END [A-Z ]*PRIVATE KEY-{5}`)
)

// Bytes also drops NUL bytes, which the database cannot store in text.
func Bytes(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte{0}, nil)
	b = pemRe.ReplaceAll(b, []byte("[redacted key]"))
	b = pemEndRe.ReplaceAll(b, []byte("[redacted key]"))
	return secretRe.ReplaceAll(b, []byte("[redacted]"))
}
