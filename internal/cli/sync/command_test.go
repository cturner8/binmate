package sync

import (
	"bytes"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/testutil"
)

func TestSyncCommand(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{
		Version: 1,
		Binaries: []config.Binary{
			{
				Id:       "tool",
				Name:     "Tool",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".zip",
			},
		},
	}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetOut(buffer)
	command.SetErr(buffer)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute sync command: %v", err)
	}
	if !strings.Contains(buffer.String(), "Sync complete") {
		t.Errorf("output = %q, want success message", buffer.String())
	}
	binary, err := DBService.Binaries.GetByUserID("tool")
	if err != nil {
		t.Fatalf("get synced binary: %v", err)
	}
	if binary.Name != "Tool" {
		t.Errorf("binary name = %q, want Tool", binary.Name)
	}
}

func TestSyncCommandInitialisationErrors(t *testing.T) {
	previousService := DBService
	previousConfig := Config
	t.Cleanup(func() {
		DBService = previousService
		Config = previousConfig
	})

	DBService = nil
	Config = &config.Config{}
	if err := NewCommand().Execute(); err == nil ||
		!strings.Contains(err.Error(), "database service not initialised") {
		t.Errorf("nil database error = %v", err)
	}

	DBService = testutil.NewRepositoryService(t)
	Config = nil
	if err := NewCommand().Execute(); err == nil ||
		!strings.Contains(err.Error(), "configuration not initialised") {
		t.Errorf("nil config error = %v", err)
	}
}

func TestSyncCommandReportsLogAndSyncFailures(t *testing.T) {
	t.Run("log start", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{}
		if err := DBService.Close(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})

		err := NewCommand().Execute()
		if err == nil || !strings.Contains(err.Error(), "sync start error") {
			t.Errorf("sync error = %v", err)
		}
	})

	t.Run("database sync", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{
			Binaries: []config.Binary{{
				Id:       "tool",
				Name:     "tool",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".tar.gz",
			}},
		}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})
		if _, err := DBService.DB.Exec(`
CREATE TRIGGER prevent_sync_binary
BEFORE INSERT ON binaries
BEGIN
	SELECT RAISE(FAIL, 'sync blocked');
END
`); err != nil {
			t.Fatal(err)
		}

		err := NewCommand().Execute()
		if err == nil || !strings.Contains(err.Error(), "error syncing to database") {
			t.Errorf("sync error = %v", err)
		}
		logs, logErr := DBService.Logs.GetRecent(1)
		if logErr != nil {
			t.Fatal(logErr)
		}
		if len(logs) != 1 || logs[0].OperationStatus != "failed" {
			t.Errorf("logs = %+v", logs)
		}
	})
}
