package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("creating data directory: %w", err)
	}

	dbPath := filepath.Join(dataDir, "transfer.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("running migrations: %w", err)
	}

	return s, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS transfer_progress (
			transfer_id TEXT NOT NULL,
			file_index INTEGER NOT NULL,
			chunk_bitmap BLOB NOT NULL,
			file_sha256 TEXT NOT NULL,
			download_dir TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			PRIMARY KEY (transfer_id, file_index)
		);
	`)
	if err != nil {
		return fmt.Errorf("creating transfer_progress table: %w", err)
	}
	return nil
}

func (s *Store) SaveProgress(transferID string, fileIndex int, chunkBitmap []byte, fileSHA256 string, downloadDir string) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`
		INSERT OR REPLACE INTO transfer_progress (transfer_id, file_index, chunk_bitmap, file_sha256, download_dir, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, transferID, fileIndex, chunkBitmap, fileSHA256, downloadDir, now)
	if err != nil {
		return fmt.Errorf("saving progress: %w", err)
	}
	return nil
}

func (s *Store) LoadProgress(transferID string, fileIndex int) (chunkBitmap []byte, fileSHA256 string, downloadDir string, err error) {
	row := s.db.QueryRow(`
		SELECT chunk_bitmap, file_sha256, download_dir
		FROM transfer_progress
		WHERE transfer_id = ? AND file_index = ?
	`, transferID, fileIndex)

	var bitmap []byte
	var sha string
	var dir string
	if err := row.Scan(&bitmap, &sha, &dir); err != nil {
		if err == sql.ErrNoRows {
			return nil, "", "", nil
		}
		return nil, "", "", fmt.Errorf("loading progress: %w", err)
	}

	return bitmap, sha, dir, nil
}

func (s *Store) ClearProgress(transferID string) error {
	_, err := s.db.Exec(`
		DELETE FROM transfer_progress WHERE transfer_id = ?
	`, transferID)
	if err != nil {
		return fmt.Errorf("clearing progress: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}
