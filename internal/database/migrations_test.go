package database

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrate(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	// Run migrations
	if err := db.Migrate(); err != nil {
		t.Fatalf("Failed to run migrations: %v", err)
	}

	// Verify migrations table exists
	var tableName string
	err = db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='migrations'").Scan(&tableName)
	if err != nil {
		t.Errorf("Migrations table not found: %v", err)
	}

	// Verify version is recorded
	var version int
	err = db.QueryRow("SELECT version FROM migrations WHERE version = 1").Scan(&version)
	if err != nil {
		t.Errorf("Migration version not recorded: %v", err)
	}
	if version != 1 {
		t.Errorf("Expected version 1, got %d", version)
	}
}

func TestInitialize(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := Initialize(dbPath)
	if err != nil {
		t.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Verify all tables exist
	tables := []string{"migrations", "binaries", "installations", "versions", "downloads", "logs"}
	for _, table := range tables {
		var name string
		err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Errorf("Table %s not found: %v", table, err)
		}
	}

	// Verify indexes exist
	indexes := []string{
		"idx_binaries_user_id",
		"idx_installations_binary_id",
		"idx_versions_installation_id",
		"idx_downloads_binary_id",
		"idx_logs_timestamp",
	}
	for _, index := range indexes {
		var name string
		err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='index' AND name=?", index).Scan(&name)
		if err != nil {
			t.Errorf("Index %s not found: %v", index, err)
		}
	}
}

func TestInitializeReportsOpenDatabaseFailure(t *testing.T) {
	originalOpenDatabase := openDatabase
	openDatabase = func(string) (*DB, error) {
		return nil, fmt.Errorf("open blocked")
	}
	t.Cleanup(func() {
		openDatabase = originalOpenDatabase
	})

	db, err := Initialize(filepath.Join(t.TempDir(), "database.db"))
	if err == nil || db != nil || !strings.Contains(err.Error(), "failed to open database") {
		t.Errorf("Initialize = %v, %v", db, err)
	}
}

func TestGetCurrentVersion(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	// Version should be 0 before migrations
	version, err := db.getCurrentVersion()
	if err != nil {
		t.Fatalf("Failed to get current version: %v", err)
	}
	if version != 0 {
		t.Errorf("Expected version 0, got %d", version)
	}

	// Run migrations
	if err := db.Migrate(); err != nil {
		t.Fatalf("Failed to run migrations: %v", err)
	}

	// Version should be 1 after migrations
	version, err = db.getCurrentVersion()
	if err != nil {
		t.Fatalf("Failed to get current version: %v", err)
	}
	if version != 1 {
		t.Errorf("Expected version 1, got %d", version)
	}
}

func TestMigrationFailuresAreWrapped(t *testing.T) {
	t.Run("current version query", func(t *testing.T) {
		db, err := Open(filepath.Join(t.TempDir(), "database.db"))
		if err != nil {
			t.Fatalf("open database: %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}

		err = db.Migrate()
		if err == nil || !strings.Contains(err.Error(), "failed to get current version") {
			t.Errorf("migration query failure = %v", err)
		}
	})

	t.Run("begin transaction", func(t *testing.T) {
		db, err := Open(filepath.Join(t.TempDir(), "database.db"))
		if err != nil {
			t.Fatalf("open database: %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}

		err = db.runMigration(Migration{SQL: InitialSchema})
		if err == nil || !strings.Contains(err.Error(), "failed to begin transaction") {
			t.Errorf("begin failure = %v", err)
		}
	})

	t.Run("execute migration", func(t *testing.T) {
		db, err := Open(filepath.Join(t.TempDir(), "database.db"))
		if err != nil {
			t.Fatalf("open database: %v", err)
		}
		defer db.Close()

		err = db.runMigration(Migration{SQL: "not valid SQL"})
		if err == nil || !strings.Contains(err.Error(), "failed to execute migration SQL") {
			t.Errorf("migration execution failure = %v", err)
		}
	})

	t.Run("invalid schema version", func(t *testing.T) {
		db, err := Open(filepath.Join(t.TempDir(), "database.db"))
		if err != nil {
			t.Fatalf("open database: %v", err)
		}
		defer db.Close()
		if _, err := db.Exec(`
CREATE TABLE migrations (version TEXT);
INSERT INTO migrations (version) VALUES ('invalid');
`); err != nil {
			t.Fatalf("create invalid migrations table: %v", err)
		}

		_, err = db.getCurrentVersion()
		if err == nil {
			t.Error("invalid migration version should fail to scan")
		}
	})
}

func TestInitializeClosesDatabaseAfterMigrationFailure(t *testing.T) {
	originalMigrations := migrations
	originalOpenDatabase := openDatabase
	var openedDatabase *DB
	migrations = []Migration{{
		Version:     1,
		Description: "invalid test migration",
		SQL:         "not valid SQL",
	}}
	openDatabase = func(path string) (*DB, error) {
		db, err := Open(path)
		openedDatabase = db
		return db, err
	}
	t.Cleanup(func() {
		migrations = originalMigrations
		openDatabase = originalOpenDatabase
	})

	db, err := Initialize(filepath.Join(t.TempDir(), "database.db"))
	if err == nil || !strings.Contains(err.Error(), "failed to run migrations") {
		t.Errorf("initialise failure = %v", err)
	}
	if db != nil {
		t.Error("Initialize returned a database after migration failure")
	}
	if openedDatabase == nil {
		t.Fatal("Initialize did not open a database")
	}
	if err := openedDatabase.Ping(); err == nil {
		t.Error("database remained open after migration failure")
	}
}
