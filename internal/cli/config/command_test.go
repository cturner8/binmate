package configcmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
)

func TestConfigCommandHumanReadable(t *testing.T) {
	Config = &config.Config{
		Version: 1,
		Binaries: []config.Binary{
			{
				Id:       "gh",
				Name:     "GitHub CLI",
				Provider: "github",
				Path:     "cli/cli",
			},
		},
	}
	t.Cleanup(func() { Config = nil })

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetOut(buffer)
	command.SetErr(buffer)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute config command: %v", err)
	}

	for _, value := range []string{
		"binmate Configuration",
		"Binaries: 1",
		"gh",
		"GitHub CLI",
		"github:cli/cli",
	} {
		if !strings.Contains(buffer.String(), value) {
			t.Errorf("output is missing %q: %s", value, buffer.String())
		}
	}
}

func TestConfigCommandJSON(t *testing.T) {
	Config = &config.Config{
		Version:  2,
		LogLevel: "debug",
		Binaries: []config.Binary{{Id: "tool", Name: "Tool"}},
	}
	t.Cleanup(func() { Config = nil })

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetArgs([]string{"--json"})
	command.SetOut(buffer)
	command.SetErr(buffer)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute config command: %v", err)
	}

	var decoded config.Config
	if err := json.Unmarshal(buffer.Bytes(), &decoded); err != nil {
		t.Fatalf("decode config output: %v\n%s", err, buffer.String())
	}
	if decoded.Version != 2 || decoded.LogLevel != "debug" || len(decoded.Binaries) != 1 {
		t.Errorf("decoded config = %+v", decoded)
	}
}

func TestConfigCommandRequiresConfiguration(t *testing.T) {
	Config = nil
	command := NewCommand()

	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "configuration not initialised") {
		t.Fatalf("config command error = %v, want initialisation error", err)
	}
}
