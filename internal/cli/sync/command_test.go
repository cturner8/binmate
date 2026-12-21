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
