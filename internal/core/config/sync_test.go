package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func TestSyncToDatabase(t *testing.T) {
	// Create temporary database
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := database.Initialize(dbPath)
	if err != nil {
		t.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	dbService := repository.NewService(db)

	// Create test config
	config := Config{
		Version: 1,
		Binaries: []Binary{
			{
				Id:       "test1",
				Name:     "test-binary",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".tar.gz",
			},
		},
	}

	// Sync to database
	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("Failed to sync to database: %v", err)
	}

	// Verify binary was created
	binaries, err := dbService.Binaries.List()
	if err != nil {
		t.Fatalf("Failed to list binaries: %v", err)
	}

	if len(binaries) != 1 {
		t.Errorf("Expected 1 binary, got %d", len(binaries))
	}

	if binaries[0].UserID != "test1" {
		t.Errorf("Expected UserID 'test1', got '%s'", binaries[0].UserID)
	}

	if binaries[0].Name != "test-binary" {
		t.Errorf("Expected Name 'test-binary', got '%s'", binaries[0].Name)
	}

	// Update config (add binary)
	config.Binaries = append(config.Binaries, Binary{
		Id:       "test2",
		Name:     "another-binary",
		Provider: "github",
		Path:     "owner/repo2",
		Format:   ".zip",
	})

	// Sync again
	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("Failed to sync updated config: %v", err)
	}

	// Verify we now have 2 binaries
	binaries, err = dbService.Binaries.List()
	if err != nil {
		t.Fatalf("Failed to list binaries: %v", err)
	}

	if len(binaries) != 2 {
		t.Errorf("Expected 2 binaries, got %d", len(binaries))
	}

	// Remove one from config
	config.Binaries = config.Binaries[1:] // Keep only test2

	// Sync again
	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("Failed to sync with removed binary: %v", err)
	}

	// Verify we now have 1 binary
	binaries, err = dbService.Binaries.List()
	if err != nil {
		t.Fatalf("Failed to list binaries: %v", err)
	}

	if len(binaries) != 1 {
		t.Errorf("Expected 1 binary after removal, got %d", len(binaries))
	}

	if binaries[0].UserID != "test2" {
		t.Errorf("Expected remaining binary to be 'test2', got '%s'", binaries[0].UserID)
	}
}

func TestSyncToDatabase_ManuallyAddedBinariesPersist(t *testing.T) {
	// This test verifies that manually added binaries (via add command or TUI)
	// are NOT deleted when syncing config, even if they're not in the config file.
	// See bug bm-5m2 for context.

	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := database.Initialize(dbPath)
	if err != nil {
		t.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	dbService := repository.NewService(db)

	// Create initial config with one binary
	config := Config{
		Version: 1,
		Binaries: []Binary{
			{
				Id:       "config-binary",
				Name:     "from-config",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".tar.gz",
			},
		},
	}

	// Sync to database - this creates a config-managed binary
	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("Failed to sync to database: %v", err)
	}

	// Manually add a binary (simulating `binmate add <url>` or TUI add)
	manualBinary := &database.Binary{
		UserID:        "manual-binary",
		Name:          "manually-added",
		Provider:      "github",
		ProviderPath:  "owner/other-repo",
		Format:        ".zip",
		ConfigVersion: 0,
		Source:        "manual",
	}
	if err := dbService.Binaries.Create(manualBinary); err != nil {
		t.Fatalf("Failed to create manual binary: %v", err)
	}

	// Verify we have 2 binaries (1 config, 1 manual)
	binaries, err := dbService.Binaries.List()
	if err != nil {
		t.Fatalf("Failed to list binaries: %v", err)
	}
	if len(binaries) != 2 {
		t.Fatalf("Expected 2 binaries, got %d", len(binaries))
	}

	// Remove config-binary from config and sync
	config.Binaries = []Binary{} // Empty config

	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("Failed to sync empty config: %v", err)
	}

	// Verify manual binary still exists, but config binary was deleted
	binaries, err = dbService.Binaries.List()
	if err != nil {
		t.Fatalf("Failed to list binaries after sync: %v", err)
	}

	if len(binaries) != 1 {
		t.Fatalf("Expected 1 binary (manual) after sync, got %d", len(binaries))
	}

	if binaries[0].UserID != "manual-binary" {
		t.Errorf("Expected manual-binary to persist, got '%s'", binaries[0].UserID)
	}

	if binaries[0].Source != "manual" {
		t.Errorf("Expected source='manual', got '%s'", binaries[0].Source)
	}
}

func TestSyncToDatabase_SourceFieldSetCorrectly(t *testing.T) {
	// Verify that binaries from config get source='config'

	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := database.Initialize(dbPath)
	if err != nil {
		t.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	dbService := repository.NewService(db)

	config := Config{
		Version: 1,
		Binaries: []Binary{
			{
				Id:       "test1",
				Name:     "test-binary",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".tar.gz",
			},
		},
	}

	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("Failed to sync to database: %v", err)
	}

	binaries, err := dbService.Binaries.List()
	if err != nil {
		t.Fatalf("Failed to list binaries: %v", err)
	}

	if len(binaries) != 1 {
		t.Fatalf("Expected 1 binary, got %d", len(binaries))
	}

	if binaries[0].Source != "config" {
		t.Errorf("Expected source='config' for config-managed binary, got '%s'", binaries[0].Source)
	}
}

func TestSyncToDatabaseAppliesGlobalDefaults(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	config := Config{
		Version: 3,
		Global: GlobalConfig{
			InstallPath: "/global/bin",
			Providers: map[string]ProviderDefaults{
				"github": {Authenticated: true},
			},
		},
		Binaries: []Binary{
			{
				Id:           "tool",
				Name:         "Tool",
				Alias:        "tool-alias",
				Provider:     "github",
				Path:         "owner/repo",
				Format:       ".zip",
				AssetRegex:   "special",
				ReleaseRegex: "v",
			},
		},
	}

	if err := SyncToDatabase(config, dbService); err != nil {
		t.Fatalf("SyncToDatabase: %v", err)
	}
	binary, err := dbService.Binaries.GetByUserID("tool")
	if err != nil {
		t.Fatalf("get synced binary: %v", err)
	}
	if binary.InstallPath == nil || *binary.InstallPath != "/global/bin" {
		t.Errorf("install path = %v, want /global/bin", binary.InstallPath)
	}
	if !binary.Authenticated {
		t.Error("authenticated = false, want global provider default")
	}
	if binary.Alias == nil || *binary.Alias != "tool-alias" {
		t.Errorf("alias = %v, want tool-alias", binary.Alias)
	}
	if binary.AssetRegex == nil || *binary.AssetRegex != "special" {
		t.Errorf("asset regex = %v, want special", binary.AssetRegex)
	}
	if binary.ReleaseRegex == nil || *binary.ReleaseRegex != "v" {
		t.Errorf("release regex = %v, want v", binary.ReleaseRegex)
	}
	if binary.ConfigVersion != 3 {
		t.Errorf("config version = %d, want 3", binary.ConfigVersion)
	}
}

func TestSyncBinary(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	config := Config{
		Version: 1,
		Global: GlobalConfig{
			InstallPath: "/global/bin",
		},
		Binaries: []Binary{
			{
				Id:       "first",
				Name:     "First",
				Provider: "github",
				Path:     "owner/first",
				Format:   ".tar.gz",
			},
			{
				Id:       "second",
				Name:     "Second",
				Provider: "github",
				Path:     "owner/second",
				Format:   ".zip",
			},
		},
	}

	if err := SyncBinary("second", config, dbService); err != nil {
		t.Fatalf("SyncBinary: %v", err)
	}
	second, err := dbService.Binaries.GetByUserID("second")
	if err != nil {
		t.Fatalf("get second binary: %v", err)
	}
	if second.InstallPath == nil || *second.InstallPath != "/global/bin" {
		t.Errorf("second install path = %v, want /global/bin", second.InstallPath)
	}
	if _, err := dbService.Binaries.GetByUserID("first"); err != database.ErrNotFound {
		t.Errorf("first binary lookup error = %v, want %v", err, database.ErrNotFound)
	}

	config.Version = 2
	config.Binaries[1].Name = "Second Updated"
	if err := SyncBinary("second", config, dbService); err != nil {
		t.Fatalf("SyncBinary update: %v", err)
	}
	second, err = dbService.Binaries.GetByUserID("second")
	if err != nil {
		t.Fatalf("get updated binary: %v", err)
	}
	if second.Name != "Second Updated" {
		t.Errorf("updated name = %q, want %q", second.Name, "Second Updated")
	}
	if second.ConfigVersion != 2 {
		t.Errorf("updated config version = %d, want 2", second.ConfigVersion)
	}
}

func TestSyncBinaryNotInConfig(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)

	err := SyncBinary("missing", Config{}, dbService)
	if err == nil || !strings.Contains(err.Error(), "binary not found in config") {
		t.Fatalf("SyncBinary error = %v, want missing config error", err)
	}
	binaries, listErr := dbService.Binaries.List()
	if listErr != nil {
		t.Fatalf("list binaries: %v", listErr)
	}
	if len(binaries) != 0 {
		t.Errorf("binaries = %d, want 0", len(binaries))
	}
}

func TestReadAndSync(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	config := Config{
		Version: 1,
		Binaries: []Binary{
			{
				Id:       "tool",
				Name:     "Tool",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".zip",
			},
		},
	}

	synced, err := ReadAndSync(config, dbService)
	if err != nil {
		t.Fatalf("ReadAndSync: %v", err)
	}
	if !reflect.DeepEqual(synced, config) {
		t.Errorf("returned config = %+v, want original config", synced)
	}
	if _, err := dbService.Binaries.GetByUserID("tool"); err != nil {
		t.Fatalf("get synced binary: %v", err)
	}
}

func TestSyncFunctionsPropagateDatabaseErrors(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	if err := dbService.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	config := Config{
		Version: 1,
		Binaries: []Binary{
			{
				Id:       "tool",
				Name:     "Tool",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".zip",
			},
		},
	}

	if err := SyncToDatabase(config, dbService); err == nil ||
		!strings.Contains(err.Error(), "failed to sync config to database") {
		t.Errorf("SyncToDatabase error = %v, want wrapped database error", err)
	}
	if err := SyncBinary("tool", config, dbService); err == nil ||
		!strings.Contains(err.Error(), "failed to sync binary to database") {
		t.Errorf("SyncBinary error = %v, want wrapped database error", err)
	}
	if _, err := ReadAndSync(config, dbService); err == nil ||
		!strings.Contains(err.Error(), "failed to sync to database") {
		t.Errorf("ReadAndSync error = %v, want wrapped database error", err)
	}
}
