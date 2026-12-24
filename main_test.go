package main

import (
	"io"
	"os"
	"testing"
)

func TestMainFunctionShowsVersion(t *testing.T) {
	previousArgs := os.Args
	previousStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.Args = previousArgs
		os.Stdout = previousStdout
		_ = reader.Close()
		_ = writer.Close()
	})

	version = "v9.8.7"
	commit = "test-commit"
	date = "2026-12-24"
	os.Args = []string{"binmate", "--version"}
	os.Stdout = writer
	main()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(output); got != "binmate v9.8.7\n" {
		t.Errorf("main output = %q", got)
	}
}
