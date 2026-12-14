//go:build !windows

package manifest

import (
	"fmt"
	"os"
	"syscall"
)

// Lock takes an exclusive advisory lock next to the manifest, so two
// pkgring processes cannot edit it at once. The lock is released by the
// returned function, or by the OS when the process exits.
func Lock(path string) (func(), error) {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("another pkgring is using %s", path)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
