package config

import (
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		input string
		want  slog.Level
	}{
		{input: "", want: slog.LevelInfo},
		{input: " ", want: slog.LevelInfo},
		{input: "unknown", want: slog.LevelInfo},
		{input: "silent", want: LevelSilent},
		{input: " SILENT ", want: LevelSilent},
		{input: "debug", want: slog.LevelDebug},
		{input: "DEBUG", want: slog.LevelDebug},
		{input: "info", want: slog.LevelInfo},
		{input: "warn", want: slog.LevelWarn},
		{input: "warning", want: slog.LevelWarn},
		{input: "error", want: slog.LevelError},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if got := ParseLogLevel(test.input); got != test.want {
				t.Errorf("ParseLogLevel(%q) = %v, want %v", test.input, got, test.want)
			}
		})
	}
}

func TestConfigureLoggerFiltersMessages(t *testing.T) {
	output := captureStderr(t, func() {
		ConfigureLogger("warn")
		slog.Debug("hidden debug")
		slog.Info("hidden info")
		slog.Warn("visible warning")
	})

	if strings.Contains(output, "hidden") {
		t.Errorf("filtered log output contains hidden messages: %q", output)
	}
	if !strings.Contains(output, "visible warning") {
		t.Errorf("log output is missing warning: %q", output)
	}
}

func TestConfigureLoggerSilentDiscardsMessages(t *testing.T) {
	output := captureStderr(t, func() {
		ConfigureLogger("silent")
		slog.Error("hidden error")
	})

	if output != "" {
		t.Errorf("silent logger output = %q, want empty", output)
	}
}

func captureStderr(t *testing.T, run func()) string {
	t.Helper()

	previousLogger := slog.Default()
	previousStderr := os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stderr pipe: %v", err)
	}
	os.Stderr = writer
	t.Cleanup(func() {
		os.Stderr = previousStderr
		slog.SetDefault(previousLogger)
		_ = reader.Close()
		_ = writer.Close()
	})

	run()
	if err := writer.Close(); err != nil {
		t.Fatalf("close stderr writer: %v", err)
	}
	os.Stderr = previousStderr
	slog.SetDefault(previousLogger)
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read stderr: %v", err)
	}
	return string(output)
}
