package config

import (
	"strings"
	"testing"
)

func TestGetBinary(t *testing.T) {
	binaries := []Binary{
		{Id: "gh", Name: "GitHub CLI"},
		{Id: "bun", Name: "Bun"},
	}

	tests := []struct {
		name      string
		id        string
		wantName  string
		wantError bool
	}{
		{
			name:     "first binary",
			id:       "gh",
			wantName: "GitHub CLI",
		},
		{
			name:     "second binary",
			id:       "bun",
			wantName: "Bun",
		},
		{
			name:      "missing binary",
			id:        "missing",
			wantError: true,
		},
		{
			name:      "empty id",
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			binary, err := GetBinary(test.id, binaries)
			if test.wantError {
				if err == nil {
					t.Fatal("GetBinary should fail")
				}
				if !strings.Contains(err.Error(), test.id) {
					t.Errorf("error = %q, want it to contain ID %q", err, test.id)
				}
				return
			}
			if err != nil {
				t.Fatalf("GetBinary: %v", err)
			}
			if binary.Name != test.wantName {
				t.Errorf("name = %q, want %q", binary.Name, test.wantName)
			}
		})
	}
}
