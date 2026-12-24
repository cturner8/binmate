package importcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/testutil"
)

func TestImportCommandKeepsOriginalLocation(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	sourcePath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(sourcePath, []byte("#!/bin/sh\necho tool"), 0o755); err != nil {
		t.Fatalf("write import source: %v", err)
	}

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetArgs([]string{
		sourcePath,
		"--name", "tool",
		"--version", "v1.2.3",
		"--keep-location",
	})
	command.SetOut(buffer)
	command.SetErr(buffer)

	if err := command.Execute(); err != nil {
		t.Fatalf("execute import command: %v", err)
	}
	if !strings.Contains(buffer.String(), "Binary tool imported successfully") {
		t.Errorf("output = %q, want success message", buffer.String())
	}

	binary, err := DBService.Binaries.GetByUserID("tool")
	if err != nil {
		t.Fatalf("get imported binary: %v", err)
	}
	installation, err := DBService.Installations.Get(binary.ID, "v1.2.3")
	if err != nil {
		t.Fatalf("get imported installation: %v", err)
	}
	if installation.InstalledPath != sourcePath {
		t.Errorf("installed path = %q, want %q", installation.InstalledPath, sourcePath)
	}
	activeVersion, err := DBService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("get active version: %v", err)
	}
	if activeVersion.SymlinkPath != "" {
		t.Errorf("keep-location symlink path = %q, want empty", activeVersion.SymlinkPath)
	}
}

func TestImportCommandValidation(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	tests := []struct {
		name      string
		args      []string
		wantError string
	}{
		{
			name:      "missing path",
			wantError: "accepts 1 arg",
		},
		{
			name:      "too many paths",
			args:      []string{"one", "two"},
			wantError: "accepts 1 arg",
		},
		{
			name:      "missing name and URL",
			args:      []string{"/tmp/tool"},
			wantError: "please provide either a name",
		},
		{
			name:      "missing source",
			args:      []string{"/tmp/missing-tool", "--name", "tool"},
			wantError: "file not found",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command := NewCommand()
			command.SetArgs(test.args)
			_, err := command.ExecuteC()
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("command error = %v, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func TestImportCommandReportsAssociatedGitHubBinary(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})
	source := testutil.NewExecutable(t, "tool", "#!/bin/sh\necho tool\n")
	url := "https://github.com/owner/repo/releases/download/v1.0.0/tool_linux_amd64.tar.gz"

	result := testutil.ExecuteCommand(t, NewCommand(), source, "--url", url)
	if result.Err != nil {
		t.Fatalf("import command: %v", result.Err)
	}
	if !strings.Contains(string(result.Output), "associated with GitHub repository") {
		t.Errorf("output = %q", result.Output)
	}
}
