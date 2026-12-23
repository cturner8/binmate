package root

import (
	"errors"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func TestRootCommandPreRunSyncsConfiguration(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{
		Version: 1,
		Binaries: []config.Binary{
			{
				Id:       "tool",
				Name:     "Tool",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".tar.gz",
			},
		},
	}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	command := NewCommand()
	if err := command.PreRunE(command, nil); err != nil {
		t.Fatalf("root pre-run: %v", err)
	}
	if _, err := DBService.Binaries.GetByUserID("tool"); err != nil {
		t.Fatalf("get pre-run binary: %v", err)
	}
}

func TestRootCommandPreRunInitialisationErrors(t *testing.T) {
	previousService := DBService
	previousConfig := Config
	t.Cleanup(func() {
		DBService = previousService
		Config = previousConfig
	})

	command := NewCommand()
	Config = nil
	DBService = testutil.NewRepositoryService(t)
	err := command.PreRunE(command, nil)
	if err == nil || !strings.Contains(err.Error(), "configuration not initialised") {
		t.Errorf("nil config error = %v", err)
	}

	Config = &config.Config{}
	DBService = nil
	err = command.PreRunE(command, nil)
	if err == nil || !strings.Contains(err.Error(), "database service not initialised") {
		t.Errorf("nil database error = %v", err)
	}
}

func TestRootCommandPreRunReturnsSyncErrors(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{Version: 1}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})
	if err := DBService.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	command := NewCommand()
	err := command.PreRunE(command, nil)
	if err == nil || !strings.Contains(err.Error(), "sync error") {
		t.Fatalf("root sync error = %v, want wrapped sync error", err)
	}
}

func TestRootCommandRunUsesTUIRunner(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	cfg := &config.Config{}
	DBService = service
	Config = cfg
	originalRunTUI := runTUI
	t.Cleanup(func() {
		DBService = nil
		Config = nil
		runTUI = originalRunTUI
	})

	var called bool
	runTUI = func(gotService *repository.Service, gotConfig *config.Config) error {
		called = true
		if gotService != service || gotConfig != cfg {
			t.Errorf("TUI dependencies = service %p config %p, want %p %p",
				gotService, gotConfig, service, cfg)
		}
		return nil
	}

	command := NewCommand()
	if err := command.RunE(command, nil); err != nil {
		t.Fatalf("run root command: %v", err)
	}
	if !called {
		t.Error("TUI runner was not called")
	}

	runTUI = func(*repository.Service, *config.Config) error {
		return errors.New("terminal unavailable")
	}
	err := command.RunE(command, nil)
	if err == nil || !strings.Contains(err.Error(), "TUI error") ||
		!strings.Contains(err.Error(), "terminal unavailable") {
		t.Errorf("TUI failure = %v", err)
	}
}
