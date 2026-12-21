package testutil

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// ArchiveEntry describes one entry written to a tar or zip test archive.
type ArchiveEntry struct {
	Name     string
	Body     []byte
	Mode     os.FileMode
	Typeflag byte
	LinkName string
}

// NewTarGz creates a temporary tar.gz archive containing the supplied entries.
func NewTarGz(t testing.TB, entries ...ArchiveEntry) string {
	t.Helper()

	archivePath := filepath.Join(t.TempDir(), "fixture.tar.gz")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create tar.gz fixture: %v", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
	}()

	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, entry := range entries {
		typeflag := entry.Typeflag
		if typeflag == 0 {
			typeflag = tar.TypeReg
		}

		size := int64(len(entry.Body))
		if typeflag != tar.TypeReg && typeflag != tar.TypeRegA {
			size = 0
		}

		header := &tar.Header{
			Name:     entry.Name,
			Mode:     int64(entry.Mode.Perm()),
			Size:     size,
			Typeflag: typeflag,
			Linkname: entry.LinkName,
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatalf("write tar.gz fixture header %q: %v", entry.Name, err)
		}
		if size > 0 {
			if _, err := tarWriter.Write(entry.Body); err != nil {
				t.Fatalf("write tar.gz fixture entry %q: %v", entry.Name, err)
			}
		}
	}

	if err := tarWriter.Close(); err != nil {
		t.Fatalf("close tar fixture writer: %v", err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatalf("close gzip fixture writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close tar.gz fixture: %v", err)
	}
	closed = true

	return archivePath
}

// NewZip creates a temporary zip archive containing the supplied entries.
func NewZip(t testing.TB, entries ...ArchiveEntry) string {
	t.Helper()

	archivePath := filepath.Join(t.TempDir(), "fixture.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create zip fixture: %v", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
	}()

	zipWriter := zip.NewWriter(file)
	for _, entry := range entries {
		header := &zip.FileHeader{
			Name:   entry.Name,
			Method: zip.Deflate,
		}
		header.SetMode(entry.Mode)

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			t.Fatalf("write zip fixture header %q: %v", entry.Name, err)
		}
		body := entry.Body
		if entry.Mode&os.ModeSymlink != 0 && entry.LinkName != "" {
			body = []byte(entry.LinkName)
		}
		if _, err := io.Copy(writer, &byteReader{data: body}); err != nil {
			t.Fatalf("write zip fixture entry %q: %v", entry.Name, err)
		}
	}

	if err := zipWriter.Close(); err != nil {
		t.Fatalf("close zip fixture writer: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close zip fixture: %v", err)
	}
	closed = true

	return archivePath
}

type byteReader struct {
	data []byte
	offset int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.offset >= len(r.data) {
		return 0, io.EOF
	}

	n := copy(p, r.data[r.offset:])
	r.offset += n
	return n, nil
}

func (e ArchiveEntry) String() string {
	return fmt.Sprintf("%s (%s)", e.Name, e.Mode)
}
