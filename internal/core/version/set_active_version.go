package version

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"cturner8/binmate/internal/core/managedpath"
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
	installPath, err = ResolveInstallationPath(installPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve install path: %w", err)
	}

	// Use alias if provided, otherwise use binary name
	symlinkName, err := activeBinaryName(binaryName, alias)
	if err != nil {
		return "", err
	}

	targetInstallPath := filepath.Join(installPath, symlinkName)

	versionPath, err = ResolveInstallationPath(versionPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve version path: %w", err)
	}
	versionInfo, err := os.Stat(versionPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve version path: %w", err)
	}
	if !versionInfo.Mode().IsRegular() {
		return "", fmt.Errorf("version path is not a regular file: %s", versionPath)
	}

	// Remove existing symlink/file if present
	info, err := os.Lstat(targetInstallPath)
	if err == nil {
		if info.IsDir() {
			return "", fmt.Errorf("install path is a directory: %s", targetInstallPath)
		}
		if info.Mode()&os.ModeSymlink == 0 && !info.Mode().IsRegular() {
			return "", fmt.Errorf("install path is not a regular file or symlink: %s", targetInstallPath)
		}
		targetInfo, statErr := os.Stat(targetInstallPath)
		if statErr == nil && os.SameFile(versionInfo, targetInfo) {
			samePath, pathErr := sameResolvedPath(versionPath, targetInstallPath)
			if pathErr != nil {
				return "", fmt.Errorf("unable to compare version and install paths: %w", pathErr)
			}
			if samePath {
				if info.Mode()&os.ModeSymlink != 0 {
					return targetInstallPath, nil
				}
				return "", nil
			}
			if info.Mode()&os.ModeSymlink == 0 {
				return targetInstallPath, nil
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

func activeBinaryName(binaryName string, alias *string) (string, error) {
	name := binaryName
	if alias != nil && *alias != "" {
		name = *alias
	}
	name, err := managedpath.Component(name)
	if err != nil {
		return "", fmt.Errorf("invalid active binary name: %w", err)
	}
	return name, nil
}

// AbsoluteInstallationPath returns a stable absolute path without resolving symlinks.
func AbsoluteInstallationPath(path string) (string, error) {
	return absolutePathPreservingComponents(path)
}

// ResolveInstallationPath returns a stable absolute path with symlinks resolved.
func ResolveInstallationPath(path string) (string, error) {
	path, err := AbsoluteInstallationPath(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func absolutePathPreservingComponents(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		return "", err
	}

	if runtime.GOOS == "windows" && len(path) > 0 && os.IsPathSeparator(path[0]) {
		volumeName := filepath.VolumeName(workingDirectory)
		if volumeName == "" {
			return "", fmt.Errorf("working directory has no volume")
		}
		return volumeName + path, nil
	}

	if runtime.GOOS == "windows" {
		if volumeName := filepath.VolumeName(path); volumeName != "" {
			driveDirectory, err := filepath.Abs(volumeName + ".")
			if err != nil {
				return "", err
			}
			return driveDirectory + string(os.PathSeparator) + path[len(volumeName):], nil
		}
	}

	return workingDirectory + string(os.PathSeparator) + path, nil
}
