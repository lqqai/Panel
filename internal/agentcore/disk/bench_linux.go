//go:build linux

package disk

import (
	"os"

	"golang.org/x/sys/unix"
)

func dropFilePageCache(f *os.File) {
	if f == nil {
		return
	}
	_ = unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED)
}
