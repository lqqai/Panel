//go:build !linux

package disk

import "os"

func dropFilePageCache(_ *os.File) {}
