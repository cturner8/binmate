package install

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"cturner8/binmate/internal/core/managedpath"
)

func getExtractPath(binaryId string, version string) (string, error) {
	baseDir, err := getLocalDataDir()
	if err != nil {
		return "", fmt.Errorf("unable to locate asset extract dir: %w", err)
	}

	managedRoot := filepath.Join(baseDir, "binmate", "versions")
	return managedpath.VersionDirectory(managedRoot, binaryId, version)
}

func getLocalDataDir() (string, error) {
	if runtime.GOOS == "windows" {
		return os.UserCacheDir()
	}

	xdgDataHome := os.Getenv("XDG_DATA_HOME")
	if xdgDataHome != "" {
		return xdgDataHome, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("unable to determine home directory: %w", err)
	}

	return filepath.Join(homeDir, ".local", "share"), nil
}
