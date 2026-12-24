package binary

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/testutil"
)

func TestAddBinaryReportsDatabaseFailures(t *testing.T) {
	t.Run("lookup", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		if err := service.Close(); err != nil {
			t.Fatal(err)
		}
		_, err := AddBinaryFromURL(
			"https://github.com/cli/cli/releases/download/v2.0.0/gh_2.0.0_linux_amd64.tar.gz",
			false,
			service,
		)
		if err == nil || !strings.Contains(err.Error(), "failed to check existing binary") {
			t.Errorf("AddBinaryFromURL error = %v", err)
		}
	})

	t.Run("create", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		if _, err := service.DB.Exec(`
CREATE TRIGGER prevent_add_binary
BEFORE INSERT ON binaries
BEGIN
	SELECT RAISE(FAIL, 'add binary blocked');
END
`); err != nil {
			t.Fatal(err)
		}
		_, err := AddBinaryFromURL(
			"https://github.com/cli/cli/releases/download/v2.0.0/gh_2.0.0_linux_amd64.tar.gz",
			false,
			service,
		)
		if err == nil || !strings.Contains(err.Error(), "add binary blocked") {
			t.Errorf("AddBinaryFromURL error = %v", err)
		}
	})
}

func TestRemoveBinaryReportsListDeleteAndCleanupFailures(t *testing.T) {
	t.Run("list installations", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		binary := testutil.NewBinary(t, service, nil)
		if _, err := service.DB.Exec("DROP TABLE installations"); err != nil {
			t.Fatal(err)
		}
		err := RemoveBinary(binary.UserID, service, false)
		if err == nil || !strings.Contains(err.Error(), "failed to list installations") {
			t.Errorf("RemoveBinary error = %v", err)
		}
	})

	t.Run("delete binary", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		binary := testutil.NewBinary(t, service, nil)
		if _, err := service.DB.Exec(`
CREATE TRIGGER prevent_binary_delete
BEFORE DELETE ON binaries
BEGIN
	SELECT RAISE(FAIL, 'binary delete blocked');
END
`); err != nil {
			t.Fatal(err)
		}
		err := RemoveBinary(binary.UserID, service, false)
		if err == nil || !strings.Contains(err.Error(), "binary delete blocked") {
			t.Errorf("RemoveBinary error = %v", err)
		}
	})

	t.Run("cleanup", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		binary := testutil.NewBinary(t, service, nil)
		installation := testutil.NewInstallation(t, service, binary, nil)
		nonEmptyDirectory := t.TempDir()
		if err := os.WriteFile(filepath.Join(nonEmptyDirectory, "keep"), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := service.Versions.Set(binary.ID, installation.ID, nonEmptyDirectory); err != nil {
			t.Fatal(err)
		}

		err := RemoveBinary(binary.UserID, service, true)
		if err == nil || !strings.Contains(err.Error(), "failed to remove binary files") ||
			!strings.Contains(err.Error(), "failed to remove symlink") {
			t.Errorf("RemoveBinary error = %v", err)
		}
	})
}

func TestImportBinaryReportsInvalidFileAndDuplicateVersion(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		_, err := ImportBinary(t.TempDir(), "tool", service)
		if err == nil || !strings.Contains(err.Error(), "path is not a regular file") {
			t.Errorf("ImportBinary error = %v", err)
		}
	})

	t.Run("existing version", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		source := testutil.NewExecutable(t, "tool", "binary")
		binary, err := ImportBinaryWithOptions(source, "tool", "", "v1", false, true, service)
		if err != nil {
			t.Fatal(err)
		}
		retrieved, err := ImportBinaryWithOptions(source, "tool", "", "v1", false, true, service)
		if err != nil {
			t.Fatalf("duplicate import: %v", err)
		}
		if retrieved.ID != binary.ID {
			t.Errorf("duplicate binary ID = %d, want %d", retrieved.ID, binary.ID)
		}
	})
}

func TestBinaryFilesystemHelpers(t *testing.T) {
	environment := testutil.NewPlatformEnvironment(t)

	t.Run("managed path", func(t *testing.T) {
		path, err := getManagedPath("tool", "v1")
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(environment.Data, "binmate", "versions", "tool", "v1")
		if path != want {
			t.Errorf("managed path = %q, want %q", path, want)
		}
	})

	t.Run("invalid managed component", func(t *testing.T) {
		if _, err := getManagedPath("../tool", "v1"); err == nil {
			t.Fatal("getManagedPath accepted invalid component")
		}
	})

	t.Run("empty configured data path", func(t *testing.T) {
		t.Setenv("XDG_DATA_HOME", "")
		path, err := getLocalDataDir()
		if err != nil {
			t.Fatal(err)
		}
		if path != "" {
			t.Errorf("empty XDG_DATA_HOME resolved to %q", path)
		}
	})

	t.Run("copy errors", func(t *testing.T) {
		if err := copyFile(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "dest")); err == nil ||
			!strings.Contains(err.Error(), "failed to open source") {
			t.Errorf("copy missing source error = %v", err)
		}
		source := testutil.NewExecutable(t, "source", "binary")
		if err := copyFile(source, t.TempDir()); err == nil ||
			!strings.Contains(err.Error(), "failed to create destination") {
			t.Errorf("copy destination error = %v", err)
		}
	})
}

func TestImportBinaryAdditionalFailureBranches(t *testing.T) {
	t.Run("invalid URL", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		source := testutil.NewExecutable(t, "tool", "binary")
		_, err := ImportBinaryWithOptions(source, "", "https://example.test/tool.zip", "v1", false, false, service)
		if err == nil || !strings.Contains(err.Error(), "failed to parse GitHub URL") {
			t.Errorf("ImportBinaryWithOptions error = %v", err)
		}
	})

	t.Run("symlink loop file access", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		path := filepath.Join(t.TempDir(), "loop")
		if err := os.Symlink(path, path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		_, err := ImportBinary(path, "tool", service)
		if err == nil || !strings.Contains(err.Error(), "failed to access file") {
			t.Errorf("ImportBinary error = %v", err)
		}
	})

	t.Run("non-executable and closed database", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		source := testutil.WriteFile(t, "tool", []byte("binary"), 0o644)
		if err := service.Close(); err != nil {
			t.Fatal(err)
		}
		_, err := ImportBinary(source, "tool", service)
		if err == nil || !strings.Contains(err.Error(), "failed to check existing binary") {
			t.Errorf("ImportBinary error = %v", err)
		}
	})

	t.Run("destination is a directory", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		environment := testutil.NewPlatformEnvironment(t)
		source := testutil.NewExecutable(t, "tool", "binary")
		destinationDirectory := filepath.Join(
			environment.Data, "binmate", "versions", "tool", "v1", "tool",
		)
		if err := os.MkdirAll(destinationDirectory, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := ImportBinaryWithOptions(source, "tool", "", "v1", false, false, service)
		if err == nil || !strings.Contains(err.Error(), "failed to copy binary") {
			t.Errorf("ImportBinaryWithOptions error = %v", err)
		}
	})
}

func TestGetLocalDataDirReportsMissingHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses the user cache directory")
	}
	t.Setenv("HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	if err := os.Unsetenv("XDG_DATA_HOME"); err != nil {
		t.Fatal(err)
	}
	_, err := getLocalDataDir()
	if err == nil || !strings.Contains(err.Error(), "unable to determine home directory") {
		t.Errorf("getLocalDataDir error = %v", err)
	}
}

func TestBinaryLocalDataDirHomeFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses the cache directory")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	if err := os.Unsetenv("XDG_DATA_HOME"); err != nil {
		t.Fatal(err)
	}

	path, err := getLocalDataDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "share"); path != want {
		t.Errorf("data directory = %q, want %q", path, want)
	}
}
