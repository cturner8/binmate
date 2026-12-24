package managedpath

import (
	"os"
	"path/filepath"
	"strings"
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

func TestVersionDirectoryCreatesContainedBinaryDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "managed")
	path, err := VersionDirectory(root, "tool", "v1.2.3")
	if err != nil {
		t.Fatalf("VersionDirectory: %v", err)
	}
	if want := filepath.Join(root, "tool", "v1.2.3"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	info, err := os.Stat(filepath.Join(root, "tool"))
	if err != nil || !info.IsDir() {
		t.Errorf("binary directory info = %v, error = %v", info, err)
	}
}

func TestVersionDirectoryRejectsInvalidComponents(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct {
		name     string
		binaryID string
		version  string
	}{
		{"invalid binary empty", "", "v1"},
		{"invalid binary nested", "nested/tool", "v1"},
		{"invalid version empty", "tool", ""},
		{"invalid version traversal", "tool", ".."},
		{"invalid version nested", "tool", "release/v1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := VersionDirectory(root, test.binaryID, test.version); err == nil {
				t.Error("VersionDirectory accepted invalid component")
			}
		})
	}
}

func TestVersionDirectoryRejectsExistingFilePaths(t *testing.T) {
	t.Run("managed root", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "root")
		if err := os.WriteFile(root, []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := VersionDirectory(root, "tool", "v1")
		if err == nil || !strings.Contains(err.Error(), "create managed root") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("binary directory", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "tool"), []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := VersionDirectory(root, "tool", "v1")
		if err == nil || !strings.Contains(err.Error(), "create managed binary directory") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("version path", func(t *testing.T) {
		root := t.TempDir()
		versionPath := filepath.Join(root, "tool", "v1")
		if err := os.MkdirAll(filepath.Dir(versionPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(versionPath, []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := VersionDirectory(root, "tool", "v1")
		if err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Errorf("error = %v", err)
		}
	})
}

func TestVersionDirectoryRejectsVersionSymlink(t *testing.T) {
	root := t.TempDir()
	versionParent := filepath.Join(root, "tool")
	if err := os.MkdirAll(versionParent, 0o755); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(versionParent, "v1")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := VersionDirectory(root, "tool", "v1")
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("error = %v", err)
	}
}

func TestContainedIn(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct {
		path string
		want bool
	}{
		{path: root, want: true},
		{path: filepath.Join(root, "tool", "v1"), want: true},
		{path: filepath.Join(filepath.Dir(root), "outside"), want: false},
	} {
		if got := containedIn(root, test.path); got != test.want {
			t.Errorf("containedIn(%q) = %v, want %v", test.path, got, test.want)
		}
	}
}

func TestVersionDirectoryAllowsContainedSymlinkAndExistingDirectory(t *testing.T) {
	root := t.TempDir()
	realBinaryDirectory := filepath.Join(root, "real-tool")
	versionDirectory := filepath.Join(realBinaryDirectory, "v1")
	if err := os.MkdirAll(versionDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realBinaryDirectory, filepath.Join(root, "tool")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	got, err := VersionDirectory(root, "tool", "v1")
	if err != nil {
		t.Fatalf("VersionDirectory: %v", err)
	}
	if got != versionDirectory {
		t.Errorf("path = %q, want %q", got, versionDirectory)
	}
}
