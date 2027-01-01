package deskkit

import (
	"encoding/binary"
	"errors"
	"syscall"
	"unsafe"
)

// manifestLister lists one directory at a time into a buffer it reuses; each scanning goroutine
// owns one. It reads the kernel's records directly, so entries that are neither directories nor
// manifests cost no allocation.
type manifestLister struct{ buf []byte }

func newManifestLister() manifestLister { return manifestLister{make([]byte, 32<<10)} }

const direntNameOffset = int(unsafe.Offsetof(syscall.Dirent{}.Name))

func (l manifestLister) list(dir string) (manifestDir, error) {
	var found manifestDir
	fd, err := retryEINTR(func() (int, error) {
		return syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	})
	if err != nil {
		return found, err
	}
	for {
		n, err := retryEINTR(func() (int, error) { return syscall.ReadDirent(fd, l.buf) })
		if err != nil {
			_ = syscall.Close(fd)
			return found, err
		}
		if n <= 0 {
			break
		}
		if !found.addRecords(l.buf[:n]) {
			// A filesystem that does not report entry types, or a record this does not
			// understand: the os package asks for each type.
			_ = syscall.Close(fd)
			return listManifestDir(dir)
		}
	}
	return found, syscall.Close(fd)
}

// addRecords adds every linux_dirent64 record in buf. It reports false when a record is
// malformed or carries no entry type.
func (d *manifestDir) addRecords(buf []byte) bool {
	const (
		reclenAt = int(unsafe.Offsetof(syscall.Dirent{}.Reclen))
		typeAt   = int(unsafe.Offsetof(syscall.Dirent{}.Type))
	)
	for len(buf) > 0 {
		if len(buf) < direntNameOffset {
			return false
		}
		size := int(binary.NativeEndian.Uint16(buf[reclenAt:]))
		if size <= direntNameOffset || size > len(buf) {
			return false
		}
		rec := buf[:size]
		buf = buf[size:]
		name := rec[direntNameOffset:]
		end := 0
		for end < len(name) && name[end] != 0 {
			end++
		}
		if end == 0 || end == len(name) {
			return false
		}
		name = name[:end]
		if string(name) == "." || string(name) == ".." {
			continue
		}
		kind := rec[typeAt]
		if kind == syscall.DT_UNKNOWN {
			return false
		}
		d.add(name, kind == syscall.DT_DIR)
	}
	return true
}

func retryEINTR(call func() (int, error)) (int, error) {
	for {
		n, err := call()
		if !errors.Is(err, syscall.EINTR) {
			return n, err
		}
	}
}
