package repository

import (
	"errors"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
)

func TestBinariesRepositoryReportsDatabaseErrors(t *testing.T) {
	newRepository := func(t *testing.T) *BinariesRepository {
		t.Helper()
		db := setupTestDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		return NewBinariesRepository(db)
	}

	for _, test := range []struct {
		name string
		call func(*BinariesRepository) error
	}{
		{"create", func(repo *BinariesRepository) error {
			return repo.Create(&database.Binary{})
		}},
		{"update", func(repo *BinariesRepository) error {
			return repo.Update(&database.Binary{ID: 1})
		}},
		{"get", func(repo *BinariesRepository) error {
			_, err := repo.Get(1)
			return err
		}},
		{"get by user ID", func(repo *BinariesRepository) error {
			_, err := repo.GetByUserID("tool")
			return err
		}},
		{"get by name", func(repo *BinariesRepository) error {
			_, err := repo.GetByName("tool")
			return err
		}},
		{"list", func(repo *BinariesRepository) error {
			_, err := repo.List()
			return err
		}},
		{"delete", func(repo *BinariesRepository) error {
			return repo.Delete(1)
		}},
		{"sync from config", func(repo *BinariesRepository) error {
			return repo.SyncFromConfig(nil, 1)
		}},
		{"sync binary", func(repo *BinariesRepository) error {
			return repo.SyncBinary(ConfigBinary{ID: "tool"}, 1)
		}},
		{"list with version details", func(repo *BinariesRepository) error {
			_, err := repo.ListWithVersionDetails("none")
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.call(newRepository(t))
			if err == nil {
				t.Fatal("repository operation should fail on a closed database")
			}
		})
	}
}

func TestDownloadsRepositoryReportsDatabaseErrors(t *testing.T) {
	newRepository := func(t *testing.T) *DownloadsRepository {
		t.Helper()
		db := setupTestDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		return NewDownloadsRepository(db)
	}

	for _, test := range []struct {
		name string
		call func(*DownloadsRepository) error
	}{
		{"create", func(repo *DownloadsRepository) error {
			return repo.Create(&database.Download{})
		}},
		{"get", func(repo *DownloadsRepository) error {
			_, err := repo.Get(1, "v1")
			return err
		}},
		{"update last accessed", func(repo *DownloadsRepository) error {
			return repo.UpdateLastAccessed(1)
		}},
		{"mark complete", func(repo *DownloadsRepository) error {
			return repo.MarkComplete(1)
		}},
		{"list for cleanup", func(repo *DownloadsRepository) error {
			_, err := repo.ListForCleanup(1, 10)
			return err
		}},
		{"get incomplete", func(repo *DownloadsRepository) error {
			_, err := repo.GetIncomplete()
			return err
		}},
		{"delete", func(repo *DownloadsRepository) error {
			return repo.Delete(1)
		}},
		{"list by binary", func(repo *DownloadsRepository) error {
			_, err := repo.ListByBinary(1)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.call(newRepository(t))
			if err == nil {
				t.Fatal("repository operation should fail on a closed database")
			}
		})
	}
}

func TestInstallationsRepositoryReportsDatabaseErrors(t *testing.T) {
	newRepository := func(t *testing.T) *InstallationsRepository {
		t.Helper()
		db := setupTestDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		return NewInstallationsRepository(db)
	}

	for _, test := range []struct {
		name string
		call func(*InstallationsRepository) error
	}{
		{"create", func(repo *InstallationsRepository) error {
			return repo.Create(&database.Installation{})
		}},
		{"get", func(repo *InstallationsRepository) error {
			_, err := repo.Get(1, "v1")
			return err
		}},
		{"get by ID", func(repo *InstallationsRepository) error {
			_, err := repo.GetByID(1)
			return err
		}},
		{"list by binary", func(repo *InstallationsRepository) error {
			_, err := repo.ListByBinary(1)
			return err
		}},
		{"get latest", func(repo *InstallationsRepository) error {
			_, err := repo.GetLatest(1)
			return err
		}},
		{"delete", func(repo *InstallationsRepository) error {
			return repo.Delete(1)
		}},
		{"verify checksum", func(repo *InstallationsRepository) error {
			_, err := repo.VerifyChecksum(1, "checksum")
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.call(newRepository(t))
			if err == nil {
				t.Fatal("repository operation should fail on a closed database")
			}
		})
	}
}

func TestVersionsRepositoryReportsDatabaseErrors(t *testing.T) {
	newRepository := func(t *testing.T) *VersionsRepository {
		t.Helper()
		db := setupTestDB(t)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		return NewVersionsRepository(db)
	}

	for _, test := range []struct {
		name string
		call func(*VersionsRepository) error
	}{
		{"set", func(repo *VersionsRepository) error {
			return repo.Set(1, 1, "/tmp/tool")
		}},
		{"get", func(repo *VersionsRepository) error {
			_, err := repo.Get(1)
			return err
		}},
		{"unset", func(repo *VersionsRepository) error {
			return repo.Unset(1)
		}},
		{"get with installation", func(repo *VersionsRepository) error {
			_, _, err := repo.GetWithInstallation(1)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.call(newRepository(t))
			if err == nil {
				t.Fatal("repository operation should fail on a closed database")
			}
		})
	}
}

func TestRepositoryErrorsDoNotMasqueradeAsNotFound(t *testing.T) {
	db := setupTestDB(t)
	_ = db.Close()
	repositories := []struct {
		name string
		call func() error
	}{
		{"binary", func() error {
			_, err := NewBinariesRepository(db).Get(1)
			return err
		}},
		{"download", func() error {
			_, err := NewDownloadsRepository(db).Get(1, "v1")
			return err
		}},
		{"installation", func() error {
			_, err := NewInstallationsRepository(db).Get(1, "v1")
			return err
		}},
		{"version", func() error {
			_, err := NewVersionsRepository(db).Get(1)
			return err
		}},
	}
	for _, test := range repositories {
		t.Run(test.name, func(t *testing.T) {
			err := test.call()
			if err == nil || errors.Is(err, database.ErrNotFound) || !strings.Contains(err.Error(), "failed") {
				t.Errorf("error = %v", err)
			}
		})
	}
}
