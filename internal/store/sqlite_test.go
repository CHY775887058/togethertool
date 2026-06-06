package store

import (
	"testing"
)

func TestStoreSaveLoadProgress(t *testing.T) {
	tmpDir := t.TempDir()

	s, err := NewStore(tmpDir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer s.Close()

	bitmap := []byte{0xFF, 0x0F, 0xAA}
	sha := "abc123def456"
	dir := "/tmp/downloads"

	if err := s.SaveProgress("transfer-1", 0, bitmap, sha, dir); err != nil {
		t.Fatalf("SaveProgress failed: %v", err)
	}

	loadedBitmap, loadedSHA, loadedDir, err := s.LoadProgress("transfer-1", 0)
	if err != nil {
		t.Fatalf("LoadProgress failed: %v", err)
	}

	if string(loadedBitmap) != string(bitmap) {
		t.Errorf("bitmap mismatch: got %v, want %v", loadedBitmap, bitmap)
	}
	if loadedSHA != sha {
		t.Errorf("SHA256 mismatch: got %q, want %q", loadedSHA, sha)
	}
	if loadedDir != dir {
		t.Errorf("download dir mismatch: got %q, want %q", loadedDir, dir)
	}
}

func TestStoreClearProgress(t *testing.T) {
	tmpDir := t.TempDir()

	s, err := NewStore(tmpDir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer s.Close()

	if err := s.SaveProgress("transfer-2", 0, []byte{0xFF}, "sha", "/dir"); err != nil {
		t.Fatalf("SaveProgress failed: %v", err)
	}

	if err := s.ClearProgress("transfer-2"); err != nil {
		t.Fatalf("ClearProgress failed: %v", err)
	}

	bitmap, sha, dir, err := s.LoadProgress("transfer-2", 0)
	if err != nil {
		t.Fatalf("LoadProgress after clear failed: %v", err)
	}
	if bitmap != nil || sha != "" || dir != "" {
		t.Errorf("expected empty result after clear, got bitmap=%v sha=%q dir=%q", bitmap, sha, dir)
	}
}
