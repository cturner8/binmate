package versions

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestVersionsCommandListsActiveVersion(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{
		TUI: config.TUIConfig{DateFormat: "2006-01-02"},
	}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	binary := &database.Binary{
		UserID:   "tool",
		Name:     "tool",
		Provider: "github",
	}
	if err := DBService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1.2.3",
		InstalledPath:     "/tmp/tool",
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
		FileSize:          10,
		InstalledAt:       86400,
	}
	if err := DBService.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}
	if err := DBService.Versions.Set(binary.ID, installation.ID, "/tmp/bin/tool"); err != nil {
		t.Fatalf("set active version: %v", err)
	}

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetArgs([]string{"--binary", "tool"})
	command.SetOut(buffer)
	command.SetErr(buffer)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute versions command: %v", err)
	}
	for _, value := range []string{
		"Versions for tool:",
		"* v1.2.3",
	} {
		if !strings.Contains(buffer.String(), value) {
			t.Errorf("output is missing %q: %s", value, buffer.String())
		}
	}
	if !regexp.MustCompile(`\d{4}-\d{2}-\d{2}`).MatchString(buffer.String()) {
		t.Errorf("output is missing configured date format: %s", buffer.String())
	}
}

func TestVersionsCommandErrors(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	command := NewCommand()
	command.SetArgs([]string{"--binary", "missing"})
	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "failed to list versions") {
		t.Errorf("missing binary error = %v", err)
	}

	command = NewCommand()
	err = command.Execute()
	if err == nil {
		t.Error("missing binary flag should fail")
	}
}
