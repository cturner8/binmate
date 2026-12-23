//go:build !windows && !plan9 && !js && !wasip1

package crypto

import (
	"os"
	"syscall"
)

func openChecksumFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
