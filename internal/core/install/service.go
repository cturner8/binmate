package install

import (
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"cturner8/binmate/internal/core/crypto"
	"cturner8/binmate/internal/core/managedpath"
	v "cturner8/binmate/internal/core/version"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/providers/github"
)

// InstallBinaryResult contains the results of a binary installation
type InstallBinaryResult struct {
	Binary       *database.Binary
	Installation *database.Installation
	Version      string
}

// InstallBinary installs a specific version of a binary
func InstallBinary(binaryID string, version string, dbService *repository.Service) (result *InstallBinaryResult, err error) {
	managedDir := ""
	defer func() {
		if managedDir == "" || err == nil {
			return
		}
		if cleanupErr := os.RemoveAll(managedDir); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("failed to remove unactivated installation files: %w", cleanupErr))
		}
	}()

	// Get the binary configuration
	binaryConfig, err := dbService.Binaries.GetByUserID(binaryID)
	if err != nil {
		return nil, fmt.Errorf("binary not found: %w", err)
	}

	if binaryConfig.Provider != "github" {
		return nil, fmt.Errorf("only github provider is currently supported")
	}
	if _, err := managedpath.Component(binaryConfig.Name); err != nil {
		return nil, fmt.Errorf("invalid binary name: %w", err)
	}

	// Create HTTP client for this binary (authenticated if required)
	client, err := github.NewClientForBinary(binaryConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client: %w", err)
	}

	// Fetch release and asset information
	release, asset, err := github.FetchReleaseAsset(client, binaryConfig, version)
	if err != nil {
		return nil, fmt.Errorf("fetch failed: %w", err)
	}

	log.Printf("Fetched asset %s from release %s", asset.Name, release.TagName)

	// Download the asset
	downloadPath, err := github.DownloadAsset(client, binaryConfig.ProviderPath, asset.Id, asset.Name)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}

	// Verify downloaded archive checksum if digest is provided
	if asset.Digest != "" {
		if err := crypto.VerifyDigest(downloadPath, asset.Digest); err != nil {
			return nil, fmt.Errorf("checksum verification failed: %w", err)
		}
		log.Printf("✓ archive checksum verified")
	}

	// Resolve version (convert "latest" to actual tag name)
	resolvedVersion := version
	if version == "latest" {
		resolvedVersion = release.TagName
	}

	// Check if this version is already installed
	existingInstallation, err := dbService.Installations.Get(binaryConfig.ID, resolvedVersion)
	if err == nil {
		log.Printf("Version %s already installed", resolvedVersion)

		// Even if already installed, ensure it's set as active version
		if err := v.SwitchVersion(binaryID, resolvedVersion, dbService); err != nil {
			return nil, fmt.Errorf("failed to activate existing version: %w", err)
		}

		return &InstallBinaryResult{
			Binary:       binaryConfig,
			Installation: existingInstallation,
			Version:      resolvedVersion,
		}, nil
	} else if err != database.ErrNotFound {
		return nil, fmt.Errorf("failed to check existing installation: %w", err)
	}

	// Extract the asset
	extractDir, pathErr := getExtractPath(binaryConfig.UserID, resolvedVersion)
	if pathErr != nil {
		return nil, fmt.Errorf("failed to determine extraction directory: %w", pathErr)
	}
	if mkdirErr := os.Mkdir(extractDir, 0o755); mkdirErr != nil {
		if !os.IsExist(mkdirErr) {
			return nil, fmt.Errorf("failed to create extraction directory: %w", mkdirErr)
		}
	} else {
		managedDir = extractDir
	}
	destPath, err := ExtractAsset(downloadPath, binaryConfig, resolvedVersion)
	if err != nil {
		return nil, fmt.Errorf("extraction failed: %w", err)
	}

	log.Printf("Extracted %s to %s", downloadPath, destPath)

	// Compute checksum of extracted binary
	binaryChecksum, err := crypto.ComputeSHA256(destPath)
	if err != nil {
		return nil, fmt.Errorf("failed to compute binary checksum: %w", err)
	}

	// Get file size of extracted binary
	fileInfo, err := os.Stat(destPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get file info: %w", err)
	}

	// Create installation record
	installation := &database.Installation{
		Version:           resolvedVersion,
		InstalledPath:     destPath,
		InstalledAt:       time.Now().Unix(),
		BinaryID:          binaryConfig.ID,
		SourceURL:         asset.BrowserDownloadUrl,
		Checksum:          binaryChecksum,
		ChecksumAlgorithm: "SHA256",
		FileSize:          fileInfo.Size(),
	}

	// Persist the installation before changing the active executable.
	if _, err := v.CreateAndActivateInstallation(binaryConfig, installation, dbService); err != nil {
		if !v.CanRemoveManagedInstallation(err) {
			managedDir = ""
		}
		return nil, err
	}
	managedDir = ""

	log.Printf("Successfully installed %s version %s", binaryID, resolvedVersion)

	return &InstallBinaryResult{
		Binary:       binaryConfig,
		Installation: installation,
		Version:      resolvedVersion,
	}, nil
}

// UpdateToLatest updates a binary to the latest available version
func UpdateToLatest(binaryID string, dbService *repository.Service) (*InstallBinaryResult, error) {
	return InstallBinary(binaryID, "latest", dbService)
}
