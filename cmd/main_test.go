package cmd

import (
	"bytes"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"cturner8/binmate/internal/cli/add"
	"cturner8/binmate/internal/cli/check"
	configcmd "cturner8/binmate/internal/cli/config"
	importcmd "cturner8/binmate/internal/cli/import"
	"cturner8/binmate/internal/cli/install"
	"cturner8/binmate/internal/cli/list"
	"cturner8/binmate/internal/cli/remove"
	"cturner8/binmate/internal/cli/root"
	switchcmd "cturner8/binmate/internal/cli/switch"
	"cturner8/binmate/internal/cli/sync"
	"cturner8/binmate/internal/cli/update"
	"cturner8/binmate/internal/cli/versions"
)

func TestRootVersionFlag_Long(t *testing.T) {
	SetBuildMetadata("v1.2.3", "abc123", "2026-02-14T11:00:00Z")

	buf := new(bytes.Buffer)
	rootCmd.SetOut(buf)
	rootCmd.SetErr(buf)
	rootCmd.SetArgs([]string{"--version"})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("command failed: %v", err)
	}

	if got := buf.String(); got != "binmate v1.2.3\n" {
		t.Fatalf("output = %q, want %q", got, "binmate v1.2.3\n")
	}
}

func TestRootVersionFlag_Short(t *testing.T) {
	SetBuildMetadata("v1.2.3", "abc123", "2026-02-14T11:00:00Z")

	buf := new(bytes.Buffer)
	rootCmd.SetOut(buf)
	rootCmd.SetErr(buf)
	rootCmd.SetArgs([]string{"-v"})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("command failed: %v", err)
	}

	if got := buf.String(); got != "binmate v1.2.3\n" {
		t.Fatalf("output = %q, want %q", got, "binmate v1.2.3\n")
	}
}

func TestPersistentDatabaseLifecycle(t *testing.T) {
	home := t.TempDir()
	configHome := filepath.Join(home, "config")
	if err := os.MkdirAll(configHome, 0o755); err != nil {
		t.Fatalf("create config home: %v", err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "cache"))
	t.Setenv("BINMATE_CONFIG_PATH", "")

	previousShowVersion := showVersion
	previousService := dbService
	previousCfg := cfg
	previousLogger := slog.Default()
	previousRootConfig, previousRootService := root.Config, root.DBService
	previousInstallConfig, previousInstallService := install.Config, install.DBService
	previousSyncConfig, previousSyncService := sync.Config, sync.DBService
	previousAddConfig, previousAddService := add.Config, add.DBService
	previousListConfig, previousListService := list.Config, list.DBService
	previousRemoveConfig, previousRemoveService := remove.Config, remove.DBService
	previousSwitchConfig, previousSwitchService := switchcmd.Config, switchcmd.DBService
	previousUpdateConfig, previousUpdateService := update.Config, update.DBService
	previousImportConfig, previousImportService := importcmd.Config, importcmd.DBService
	previousConfigCmdConfig, previousConfigCmdService := configcmd.Config, configcmd.DBService
	previousVersionsConfig, previousVersionsService := versions.Config, versions.DBService
	previousCheckConfig, previousCheckService := check.Config, check.DBService
	showVersion = false
	dbService = nil
	t.Cleanup(func() {
		showVersion = previousShowVersion
		if dbService != nil {
			_ = dbService.Close()
		}
		cfg = previousCfg
		dbService = previousService
		slog.SetDefault(previousLogger)
		root.Config, root.DBService = previousRootConfig, previousRootService
		install.Config, install.DBService = previousInstallConfig, previousInstallService
		sync.Config, sync.DBService = previousSyncConfig, previousSyncService
		add.Config, add.DBService = previousAddConfig, previousAddService
		list.Config, list.DBService = previousListConfig, previousListService
		remove.Config, remove.DBService = previousRemoveConfig, previousRemoveService
		switchcmd.Config, switchcmd.DBService = previousSwitchConfig, previousSwitchService
		update.Config, update.DBService = previousUpdateConfig, previousUpdateService
		importcmd.Config, importcmd.DBService = previousImportConfig, previousImportService
		configcmd.Config, configcmd.DBService = previousConfigCmdConfig, previousConfigCmdService
		versions.Config, versions.DBService = previousVersionsConfig, previousVersionsService
		check.Config, check.DBService = previousCheckConfig, previousCheckService
	})

	rootCmd.PersistentPreRun(rootCmd, nil)
	if dbService == nil {
		t.Fatal("persistent pre-run did not initialise the database service")
	}
	if err := dbService.DB.Ping(); err != nil {
		t.Fatalf("database is not open after pre-run: %v", err)
	}
	if root.Config != &cfg || root.DBService != dbService {
		t.Error("root command dependencies were not injected")
	}
	if add.Config != &cfg || add.DBService != dbService {
		t.Error("add command dependencies were not injected")
	}

	rootCmd.PersistentPostRun(rootCmd, nil)
	if err := dbService.DB.Ping(); err == nil {
		t.Error("database remained open after post-run")
	}
	dbService = nil
}

func TestVersionFlagBypassesDatabaseLifecycle(t *testing.T) {
	previousShowVersion := showVersion
	previousService := dbService
	showVersion = true
	dbService = nil
	t.Cleanup(func() {
		showVersion = previousShowVersion
		dbService = previousService
	})

	rootCmd.PersistentPreRun(rootCmd, nil)
	if dbService != nil {
		t.Error("version-only invocation initialised the database service")
	}
	rootCmd.PersistentPostRun(rootCmd, nil)
}

func TestExecuteReturnsAfterSuccessfulCommand(t *testing.T) {
	previousArgs := os.Args
	rootCmd.SetArgs([]string{"--version"})
	t.Cleanup(func() {
		os.Args = previousArgs
		rootCmd.SetArgs(nil)
	})

	var output bytes.Buffer
	rootCmd.SetOut(&output)
	Execute()
	if output.Len() == 0 {
		t.Error("Execute did not run the version command")
	}
}

func TestExecuteExitsOnCommandFailure(t *testing.T) {
	if os.Getenv("BINMATE_TEST_EXECUTE_FAILURE") == "1" {
		rootCmd.SetArgs([]string{"--invalid-flag"})
		Execute()
		return
	}

	command := exec.Command(os.Args[0], "-test.run=^TestExecuteExitsOnCommandFailure$")
	command.Env = append(os.Environ(), "BINMATE_TEST_EXECUTE_FAILURE=1")
	err := command.Run()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		t.Errorf("Execute exit = %v, want status 1", err)
	}
}
