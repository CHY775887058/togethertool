package transfer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"togethertool/internal/session"
	"togethertool/internal/store"
)

const tempDirName = ".togethertool_tmp"

// isSafePath checks that a relative path does not escape the base directory.
// It rejects paths containing ".." elements or absolute paths.
func isSafePath(baseDir, relPath string) bool {
	// Reject absolute paths
	if filepath.IsAbs(relPath) {
		return false
	}
	// Reject paths with ".." elements
	for _, part := range strings.Split(relPath, string(filepath.Separator)) {
		if part == ".." {
			return false
		}
	}
	// Also check with forward slashes (cross-platform paths from sender)
	for _, part := range strings.Split(relPath, "/") {
		if part == ".." {
			return false
		}
	}
	// Verify the joined path is still under baseDir
	joined := filepath.Join(baseDir, relPath)
	absBase, _ := filepath.Abs(baseDir)
	absJoined, _ := filepath.Abs(joined)
	return strings.HasPrefix(absJoined, absBase+string(filepath.Separator)) || absJoined == absBase
}

// Receiver handles receiving files from a remote peer.
type Receiver struct {
	session   *session.Session
	store     *store.Store
	OnProgress func(transferID string, fileIndex int32, progress float64, speedBps int64)
	OnOffer    func(offer *TransferOffer) // notify UI of incoming transfer

	mu          sync.Mutex
	pendingOffer *TransferOffer
	// Track received chunks per file
	fileState map[string]*receiveFileState
}

type receiveFileState struct {
	fileIndex      int32
	chunkCount     int32
	chunkBitmap    []byte
	tempFile       *os.File
	bytesWritten   int64
	startTime      time.Time
	chunksSinceAck int32
	downloadDir    string
	relativePath   string
	expectedSHA256 string
}

// NewReceiver creates a new Receiver.
func NewReceiver(sess *session.Session, store *store.Store) *Receiver {
	return &Receiver{
		session:   sess,
		store:     store,
		fileState: make(map[string]*receiveFileState),
	}
}

// AcceptTransfer accepts an incoming transfer offer.
func (r *Receiver) AcceptTransfer(transferID string, acceptedFiles []int32, downloadDir string) error {
	acceptPayload, err := json.Marshal(map[string]interface{}{
		"transfer_id":    transferID,
		"accepted_files": acceptedFiles,
		"download_dir":   downloadDir,
	})
	if err != nil {
		return fmt.Errorf("marshaling transfer accept: %w", err)
	}

	if err := r.session.SendMessage(&session.Message{
		Type:    session.MsgTransferAccept,
		Payload: acceptPayload,
	}); err != nil {
		return fmt.Errorf("sending transfer accept: %w", err)
	}

	return nil
}

// RejectTransfer rejects an incoming transfer offer.
func (r *Receiver) RejectTransfer(transferID string) error {
	rejectPayload, err := json.Marshal(map[string]string{
		"transfer_id": transferID,
	})
	if err != nil {
		return fmt.Errorf("marshaling transfer reject: %w", err)
	}

	if err := r.session.SendMessage(&session.Message{
		Type:    session.MsgTransferReject,
		Payload: rejectPayload,
	}); err != nil {
		return fmt.Errorf("sending transfer reject: %w", err)
	}

	return nil
}

// HandleMessage dispatches a received message to the appropriate handler.
// This is called from the main receiveLoop; the receiver does NOT read from the session itself.
func (r *Receiver) HandleMessage(msg *session.Message) error {
	switch msg.Type {
	case session.MsgTransferOffer:
		return r.handleTransferOffer(msg)
	case session.MsgChunkData:
		return r.handleChunkData(msg)
	case session.MsgTransferComplete:
		return r.handleTransferComplete(msg)
	case session.MsgTransferCancel:
		return r.handleTransferCancel(msg)
	}
	return nil
}

func (r *Receiver) handleTransferOffer(msg *session.Message) error {
	var offer TransferOffer
	if err := json.Unmarshal(msg.Payload, &offer); err != nil {
		return fmt.Errorf("unmarshaling transfer offer: %w", err)
	}

	r.mu.Lock()
	r.pendingOffer = &offer
	r.mu.Unlock()

	if r.OnOffer != nil {
		r.OnOffer(&offer)
	}

	return nil
}

func (r *Receiver) handleChunkData(msg *session.Message) error {
	var chunk ChunkData
	if err := json.Unmarshal(msg.Payload, &chunk); err != nil {
		return fmt.Errorf("unmarshaling chunk data: %w", err)
	}

	// Decode the base64 data
	rawData, err := chunk.DecodeData()
	if err != nil {
		return fmt.Errorf("decoding chunk data: %w", err)
	}

	// Verify CRC32
	if ComputeCRC32(rawData) != chunk.CRC32 {
		return fmt.Errorf("CRC32 mismatch for chunk %d of file %d", chunk.ChunkIndex, chunk.FileIndex)
	}

	key := fileStateKey(chunk.TransferID, chunk.FileIndex)

	r.mu.Lock()
	state, exists := r.fileState[key]
	if !exists {
		r.mu.Unlock()
		return fmt.Errorf("received chunk for unknown file state: %s", key)
	}

	// Write data to temp file (under lock to prevent concurrent writes)
	offset := int64(chunk.ChunkIndex) * int64(DefaultChunkSize)
	if _, err := state.tempFile.WriteAt(rawData, offset); err != nil {
		r.mu.Unlock()
		return fmt.Errorf("writing chunk to temp file: %w", err)
	}

	// Update bitmap
	byteIdx := chunk.ChunkIndex / 8
	bitIdx := uint(chunk.ChunkIndex % 8)
	if int(byteIdx) < len(state.chunkBitmap) {
		state.chunkBitmap[byteIdx] |= 1 << bitIdx
	}

	state.bytesWritten += int64(len(rawData))
	state.chunksSinceAck++

	// Snapshot values for callbacks (under lock)
	chunkCount := state.chunkCount
	bytesWritten := state.bytesWritten
	startTime := state.startTime
	chunksSinceAck := state.chunksSinceAck

	// Send ACK every ackInterval chunks
	if chunksSinceAck >= ackInterval {
		if err := r.sendChunkAck(chunk.TransferID, chunk.FileIndex, chunk.ChunkIndex, state); err != nil {
			r.mu.Unlock()
			return fmt.Errorf("sending chunk ACK: %w", err)
		}
		state.chunksSinceAck = 0
	}

	// Save progress periodically
	if state.chunksSinceAck == 0 {
		_ = r.store.SaveProgress(chunk.TransferID, int(chunk.FileIndex), state.chunkBitmap, "", "")
	}

	r.mu.Unlock()

	// Report progress (every 8 chunks, outside lock)
	if r.OnProgress != nil && (chunk.ChunkIndex+1)%8 == 0 {
		progress := float64(chunk.ChunkIndex+1) / float64(chunkCount)
		elapsed := time.Since(startTime).Seconds()
		var speedBps int64
		if elapsed > 0 {
			speedBps = int64(float64(bytesWritten) / elapsed)
		}
		r.OnProgress(chunk.TransferID, chunk.FileIndex, progress, speedBps)
	}

	return nil
}

func (r *Receiver) handleTransferComplete(msg *session.Message) error {
	var completeMsg struct {
		TransferID string `json:"transfer_id"`
	}
	if err := json.Unmarshal(msg.Payload, &completeMsg); err != nil {
		return fmt.Errorf("unmarshaling transfer complete: %w", err)
	}

	// Verify SHA-256 for all files and rename temp files to final
	r.mu.Lock()
	defer r.mu.Unlock()

	for key, state := range r.fileState {
		if state.tempFile == nil {
			continue
		}

		tempPath := state.tempFile.Name()
		state.tempFile.Close()

		// The final path is downloadDir/relativePath
		finalPath := filepath.Join(state.downloadDir, state.relativePath)

		// Validate path again before rename (defense in depth)
		if !isSafePath(state.downloadDir, state.relativePath) {
			_ = os.Remove(tempPath)
			return fmt.Errorf("unsafe relative path rejected: %s", state.relativePath)
		}

		// Verify SHA-256
		computedSHA, err := ComputeFileSHA256(tempPath)
		if err != nil {
			return fmt.Errorf("computing SHA256 for temp file: %w", err)
		}

		if computedSHA != state.expectedSHA256 {
			_ = os.Remove(tempPath)
			return fmt.Errorf("SHA256 mismatch for file %s: expected %s, got %s",
				state.relativePath, state.expectedSHA256, computedSHA)
		}

		// Ensure parent directory exists
		if err := os.MkdirAll(filepath.Dir(finalPath), 0755); err != nil {
			return fmt.Errorf("creating final directory: %w", err)
		}

		// Rename temp file to final (remove existing file first on Windows)
		if _, err := os.Stat(finalPath); err == nil {
			_ = os.Remove(finalPath)
		}
		if err := os.Rename(tempPath, finalPath); err != nil {
			return fmt.Errorf("renaming temp file to final: %w", err)
		}

		// Send verify message
		verifyPayload, err := json.Marshal(map[string]interface{}{
			"transfer_id": completeMsg.TransferID,
			"file_index":  state.fileIndex,
			"sha256":      computedSHA,
			"status":      "ok",
		})
		if err != nil {
			return fmt.Errorf("marshaling transfer verify: %w", err)
		}

		if err := r.session.SendMessage(&session.Message{
			Type:    session.MsgTransferVerify,
			Payload: verifyPayload,
		}); err != nil {
			return fmt.Errorf("sending transfer verify: %w", err)
		}

		delete(r.fileState, key)
	}

	// Clear progress
	_ = r.store.ClearProgress(completeMsg.TransferID)

	return nil
}

func (r *Receiver) handleTransferCancel(msg *session.Message) error {
	var cancelMsg struct {
		TransferID string `json:"transfer_id"`
	}
	if err := json.Unmarshal(msg.Payload, &cancelMsg); err != nil {
		return fmt.Errorf("unmarshaling transfer cancel: %w", err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Clean up temp files
	for key, state := range r.fileState {
		if state.tempFile != nil {
			tempPath := state.tempFile.Name()
			state.tempFile.Close()
			_ = os.Remove(tempPath)
		}
		delete(r.fileState, key)
	}

	_ = r.store.ClearProgress(cancelMsg.TransferID)

	return nil
}

func (r *Receiver) sendChunkAck(transferID string, fileIndex int32, lastChunk int32, state *receiveFileState) error {
	ack := ChunkAck{
		TransferID:    transferID,
		FileIndex:     fileIndex,
		LastChunk:     lastChunk,
		ReceivedCount: countReceivedChunks(state.chunkBitmap),
	}

	payload, err := json.Marshal(ack)
	if err != nil {
		return fmt.Errorf("marshaling chunk ACK: %w", err)
	}

	if err := r.session.SendMessage(&session.Message{
		Type:    session.MsgChunkAck,
		Payload: payload,
	}); err != nil {
		return fmt.Errorf("sending chunk ACK: %w", err)
	}

	return nil
}

// InitFileReceiveState initializes the receive state for a file.
// This should be called after accepting a transfer to prepare temp files.
func (r *Receiver) InitFileReceiveState(transferID string, fi FileItem, downloadDir string) error {
	// Validate relative path to prevent path traversal
	if !isSafePath(downloadDir, fi.RelativePath) {
		return fmt.Errorf("unsafe relative path rejected: %s", fi.RelativePath)
	}

	key := fileStateKey(transferID, fi.FileIndex)

	// Create temp directory
	tmpDir := filepath.Join(downloadDir, tempDirName)
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return fmt.Errorf("creating temp directory: %w", err)
	}

	// Create temp file
	tempPath := filepath.Join(tmpDir, fi.RelativePath+".tmp")
	if err := os.MkdirAll(filepath.Dir(tempPath), 0755); err != nil {
		return fmt.Errorf("creating temp file parent directory: %w", err)
	}

	tempFile, err := os.OpenFile(tempPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}

	// Pre-allocate file size
	if err := tempFile.Truncate(fi.Size); err != nil {
		tempFile.Close()
		_ = os.Remove(tempPath)
		return fmt.Errorf("pre-allocating temp file: %w", err)
	}

	bitmapLen := (fi.ChunkCount + 7) / 8
	bitmap := make([]byte, bitmapLen)

	r.mu.Lock()
	r.fileState[key] = &receiveFileState{
		fileIndex:      fi.FileIndex,
		chunkCount:     fi.ChunkCount,
		chunkBitmap:    bitmap,
		tempFile:       tempFile,
		startTime:      time.Now(),
		downloadDir:    downloadDir,
		relativePath:   fi.RelativePath,
		expectedSHA256: fi.SHA256,
	}
	r.mu.Unlock()

	return nil
}

func fileStateKey(transferID string, fileIndex int32) string {
	return fmt.Sprintf("%s:%d", transferID, fileIndex)
}

func countReceivedChunks(bitmap []byte) int32 {
	var count int32
	for _, b := range bitmap {
		for b != 0 {
			count += int32(b & 1)
			b >>= 1
		}
	}
	return count
}
