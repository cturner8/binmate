package version

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
			selectedAtDestination, compareErr := sameResolvedPath(targetInstallPath, installation.InstalledPath)
			if compareErr != nil {
				return "", fmt.Errorf("unable to compare selected version: %w", compareErr)
			}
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
	if runtime.GOOS == "windows" {
		return strings.EqualFold(leftPath, rightPath), nil
	}
	return leftPath == rightPath, nil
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
