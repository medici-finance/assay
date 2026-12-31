package deskkit

import (
	"encoding/binary"
	"reflect"
	"syscall"
	"testing"
)

func direntRecord(kind byte, name string) []byte {
	size := (direntNameOffset + len(name) + 1 + 7) &^ 7
	rec := make([]byte, size)
	binary.NativeEndian.PutUint16(rec[16:], uint16(size))
	rec[18] = kind
	copy(rec[direntNameOffset:], name)
	return rec
}

// Records the lister cannot take at their word are handed to the os package, never guessed at: a
// filesystem that reports no entry types must not lose a directory, or a manifest, silently.
func TestManifestListerRefusesUntypedRecords(t *testing.T) {
	good := append(append(append(direntRecord(syscall.DT_DIR, "."), direntRecord(syscall.DT_DIR, "..")...),
		direntRecord(syscall.DT_DIR, "sub")...), direntRecord(syscall.DT_LNK, "component.yaml")...)
	var found manifestDir
	if !found.addRecords(good) {
		t.Fatal("well-formed records refused")
	}
	if want := (manifestDir{subdirs: []string{"sub"}, manifest: true}); !reflect.DeepEqual(found, want) {
		t.Fatalf("read %+v, want %+v", found, want)
	}
	short := direntRecord(syscall.DT_DIR, "sub")
	short[16], short[17] = 0, 0
	long := direntRecord(syscall.DT_DIR, "sub")
	binary.NativeEndian.PutUint16(long[16:], 4096)
	unterminated := direntRecord(syscall.DT_DIR, "abcde") // fills the record but for one byte
	for i := direntNameOffset; i < len(unterminated); i++ {
		unterminated[i] = 'a'
	}
	for name, bad := range map[string][]byte{
		"no entry type":     direntRecord(syscall.DT_UNKNOWN, "sub"),
		"zero length":       short,
		"beyond the buffer": long,
		"no terminator":     unterminated,
		"truncated header":  good[:10],
		"empty name":        direntRecord(syscall.DT_DIR, ""),
	} {
		var found manifestDir
		if found.addRecords(append(direntRecord(syscall.DT_REG, "x"), bad...)) {
			t.Errorf("%s: accepted", name)
		}
	}
}
