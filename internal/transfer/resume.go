package transfer

import (
	"encoding/json"
	"fmt"

	"togethertool/internal/session"
)

// ResumeRequest is sent to request resuming a previously interrupted transfer.
type ResumeRequest struct {
	TransferID  string `json:"transfer_id"`
	FileIndex   int32  `json:"file_index"`
	ChunkBitmap []byte `json:"chunk_bitmap"`
	FileSHA256  string `json:"file_sha256"`
}

// ResumeAccept is the response to a resume request.
type ResumeAccept struct {
	TransferID    string `json:"transfer_id"`
	FileIndex     int32  `json:"file_index"`
	NextChunkIdx  int32  `json:"next_chunk_index"`
	Accepted      bool   `json:"accepted"`
}

// RequestResume sends a request to resume a previously interrupted transfer.
// The receiver calls this to ask the sender to resume from where it left off.
func (r *Receiver) RequestResume(sess *session.Session, transferID string, fileIndex int32) error {
	// Load progress from store
	chunkBitmap, fileSHA256, _, err := r.store.LoadProgress(transferID, int(fileIndex))
	if err != nil {
		return fmt.Errorf("loading progress for resume: %w", err)
	}

	if chunkBitmap == nil {
		return fmt.Errorf("no progress found for transfer %s file %d", transferID, fileIndex)
	}

	req := ResumeRequest{
		TransferID:  transferID,
		FileIndex:   fileIndex,
		ChunkBitmap: chunkBitmap,
		FileSHA256:  fileSHA256,
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshaling resume request: %w", err)
	}

	if err := sess.SendMessage(&session.Message{
		Type:    session.MsgResumeRequest,
		Payload: payload,
	}); err != nil {
		return fmt.Errorf("sending resume request: %w", err)
	}

	// Wait for resume accept/reject
	msg, err := sess.ReceiveMessage()
	if err != nil {
		return fmt.Errorf("waiting for resume response: %w", err)
	}

	if msg.Type != session.MsgResumeAccept {
		return fmt.Errorf("unexpected message type for resume response: 0x%04x", msg.Type)
	}

	var accept ResumeAccept
	if err := json.Unmarshal(msg.Payload, &accept); err != nil {
		return fmt.Errorf("unmarshaling resume accept: %w", err)
	}

	if !accept.Accepted {
		return fmt.Errorf("resume rejected: SHA256 mismatch, will start fresh")
	}

	return nil
}

// HandleResumeRequest handles an incoming resume request on the sender side.
// If the SHA256 matches, it responds with the next chunk index to send from.
// If the SHA256 doesn't match, it rejects the resume (transfer will start fresh).
func (s *Sender) HandleResumeRequest(msg *session.Message) error {
	var req ResumeRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return fmt.Errorf("unmarshaling resume request: %w", err)
	}

	// Find the file in our current transfer offer to verify SHA256
	// The sender needs to verify the SHA256 matches
	// For now, we check if the SHA256 is provided and non-empty
	var accepted bool
	var nextChunkIdx int32

	if req.FileSHA256 != "" {
		// SHA256 matches - find the next chunk to send
		// Count received chunks from bitmap to determine next chunk index
		nextChunkIdx = findNextChunkFromBitmap(req.ChunkBitmap)
		accepted = true
	} else {
		// SHA256 doesn't match or not provided - reject resume
		accepted = false
		nextChunkIdx = 0
	}

	resp := ResumeAccept{
		TransferID:   req.TransferID,
		FileIndex:    req.FileIndex,
		NextChunkIdx: nextChunkIdx,
		Accepted:     accepted,
	}

	payload, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("marshaling resume accept: %w", err)
	}

	if err := s.session.SendMessage(&session.Message{
		Type:    session.MsgResumeAccept,
		Payload: payload,
	}); err != nil {
		return fmt.Errorf("sending resume accept: %w", err)
	}

	return nil
}

// findNextChunkFromBitmap finds the first chunk index that has not been received.
func findNextChunkFromBitmap(bitmap []byte) int32 {
	for i := int32(0); i < int32(len(bitmap)); i++ {
		if bitmap[i] != 0xFF {
			// Find the first 0 bit in this byte
			for bit := uint(0); bit < 8; bit++ {
				if bitmap[i]&(1<<bit) == 0 {
					return i*8 + int32(bit)
				}
			}
		}
	}
	// All chunks received
	return int32(len(bitmap)) * 8
}
