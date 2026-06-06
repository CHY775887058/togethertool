package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// FileItem describes a single file in a transfer.
type FileItem struct {
	FileIndex    int32  `json:"file_index"`
	RelativePath string `json:"relative_path"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	ChunkCount   int32  `json:"chunk_count"`
	IsDir        bool   `json:"is_dir"`
}

// TransferOffer describes the initial offer sent from sender to receiver.
type TransferOffer struct {
	TransferID string     `json:"transfer_id"`
	TotalSize  int64      `json:"total_size"`
	TotalFiles int32      `json:"total_files"`
	ChunkSize  int32      `json:"chunk_size"`
	Files      []FileItem `json:"files"`
}

// ScanFolder recursively scans a directory and returns all file items.
// Symlinks are skipped.
func ScanFolder(rootPath string) ([]FileItem, int64, error) {
	absRoot, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, 0, fmt.Errorf("resolving path: %w", err)
	}

	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, 0, fmt.Errorf("stat root path: %w", err)
	}
	if !info.IsDir() {
		return ScanFile(absRoot)
	}

	var files []FileItem
	var totalSize int64
	var fileIndex int32

	err = filepath.Walk(absRoot, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip symlinks
		if fi.Mode()&os.ModeSymlink != 0 {
			if fi.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		relPath, err := filepath.Rel(absRoot, path)
		if err != nil {
			return fmt.Errorf("computing relative path: %w", err)
		}

		// Use forward slashes for cross-platform compatibility
		relPath = filepath.ToSlash(relPath)

		if fi.IsDir() {
			files = append(files, FileItem{
				FileIndex:    fileIndex,
				RelativePath: relPath,
				Size:         0,
				SHA256:       "",
				ChunkCount:   0,
				IsDir:        true,
			})
			fileIndex++
			return nil
		}

		sha, err := ComputeFileSHA256(path)
		if err != nil {
			return fmt.Errorf("computing SHA256 for %s: %w", path, err)
		}

		chunkCount := int32(fi.Size() / int64(DefaultChunkSize))
		if fi.Size()%int64(DefaultChunkSize) != 0 {
			chunkCount++
		}

		files = append(files, FileItem{
			FileIndex:    fileIndex,
			RelativePath: relPath,
			Size:         fi.Size(),
			SHA256:       sha,
			ChunkCount:   chunkCount,
			IsDir:        false,
		})
		totalSize += fi.Size()
		fileIndex++

		return nil
	})

	if err != nil {
		return nil, 0, fmt.Errorf("walking directory: %w", err)
	}

	return files, totalSize, nil
}

// ScanFile scans a single file and returns its file item.
func ScanFile(filePath string) ([]FileItem, int64, error) {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return nil, 0, fmt.Errorf("resolving path: %w", err)
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, 0, fmt.Errorf("stat file: %w", err)
	}

	if info.IsDir() {
		return ScanFolder(absPath)
	}

	sha, err := ComputeFileSHA256(absPath)
	if err != nil {
		return nil, 0, fmt.Errorf("computing SHA256: %w", err)
	}

	chunkCount := int32(info.Size() / int64(DefaultChunkSize))
	if info.Size()%int64(DefaultChunkSize) != 0 {
		chunkCount++
	}

	files := []FileItem{
		{
			FileIndex:    0,
			RelativePath: filepath.Base(absPath),
			Size:         info.Size(),
			SHA256:       sha,
			ChunkCount:   chunkCount,
			IsDir:        false,
		},
	}

	return files, info.Size(), nil
}

// RebuildFolder creates the directory structure for the transferred files.
func RebuildFolder(downloadDir string, files []FileItem) error {
	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		return fmt.Errorf("creating download directory: %w", err)
	}

	for _, f := range files {
		// Validate relative path to prevent path traversal
		if !isSafePath(downloadDir, f.RelativePath) {
			return fmt.Errorf("unsafe relative path rejected: %s", f.RelativePath)
		}

		if !f.IsDir {
			// Ensure the parent directory exists
			parentDir := filepath.Dir(filepath.Join(downloadDir, f.RelativePath))
			if err := os.MkdirAll(parentDir, 0755); err != nil {
				return fmt.Errorf("creating directory %s: %w", parentDir, err)
			}
		} else {
			dirPath := filepath.Join(downloadDir, f.RelativePath)
			if err := os.MkdirAll(dirPath, 0755); err != nil {
				return fmt.Errorf("creating directory %s: %w", dirPath, err)
			}
		}
	}

	return nil
}

// ComputeFileSHA256 computes the SHA-256 hash of a file.
func ComputeFileSHA256(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("opening file: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hashing file: %w", err)
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}
