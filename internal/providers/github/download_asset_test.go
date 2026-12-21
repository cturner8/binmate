package github

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cturner8/binmate/internal/testutil"
)

func TestDownloadAsset(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("LOCALAPPDATA", root)

	transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
		Body: []byte("downloaded binary"),
	})
	client := &http.Client{Transport: transport}

	downloadPath, err := DownloadAsset(client, "owner/repo", 42, "tool.tar.gz")
	if err != nil {
		t.Fatalf("DownloadAsset: %v", err)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("resolve cache directory: %v", err)
	}
	relativeCacheDir, err := filepath.Rel(root, cacheDir)
	if err != nil {
		t.Fatalf("resolve relative cache directory: %v", err)
	}
	if relativeCacheDir == ".." || strings.HasPrefix(relativeCacheDir, ".."+string(filepath.Separator)) {
		t.Fatalf("cache directory %q is outside test root %q", cacheDir, root)
	}
	wantPath := filepath.Join(cacheDir, "binmate", "tool.tar.gz")
	if downloadPath != wantPath {
		t.Errorf("download path = %q, want %q", downloadPath, wantPath)
	}
	content, err := os.ReadFile(downloadPath)
	if err != nil {
		t.Fatalf("read downloaded asset: %v", err)
	}
	if string(content) != "downloaded binary" {
		t.Errorf("downloaded content = %q, want %q", content, "downloaded binary")
	}

	requests := transport.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	if requests[0].Method != http.MethodGet {
		t.Errorf("method = %q, want %q", requests[0].Method, http.MethodGet)
	}
	wantURL := "https://api.github.com/repos/owner/repo/releases/assets/42"
	if requests[0].URL != wantURL {
		t.Errorf("URL = %q, want %q", requests[0].URL, wantURL)
	}
	if requests[0].Header.Get("Accept") != "application/octet-stream" {
		t.Errorf("Accept = %q, want %q", requests[0].Header.Get("Accept"), "application/octet-stream")
	}
}

func TestDownloadAssetResponseErrors(t *testing.T) {
	tests := []struct {
		name      string
		response  testutil.HTTPResponse
		wantError string
	}{
		{
			name:      "transport error",
			response:  testutil.HTTPResponse{Err: errors.New("connection failed")},
			wantError: "connection failed",
		},
		{
			name: "unexpected status",
			response: testutil.HTTPResponse{
				StatusCode: http.StatusForbidden,
				Body:       []byte("rate limited"),
			},
			wantError: "unexpected status 403",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(test.response)
			_, err := DownloadAsset(
				&http.Client{Transport: transport},
				"owner/repo",
				42,
				"tool.tar.gz",
			)
			if err == nil {
				t.Fatal("DownloadAsset should fail")
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func TestSaveAssetWritesFileToDestination(t *testing.T) {
	dir := t.TempDir()
	content := []byte("binary content")
	assetName := "tool-1.0.0-linux_amd64.tar.gz"

	destPath, err := saveAsset(bytes.NewReader(content), dir, assetName)
	if err != nil {
		t.Fatalf("saveAsset() unexpected error: %v", err)
	}

	if destPath != filepath.Join(dir, assetName) {
		t.Errorf("saveAsset() destPath = %q, want %q", destPath, filepath.Join(dir, assetName))
	}

	got, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatalf("reading dest file: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("saveAsset() file content = %q, want %q", got, content)
	}
}

func TestSaveAssetCreatesDirIfAbsent(t *testing.T) {
	parent := t.TempDir()
	basePath := filepath.Join(parent, "binmate")
	assetName := "tool-1.0.0-linux_amd64.tar.gz"

	if _, err := os.Stat(basePath); !os.IsNotExist(err) {
		t.Fatalf("expected basePath to not exist before saveAsset")
	}

	if _, err := saveAsset(strings.NewReader("data"), basePath, assetName); err != nil {
		t.Fatalf("saveAsset() unexpected error: %v", err)
	}

	if _, err := os.Stat(basePath); err != nil {
		t.Errorf("saveAsset() did not create basePath: %v", err)
	}
}

func TestSaveAssetReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	assetName := "tool.tar.gz"
	destPath := filepath.Join(dir, assetName)
	if err := os.WriteFile(destPath, []byte("old"), 0o644); err != nil {
		t.Fatalf("write existing asset: %v", err)
	}

	downloadPath, err := saveAsset(strings.NewReader("new"), dir, assetName)
	if err != nil {
		t.Fatalf("saveAsset: %v", err)
	}
	content, err := os.ReadFile(downloadPath)
	if err != nil {
		t.Fatalf("read replaced asset: %v", err)
	}
	if string(content) != "new" {
		t.Errorf("replaced content = %q, want %q", content, "new")
	}
}

func TestSaveAssetFinaliseErrorCleansTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	assetName := "tool.tar.gz"
	if err := os.Mkdir(filepath.Join(dir, assetName), 0o755); err != nil {
		t.Fatalf("create destination directory: %v", err)
	}

	_, err := saveAsset(strings.NewReader("binary"), dir, assetName)
	if err == nil {
		t.Fatal("saveAsset should fail to replace a directory")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read destination directory: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != assetName || !entries[0].IsDir() {
		t.Errorf("destination should contain only %q after cleanup, got %v", assetName, entries)
	}
}

func TestSaveAssetCreateDirectoryError(t *testing.T) {
	parent := t.TempDir()
	basePath := filepath.Join(parent, "not-a-directory")
	if err := os.WriteFile(basePath, []byte("file"), 0o644); err != nil {
		t.Fatalf("write base path file: %v", err)
	}

	_, err := saveAsset(strings.NewReader("binary"), basePath, "tool.tar.gz")
	if err == nil {
		t.Fatal("saveAsset should fail when the base path is a file")
	}
}

func TestSaveAssetTempFileInSameDir(t *testing.T) {
	// Verify no leftover temp files remain after a successful save.
	dir := t.TempDir()
	assetName := "tool-1.0.0-linux_amd64.tar.gz"

	if _, err := saveAsset(strings.NewReader("data"), dir, assetName); err != nil {
		t.Fatalf("saveAsset() unexpected error: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, len(entries))
		for i, e := range entries {
			names[i] = e.Name()
		}
		t.Errorf("expected exactly 1 file in dir, got %d: %v", len(entries), names)
	}
	if entries[0].Name() != assetName {
		t.Errorf("expected file %q, got %q", assetName, entries[0].Name())
	}
}

func TestSaveAssetWriteError(t *testing.T) {
	dir := t.TempDir()
	// errReader always returns an error on read.
	_, err := saveAsset(&errReader{}, dir, "asset.tar.gz")
	if err == nil {
		t.Fatal("saveAsset() expected error from write failure, got nil")
	}

	// Temp file must be cleaned up.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("expected temp file to be cleaned up, found %d entries", len(entries))
	}
}

type errReader struct{}

func (e *errReader) Read(_ []byte) (int, error) {
	return 0, os.ErrInvalid
}
