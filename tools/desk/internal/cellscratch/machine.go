package cellscratch

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// hashMachine keeps a machine's identity out of the record: it need only be compared,
// and the raw value is not meant to leave the machine.
func hashMachine(id string) string {
	if len(id) < 16 || strings.Trim(id, "0-") == "" || id == "uninitialized" {
		return ""
	}
	sum := sha256.Sum256([]byte("assay-scratch-machine\x00" + id))
	return hex.EncodeToString(sum[:16])
}

// platformUUID reads the IOPlatformUUID row of `ioreg -c IOPlatformExpertDevice`.
func platformUUID(out string) string {
	for line := range strings.Lines(out) {
		if _, value, ok := strings.Cut(line, `"IOPlatformUUID" = "`); ok {
			id, _, _ := strings.Cut(value, `"`)
			return id
		}
	}
	return ""
}
