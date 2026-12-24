package testutil

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"testing"
)

func TestArchiveEntryString(t *testing.T) {
	entry := ArchiveEntry{Name: "bin/tool", Mode: 0o751}
	if got, want := entry.String(), "bin/tool (-rwxr-x--x)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestNewTarGz(t *testing.T) {
	archivePath := NewTarGz(t,
		ArchiveEntry{Name: "bin/tool", Body: []byte("binary"), Mode: 0o751},
		ArchiveEntry{Name: "link", Mode: os.ModeSymlink | 0o777, Typeflag: tar.TypeSymlink, LinkName: "bin/tool"},
	)

	file, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer file.Close()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("open gzip fixture: %v", err)
	}
	defer gzipReader.Close()

	tarReader := tar.NewReader(gzipReader)
	header, err := tarReader.Next()
	if err != nil {
		t.Fatalf("read first tar entry: %v", err)
	}
	if header.Name != "bin/tool" {
		t.Fatalf("first entry name = %q, want %q", header.Name, "bin/tool")
	}
	body, err := io.ReadAll(tarReader)
	if err != nil {
		t.Fatalf("read first tar entry: %v", err)
	}
	if string(body) != "binary" {
		t.Errorf("first entry body = %q, want %q", body, "binary")
	}
	if header.Mode != 0o751 {
		t.Errorf("first entry mode = %o, want %o", header.Mode, 0o751)
	}

	header, err = tarReader.Next()
	if err != nil {
		t.Fatalf("read second tar entry: %v", err)
	}
	if header.Typeflag != tar.TypeSymlink || header.Linkname != "bin/tool" {
		t.Errorf("second entry = type %d link %q, want symlink to bin/tool", header.Typeflag, header.Linkname)
	}
}

func TestNewZip(t *testing.T) {
	archivePath := NewZip(t,
		ArchiveEntry{Name: "bin/tool", Body: []byte("binary"), Mode: 0o751},
		ArchiveEntry{Name: "link", Mode: os.ModeSymlink | 0o777, LinkName: "bin/tool"},
	)

	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		t.Fatalf("open zip fixture: %v", err)
	}
	defer reader.Close()

	if len(reader.File) != 2 {
		t.Fatalf("zip entries = %d, want 2", len(reader.File))
	}
	if reader.File[0].Mode().Perm() != 0o751 {
		t.Errorf("first entry mode = %o, want %o", reader.File[0].Mode().Perm(), 0o751)
	}
	file, err := reader.File[0].Open()
	if err != nil {
		t.Fatalf("open first zip entry: %v", err)
	}
	body, err := io.ReadAll(file)
	file.Close()
	if err != nil {
		t.Fatalf("read first zip entry: %v", err)
	}
	if string(body) != "binary" {
		t.Errorf("first entry body = %q, want %q", body, "binary")
	}
	if reader.File[1].Mode()&os.ModeSymlink == 0 {
		t.Error("second entry should be a symlink")
	}
	link, err := reader.File[1].Open()
	if err != nil {
		t.Fatalf("open zip symlink: %v", err)
	}
	target, err := io.ReadAll(link)
	link.Close()
	if err != nil {
		t.Fatalf("read zip symlink: %v", err)
	}
	if string(target) != "bin/tool" {
		t.Errorf("symlink target = %q, want %q", target, "bin/tool")
	}
}
