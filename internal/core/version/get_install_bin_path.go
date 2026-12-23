package version

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func getInstallBinPath(userInstallPath string) (string, error) {
	installPath := userInstallPath
	if installPath == "" {
		if runtime.GOOS == "windows" {
			cacheDir, err := os.UserCacheDir()
			if err != nil {
				return "", fmt.Errorf("unable to find user cache directory: %s", err)
			}

			installPath = filepath.Join(cacheDir, "binmate", "bin")
		} else {
			homeDir, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("unable to find user home directory: %s", err)
			}

			installPath = filepath.Join(homeDir, ".local", "bin")
		}
	} else {
		absolutePath, err := AbsoluteInstallationPath(installPath)
		if err != nil {
			return "", fmt.Errorf("unable to resolve install path: %w", err)
		}
		installPath = absolutePath
	}

	return installPath, nil
}
