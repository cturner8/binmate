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

	if _, err := activateAndPersistInstallation(binary, installation, dbService); err != nil {
		return err
	}

	log.Printf("Switched %s to version %s", binaryID, version)
	return nil
}

// SetActiveInstallation validates and activates an installation without updating its version record.
func SetActiveInstallation(binary *database.Binary, installation *database.Installation, dbService *repository.Service) (string, error) {
	symlinkPath, snapshot, err := prepareActiveInstallation(binary, installation, dbService)
	if err != nil {
		return "", err
	}
	if err := snapshot.commit(); err != nil {
		log.Printf("Warning: failed to remove activation backup %s: %v", snapshot.backupPath, err)
	}
	return symlinkPath, nil
}

func activateAndPersistInstallation(binary *database.Binary, installation *database.Installation, dbService *repository.Service) (string, error) {
	symlinkPath, snapshot, err := prepareActiveInstallation(binary, installation, dbService)
	if err != nil {
		return "", err
	}
	return persistActiveInstallation(binary, installation, symlinkPath, snapshot, dbService)
}

func persistActiveInstallation(binary *database.Binary, installation *database.Installation, symlinkPath string, snapshot *activationSnapshot, dbService *repository.Service) (string, error) {
	if err := dbService.Versions.Set(binary.ID, installation.ID, symlinkPath); err != nil {
		return "", restoreActivationAfterFailure(
			snapshot,
			fmt.Errorf("failed to update version record: %w", err),
		)
	}
	if err := snapshot.commit(); err != nil {
		log.Printf("Warning: failed to remove activation backup %s: %v", snapshot.backupPath, err)
	}
	return symlinkPath, nil
}

func prepareActiveInstallation(binary *database.Binary, installation *database.Installation, dbService *repository.Service) (string, *activationSnapshot, error) {
	resolvedPath, err := ResolveInstallationPath(installation.InstalledPath)
	if err != nil {
		return "", nil, fmt.Errorf("unable to resolve version path: %w", err)
	}
	installation.InstalledPath = resolvedPath

	if installation.Checksum != "" {
		if installation.ChecksumAlgorithm == "" {
			return "", nil, fmt.Errorf("failed to verify version %s: checksum algorithm is missing", installation.Version)
		}
		digest := strings.ToLower(installation.ChecksumAlgorithm) + ":" + installation.Checksum
		if err := crypto.VerifyDigest(installation.InstalledPath, digest); err != nil {
			return "", nil, fmt.Errorf("version %s does not match its recorded checksum: %w", installation.Version, err)
		}
	}

	// Handle optional InstallPath
	customInstallPath := ""
	if binary.InstallPath != nil {
		absoluteInstallPath, resolveErr := AbsoluteInstallationPath(*binary.InstallPath)
		if resolveErr != nil {
			return "", nil, fmt.Errorf("unable to resolve install path: %w", resolveErr)
		}
		customInstallPath = absoluteInstallPath
		if absoluteInstallPath != *binary.InstallPath {
			originalInstallPath := binary.InstallPath
			binary.InstallPath = &absoluteInstallPath
			if updateErr := dbService.Binaries.Update(binary); updateErr != nil {
				binary.InstallPath = originalInstallPath
				return "", nil, fmt.Errorf("failed to persist resolved install path: %w", updateErr)
			}
		}
	}

	installPath, err := getInstallBinPath(customInstallPath)
	if err != nil {
		return "", nil, fmt.Errorf("unable to resolve install path: %w", err)
	}
	if err := os.MkdirAll(installPath, 0o755); err != nil {
		return "", nil, fmt.Errorf("unable to create install path: %w", err)
	}
	installPath, err = ResolveInstallationPath(installPath)
	if err != nil {
		return "", nil, fmt.Errorf("unable to resolve install path: %w", err)
	}
	symlinkName, err := activeBinaryName(binary.Name, binary.Alias)
	if err != nil {
		return "", nil, err
	}
	targetInstallPath := filepath.Join(installPath, symlinkName)
	targetInfo, targetErr := os.Lstat(targetInstallPath)
	if targetErr != nil && !errors.Is(targetErr, os.ErrNotExist) {
		return "", nil, fmt.Errorf("unable to inspect install path: %w", targetErr)
	}
	if targetErr == nil && targetInfo.Mode()&os.ModeSymlink != 0 {
		installations, listErr := dbService.Installations.ListByBinary(binary.ID)
		if listErr != nil {
			return "", nil, fmt.Errorf("failed to list installed versions: %w", listErr)
		}
		for _, other := range installations {
			if other.ID == installation.ID {
				continue
			}
			samePath, compareErr := sameUnresolvedPath(targetInstallPath, other.InstalledPath)
			if compareErr != nil {
				return "", nil, fmt.Errorf("unable to compare installed version %s: %w", other.Version, compareErr)
			}
			if samePath {
				selectedAtDestination, compareErr := sameResolvedPath(targetInstallPath, installation.InstalledPath)
				if compareErr != nil {
					return "", nil, fmt.Errorf("unable to compare selected version: %w", compareErr)
				}
				if !selectedAtDestination {
					return "", nil, fmt.Errorf("cannot activate version %s because it would overwrite in-place version %s", installation.Version, other.Version)
				}
			}
		}
	} else if targetErr == nil {
		targetInfo, targetErr = os.Stat(targetInstallPath)
		if targetErr != nil {
			return "", nil, fmt.Errorf("unable to inspect install path: %w", targetErr)
		}
		if targetInfo.Mode().IsRegular() {
			selectedInfo, statErr := os.Stat(installation.InstalledPath)
			if statErr != nil {
				return "", nil, fmt.Errorf("unable to inspect selected version: %w", statErr)
			}
			selectedAtDestination := os.SameFile(targetInfo, selectedInfo)
			if !selectedAtDestination {
				installations, listErr := dbService.Installations.ListByBinary(binary.ID)
				if listErr != nil {
					return "", nil, fmt.Errorf("failed to list installed versions: %w", listErr)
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
						return "", nil, fmt.Errorf("unable to inspect installed version %s: %w", other.Version, statErr)
					}
					if otherInfo.Mode().IsRegular() {
						samePath, compareErr := sameResolvedPath(targetInstallPath, other.InstalledPath)
						if compareErr != nil {
							return "", nil, fmt.Errorf("unable to compare installed version %s: %w", other.Version, compareErr)
						}
						if samePath {
							return "", nil, fmt.Errorf("cannot activate version %s because it would overwrite in-place version %s", installation.Version, other.Version)
						}
					}
				}
			}
		}
	}

	if targetErr == nil && targetInfo.Mode().IsRegular() {
		selectedInfo, statErr := os.Stat(installation.InstalledPath)
		if statErr != nil {
			return "", nil, fmt.Errorf("unable to inspect selected version: %w", statErr)
		}
		if os.SameFile(targetInfo, selectedInfo) {
			samePath, compareErr := sameResolvedPath(targetInstallPath, installation.InstalledPath)
			if compareErr != nil {
				return "", nil, fmt.Errorf("unable to compare selected version: %w", compareErr)
			}
			symlinkPath := targetInstallPath
			if samePath {
				symlinkPath = ""
			}
			return symlinkPath, &activationSnapshot{path: targetInstallPath, unchanged: true}, nil
		}
	}

	snapshot, err := captureActivationSnapshot(targetInstallPath)
	if err != nil {
		return "", nil, fmt.Errorf("failed to preserve current install path: %w", err)
	}

	// Update the symlink
	symlinkPath, err := SetActiveVersion(installation.InstalledPath, customInstallPath, binary.Name, binary.Alias)
	if err != nil {
		return "", nil, restoreActivationAfterFailure(
			snapshot,
			fmt.Errorf("failed to set active version: %w", err),
		)
	}

	return symlinkPath, snapshot, nil
}

// CreateAndActivateInstallation persists and activates an installation before recording it as active.
func CreateAndActivateInstallation(binary *database.Binary, installation *database.Installation, dbService *repository.Service) (string, error) {
	resolvedPath, err := ResolveInstallationPath(installation.InstalledPath)
	if err != nil {
		return "", newManagedInstallationError(
			fmt.Errorf("failed to resolve installation path: %w", err), true,
		)
	}
	installation.InstalledPath = resolvedPath

	if err := dbService.Installations.Create(installation); err != nil {
		return "", newManagedInstallationError(
			fmt.Errorf("failed to save installation: %w", err), true,
		)
	}

	symlinkPath, err := activateAndPersistInstallation(binary, installation, dbService)
	if err == nil {
		return symlinkPath, nil
	}

	return "", rollbackFailedInstallation(installation, dbService, err)
}

func rollbackFailedInstallation(installation *database.Installation, dbService *repository.Service, err error) error {
	activationErr := fmt.Errorf("failed to activate installation: %w", err)
	var rollbackErr *activationRollbackFailure
	if errors.As(err, &rollbackErr) {
		return newManagedInstallationError(activationErr, false)
	}
	if rollbackErr := dbService.Installations.Delete(installation.ID); rollbackErr != nil {
		return newManagedInstallationError(
			errors.Join(
				activationErr,
				fmt.Errorf("failed to remove unactivated installation: %w", rollbackErr),
			),
			false,
		)
	}

	return newManagedInstallationError(activationErr, true)
}

type managedInstallationError struct {
	err              error
	canRemovePayload bool
}

func newManagedInstallationError(err error, canRemovePayload bool) error {
	return &managedInstallationError{err: err, canRemovePayload: canRemovePayload}
}

func (err *managedInstallationError) Error() string {
	return err.err.Error()
}

func (err *managedInstallationError) Unwrap() error {
	return err.err
}

type activationRollbackFailure struct {
	err error
}

func (err *activationRollbackFailure) Error() string {
	return err.err.Error()
}

func (err *activationRollbackFailure) Unwrap() error {
	return err.err
}

func restoreActivationAfterFailure(snapshot *activationSnapshot, activationErr error) error {
	restoreErr := snapshot.restore()
	if restoreErr == nil {
		return activationErr
	}
	return &activationRollbackFailure{
		err: errors.Join(activationErr, restoreErr),
	}
}

// CanRemoveManagedInstallation reports whether a failed activation left no installation row.
func CanRemoveManagedInstallation(err error) bool {
	var installationErr *managedInstallationError
	return errors.As(err, &installationErr) && installationErr.canRemovePayload
}

type activationSnapshot struct {
	path          string
	backupPath    string
	symlinkTarget string
	existed       bool
	regularFile   bool
	unchanged     bool
}

func captureActivationSnapshot(path string) (*activationSnapshot, error) {
	snapshot := &activationSnapshot{path: path}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return snapshot, nil
	}
	if err != nil {
		return nil, err
	}
	snapshot.existed = true
	if info.Mode()&os.ModeSymlink != 0 {
		snapshot.symlinkTarget, err = os.Readlink(path)
		return snapshot, err
	}
	if !info.Mode().IsRegular() {
		snapshot.unchanged = true
		return snapshot, nil
	}

	backup, err := os.CreateTemp(filepath.Dir(path), ".binmate-active-backup-*")
	if err != nil {
		return nil, err
	}
	backupPath := backup.Name()
	if closeErr := backup.Close(); closeErr != nil {
		_ = os.Remove(backupPath)
		return nil, closeErr
	}
	if err := os.Remove(backupPath); err != nil {
		return nil, err
	}
	if err := os.Link(path, backupPath); err != nil {
		return nil, err
	}
	snapshot.backupPath = backupPath
	snapshot.regularFile = true
	return snapshot, nil
}

func (snapshot *activationSnapshot) restore() error {
	if snapshot.unchanged {
		return nil
	}
	if err := os.Remove(snapshot.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove new active path: %w", err)
	}
	if !snapshot.existed {
		return nil
	}
	if snapshot.regularFile {
		if err := os.Rename(snapshot.backupPath, snapshot.path); err != nil {
			return fmt.Errorf("failed to restore previous active file %s: %w", snapshot.path, err)
		}
		return nil
	}
	if snapshot.symlinkTarget != "" {
		if err := os.Symlink(snapshot.symlinkTarget, snapshot.path); err != nil {
			return fmt.Errorf("failed to restore previous active symlink %s: %w", snapshot.path, err)
		}
	}
	return nil
}

func (snapshot *activationSnapshot) commit() error {
	if snapshot.backupPath == "" {
		return nil
	}
	return os.Remove(snapshot.backupPath)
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

func sameUnresolvedPath(left string, right string) (bool, error) {
	leftPath, err := AbsoluteInstallationPath(left)
	if err != nil {
		return false, err
	}
	rightPath, err := AbsoluteInstallationPath(right)
	if err != nil {
		return false, err
	}
	leftInfo, err := os.Lstat(leftPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rightInfo, err := os.Lstat(rightPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !os.SameFile(leftInfo, rightInfo) {
		return false, nil
	}

	leftParent, leftName, err := splitFinalPathComponent(leftPath)
	if err != nil {
		return false, err
	}
	rightParent, rightName, err := splitFinalPathComponent(rightPath)
	if err != nil {
		return false, err
	}
	leftParent, err = filepath.EvalSymlinks(leftParent)
	if err != nil {
		return false, err
	}
	rightParent, err = filepath.EvalSymlinks(rightParent)
	if err != nil {
		return false, err
	}
	caseInsensitive := runtime.GOOS == "windows" ||
		pathHasCaseInsensitiveDirectory(leftPath) ||
		pathHasCaseInsensitiveDirectory(rightPath)
	parentsEqual := leftParent == rightParent ||
		(strings.EqualFold(leftParent, rightParent) &&
			caseInsensitive)
	namesEqual := leftName == rightName ||
		(strings.EqualFold(leftName, rightName) &&
			caseInsensitive)
	return parentsEqual && namesEqual, nil
}

func splitFinalPathComponent(path string) (string, string, error) {
	end := len(path)
	for end > 0 && os.IsPathSeparator(path[end-1]) {
		end--
	}
	if end == 0 {
		return "", "", fmt.Errorf("path has no final component: %s", path)
	}
	separator := end - 1
	for separator >= 0 && !os.IsPathSeparator(path[separator]) {
		separator--
	}
	name := path[separator+1 : end]
	parent := path[:separator+1]
	if parent == "" {
		parent = "."
	}
	return parent, name, nil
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
