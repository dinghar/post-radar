package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type SeenStore struct {
	db *sql.DB
}

func NewSeenStore() (*SeenStore, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting home dir: %w", err)
	}

	dbDir := filepath.Join(homeDir, ".post-radar")
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return nil, fmt.Errorf("creating db dir: %w", err)
	}

	dbPath := filepath.Join(dbDir, "seen.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS seen_posts (
		id TEXT PRIMARY KEY,
		source TEXT NOT NULL,
		first_seen TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		return nil, fmt.Errorf("creating table: %w", err)
	}

	return &SeenStore{db: db}, nil
}

func (s *SeenStore) FilterUnseen(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	seen := make(map[string]bool)
	for _, id := range ids {
		var exists int
		err := s.db.QueryRow("SELECT COUNT(*) FROM seen_posts WHERE id = ?", id).Scan(&exists)
		if err != nil {
			return nil, fmt.Errorf("checking seen status: %w", err)
		}
		if exists > 0 {
			seen[id] = true
		}
	}

	var unseen []string
	for _, id := range ids {
		if !seen[id] {
			unseen = append(unseen, id)
		}
	}
	return unseen, nil
}

func (s *SeenStore) MarkSeen(id, source string) error {
	_, err := s.db.Exec("INSERT OR IGNORE INTO seen_posts (id, source) VALUES (?, ?)", id, source)
	return err
}

func (s *SeenStore) Prune(olderThan time.Duration) error {
	cutoff := time.Now().Add(-olderThan)
	_, err := s.db.Exec("DELETE FROM seen_posts WHERE first_seen < ?", cutoff)
	return err
}

func (s *SeenStore) Close() error {
	return s.db.Close()
}
