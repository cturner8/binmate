package github

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestFilterAssetFallbacksAndSelection(t *testing.T) {
	assets := []ReleaseAsset{
		{Name: "tool-plan9-mips.bin"},
		{Name: "tool-plan9-mips-debug.bin"},
	}
	filtered := filterByOS(assets, "plan9")
	if len(filtered) != 2 {
		t.Errorf("unknown OS matches = %d, want 2", len(filtered))
	}
	filtered = filterByArch(assets, "mips")
	if len(filtered) != 2 {
		t.Errorf("unknown architecture matches = %d, want 2", len(filtered))
	}
	filtered = filterByExtension(assets, "bin")
	if len(filtered) != 2 {
		t.Errorf("extension matches = %d, want 2", len(filtered))
	}

	best, err := SelectBestAsset(assets)
	if err != nil {
		t.Fatal(err)
	}
	if best.Name != "tool-plan9-mips.bin" {
		t.Errorf("fallback best asset = %q", best.Name)
	}

	preferred := []ReleaseAsset{
		{Name: "tool-debug.tar.gz"},
		{Name: "tool.tar.gz"},
		{Name: "tool.zip"},
	}
	best, err = SelectBestAsset(preferred)
	if err != nil {
		t.Fatal(err)
	}
	if best.Name != "tool.tar.gz" {
		t.Errorf("preferred best asset = %q", best.Name)
	}
}

func TestDownloadAssetRequestAndCacheFailures(t *testing.T) {
	t.Run("invalid request URL", func(t *testing.T) {
		_, err := DownloadAsset(
			&http.Client{Transport: testutil.NewRecordingTransport()},
			"owner/\nrepo",
			1,
			"tool",
		)
		if err == nil || !strings.Contains(err.Error(), "failed to create request") {
			t.Errorf("DownloadAsset error = %v", err)
		}
	})

	t.Run("cache directory", func(t *testing.T) {
		t.Setenv("HOME", "")
		t.Setenv("USERPROFILE", "")
		t.Setenv("XDG_CACHE_HOME", "")
		t.Setenv("LOCALAPPDATA", "")
		_, err := DownloadAsset(
			&http.Client{Transport: testutil.NewRecordingTransport(testutil.HTTPResponse{Body: []byte("binary")})},
			"owner/repo",
			1,
			"tool",
		)
		if err == nil || !strings.Contains(err.Error(), "unable to locate cache directory") {
			t.Errorf("DownloadAsset error = %v", err)
		}
	})
}

func TestSaveAssetRejectsInvalidTemporaryName(t *testing.T) {
	_, err := saveAsset(strings.NewReader("binary"), t.TempDir(), filepath.Join("missing", "tool"))
	if err == nil || !strings.Contains(err.Error(), "create temp file") {
		t.Errorf("saveAsset error = %v", err)
	}
}

func TestNewClientForBinaryAuthenticationErrors(t *testing.T) {
	testutil.ClearGitHubAuth(t)
	_, err := NewClientForBinary(&database.Binary{Name: "private", Authenticated: true})
	if err == nil || !strings.Contains(err.Error(), "no GitHub token") {
		t.Errorf("NewClientForBinary error = %v", err)
	}

	t.Setenv("BINMATE_GITHUB_ASKPASS", filepath.Join(t.TempDir(), "missing"))
	_, err = NewClientForBinary(&database.Binary{Name: "private", Authenticated: true})
	if err == nil || !strings.Contains(err.Error(), "failed to resolve GitHub token") {
		t.Errorf("NewClientForBinary error = %v", err)
	}
}

func TestReleaseInfoResponseBodyErrors(t *testing.T) {
	binary := &database.Binary{ProviderPath: "owner/repo"}
	invalidJSON := testutil.HTTPResponse{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       []byte("{"),
	}
	for _, test := range []struct {
		name string
		call func(*http.Client) error
	}{
		{"notes", func(client *http.Client) error {
			_, err := FetchReleaseNotes(client, binary, "v1")
			return err
		}},
		{"versions", func(client *http.Client) error {
			_, err := ListAvailableVersions(client, binary, 0)
			return err
		}},
		{"repository", func(client *http.Client) error {
			_, err := GetRepositoryInfo(client, binary)
			return err
		}},
		{"star", func(client *http.Client) error {
			return StarRepository(client, binary)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := invalidJSON
			if test.name == "star" {
				response.StatusCode = http.StatusForbidden
				response.Body = []byte("forbidden")
			}
			err := test.call(&http.Client{Transport: testutil.NewRecordingTransport(response)})
			if err == nil {
				t.Fatal("GitHub operation should fail")
			}
		})
	}
}

func TestSaveAssetPropagatesReadError(t *testing.T) {
	dir := t.TempDir()
	_, err := saveAsset(errorReader{err: errors.New("read failed")}, dir, "tool")
	if err == nil || !strings.Contains(err.Error(), "write asset") {
		t.Errorf("saveAsset error = %v", err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		t.Errorf("unexpected entries after failed save: %v", entries)
	}
}

type errorReader struct {
	err error
}

func (reader errorReader) Read([]byte) (int, error) {
	return 0, reader.err
}
