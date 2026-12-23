package version

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"cturner8/binmate/internal/core/crypto"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
)

// SwitchVersion switches the active version of a binary
func SwitchVersion(binaryID string, version string, dbService *repository.Service) error {
	// Get the binary
	binary, err := dbService.Binaries.GetByUserID(binaryID)
	if err != nil {
		return fmt.Errorf("binary not found: %w", err)
	}

	// Get the installation for this version
	installation, err := dbService.Installations.Get(binary.ID, version)
	if err != nil {
		return fmt.Errorf("version %s not installed: %w", version, err)
	}

	symlinkPath, err := SetActiveInstallation(binary, installation, dbService)
	if err != nil {
		return err
	}

	// Update the versions table
	if err := dbService.Versions.Set(binary.ID, installation.ID, symlinkPath); err != nil {
		return fmt.Errorf("failed to update version record: %w", err)
	}

	log.Printf("Switched %s to version %s", binaryID, version)
	return nil
}

// SetActiveInstallation validates and activates an installation without updating its version record.
func SetActiveInstallation(binary *database.Binary, installation *database.Installation, dbService *repository.Service) (string, error) {
	resolvedPath, err := ResolveInstallationPath(installation.InstalledPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve version path: %w", err)
	}
	installation.InstalledPath = resolvedPath

	if installation.Checksum != "" {
		if installation.ChecksumAlgorithm == "" {
			return "", fmt.Errorf("failed to verify version %s: checksum algorithm is missing", installation.Version)
		}
		digest := strings.ToLower(installation.ChecksumAlgorithm) + ":" + installation.Checksum
		if err := crypto.VerifyDigest(installation.InstalledPath, digest); err != nil {
			return "", fmt.Errorf("version %s does not match its recorded checksum: %w", installation.Version, err)
		}
	}

	// Handle optional InstallPath
	customInstallPath := ""
	if binary.InstallPath != nil {
		customInstallPath = *binary.InstallPath
	}

	installPath, err := getInstallBinPath(customInstallPath)
	if err != nil {
		return "", fmt.Errorf("unable to resolve install path: %w", err)
	}
	symlinkName := binary.Name
	if binary.Alias != nil && *binary.Alias != "" {
		symlinkName = *binary.Alias
	}
	targetInstallPath := filepath.Join(installPath, symlinkName)
	targetInfo, targetErr := os.Lstat(targetInstallPath)
	if targetErr != nil && !errors.Is(targetErr, os.ErrNotExist) {
		return "", fmt.Errorf("unable to inspect install path: %w", targetErr)
	}
	if targetErr == nil && targetInfo.Mode()&os.ModeSymlink == 0 {
		targetInfo, targetErr = os.Stat(targetInstallPath)
		if targetErr != nil {
			return "", fmt.Errorf("unable to inspect install path: %w", targetErr)
		}
		if targetInfo.Mode().IsRegular() {
			selectedInfo, statErr := os.Stat(installation.InstalledPath)
			if statErr != nil {
				return "", fmt.Errorf("unable to inspect selected version: %w", statErr)
			}
			selectedAtDestination := os.SameFile(targetInfo, selectedInfo)
			if !selectedAtDestination {
				installations, listErr := dbService.Installations.ListByBinary(binary.ID)
				if listErr != nil {
					return "", fmt.Errorf("failed to list installed versions: %w", listErr)
				}
				for _, other := range installations {
					if other.ID == installation.ID {
						continue
					}
					otherInfo, statErr := os.Stat(other.InstalledPath)
					if statErr != nil {
						if errors.Is(statErr, os.ErrNotExist) {
							continue
						}
						return "", fmt.Errorf("unable to inspect installed version %s: %w", other.Version, statErr)
					}
					if otherInfo.Mode().IsRegular() {
						samePath, compareErr := sameResolvedPath(targetInstallPath, other.InstalledPath)
						if compareErr != nil {
							return "", fmt.Errorf("unable to compare installed version %s: %w", other.Version, compareErr)
						}
						if samePath {
							return "", fmt.Errorf("cannot activate version %s because it would overwrite in-place version %s", installation.Version, other.Version)
						}
					}
				}
			}
		}
	}

	// Update the symlink
	symlinkPath, err := SetActiveVersion(installation.InstalledPath, customInstallPath, binary.Name, binary.Alias)
	if err != nil {
		return "", fmt.Errorf("failed to set active version: %w", err)
	}

	return symlinkPath, nil
}

// CreateAndActivateInstallation persists an installation before it can change the active executable.
func CreateAndActivateInstallation(binary *database.Binary, installation *database.Installation, dbService *repository.Service) (string, error) {
	resolvedPath, err := ResolveInstallationPath(installation.InstalledPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve installation path: %w", err)
	}
	installation.InstalledPath = resolvedPath

	if err := dbService.Installations.Create(installation); err != nil {
		return "", fmt.Errorf("failed to save installation: %w", err)
	}

	symlinkPath, err := SetActiveInstallation(binary, installation, dbService)
	if err == nil {
		return symlinkPath, nil
	}

	activationErr := fmt.Errorf("failed to activate installation: %w", err)
	if rollbackErr := dbService.Installations.Delete(installation.ID); rollbackErr != nil {
		return "", errors.Join(
			activationErr,
			fmt.Errorf("failed to remove unactivated installation: %w", rollbackErr),
		)
	}

	return "", activationErr
}

func sameResolvedPath(left string, right string) (bool, error) {
	leftPath, err := absolutePathPreservingComponents(left)
	if err != nil {
		return false, err
	}
	rightPath, err := absolutePathPreservingComponents(right)
	if err != nil {
		return false, err
	}
	leftPath, err = filepath.EvalSymlinks(leftPath)
	if err != nil {
		return false, err
	}
	rightPath, err = filepath.EvalSymlinks(rightPath)
	if err != nil {
		return false, err
	}
	if leftPath == rightPath {
		return true, nil
	}
	if strings.EqualFold(leftPath, rightPath) &&
		(runtime.GOOS == "windows" || pathHasCaseInsensitiveDirectory(leftPath)) {
		return strings.EqualFold(leftPath, rightPath), nil
	}
	return false, nil
}

func pathHasCaseInsensitiveDirectory(path string) bool {
	directory := filepath.Dir(path)
	for {
		parent := filepath.Dir(directory)
		if parent == directory {
			return false
		}
		alternateName := alternateCase(filepath.Base(directory))
		if alternateName != "" {
			originalInfo, originalErr := os.Lstat(directory)
			alternateInfo, alternateErr := os.Lstat(filepath.Join(parent, alternateName))
			if originalErr == nil && alternateErr == nil &&
				originalInfo.IsDir() && alternateInfo.IsDir() &&
				os.SameFile(originalInfo, alternateInfo) {
				return true
			}
		}
		directory = parent
	}
}

func alternateCase(name string) string {
	runes := []rune(name)
	for i, current := range runes {
		lower := unicode.ToLower(current)
		upper := unicode.ToUpper(current)
		switch {
		case lower != current:
			runes[i] = lower
			return string(runes)
		case upper != current:
			runes[i] = upper
			return string(runes)
		}
	}
	return ""
}

// GetActiveVersion retrieves the currently active version for a binary
func GetActiveVersion(binaryID string, dbService *repository.Service) (*database.Version, error) {
	// Get the binary
	binary, err := dbService.Binaries.GetByUserID(binaryID)
	if err != nil {
		return nil, fmt.Errorf("binary not found: %w", err)
	}

	// Get the active version
	version, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		return nil, fmt.Errorf("no active version found: %w", err)
	}

	return version, nil
}

// ListVersions retrieves all installed versions for a binary
func ListVersions(binaryID string, dbService *repository.Service) ([]*database.Installation, error) {
	// Get the binary
	binary, err := dbService.Binaries.GetByUserID(binaryID)
	if err != nil {
		return nil, fmt.Errorf("binary not found: %w", err)
	}

	// Get all installations
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to list versions: %w", err)
	}

	return installations, nil
}
