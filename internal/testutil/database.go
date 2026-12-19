package testutil

import (
	"path/filepath"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
)

// NewRepositoryService creates an isolated repository service and closes it at test cleanup.
func NewRepositoryService(t testing.TB) *repository.Service {
	t.Helper()

	databasePath := filepath.Join(t.TempDir(), "binmate.db")
	db, err := database.Initialize(databasePath)
	if err != nil {
		t.Fatalf("initialise test database: %v", err)
	}

	service := repository.NewService(db)
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})

	return service
}
