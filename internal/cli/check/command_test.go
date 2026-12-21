package check

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestCheckCommandReportsVersionState(t *testing.T) {
	tests := []struct {
		name             string
		installedVersion string
		wantOutput       string
	}{
		{
			name:       "not installed",
			wantOutput: "No version currently installed. Latest version: v2.0.0",
		},
		{
			name:             "up to date",
			installedVersion: "v2.0.0",
			wantOutput:       "tool is up to date (version v2.0.0)",
		},
		{
			name:             "update available",
			installedVersion: "v1.0.0",
			wantOutput:       "Update available for tool: v1.0.0 → v2.0.0",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			DBService = testutil.NewRepositoryService(t)
			Config = &config.Config{}
			t.Cleanup(func() {
				DBService = nil
				Config = nil
			})

			binary := &database.Binary{
				UserID:       "tool",
				Name:         "tool",
				Provider:     "github",
				ProviderPath: "owner/repo",
				Format:       ".zip",
			}
			if err := DBService.Binaries.Create(binary); err != nil {
				t.Fatalf("create binary: %v", err)
			}
			if test.installedVersion != "" {
				installation := &database.Installation{
					BinaryID:          binary.ID,
					Version:           test.installedVersion,
					InstalledPath:     "/tmp/tool",
					Checksum:          "checksum",
					ChecksumAlgorithm: "SHA256",
					FileSize:          1,
				}
				if err := DBService.Installations.Create(installation); err != nil {
					t.Fatalf("create installation: %v", err)
				}
				if err := DBService.Versions.Set(binary.ID, installation.ID, "/tmp/bin/tool"); err != nil {
					t.Fatalf("set active version: %v", err)
				}
			}
			useLatestReleaseTransport(t, "v2.0.0")

			buffer := new(bytes.Buffer)
			command := NewCommand()
			command.SetArgs([]string{"--binary", "tool"})
			command.SetOut(buffer)
			command.SetErr(buffer)
			if err := command.Execute(); err != nil {
				t.Fatalf("execute check command: %v", err)
			}
			if !strings.Contains(buffer.String(), test.wantOutput) {
				t.Errorf("output = %q, want it to contain %q", buffer.String(), test.wantOutput)
			}
		})
	}
}

func TestCheckCommandAll(t *testing.T) {
	t.Run("empty database", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})

		buffer := new(bytes.Buffer)
		command := NewCommand()
		command.SetArgs([]string{"--all"})
		command.SetOut(buffer)
		if err := command.Execute(); err != nil {
			t.Fatalf("execute check all: %v", err)
		}
		if !strings.Contains(buffer.String(), "No binaries to check") {
			t.Errorf("output = %q, want empty message", buffer.String())
		}
	})

	t.Run("reports update count", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})

		binary := &database.Binary{
			UserID:       "tool",
			Name:         "Tool",
			Provider:     "github",
			ProviderPath: "owner/repo",
			Format:       ".zip",
		}
		if err := DBService.Binaries.Create(binary); err != nil {
			t.Fatalf("create binary: %v", err)
		}
		useLatestReleaseTransport(t, "v2.0.0")

		buffer := new(bytes.Buffer)
		command := NewCommand()
		command.SetArgs([]string{"--all"})
		command.SetOut(buffer)
		if err := command.Execute(); err != nil {
			t.Fatalf("execute check all: %v", err)
		}
		for _, value := range []string{
			"Tool: No version installed (latest: v2.0.0)",
			"1 update(s) available",
		} {
			if !strings.Contains(buffer.String(), value) {
				t.Errorf("output is missing %q: %s", value, buffer.String())
			}
		}
	})
}

func TestCheckCommandValidation(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	tests := []struct {
		name string
		args []string
	}{
		{name: "missing selection"},
		{name: "mutually exclusive", args: []string{"--binary", "tool", "--all"}},
		{name: "missing binary", args: []string{"--binary", "missing"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command := NewCommand()
			command.SetArgs(test.args)
			if err := command.Execute(); err == nil {
				t.Error("command should fail")
			}
		})
	}

	unsupported := &database.Binary{
		UserID:   "local",
		Name:     "local",
		Provider: "local",
		Format:   "binary",
	}
	if err := DBService.Binaries.Create(unsupported); err != nil {
		t.Fatalf("create unsupported binary: %v", err)
	}
	command := NewCommand()
	command.SetArgs([]string{"--binary", "local"})
	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "only github provider") {
		t.Errorf("unsupported provider error = %v", err)
	}
}

type releaseRoundTripFunc func(*http.Request) (*http.Response, error)

func (function releaseRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}

func useLatestReleaseTransport(t *testing.T, tag string) {
	t.Helper()

	previous := http.DefaultTransport
	http.DefaultTransport = releaseRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.String() != "https://api.github.com/repos/owner/repo/releases/latest" {
			t.Errorf("unexpected URL %q", request.URL)
		}
		assetName := fmt.Sprintf("tool_%s_%s.zip", runtime.GOOS, runtime.GOARCH)
		body := fmt.Sprintf(
			`{"tag_name":%q,"assets":[{"id":42,"name":%q}]}`,
			tag,
			assetName,
		)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    request,
		}, nil
	})
	t.Cleanup(func() {
		http.DefaultTransport = previous
	})
}
