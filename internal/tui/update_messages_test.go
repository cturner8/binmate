package tui

import (
	"errors"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestUpdateVersionsLoadedMessage(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	installation := &database.Installation{ID: 4, Version: "v1"}

	updated, _ := state.Update(versionsLoadedMsg{
		installations: []*database.Installation{installation},
	})
	result := updated.(model)
	if result.loading {
		t.Error("loading = true, want false")
	}
	if len(result.installations) != 1 || result.installations[0].ID != installation.ID {
		t.Errorf("installations = %+v", result.installations)
	}

	updated, _ = state.Update(versionsLoadedMsg{err: errors.New("load failed")})
	result = updated.(model)
	if result.errorMessage != "load failed" {
		t.Errorf("error = %q, want load failed", result.errorMessage)
	}
}

func TestUpdateBinaryOperationMessages(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := &database.Binary{ID: 1, UserID: "tool", Name: "Tool"}
	installation := &database.Installation{ID: 7, Version: "v1.2.3"}

	t.Run("saved binary", func(t *testing.T) {
		state := initialModel(service, &config.Config{})
		state.currentView = viewAddBinaryForm
		updated, command := state.Update(binarySavedMsg{binary: binary})
		result := updated.(model)
		if result.currentView != viewBinariesList || !result.loading {
			t.Errorf("saved state = view %v loading %v", result.currentView, result.loading)
		}
		if command == nil || !strings.Contains(result.successMessage, "Tool") {
			t.Errorf("saved result command=%v message=%q", command, result.successMessage)
		}
	})

	t.Run("installed binary", func(t *testing.T) {
		state := initialModel(service, &config.Config{})
		state.currentView = viewInstallBinary
		state.selectedBinary = binary
		state.installReturnView = viewVersions
		state.installingInProgress = true
		updated, command := state.Update(binaryInstalledMsg{
			binary:       binary,
			installation: installation,
		})
		result := updated.(model)
		if result.currentView != viewVersions || result.installingInProgress || !result.loading {
			t.Errorf("installed state = view %v progress %v loading %v", result.currentView, result.installingInProgress, result.loading)
		}
		if command == nil || !strings.Contains(result.successMessage, "v1.2.3") {
			t.Errorf("installed result command=%v message=%q", command, result.successMessage)
		}
	})

	t.Run("updated binary", func(t *testing.T) {
		state := initialModel(service, &config.Config{})
		updated, command := state.Update(binaryUpdatedMsg{
			binaryID:   "tool",
			oldVersion: "v1",
			newVersion: "v2",
		})
		result := updated.(model)
		if command == nil || !strings.Contains(result.successMessage, "v1") ||
			!strings.Contains(result.successMessage, "v2") {
			t.Errorf("updated result command=%v message=%q", command, result.successMessage)
		}

		updated, _ = state.Update(binaryUpdatedMsg{
			binaryID:   "tool",
			oldVersion: "v2",
			newVersion: "v2",
		})
		result = updated.(model)
		if !strings.Contains(result.successMessage, "already up to date") {
			t.Errorf("up-to-date message = %q", result.successMessage)
		}
	})

	t.Run("removed binary", func(t *testing.T) {
		state := initialModel(service, &config.Config{})
		updated, command := state.Update(binaryRemovedMsg{binaryID: "tool"})
		result := updated.(model)
		if command == nil || !strings.Contains(result.successMessage, "removed") {
			t.Errorf("removed result command=%v message=%q", command, result.successMessage)
		}
	})

	t.Run("imported binary", func(t *testing.T) {
		state := initialModel(service, &config.Config{})
		state.currentView = viewImportBinary
		updated, command := state.Update(binaryImportedMsg{binary: binary})
		result := updated.(model)
		if result.currentView != viewBinariesList || command == nil {
			t.Errorf("imported state = view %v command %v", result.currentView, command)
		}
		if !strings.Contains(result.successMessage, "tool") {
			t.Errorf("imported message = %q", result.successMessage)
		}
	})
}

func TestUpdateOperationErrorsClearSuccess(t *testing.T) {
	messages := []struct {
		name string
		msg  any
	}{
		{name: "save", msg: binarySavedMsg{err: errors.New("save failed")}},
		{name: "install", msg: binaryInstalledMsg{err: errors.New("install failed")}},
		{name: "update", msg: binaryUpdatedMsg{err: errors.New("update failed")}},
		{name: "remove", msg: binaryRemovedMsg{err: errors.New("remove failed")}},
		{name: "import", msg: binaryImportedMsg{err: errors.New("import failed")}},
		{name: "switch", msg: versionSwitchedMsg{err: errors.New("switch failed")}},
		{name: "delete", msg: versionDeletedMsg{err: errors.New("delete failed")}},
	}

	for _, test := range messages {
		t.Run(test.name, func(t *testing.T) {
			state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
			state.selectedBinary = &database.Binary{ID: 1}
			state.successMessage = "old success"
			updated, _ := state.Update(test.msg)
			result := updated.(model)
			if result.errorMessage == "" {
				t.Error("error message is empty")
			}
			if result.successMessage != "" {
				t.Errorf("success message = %q, want empty", result.successMessage)
			}
		})
	}
}

func TestUpdateCheckMessages(t *testing.T) {
	tests := []struct {
		name       string
		message    updateCheckMsg
		wantOutput string
	}{
		{
			name: "not installed",
			message: updateCheckMsg{
				binaryID:       "tool",
				currentVersion: "none",
				latestVersion:  "v2",
				hasUpdate:      true,
				neverInstalled: true,
			},
			wantOutput: "No version installed",
		},
		{
			name: "no active version",
			message: updateCheckMsg{
				binaryID:       "tool",
				currentVersion: "none",
				latestVersion:  "v2",
				hasUpdate:      true,
			},
			wantOutput: "No active version",
		},
		{
			name: "update available",
			message: updateCheckMsg{
				binaryID:       "tool",
				currentVersion: "v1",
				latestVersion:  "v2",
				hasUpdate:      true,
			},
			wantOutput: "Update available",
		},
		{
			name: "latest installed",
			message: updateCheckMsg{
				binaryID:        "tool",
				currentVersion:  "v1",
				latestVersion:   "v2",
				latestInstalled: true,
			},
			wantOutput: "installed but not active",
		},
		{
			name: "up to date",
			message: updateCheckMsg{
				binaryID:       "tool",
				currentVersion: "v2",
				latestVersion:  "v2",
			},
			wantOutput: "up to date",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
			state.loading = true
			updated, _ := state.Update(test.message)
			result := updated.(model)
			if result.loading {
				t.Error("loading = true, want false")
			}
			if !strings.Contains(result.successMessage, test.wantOutput) {
				t.Errorf("success message = %q, want %q", result.successMessage, test.wantOutput)
			}
		})
	}
}

func TestUpdateConfigAndVersionMessages(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	state := initialModel(service, &config.Config{})
	updated, command := state.Update(configSyncedMsg{})
	result := updated.(model)
	if command == nil || !strings.Contains(result.successMessage, "Configuration synced") {
		t.Errorf("config sync result command=%v message=%q", command, result.successMessage)
	}

	state.selectedBinary = &database.Binary{ID: 1}
	updated, command = state.Update(versionSwitchedMsg{
		installation: &database.Installation{ID: 2, Version: "v2"},
	})
	result = updated.(model)
	if command == nil || result.successMessage != "Switched to version v2" {
		t.Errorf("switch result command=%v message=%q", command, result.successMessage)
	}

	updated, command = state.Update(versionDeletedMsg{installationID: 2})
	result = updated.(model)
	if command == nil || result.successMessage != "Version deleted successfully" {
		t.Errorf("delete result command=%v message=%q", command, result.successMessage)
	}
}

func TestUpdateGitHubAndTokenMessages(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.githubLoading = true

	updated, _ := state.Update(githubRepoInfoMsg{
		info: &githubRepositoryInfo{FullName: "owner/repo"},
	})
	result := updated.(model)
	if result.githubLoading || result.githubRepoInfo == nil {
		t.Errorf("repository state = loading %v info %+v", result.githubLoading, result.githubRepoInfo)
	}

	updated, _ = result.Update(githubAvailableVersionsMsg{
		versions: []githubReleaseInfo{{TagName: "v1"}},
	})
	result = updated.(model)
	if len(result.githubAvailableVers) != 1 || result.selectedAvailableVersionIdx != 0 {
		t.Errorf("available versions = %+v", result.githubAvailableVers)
	}

	updated, _ = result.Update(githubReleaseNotesMsg{
		release: &githubReleaseInfo{TagName: "v1"},
	})
	result = updated.(model)
	if result.githubReleaseInfo == nil {
		t.Error("release info was not stored")
	}

	updated, _ = result.Update(githubRepoStarredMsg{})
	result = updated.(model)
	if result.successMessage != "Repository starred successfully" {
		t.Errorf("star success message = %q", result.successMessage)
	}

	updated, _ = result.Update(githubTokenResolvedMsg{token: "token"})
	result = updated.(model)
	if !result.githubTokenResolved || result.resolvedGithubToken != "token" {
		t.Errorf("token state = resolved %v token %q", result.githubTokenResolved, result.resolvedGithubToken)
	}
}
