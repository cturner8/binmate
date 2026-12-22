package version

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func SetActiveVersion(versionPath string, initialInstallPath string, binaryName string, alias *string) (string, error) {
	installPath, err := getInstallBinPath(initialInstallPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve install path: %s", err)

	}

	mode := os.FileMode(0o755)
	err = os.MkdirAll(installPath, mode)
	if err != nil {
		return "", fmt.Errorf("unable to create install path: %s", err)
	}

	// Use alias if provided, otherwise use binary name
	symlinkName := binaryName
	if alias != nil && *alias != "" {
		symlinkName = *alias
	}

	targetInstallPath := filepath.Join(installPath, symlinkName)

	versionPath, err = filepath.Abs(versionPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve version path: %w", err)
	}
	resolvedVersionPath, err := filepath.EvalSymlinks(versionPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve version path: %w", err)
	}

	// Remove existing symlink/file if present
	info, err := os.Lstat(targetInstallPath)
	if err == nil {
		resolvedTargetPath, resolveErr := filepath.EvalSymlinks(targetInstallPath)
		if resolveErr == nil {
			resolvedTargetPath, resolveErr = filepath.Abs(resolvedTargetPath)
			if resolveErr != nil {
				return "", fmt.Errorf("unable to resolve install path: %w", resolveErr)
			}
			if resolvedVersionPath == resolvedTargetPath {
				if info.Mode()&os.ModeSymlink != 0 {
					return targetInstallPath, nil
				}
				return "", nil
			}
		}
		// File exists, remove it
		if err := os.Remove(targetInstallPath); err != nil {
			return "", fmt.Errorf("unable to remove existing symlink: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		// Error other than "file not found" - could be permission issue, etc.
		return "", fmt.Errorf("unable to check existing symlink: %w", err)
	}

	err = os.Symlink(versionPath, targetInstallPath)
	if err != nil {
		return "", fmt.Errorf("unable to create symlink: %w", err)
	}

	return targetInstallPath, nil
}
