//go:build windows || plan9 || js || wasip1

package crypto

import "os"

func openChecksumFile(path string) (*os.File, error) {
	return os.Open(path)
}
