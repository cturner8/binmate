//go:build !windows && !plan9 && !js && !wasip1

package crypto

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestComputeSHA256RejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "binary.fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		_, err := ComputeSHA256(path)
		result <- err
	}()

	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("ComputeSHA256 error = %v, want regular-file error", err)
		}
	case <-time.After(time.Second):
		t.Fatal("ComputeSHA256 blocked while opening a FIFO")
	}
}
