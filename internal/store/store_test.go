package store

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestOpenMigratesOnceAndKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	db.Set("catalog.active", "v1.0.0")
	db.Close()
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if db.Get("catalog.active") != "v1.0.0" {
		t.Fatal("data lost on reopen")
	}
	var versions int
	db.QueryRow(`SELECT COUNT(*) FROM schema_version`).Scan(&versions)
	if versions != len(Migrations) {
		t.Fatalf("%d migration rows, want %d", versions, len(Migrations))
	}
}

func TestRefusesANewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.db")
	db, _ := Open(path)
	db.Exec(`INSERT INTO schema_version (version) VALUES (999)`)
	db.Close()
	if _, err := Open(path); err == nil {
		t.Fatal("opened a database from a newer version")
	}
}

func TestConcurrentWritersFromSeparateConnections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forge.db")
	first, _ := Open(path)
	first.Close()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			db, err := Open(path)
			if err != nil {
				errs <- err
				return
			}
			defer db.Close()
			for j := 0; j < 20; j++ {
				if err := db.Set("k", "v"); err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestSchemaStaysReadableByTheLastRelease(t *testing.T) {
	// 0.1.x knows 4 migrations and refuses a newer schema; speed indexes must not bump it
	db, err := Open(filepath.Join(t.TempDir(), "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	db.QueryRow(`SELECT MAX(version) FROM schema_version`).Scan(&version)
	if version != 4 || len(Migrations) != 4 {
		t.Fatalf("schema %d with %d migrations: a new migration breaks rollback to 0.1.x; add it only with a release that says so", version, len(Migrations))
	}
	var index string
	if db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'index' AND name = 'prompts_session'`).Scan(&index); index == "" {
		t.Fatal("the prompts index was not created")
	}
}
