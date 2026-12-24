package managedpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestComponentRejectsTraversal(t *testing.T) {
	for _, value := range []string{"", ".", "..", "../tool", "one/two"} {
		if _, err := Component(value); err == nil {
			t.Errorf("Component(%q) succeeded", value)
		}
	}
	if value, err := Component("v1.2.3"); err != nil || value != "v1.2.3" {
		t.Errorf("Component(valid) = %q, %v", value, err)
	}
}

func TestVersionDirectoryRejectsEscapedSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "tool")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := VersionDirectory(root, "tool", "v1"); err == nil {
		t.Fatal("VersionDirectory accepted a binary directory outside the root")
	}
}
