package transfer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"togethertool/internal/session"
	"togethertool/internal/store"
)

const (
	ackInterval      = 64  // send ACK every 64 chunks
	maxUnackedChunks = 128 // flow control: max unacked chunks
	ackTimeout       = 5 * time.Second
)

// Sender handles sending files over a session.
type Sender struct {
	session   *session.Session
	store     *store.Store
	chunkSize int32

	// callbacks for UI updates
	OnProgress func(transferID string, fileIndex int32, progress float64, speedBps int64)

	// rootPaths maps fileIndex prefix to the original root path for file opening
	rootPaths map[int32]string
	mu        sync.Mutex

	// pendingAcceptCh is used to deliver MsgTransferAccept to a waiting sender.
	pendingAcceptCh chan *session.Message
	// pendingAckCh is used to deliver MsgChunkAck to a waiting sender.
	pendingAckCh chan *session.Message
	// pendingVerifyCh is used to deliver MsgTransferVerify to a waiting sender.
	pendingVerifyCh chan *session.Message
}

// NewSender creates a new Sender.
func NewSender(sess *session.Session, store *store.Store) *Sender {
	return &Sender{
		session:         sess,
		store:           store,
		chunkSize:       DefaultChunkSize,
		rootPaths:       make(map[int32]string),
		pendingAcceptCh: make(chan *session.Message, 1),
		pendingAckCh:    make(chan *session.Message, 64),
		pendingVerifyCh: make(chan *session.Message, 1),
	}
}

// DeliverMessage routes a received message to the sender's internal channel.
// Called from the main receiveLoop.
func (s *Sender) DeliverMessage(msg *session.Message) {
	switch msg.Type {
	case session.MsgTransferAccept:
		select {
		case s.pendingAcceptCh <- msg:
		default:
		}
	case session.MsgChunkAck:
		select {
		case s.pendingAckCh <- msg:
		default:
		}
	case session.MsgTransferVerify:
		select {
		case s.pendingVerifyCh <- msg:
		default:
		}
	case session.MsgTransferReject:
		select {
		case s.pendingAcceptCh <- msg:
		default:
		}
	case session.MsgTransferCancel:
		select {
		case s.pendingAckCh <- msg:
		default:
		}
	}
}

// SendFiles sends the given files to the remote peer.
func (s *Sender) SendFiles(transferID string, filePaths []string, downloadDir string) error {
	// Scan all files and track root paths for each group
	var allFiles []FileItem
	var totalSize int64
	rootPaths := make(map[int32]string) // baseIndex -> rootPath
	for _, p := range filePaths {
		absPath, err := filepath.Abs(p)
		if err != nil {
			return fmt.Errorf("resolving path %s: %w", p, err)
		}
		files, size, err := ScanFolder(p)
		if err != nil {
			return fmt.Errorf("scanning %s: %w", p, err)
		}
		baseIndex := int32(len(allFiles))
		rootPaths[baseIndex] = absPath
		for i := range files {
			files[i].FileIndex = baseIndex + int32(i)
		}
		allFiles = append(allFiles, files...)
		totalSize += size
	}
	s.rootPaths = rootPaths

	// Build and send transfer offer
	offer := &TransferOffer{
		TransferID: transferID,
		TotalSize:  totalSize,
		TotalFiles: int32(len(allFiles)),
		ChunkSize:  s.chunkSize,
		Files:      allFiles,
	}

	offerPayload, err := json.Marshal(offer)
	if err != nil {
		return fmt.Errorf("marshaling transfer offer: %w", err)
	}

	if err := s.session.SendMessage(&session.Message{
		Type:    session.MsgTransferOffer,
		Payload: offerPayload,
	}); err != nil {
		return fmt.Errorf("sending transfer offer: %w", err)
	}

	// Wait for transfer accept via channel (delivered by receiveLoop)
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()

	select {
	case msg := <-s.pendingAcceptCh:
		if msg.Type == session.MsgTransferReject {
			return fmt.Errorf("transfer rejected by remote peer")
		}
		if msg.Type == session.MsgTransferCancel {
			return fmt.Errorf("transfer cancelled by remote peer")
		}
		if msg.Type != session.MsgTransferAccept {
			return fmt.Errorf("unexpected message type: 0x%04x, expected MsgTransferAccept", msg.Type)
		}

	case <-deadline.C:
		return fmt.Errorf("timeout waiting for transfer accept")
	}

	// Send all files (non-dir)
	for _, fi := range allFiles {
		if fi.IsDir {
			continue
		}

		if err := s.sendFile(transferID, fi, downloadDir); err != nil {
			return fmt.Errorf("sending file %s: %w", fi.RelativePath, err)
		}
	}

	// Send transfer complete
	completePayload, err := json.Marshal(map[string]string{
		"transfer_id": transferID,
	})
	if err != nil {
		return fmt.Errorf("marshaling transfer complete: %w", err)
	}

	if err := s.session.SendMessage(&session.Message{
		Type:    session.MsgTransferComplete,
		Payload: completePayload,
	}); err != nil {
		return fmt.Errorf("sending transfer complete: %w", err)
	}

	// Wait for transfer verify via channel
	select {
	case <-s.pendingVerifyCh:
	case <-time.After(30 * time.Second):
		return fmt.Errorf("timeout waiting for transfer verify")
	}

	// Clear progress on successful completion
	_ = s.store.ClearProgress(transferID)

	return nil
}

func (s *Sender) sendFile(transferID string, fi FileItem, downloadDir string) error {
	// Find the root path for this file: the largest baseIdx <= fi.FileIndex
	var bestBase int32 = -1
	var rootPath string
	for baseIdx, root := range s.rootPaths {
		if baseIdx <= fi.FileIndex && baseIdx > bestBase {
			bestBase = baseIdx
			rootPath = root
		}
	}

	var fullPath string
	if rootPath != "" {
		fullPath = filepath.Join(rootPath, fi.RelativePath)
	} else {
		fullPath = fi.RelativePath
	}

	file, err := os.Open(fullPath)
	if err != nil {
		return fmt.Errorf("opening file: %w", err)
	}
	defer file.Close()

	var unackedCount int32
	var chunksSinceAck int32
	startTime := time.Now()
	var bytesSent int64

	for chunkIdx := int32(0); chunkIdx < fi.ChunkCount; chunkIdx++ {
		data, err := ReadChunk(file, chunkIdx, s.chunkSize)
		if err != nil {
			return fmt.Errorf("reading chunk %d: %w", chunkIdx, err)
		}

		chunk := EncodeChunkData(transferID, fi.FileIndex, chunkIdx, data)

		payload, err := json.Marshal(chunk)
		if err != nil {
			return fmt.Errorf("marshaling chunk data: %w", err)
		}

		if err := s.session.SendMessage(&session.Message{
			Type:    session.MsgChunkData,
			Payload: payload,
		}); err != nil {
			return fmt.Errorf("sending chunk %d: %w", chunkIdx, err)
		}

		unackedCount++
		chunksSinceAck++
		bytesSent += int64(len(data))

		// Flow control: drain ACKs from channel every ackInterval chunks
		if chunksSinceAck >= ackInterval || unackedCount >= maxUnackedChunks {
			// Drain all pending ACKs
			draining := true
			for draining {
				select {
				case msg := <-s.pendingAckCh:
					if msg.Type == session.MsgTransferCancel {
						return fmt.Errorf("transfer cancelled by remote peer")
					}
				default:
					draining = false
				}
			}
			unackedCount = 0
			chunksSinceAck = 0
		}

		// Report progress (every 8 chunks to reduce UI updates, skip first)
		if chunkIdx > 0 && chunkIdx%8 == 0 && s.OnProgress != nil {
			progress := float64(chunkIdx+1) / float64(fi.ChunkCount)
			elapsed := time.Since(startTime).Seconds()
			var speedBps int64
			if elapsed > 0 {
				speedBps = int64(float64(bytesSent) / elapsed)
			}
			s.OnProgress(transferID, fi.FileIndex, progress, speedBps)
		}

		// Save progress periodically
		if chunkIdx%ackInterval == 0 {
			bitmap := makeChunkBitmap(fi.ChunkCount, chunkIdx+1)
			_ = s.store.SaveProgress(transferID, int(fi.FileIndex), bitmap, fi.SHA256, downloadDir)
		}
	}

	// Drain any remaining ACKs
	draining := true
	for draining {
		select {
		case msg := <-s.pendingAckCh:
			if msg.Type == session.MsgTransferCancel {
				return fmt.Errorf("transfer cancelled by remote peer")
			}
		default:
			draining = false
		}
	}

	return nil
}

// makeChunkBitmap creates a bitmap of received chunks up to receivedCount.
func makeChunkBitmap(totalChunks int32, receivedCount int32) []byte {
	byteLen := (totalChunks + 7) / 8
	bitmap := make([]byte, byteLen)
	for i := int32(0); i < receivedCount && i < totalChunks; i++ {
		byteIdx := i / 8
		bitIdx := uint(i % 8)
		bitmap[byteIdx] |= 1 << bitIdx
	}
	return bitmap
}
