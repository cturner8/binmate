package tui

import (
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/core/format"
)

func TestGetDateFormat(t *testing.T) {
	if got := getDateFormat(nil); got != format.GetDefaultDateFormat() {
		t.Errorf("nil config format = %q, want %q", got, format.GetDefaultDateFormat())
	}
	if got := getDateFormat(&config.Config{}); got != format.GetDefaultDateFormat() {
		t.Errorf("empty config format = %q, want %q", got, format.GetDefaultDateFormat())
	}
	custom := &config.Config{TUI: config.TUIConfig{DateFormat: "2006-01-02"}}
	if got := getDateFormat(custom); got != custom.TUI.DateFormat {
		t.Errorf("custom format = %q, want %q", got, custom.TUI.DateFormat)
	}
}
