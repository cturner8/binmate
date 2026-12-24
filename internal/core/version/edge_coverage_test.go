package version

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestSetActiveInstallationCommitsActivationWithoutPersistingVersion(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	installPath := t.TempDir()
	alias := "tool"
	binary := testutil.NewBinary(t, service, func(binary *database.Binary) {
		binary.Name = "tool-source"
		binary.Alias = &alias
		binary.InstallPath = &installPath
	})
	installation := testutil.NewInstallation(t, service, binary, func(installation *database.Installation) {
		installation.Checksum = ""
		installation.ChecksumAlgorithm = ""
	})

	activePath, err := SetActiveInstallation(binary, installation, service)
	if err != nil {
		t.Fatalf("SetActiveInstallation: %v", err)
	}
	if activePath != filepath.Join(installPath, alias) {
		t.Errorf("active path = %q", activePath)
	}
	target, err := os.Readlink(activePath)
	if err != nil {
		t.Fatalf("read active link: %v", err)
	}
	if target != installation.InstalledPath {
		t.Errorf("active target = %q, want %q", target, installation.InstalledPath)
	}
	if _, err := service.Versions.Get(binary.ID); !errors.Is(err, database.ErrNotFound) {
		t.Errorf("SetActiveInstallation persisted a version: %v", err)
	}
}

func TestActivationSnapshotRestoresAndReportsFailures(t *testing.T) {
	t.Run("directory is unchanged", func(t *testing.T) {
		path := t.TempDir()
		snapshot, err := captureActivationSnapshot(path)
		if err != nil {
			t.Fatal(err)
		}
		if !snapshot.unchanged {
			t.Error("directory snapshot was not marked unchanged")
		}
		if err := snapshot.restore(); err != nil {
			t.Fatalf("restore unchanged snapshot: %v", err)
		}
	})

	t.Run("symlink is restored", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "target")
		path := filepath.Join(root, "active")
		if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		snapshot, err := captureActivationSnapshot(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := snapshot.restore(); err != nil {
			t.Fatalf("restore symlink: %v", err)
		}
		restored, err := os.Readlink(path)
		if err != nil || restored != target {
			t.Errorf("restored target = %q, error = %v", restored, err)
		}
	})

	t.Run("regular-file restore failure", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "install")
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "active")
		if err := os.WriteFile(path, []byte("original"), 0o755); err != nil {
			t.Fatal(err)
		}
		snapshot, err := captureActivationSnapshot(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if err := snapshot.restore(); err == nil || !strings.Contains(err.Error(), "restore previous active file") {
			t.Errorf("restore failure = %v", err)
		}
	})

	t.Run("symlink restore failure", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "install")
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, "active")
		if err := os.Symlink("target", path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		snapshot, err := captureActivationSnapshot(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if err := snapshot.restore(); err == nil || !strings.Contains(err.Error(), "restore previous active symlink") {
			t.Errorf("restore failure = %v", err)
		}
	})

	t.Run("commit reports missing backup", func(t *testing.T) {
		backup := filepath.Join(t.TempDir(), "missing-backup")
		if err := (&activationSnapshot{backupPath: backup}).commit(); err == nil {
			t.Fatal("commit should fail for a missing backup")
		}
	})
}

func TestManagedActivationErrorsUnwrap(t *testing.T) {
	inner := errors.New("activation failed")
	managed := newManagedInstallationError(inner, true)
	if !errors.Is(managed, inner) {
		t.Error("managed activation error did not unwrap")
	}
	rollback := &activationRollbackFailure{err: inner}
	if !errors.Is(rollback, inner) {
		t.Error("rollback error did not unwrap")
	}
}

func TestSetActiveVersionRejectsDestinationAndSourceTypes(t *testing.T) {
	source := testutil.NewExecutable(t, "source", "binary")

	t.Run("install path is a file", func(t *testing.T) {
		installPath := testutil.WriteFile(t, "install-path", []byte("file"), 0o644)
		_, err := SetActiveVersion(source, installPath, "tool", nil)
		if err == nil || !strings.Contains(err.Error(), "create install path") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("source is a directory", func(t *testing.T) {
		_, err := SetActiveVersion(t.TempDir(), t.TempDir(), "tool", nil)
		if err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("invalid binary name", func(t *testing.T) {
		_, err := SetActiveVersion(source, t.TempDir(), "../tool", nil)
		if err == nil || !strings.Contains(err.Error(), "invalid active binary name") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("install destination is a socket-like path", func(t *testing.T) {
		installPath := t.TempDir()
		target := filepath.Join(installPath, "tool")
		if err := os.Symlink("missing", target); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		_, err := SetActiveVersion(source, installPath, "tool", nil)
		if err != nil {
			t.Fatalf("replace dangling symlink: %v", err)
		}
	})
}

func TestPathComparisonAndSplittingEdges(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	if err := os.WriteFile(left, []byte("left"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(right, []byte("right"), 0o755); err != nil {
		t.Fatal(err)
	}

	same, err := sameUnresolvedPath(left, right)
	if err != nil || same {
		t.Errorf("distinct paths same = %v, error = %v", same, err)
	}
	same, err = sameUnresolvedPath(left, filepath.Join(root, "missing"))
	if err != nil || same {
		t.Errorf("missing second path same = %v, error = %v", same, err)
	}
	same, err = sameUnresolvedPath(filepath.Join(root, "missing"), left)
	if err != nil || same {
		t.Errorf("missing first path same = %v, error = %v", same, err)
	}

	for _, test := range []struct {
		path   string
		parent string
		name   string
	}{
		{"/tool", "/", "tool"},
		{"tool", ".", "tool"},
		{filepath.Join(root, "tool") + string(os.PathSeparator), root + string(os.PathSeparator), "tool"},
	} {
		parent, name, err := splitFinalPathComponent(test.path)
		if err != nil || parent != test.parent || name != test.name {
			t.Errorf("split %q = %q, %q, %v; want %q, %q", test.path, parent, name, err, test.parent, test.name)
		}
	}
	if _, _, err := splitFinalPathComponent(string(os.PathSeparator)); err == nil {
		t.Error("root path should not have a final component")
	}
}

func TestGetInstallBinPathUsesRelativeCustomPath(t *testing.T) {
	path, err := getInstallBinPath("relative-bin")
	if err != nil {
		t.Fatal(err)
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(workingDirectory, "relative-bin"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

func TestGetInstallBinPathReportsMissingHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses the user cache directory")
	}
	t.Setenv("HOME", "")
	_, err := getInstallBinPath("")
	if err == nil || !strings.Contains(err.Error(), "unable to find user home directory") {
		t.Errorf("getInstallBinPath error = %v", err)
	}
}

func TestVersionQueriesReportDatabaseFailures(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := testutil.NewBinary(t, service, nil)
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := GetActiveVersion(binary.UserID, service); err == nil ||
		!strings.Contains(err.Error(), "binary not found") {
		t.Errorf("GetActiveVersion error = %v", err)
	}
	if _, err := ListVersions(binary.UserID, service); err == nil ||
		!strings.Contains(err.Error(), "binary not found") {
		t.Errorf("ListVersions error = %v", err)
	}
}

func TestSetActiveInstallationReportsInstallPathPersistenceFailure(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	relativeInstallPath := "relative-bin"
	binary := testutil.NewBinary(t, service, func(binary *database.Binary) {
		binary.InstallPath = &relativeInstallPath
	})
	installation := testutil.NewInstallation(t, service, binary, func(installation *database.Installation) {
		installation.Checksum = ""
		installation.ChecksumAlgorithm = ""
	})
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	_, err := SetActiveInstallation(binary, installation, service)
	if err == nil || !strings.Contains(err.Error(), "failed to persist resolved install path") {
		t.Errorf("SetActiveInstallation error = %v", err)
	}
}

func TestSetActiveInstallationRejectsChecksumMismatch(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := testutil.NewBinary(t, service, nil)
	installation := testutil.NewInstallation(t, service, binary, func(installation *database.Installation) {
		installation.Checksum = strings.Repeat("0", 64)
		installation.ChecksumAlgorithm = "SHA256"
	})

	_, err := SetActiveInstallation(binary, installation, service)
	if err == nil || !strings.Contains(err.Error(), "recorded checksum") {
		t.Errorf("SetActiveInstallation error = %v", err)
	}
}

func TestPersistActiveInstallationIgnoresBackupCommitWarning(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := testutil.NewBinary(t, service, nil)
	installation := testutil.NewInstallation(t, service, binary, nil)

	path, err := persistActiveInstallation(
		binary,
		installation,
		"/tmp/active",
		&activationSnapshot{backupPath: filepath.Join(t.TempDir(), "missing-backup")},
		service,
	)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/tmp/active" {
		t.Errorf("path = %q", path)
	}
}

func TestSameUnresolvedPathCoversSameFileIdentity(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "tool")
	if err := os.WriteFile(path, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	same, err := sameUnresolvedPath(path, path)
	if err != nil || !same {
		t.Errorf("same path = %v, error = %v", same, err)
	}

	hardLink := filepath.Join(root, "tool-copy")
	if err := os.Link(path, hardLink); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	same, err = sameUnresolvedPath(path, hardLink)
	if err != nil || same {
		t.Errorf("different names on same inode = %v, error = %v", same, err)
	}
}

func TestSameUnresolvedPathReportsSymlinkLoopErrors(t *testing.T) {
	root := t.TempDir()
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	regular := filepath.Join(root, "regular")
	if err := os.WriteFile(regular, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	loopPath := filepath.Join(loop, "file")
	if _, err := sameUnresolvedPath(loopPath, regular); err == nil {
		t.Error("sameUnresolvedPath should report a left-side symlink loop")
	}
	if _, err := sameUnresolvedPath(regular, loopPath); err == nil {
		t.Error("sameUnresolvedPath should report a right-side symlink loop")
	}
}
