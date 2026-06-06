package transfer

import (
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func TestComputeCRC32(t *testing.T) {
	data := []byte("hello world")
	expected := crc32.ChecksumIEEE(data)
	result := ComputeCRC32(data)
	if result != expected {
		t.Errorf("ComputeCRC32: got %d, want %d", result, expected)
	}
}

func TestReadChunk(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "testfile.bin")

	content := make([]byte, 200)
	for i := range content {
		content[i] = byte(i)
	}
	if err := os.WriteFile(filePath, content, 0644); err != nil {
		t.Fatalf("writing test file: %v", err)
	}

	f, err := os.Open(filePath)
	if err != nil {
		t.Fatalf("opening test file: %v", err)
	}
	defer f.Close()

	// Read first chunk (chunkSize=100)
	chunk, err := ReadChunk(f, 0, 100)
	if err != nil {
		t.Fatalf("ReadChunk failed: %v", err)
	}
	if len(chunk) != 100 {
		t.Errorf("chunk length: got %d, want 100", len(chunk))
	}
	for i, b := range chunk {
		if b != byte(i) {
			t.Errorf("chunk[%d]: got %d, want %d", i, b, byte(i))
			break
		}
	}

	// Read second chunk
	chunk2, err := ReadChunk(f, 1, 100)
	if err != nil {
		t.Fatalf("ReadChunk (second) failed: %v", err)
	}
	if len(chunk2) != 100 {
		t.Errorf("chunk2 length: got %d, want 100", len(chunk2))
	}
}
