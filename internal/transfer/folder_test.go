package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestScanFile(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "testfile.txt")
	content := []byte("test content for scanning")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	files, totalSize, err := ScanFile(filePath)
	if err != nil {
		t.Fatalf("ScanFile failed: %v", err)
	}

	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	f := files[0]
	if f.RelativePath != "testfile.txt" {
		t.Errorf("RelativePath: got %q, want %q", f.RelativePath, "testfile.txt")
	}
	if f.Size != int64(len(content)) {
		t.Errorf("Size: got %d, want %d", f.Size, len(content))
	}
	if f.IsDir {
		t.Error("IsDir should be false")
	}
	if f.SHA256 == "" {
		t.Error("SHA256 should not be empty")
	}
	if totalSize != int64(len(content)) {
		t.Errorf("totalSize: got %d, want %d", totalSize, len(content))
	}
}

func TestScanFolder(t *testing.T) {
	tmpDir := t.TempDir()

	// Create files
	if err := os.WriteFile(filepath.Join(tmpDir, "a.txt"), []byte("aaa"), 0644); err != nil {
		t.Fatalf("writing a.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "b.txt"), []byte("bbbb"), 0644); err != nil {
		t.Fatalf("writing b.txt: %v", err)
	}

	// Create empty subdirectory
	if err := os.MkdirAll(filepath.Join(tmpDir, "subdir"), 0755); err != nil {
		t.Fatalf("creating subdir: %v", err)
	}

	files, totalSize, err := ScanFolder(tmpDir)
	if err != nil {
		t.Fatalf("ScanFolder failed: %v", err)
	}

	// Should have: "." (root), a.txt, b.txt, subdir = 4 items
	if len(files) != 4 {
		t.Errorf("expected 4 items, got %d", len(files))
	}

	// Verify total size
	expectedSize := int64(3 + 4) // "aaa" + "bbbb"
	if totalSize != expectedSize {
		t.Errorf("totalSize: got %d, want %d", totalSize, expectedSize)
	}

	// Verify subdir is marked as directory
	foundDir := false
	for _, f := range files {
		if f.RelativePath == "subdir" && f.IsDir {
			foundDir = true
		}
	}
	if !foundDir {
		t.Error("subdir not found or not marked as directory")
	}
}

func TestComputeFileSHA256(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "hashme.txt")
	content := []byte("known content for sha256")
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	result, err := ComputeFileSHA256(filePath)
	if err != nil {
		t.Fatalf("ComputeFileSHA256 failed: %v", err)
	}

	// Compute expected SHA256
	h := sha256.Sum256(content)
	expected := hex.EncodeToString(h[:])

	if result != expected {
		t.Errorf("SHA256 mismatch: got %s, want %s", result, expected)
	}
}
