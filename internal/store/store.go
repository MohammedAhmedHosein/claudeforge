// Package store is ClaudeForge's local SQLite database: one file, WAL mode, numbered migrations.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, no CGO
)

// DB wraps the connection.
type DB struct{ *sql.DB }

// Path is the database file inside ClaudeForge's home.
func Path(forgeHome string) string { return filepath.Join(forgeHome, "forge.db") }

// Open opens (creating if needed) and migrates the database.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	db := &DB{conn}
	if err := db.migrate(); err != nil {
		conn.Close()
		return nil, err
	}
	// Indexes that only make queries faster live outside the versioned migrations, so a database
	// touched by this version still opens in an older one after `claudeforge rollback`.
	for _, index := range speedIndexes {
		db.Exec(index)
	}
	os.Chmod(path, 0o600)
	return db, nil
}

// speedIndexes are created if missing on every open.
var speedIndexes = []string{
	`CREATE INDEX IF NOT EXISTS prompts_session ON prompts (session_id)`, // the dashboard counts prompts per session
}

// Migrations are applied in order; never edit one that has shipped, add a new one.
var Migrations = []string{
	// 1: skill catalog and search index
	`CREATE TABLE kv (key TEXT PRIMARY KEY, value TEXT NOT NULL);
	 CREATE TABLE catalog_versions (tag TEXT PRIMARY KEY, commit_id TEXT, source TEXT, reviewed_at TEXT, counts TEXT);
	 CREATE TABLE catalog_skills (tag TEXT NOT NULL, id TEXT NOT NULL, status TEXT NOT NULL, risk TEXT, category TEXT, source TEXT,
	   description TEXT, hash TEXT, reasons TEXT, findings TEXT, files INTEGER, setup TEXT, PRIMARY KEY (tag, id));
	 CREATE TABLE decisions (id TEXT PRIMARY KEY, decision TEXT NOT NULL, reason TEXT NOT NULL, hash TEXT NOT NULL, decided_at TEXT NOT NULL);
	 CREATE TABLE search_docs (ns TEXT NOT NULL, n INTEGER NOT NULL, id TEXT NOT NULL, description TEXT, kind TEXT, len INTEGER NOT NULL, PRIMARY KEY (ns, n));
	 CREATE TABLE search_terms (ns TEXT NOT NULL, term TEXT NOT NULL, n INTEGER NOT NULL, tf INTEGER NOT NULL);
	 CREATE INDEX search_terms_lookup ON search_terms (ns, term);`,
	// 2: output compression savings, measured in characters
	`CREATE TABLE compressions (at TEXT NOT NULL, session_id TEXT, command TEXT, before_chars INTEGER NOT NULL, after_chars INTEGER NOT NULL, via TEXT NOT NULL);
	 CREATE INDEX compressions_at ON compressions (at);`,
	// 3: per-session working state and quality gate results
	`CREATE TABLE session_files (session_id TEXT NOT NULL, path TEXT NOT NULL, edited_at REAL NOT NULL, syntax_error TEXT, PRIMARY KEY (session_id, path));
	 CREATE TABLE session_checks (session_id TEXT NOT NULL, command TEXT NOT NULL, ok INTEGER NOT NULL, at REAL NOT NULL);
	 CREATE TABLE session_flags (session_id TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL, PRIMARY KEY (session_id, key));
	 CREATE TABLE gate_results (project TEXT PRIMARY KEY, at TEXT NOT NULL, fingerprint TEXT NOT NULL, data TEXT NOT NULL);
	 CREATE TABLE gate_baselines (project TEXT PRIMARY KEY, data TEXT NOT NULL);`,
	// 4: local history: sessions, prompts, tool actions, agents, token usage, opt-in full text
	`CREATE TABLE sessions (id TEXT PRIMARY KEY, started_at TEXT NOT NULL, ended_at TEXT, cwd TEXT, project TEXT, model TEXT, source TEXT, end_reason TEXT,
	   messages INTEGER, input_tokens INTEGER, output_tokens INTEGER, cache_read_tokens INTEGER, cache_write_tokens INTEGER);
	 CREATE TABLE prompts (session_id TEXT NOT NULL, at TEXT NOT NULL, chars INTEGER NOT NULL, text TEXT);
	 CREATE TABLE actions (session_id TEXT NOT NULL, at TEXT NOT NULL, tool TEXT NOT NULL, agent_type TEXT, target TEXT, outcome TEXT NOT NULL, reason TEXT, duration_ms INTEGER);
	 CREATE INDEX actions_session ON actions (session_id);
	 CREATE INDEX actions_at ON actions (at);
	 CREATE TABLE agents (session_id TEXT NOT NULL, agent_id TEXT NOT NULL, agent_type TEXT, started_at TEXT, ended_at TEXT, PRIMARY KEY (session_id, agent_id));
	 CREATE VIRTUAL TABLE history_text USING fts5 (session_id UNINDEXED, at UNINDEXED, role UNINDEXED, text);`,
}

// LogCompression records one shortened output.
func (db *DB) LogCompression(session, command string, before, after int, via string) error {
	if len(command) > 120 {
		command = command[:120]
	}
	_, err := db.Exec(`INSERT INTO compressions (at, session_id, command, before_chars, after_chars, via) VALUES (strftime('%Y-%m-%dT%H:%M:%SZ','now'), ?, ?, ?, ?, ?)`,
		session, command, before, after, via)
	return err
}

func (db *DB) migrate() error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`); err != nil {
		return err
	}
	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&current); err != nil {
		return err
	}
	if current > len(Migrations) {
		return fmt.Errorf("the database is from a newer ClaudeForge (schema %d, this one knows %d); update claudeforge", current, len(Migrations))
	}
	for i := current; i < len(Migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		for _, stmt := range strings.Split(Migrations[i], ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %d: %v", i+1, err)
			}
		}
		if _, err := tx.Exec(`INSERT INTO schema_version (version) VALUES (?)`, i+1); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Get reads a key from the kv table; "" when absent.
func (db *DB) Get(key string) string {
	var v string
	db.QueryRow(`SELECT value FROM kv WHERE key = ?`, key).Scan(&v)
	return v
}

// Set writes a key.
func (db *DB) Set(key, value string) error {
	_, err := db.Exec(`INSERT INTO kv (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
