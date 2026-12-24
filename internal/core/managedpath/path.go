package managedpath

import (
	"fmt"
	"os"
	"path/filepath"
)

// Component validates a single path component.
func Component(value string) (string, error) {
	if value == "" || value == "." || value == ".." ||
		!filepath.IsLocal(value) || filepath.Base(value) != value {
		return "", fmt.Errorf("invalid path component %q", value)
	}
	return value, nil
}

// VersionDirectory returns a version directory contained below root.
func VersionDirectory(root string, binaryID string, version string) (string, error) {
	binaryID, err := Component(binaryID)
	if err != nil {
		return "", err
	}
	version, err = Component(version)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("create managed root: %w", err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve managed root: %w", err)
	}

	binaryDirectory := filepath.Join(resolvedRoot, binaryID)
	if err := os.MkdirAll(binaryDirectory, 0o755); err != nil {
		return "", fmt.Errorf("create managed binary directory: %w", err)
	}
	resolvedBinaryDirectory, err := filepath.EvalSymlinks(binaryDirectory)
	if err != nil {
		return "", fmt.Errorf("resolve managed binary directory: %w", err)
	}
	if !containedIn(resolvedRoot, resolvedBinaryDirectory) {
		return "", fmt.Errorf("managed binary directory escapes managed root: %s", resolvedBinaryDirectory)
	}

	versionDirectory := filepath.Join(resolvedBinaryDirectory, version)
	info, err := os.Lstat(versionDirectory)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", fmt.Errorf("managed version path is not a directory: %s", versionDirectory)
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect managed version directory: %w", err)
	}
	if !containedIn(resolvedRoot, versionDirectory) {
		return "", fmt.Errorf("managed version directory escapes managed root: %s", versionDirectory)
	}
	return versionDirectory, nil
}

func containedIn(root string, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(relative)
}
