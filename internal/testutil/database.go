package testutil

import (
	"path/filepath"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
)

// NewDatabase creates an isolated database and closes it at test cleanup.
func NewDatabase(t testing.TB) *database.DB {
	t.Helper()

	db := initializeDatabase(t)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})
	return db
}

// NewRepositoryService creates an isolated repository service and closes it at test cleanup.
func NewRepositoryService(t testing.TB) *repository.Service {
	t.Helper()

	service := repository.NewService(initializeDatabase(t))
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})

	return service
}

func initializeDatabase(t testing.TB) *database.DB {
	t.Helper()

	databasePath := filepath.Join(t.TempDir(), "binmate.db")
	db, err := database.Initialize(databasePath)
	if err != nil {
		t.Fatalf("initialise test database: %v", err)
	}
	return db
}
