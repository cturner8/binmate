package install

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

// Test helpers for creating test archives

// createTestTarGz creates a tar.gz archive with test files
func createTestTarGz(t *testing.T, files map[string]string) string {
	t.Helper()

	tmpDir := t.TempDir()
	tarPath := filepath.Join(tmpDir, "test.tar.gz")

	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatalf("Failed to create tar file: %v", err)
	}
	defer f.Close()

	gw := gzip.NewWriter(f)
	defer gw.Close()

	tw := tar.NewWriter(gw)
	defer tw.Close()

	for name, content := range files {
		header := &tar.Header{
			Name:     name,
			Mode:     0755,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}

		if err := tw.WriteHeader(header); err != nil {
			t.Fatalf("Failed to write tar header: %v", err)
		}

		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("Failed to write tar content: %v", err)
		}
	}

	return tarPath
}

// createTestZip creates a zip archive with test files
func createTestZip(t *testing.T, files map[string]string) string {
	t.Helper()

	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "test.zip")

	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("Failed to create zip file: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	for name, content := range files {
		fw, err := zw.CreateHeader(&zip.FileHeader{
			Name:   name,
			Method: zip.Deflate,
		})
		if err != nil {
			t.Fatalf("Failed to create zip header: %v", err)
		}

		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatalf("Failed to write zip content: %v", err)
		}
	}

	return zipPath
}

// TestExtractTar tests tar.gz extraction
func TestExtractTar_Success(t *testing.T) {
	// Create test tar.gz with binary
	files := map[string]string{
		"testbin": "#!/bin/bash\necho 'test binary'",
	}
	tarPath := createTestTarGz(t, files)
	destDir := t.TempDir()

	// Extract
	extractedPath, err := extractTar(tarPath, destDir, "testbin")
	if err != nil {
		t.Fatalf("extractTar failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(extractedPath); os.IsNotExist(err) {
		t.Errorf("Extracted file does not exist: %s", extractedPath)
	}

	// Verify content
	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("Failed to read extracted file: %v", err)
	}

	expected := files["testbin"]
	if string(content) != expected {
		t.Errorf("Content mismatch:\nExpected: %s\nGot: %s", expected, string(content))
	}

	// Verify executable permissions
	info, err := os.Stat(extractedPath)
	if err != nil {
		t.Fatalf("Failed to stat extracted file: %v", err)
	}
	if info.Mode().Perm()&0100 == 0 {
		t.Error("Extracted binary should be executable")
	}
}

func TestExtractTar_BinaryInSubdirectory(t *testing.T) {
	// Create tar.gz with binary in subdirectory
	files := map[string]string{
		"bin/mybin": "binary content",
	}
	tarPath := createTestTarGz(t, files)
	destDir := t.TempDir()

	// Extract (should find mybin even though it's in bin/)
	extractedPath, err := extractTar(tarPath, destDir, "mybin")
	if err != nil {
		t.Fatalf("extractTar failed: %v", err)
	}

	// Verify extracted to root of destDir, not bin/
	expectedPath := filepath.Join(destDir, "mybin")
	if extractedPath != expectedPath {
		t.Errorf("Expected path %s, got %s", expectedPath, extractedPath)
	}

	// Verify content
	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("Failed to read extracted file: %v", err)
	}
	if string(content) != "binary content" {
		t.Errorf("Content mismatch: got %s", string(content))
	}
}

func TestExtractTar_BinaryNotFound(t *testing.T) {
	files := map[string]string{
		"other": "content",
	}
	tarPath := createTestTarGz(t, files)
	destDir := t.TempDir()

	_, err := extractTar(tarPath, destDir, "missing")
	if err == nil {
		t.Error("Expected error for missing binary, got none")
	}
	if err != nil && err.Error() != "binary missing not found in archive" {
		t.Errorf("Expected 'not found' error, got: %v", err)
	}
}

func TestExtractTar_InvalidTarFile(t *testing.T) {
	// Create invalid tar file
	tmpDir := t.TempDir()
	invalidTar := filepath.Join(tmpDir, "invalid.tar.gz")
	if err := os.WriteFile(invalidTar, []byte("not a tar file"), 0644); err != nil {
		t.Fatalf("Failed to create invalid tar: %v", err)
	}

	destDir := t.TempDir()
	_, err := extractTar(invalidTar, destDir, "anybin")
	if err == nil {
		t.Error("Expected error for invalid tar file, got none")
	}
}

func TestExtractTar_EmptyDestDir(t *testing.T) {
	files := map[string]string{
		"testbin": "content",
	}
	tarPath := createTestTarGz(t, files)

	_, err := extractTar(tarPath, "", "testbin")
	if err == nil {
		t.Error("Expected error for empty destDir, got none")
	}
}

func TestExtractTar_EmptyBinaryName(t *testing.T) {
	files := map[string]string{
		"testbin": "content",
	}
	tarPath := createTestTarGz(t, files)
	destDir := t.TempDir()

	_, err := extractTar(tarPath, destDir, "")
	if err == nil {
		t.Error("Expected error for empty binary name, got none")
	}
}

func TestExtractTar_NonExistentFile(t *testing.T) {
	destDir := t.TempDir()
	_, err := extractTar("/nonexistent/file.tar.gz", destDir, "testbin")
	if err == nil {
		t.Error("Expected error for nonexistent tar file, got none")
	}
}

// TestExtractZip tests zip extraction
func TestExtractZip_Success(t *testing.T) {
	files := map[string]string{
		"testbin": "#!/bin/bash\necho 'test binary'",
	}
	zipPath := createTestZip(t, files)
	destDir := t.TempDir()

	extractedPath, err := extractZip(zipPath, destDir, "testbin")
	if err != nil {
		t.Fatalf("extractZip failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(extractedPath); os.IsNotExist(err) {
		t.Errorf("Extracted file does not exist: %s", extractedPath)
	}

	// Verify content
	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("Failed to read extracted file: %v", err)
	}

	expected := files["testbin"]
	if string(content) != expected {
		t.Errorf("Content mismatch:\nExpected: %s\nGot: %s", expected, string(content))
	}
}

func TestExtractZip_BinaryInSubdirectory(t *testing.T) {
	files := map[string]string{
		"bin/mybin": "binary content",
	}
	zipPath := createTestZip(t, files)
	destDir := t.TempDir()

	extractedPath, err := extractZip(zipPath, destDir, "mybin")
	if err != nil {
		t.Fatalf("extractZip failed: %v", err)
	}

	// Verify extracted to root of destDir
	expectedPath := filepath.Join(destDir, "mybin")
	if extractedPath != expectedPath {
		t.Errorf("Expected path %s, got %s", expectedPath, extractedPath)
	}

	// Verify content
	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("Failed to read extracted file: %v", err)
	}
	if string(content) != "binary content" {
		t.Errorf("Content mismatch: got %s", string(content))
	}
}

func TestExtractZip_BinaryNotFound(t *testing.T) {
	files := map[string]string{
		"other": "content",
	}
	zipPath := createTestZip(t, files)
	destDir := t.TempDir()

	_, err := extractZip(zipPath, destDir, "missing")
	if err == nil {
		t.Error("Expected error for missing binary, got none")
	}
	if err != nil && err.Error() != "binary missing not found in archive" {
		t.Errorf("Expected 'not found' error, got: %v", err)
	}
}

func TestExtractZip_InvalidZipFile(t *testing.T) {
	// Create invalid zip file
	tmpDir := t.TempDir()
	invalidZip := filepath.Join(tmpDir, "invalid.zip")
	if err := os.WriteFile(invalidZip, []byte("not a zip file"), 0644); err != nil {
		t.Fatalf("Failed to create invalid zip: %v", err)
	}

	destDir := t.TempDir()
	_, err := extractZip(invalidZip, destDir, "anybin")
	if err == nil {
		t.Error("Expected error for invalid zip file, got none")
	}
}

func TestExtractZip_EmptyDestDir(t *testing.T) {
	files := map[string]string{
		"testbin": "content",
	}
	zipPath := createTestZip(t, files)

	_, err := extractZip(zipPath, "", "testbin")
	if err == nil {
		t.Error("Expected error for empty destDir, got none")
	}
}

func TestExtractZip_EmptyBinaryName(t *testing.T) {
	files := map[string]string{
		"testbin": "content",
	}
	zipPath := createTestZip(t, files)
	destDir := t.TempDir()

	_, err := extractZip(zipPath, destDir, "")
	if err == nil {
		t.Error("Expected error for empty binary name, got none")
	}
}

func TestExtractZip_NonExistentFile(t *testing.T) {
	destDir := t.TempDir()
	_, err := extractZip("/nonexistent/file.zip", destDir, "testbin")
	if err == nil {
		t.Error("Expected error for nonexistent zip file, got none")
	}
}

func TestExtractRaw(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source")
	content := []byte("#!/bin/sh\necho raw")
	if err := os.WriteFile(sourcePath, content, 0o644); err != nil {
		t.Fatalf("write source binary: %v", err)
	}

	destination, err := extractRaw(sourcePath, t.TempDir(), "tool")
	if err != nil {
		t.Fatalf("extractRaw: %v", err)
	}
	extracted, err := os.ReadFile(destination)
	if err != nil {
		t.Fatalf("read extracted binary: %v", err)
	}
	if string(extracted) != string(content) {
		t.Errorf("extracted content = %q, want %q", extracted, content)
	}
	info, err := os.Stat(destination)
	if err != nil {
		t.Fatalf("stat extracted binary: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
		t.Errorf("extracted mode = %o, want %o", info.Mode().Perm(), 0o755)
	}
}

func TestExtractRawErrors(t *testing.T) {
	sourcePath := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(sourcePath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write source binary: %v", err)
	}

	tests := []struct {
		name      string
		source    string
		direction string
		binary    string
	}{
		{
			name:   "empty destination",
			source: sourcePath,
			binary: "tool",
		},
		{
			name:      "empty binary name",
			source:    sourcePath,
			direction: t.TempDir(),
		},
		{
			name:      "missing source",
			source:    filepath.Join(t.TempDir(), "missing"),
			direction: t.TempDir(),
			binary:    "tool",
		},
		{
			name:      "source directory",
			source:    t.TempDir(),
			direction: t.TempDir(),
			binary:    "tool",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := extractRaw(test.source, test.direction, test.binary)
			if err == nil {
				t.Fatal("extractRaw should fail")
			}
		})
	}
}

func TestExtractAssetFormats(t *testing.T) {
	environment := t.TempDir()
	t.Setenv("XDG_DATA_HOME", environment)
	t.Setenv("LOCALAPPDATA", environment)

	tests := []struct {
		name   string
		format string
		source func(*testing.T) string
		body   string
	}{
		{
			name:   "raw",
			format: "raw",
			body:   "raw binary",
			source: func(t *testing.T) string {
				path := filepath.Join(t.TempDir(), "download")
				if err := os.WriteFile(path, []byte("raw binary"), 0o644); err != nil {
					t.Fatalf("write raw fixture: %v", err)
				}
				return path
			},
		},
		{
			name:   "tar gzip",
			format: ".tar.gz",
			body:   "tar binary",
			source: func(t *testing.T) string {
				return testutil.NewTarGz(t, testutil.ArchiveEntry{
					Name: "bin/tool",
					Body: []byte("tar binary"),
					Mode: 0o751,
				})
			},
		},
		{
			name:   "zip",
			format: ".zip",
			body:   "zip binary",
			source: func(t *testing.T) string {
				return testutil.NewZip(t, testutil.ArchiveEntry{
					Name: "bin/tool",
					Body: []byte("zip binary"),
					Mode: 0o751,
				})
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			binary := &database.Binary{
				UserID: "tool-" + strings.ReplaceAll(test.name, " ", "-"),
				Name:   "tool",
				Format: test.format,
			}
			destination, err := ExtractAsset(test.source(t), binary, "v1.2.3")
			if err != nil {
				t.Fatalf("ExtractAsset: %v", err)
			}
			content, err := os.ReadFile(destination)
			if err != nil {
				t.Fatalf("read extracted asset: %v", err)
			}
			if string(content) != test.body {
				t.Errorf("content = %q, want %q", content, test.body)
			}
		})
	}
}

func TestArchiveExtractionRejectsSymlinks(t *testing.T) {
	t.Run("tar", func(t *testing.T) {
		archive := testutil.NewTarGz(t, testutil.ArchiveEntry{
			Name:     "tool",
			Mode:     os.ModeSymlink | 0o777,
			Typeflag: tar.TypeSymlink,
			LinkName: "outside",
		})
		_, err := extractTar(archive, t.TempDir(), "tool")
		if err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("extractTar symlink error = %v, want not-found error", err)
		}
	})

	t.Run("zip", func(t *testing.T) {
		archive := testutil.NewZip(t, testutil.ArchiveEntry{
			Name:     "tool",
			Mode:     os.ModeSymlink | 0o777,
			LinkName: "outside",
		})
		_, err := extractZip(archive, t.TempDir(), "tool")
		if err == nil || !strings.Contains(err.Error(), "symlinks are not supported") {
			t.Fatalf("extractZip symlink error = %v, want unsupported error", err)
		}
	})
}

func TestArchiveExtractionDefaultsToExecutableMode(t *testing.T) {
	tests := []struct {
		name    string
		archive func(*testing.T) string
		extract func(string, string, string) (string, error)
	}{
		{
			name: "tar",
			archive: func(t *testing.T) string {
				return testutil.NewTarGz(t, testutil.ArchiveEntry{
					Name: "tool",
					Body: []byte("binary"),
					Mode: 0,
				})
			},
			extract: extractTar,
		},
		{
			name: "zip",
			archive: func(t *testing.T) string {
				return testutil.NewZip(t, testutil.ArchiveEntry{
					Name: "tool",
					Body: []byte("binary"),
					Mode: 0,
				})
			},
			extract: extractZip,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			destination, err := test.extract(test.archive(t), t.TempDir(), "tool")
			if err != nil {
				t.Fatalf("extract archive: %v", err)
			}
			info, err := os.Stat(destination)
			if err != nil {
				t.Fatalf("stat extracted binary: %v", err)
			}
			if runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
				t.Errorf("mode = %o, want %o", info.Mode().Perm(), 0o755)
			}
		})
	}
}

func TestGetExtractPathUsesConfiguredDataDirectory(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)

	path, err := getExtractPath("tool", "v1.2.3")
	if err != nil {
		t.Fatalf("getExtractPath: %v", err)
	}
	baseDir, err := getLocalDataDir()
	if err != nil {
		t.Fatalf("getLocalDataDir: %v", err)
	}
	want := filepath.Join(baseDir, "binmate", "versions", "tool", "v1.2.3")
	if path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

func TestGetLocalDataDirIgnoresEmptyXDGDataHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses the user cache directory")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")

	path, err := getLocalDataDir()
	if err != nil {
		t.Fatalf("getLocalDataDir: %v", err)
	}
	want := filepath.Join(home, ".local", "share")
	if path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

// TestExtractAsset tests the main extraction function
func TestExtractAsset_TarGz(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	files := map[string]string{
		"mybin": "binary content",
	}
	tarPath := createTestTarGz(t, files)

	binary := &database.Binary{
		UserID: "testbin",
		Name:   "mybin",
		Format: ".tar.gz",
	}

	extractedPath, err := ExtractAsset(tarPath, binary, "v1.0.0")
	if err != nil {
		t.Fatalf("ExtractAsset tar.gz: %v", err)
	}
	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("read extracted tar.gz binary: %v", err)
	}
	if string(content) != "binary content" {
		t.Errorf("tar.gz content = %q, want binary content", content)
	}
}

func TestExtractAsset_Zip(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	files := map[string]string{
		"mybin": "binary content",
	}
	zipPath := createTestZip(t, files)

	binary := &database.Binary{
		UserID: "testbin",
		Name:   "mybin",
		Format: ".zip",
	}

	extractedPath, err := ExtractAsset(zipPath, binary, "v1.0.0")
	if err != nil {
		t.Fatalf("ExtractAsset zip: %v", err)
	}
	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("read extracted zip binary: %v", err)
	}
	if string(content) != "binary content" {
		t.Errorf("zip content = %q, want binary content", content)
	}
}

func TestExtractAsset_UnsupportedFormat(t *testing.T) {
	binary := &database.Binary{
		UserID: "testbin",
		Name:   "mybin",
		Format: ".rar",
	}

	_, err := ExtractAsset("/some/path", binary, "v1.0.0")
	if err == nil {
		t.Error("Expected error for unsupported format, got none")
	}
	if err != nil && err.Error() != "unsupported asset format: .rar" {
		t.Errorf("Expected unsupported format error, got: %v", err)
	}
}

// Test extraction with multiple files to ensure we find the right one
func TestExtractTar_MultipleFiles(t *testing.T) {
	files := map[string]string{
		"README.md":     "readme content",
		"LICENSE":       "license content",
		"bin/testbin":   "this is the binary",
		"bin/other":     "another file",
		"doc/guide.txt": "documentation",
	}
	tarPath := createTestTarGz(t, files)
	destDir := t.TempDir()

	extractedPath, err := extractTar(tarPath, destDir, "testbin")
	if err != nil {
		t.Fatalf("extractTar failed: %v", err)
	}

	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("Failed to read extracted file: %v", err)
	}
	if string(content) != "this is the binary" {
		t.Errorf("Extracted wrong file, got: %s", string(content))
	}
}

func TestExtractZip_MultipleFiles(t *testing.T) {
	files := map[string]string{
		"README.md":     "readme content",
		"LICENSE":       "license content",
		"bin/testbin":   "this is the binary",
		"bin/other":     "another file",
		"doc/guide.txt": "documentation",
	}
	zipPath := createTestZip(t, files)
	destDir := t.TempDir()

	extractedPath, err := extractZip(zipPath, destDir, "testbin")
	if err != nil {
		t.Fatalf("extractZip failed: %v", err)
	}

	content, err := os.ReadFile(extractedPath)
	if err != nil {
		t.Fatalf("Failed to read extracted file: %v", err)
	}
	if string(content) != "this is the binary" {
		t.Errorf("Extracted wrong file, got: %s", string(content))
	}
}

// Test large binary extraction
func TestExtractTar_LargeBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping large binary test in short mode")
	}

	// Create a "large" binary (1MB)
	largeContent := make([]byte, 1024*1024)
	for i := range largeContent {
		largeContent[i] = byte(i % 256)
	}

	files := map[string]string{
		"largebin": string(largeContent),
	}
	tarPath := createTestTarGz(t, files)
	destDir := t.TempDir()

	extractedPath, err := extractTar(tarPath, destDir, "largebin")
	if err != nil {
		t.Fatalf("extractTar failed for large binary: %v", err)
	}

	// Verify size
	info, err := os.Stat(extractedPath)
	if err != nil {
		t.Fatalf("Failed to stat extracted file: %v", err)
	}
	if info.Size() != int64(len(largeContent)) {
		t.Errorf("Size mismatch: expected %d, got %d", len(largeContent), info.Size())
	}
}

// Benchmark extraction performance
func BenchmarkExtractTar(b *testing.B) {
	files := map[string]string{
		"bin/testbin": "binary content here",
	}

	// Create tar once
	tmpFile, err := os.CreateTemp("", "bench-*.tar.gz")
	if err != nil {
		b.Fatalf("Failed to create temp file: %v", err)
	}
	tarPath := tmpFile.Name()
	defer os.Remove(tarPath)
	tmpFile.Close()

	// Write tar
	f, _ := os.Create(tarPath)
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)

	for name, content := range files {
		header := &tar.Header{
			Name:     name,
			Mode:     0755,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}
		tw.WriteHeader(header)
		tw.Write([]byte(content))
	}
	tw.Close()
	gw.Close()
	f.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		destDir := b.TempDir()
		if _, err := extractTar(tarPath, destDir, "testbin"); err != nil {
			b.Fatalf("extractTar failed: %v", err)
		}
	}
}

func BenchmarkExtractZip(b *testing.B) {
	files := map[string]string{
		"bin/testbin": "binary content here",
	}

	// Create zip once
	tmpFile, err := os.CreateTemp("", "bench-*.zip")
	if err != nil {
		b.Fatalf("Failed to create temp file: %v", err)
	}
	zipPath := tmpFile.Name()
	defer os.Remove(zipPath)
	tmpFile.Close()

	// Write zip
	f, _ := os.Create(zipPath)
	zw := zip.NewWriter(f)

	for name, content := range files {
		fw, _ := zw.Create(name)
		fw.Write([]byte(content))
	}
	zw.Close()
	f.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		destDir := b.TempDir()
		if _, err := extractZip(zipPath, destDir, "testbin"); err != nil {
			b.Fatalf("extractZip failed: %v", err)
		}
	}
}
