package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestLoadBinariesCommand(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := &database.Binary{UserID: "tool", Name: "Tool", Provider: "local", Format: "binary"}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}

	message, ok := loadBinaries(service)().(binariesLoadedMsg)
	if !ok {
		t.Fatal("loadBinaries did not return binariesLoadedMsg")
	}
	if message.err != nil {
		t.Fatalf("loadBinaries error: %v", message.err)
	}
	if len(message.binaries) != 1 || message.binaries[0].Binary.ID != binary.ID {
		t.Errorf("loaded binaries = %+v", message.binaries)
	}
}

func TestResolveGitHubTokenCommand(t *testing.T) {
	for _, key := range []string{
		"BINMATE_GITHUB_ASKPASS",
		"GITHUB_ASKPASS",
		"BINMATE_GITHUB_TOKEN",
		"GITHUB_TOKEN",
	} {
		t.Setenv(key, "")
	}

	message, ok := resolveGithubTokenCmd()().(githubTokenResolvedMsg)
	if !ok {
		t.Fatal("resolveGithubTokenCmd did not return githubTokenResolvedMsg")
	}
	if message.err != nil {
		t.Fatalf("resolve token: %v", message.err)
	}
	if message.token != "" {
		t.Errorf("token = %q, want empty", message.token)
	}
}

func TestInitBatchesStartupCommands(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	for _, test := range []struct {
		name      string
		mode      string
		wantCount int
	}{
		{name: "startup token resolution", mode: "startup", wantCount: 2},
		{name: "on-demand token resolution", mode: "always", wantCount: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := initialModel(service, &config.Config{
				TUI: config.TUIConfig{AskpassMode: test.mode},
			})
			message := model.Init()()
			if test.wantCount == 1 {
				if _, ok := message.(binariesLoadedMsg); !ok {
					t.Fatalf("Init single command returned %T, want binariesLoadedMsg", message)
				}
				return
			}
			batch, ok := message.(tea.BatchMsg)
			if !ok {
				t.Fatalf("Init batch returned %T, want tea.BatchMsg", message)
			}
			if len(batch) != test.wantCount {
				t.Errorf("startup commands = %d, want %d", len(batch), test.wantCount)
			}
		})
	}
}
