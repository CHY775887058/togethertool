package transfer

import (
	"encoding/json"
	"fmt"
	"sync"

	"togethertool/internal/session"
	"togethertool/internal/store"
)

// TransferState represents the current state of a transfer.
type TransferState int

const (
	StateIdle TransferState = iota
	StateOffered
	StateTransferring
	StatePaused
	StateCompleted
	StateCancelled
)

func (s TransferState) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateOffered:
		return "offered"
	case StateTransferring:
		return "transferring"
	case StatePaused:
		return "paused"
	case StateCompleted:
		return "completed"
	case StateCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

// TransferInfo holds information about an active or completed transfer.
type TransferInfo struct {
	ID        string
	State     TransferState
	Direction string // "send" or "receive"
	Files     []FileItem
	Progress  map[int32]float64 // fileIndex -> progress (0.0 to 1.0)
}

// Manager manages all file transfers.
type Manager struct {
	sender      *Sender
	receiver    *Receiver
	store       *store.Store
	session     *session.Session
	active      map[string]*TransferInfo
	mu          sync.RWMutex
	downloadDir string // default download directory

	// OnProgress is called when transfer progress updates.
	OnProgress func(transferID string, fileIndex int32, progress float64, speedBps int64)
	// OnComplete is called when a transfer completes successfully.
	OnComplete func(transferID string)
	// OnError is called when a transfer encounters an error.
	OnError func(transferID string, err error)
}

// NewManager creates a new transfer Manager.
func NewManager(sess *session.Session, store *store.Store, downloadDir string) *Manager {
	m := &Manager{
		store:       store,
		session:     sess,
		active:      make(map[string]*TransferInfo),
		downloadDir: downloadDir,
	}

	m.sender = NewSender(sess, store)
	m.receiver = NewReceiver(sess, store)

	// Wire up progress callbacks
	m.sender.OnProgress = func(transferID string, fileIndex int32, progress float64, speedBps int64) {
		m.mu.Lock()
		if info, ok := m.active[transferID]; ok {
			info.Progress[fileIndex] = progress
		}
		m.mu.Unlock()

		if m.OnProgress != nil {
			m.OnProgress(transferID, fileIndex, progress, speedBps)
		}
	}

	m.receiver.OnProgress = func(transferID string, fileIndex int32, progress float64, speedBps int64) {
		m.mu.Lock()
		if info, ok := m.active[transferID]; ok {
			info.Progress[fileIndex] = progress
		}
		m.mu.Unlock()

		if m.OnProgress != nil {
			m.OnProgress(transferID, fileIndex, progress, speedBps)
		}
	}

	m.receiver.OnOffer = func(offer *TransferOffer) {
		m.mu.Lock()
		m.active[offer.TransferID] = &TransferInfo{
			ID:        offer.TransferID,
			State:     StateOffered,
			Direction: "receive",
			Files:     offer.Files,
			Progress:  make(map[int32]float64),
		}
		m.mu.Unlock()

		// 宽松连接策略：自动接受所有传输
		var acceptedFiles []int32
		for _, f := range offer.Files {
			if !f.IsDir {
				acceptedFiles = append(acceptedFiles, f.FileIndex)
			}
		}
		if len(acceptedFiles) > 0 {
			// 初始化接收状态
			for _, fi := range offer.Files {
				if fi.IsDir {
					continue
				}
				accepted := false
				for _, idx := range acceptedFiles {
					if fi.FileIndex == idx {
						accepted = true
						break
					}
				}
				if !accepted {
					continue
				}
				if err := m.receiver.InitFileReceiveState(offer.TransferID, fi, m.downloadDir); err != nil {
					continue
				}
			}

			// 重建文件夹结构
			_ = RebuildFolder(m.downloadDir, offer.Files)

			// 发送接受消息
			_ = m.receiver.AcceptTransfer(offer.TransferID, acceptedFiles, m.downloadDir)

			// 更新状态
			m.mu.Lock()
			if info, ok := m.active[offer.TransferID]; ok {
				info.State = StateTransferring
			}
			m.mu.Unlock()
		}
	}

	return m
}

// StartSend initiates sending files.
func (m *Manager) StartSend(transferID string, filePaths []string) error {
	// Scan files to get file info
	var allFiles []FileItem
	var totalSize int64
	for _, p := range filePaths {
		files, size, err := ScanFolder(p)
		if err != nil {
			return fmt.Errorf("scanning %s: %w", p, err)
		}
		baseIndex := len(allFiles)
		for i := range files {
			files[i].FileIndex = int32(baseIndex + i)
		}
		allFiles = append(allFiles, files...)
		totalSize += size
	}

	m.mu.Lock()
	info := &TransferInfo{
		ID:        transferID,
		State:     StateTransferring,
		Direction: "send",
		Files:     allFiles,
		Progress:  make(map[int32]float64),
	}
	m.active[transferID] = info
	m.mu.Unlock()

	// Run send in a goroutine
	go func() {
		defer func() {
			if r := recover(); r != nil {
				m.mu.Lock()
				info.State = StateCancelled
				m.mu.Unlock()
				if m.OnError != nil {
					m.OnError(transferID, fmt.Errorf("panic in send: %v", r))
				}
			}
		}()
		err := m.sender.SendFiles(transferID, filePaths, "")
		m.mu.Lock()
		if err != nil {
			info.State = StateCancelled
		} else {
			info.State = StateCompleted
		}
		m.mu.Unlock()

		if err != nil {
			if m.OnError != nil {
				m.OnError(transferID, err)
			}
		} else {
			if m.OnComplete != nil {
				m.OnComplete(transferID)
			}
		}
	}()

	return nil
}

// AcceptReceive accepts an incoming transfer offer.
func (m *Manager) AcceptReceive(transferID string, acceptedFiles []int32, downloadDir string) error {
	m.mu.Lock()
	info, ok := m.active[transferID]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("no pending transfer with ID %s", transferID)
	}
	if info.State != StateOffered {
		m.mu.Unlock()
		return fmt.Errorf("transfer %s is not in offered state", transferID)
	}
	info.State = StateTransferring
	m.mu.Unlock()

	// Initialize receive state for each accepted file
	for _, fi := range info.Files {
		if fi.IsDir {
			continue
		}
		accepted := false
		for _, idx := range acceptedFiles {
			if fi.FileIndex == idx {
				accepted = true
				break
			}
		}
		if !accepted {
			continue
		}
		if err := m.receiver.InitFileReceiveState(transferID, fi, downloadDir); err != nil {
			return fmt.Errorf("initializing receive state for file %d: %w", fi.FileIndex, err)
		}
	}

	// Rebuild folder structure
	if err := RebuildFolder(downloadDir, info.Files); err != nil {
		return fmt.Errorf("rebuilding folder structure: %w", err)
	}

	return m.receiver.AcceptTransfer(transferID, acceptedFiles, downloadDir)
}

// RejectReceive rejects an incoming transfer offer.
func (m *Manager) RejectReceive(transferID string) error {
	m.mu.Lock()
	info, ok := m.active[transferID]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("no pending transfer with ID %s", transferID)
	}
	info.State = StateCancelled
	m.mu.Unlock()

	return m.receiver.RejectTransfer(transferID)
}

// Cancel cancels an active transfer.
func (m *Manager) Cancel(transferID string) error {
	m.mu.Lock()
	info, ok := m.active[transferID]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("no active transfer with ID %s", transferID)
	}
	info.State = StateCancelled
	m.mu.Unlock()

	// Send cancel message
	cancelPayload, err := makeCancelPayload(transferID)
	if err != nil {
		return err
	}

	if err := m.session.SendMessage(&session.Message{
		Type:    session.MsgTransferCancel,
		Payload: cancelPayload,
	}); err != nil {
		return fmt.Errorf("sending transfer cancel: %w", err)
	}

	// Clean up progress
	_ = m.store.ClearProgress(transferID)

	return nil
}

// GetSender returns the sender instance (used by ShareList to send files).
func (m *Manager) GetSender() *Sender {
	return m.sender
}

// GetReceiver returns the receiver instance.
func (m *Manager) GetReceiver() *Receiver {
	return m.receiver
}

// GetTransfers returns all tracked transfers.
func (m *Manager) GetTransfers() []*TransferInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*TransferInfo, 0, len(m.active))
	for _, info := range m.active {
		result = append(result, info)
	}
	return result
}

func makeCancelPayload(transferID string) ([]byte, error) {
	type cancelMsg struct {
		TransferID string `json:"transfer_id"`
	}
	return json.Marshal(cancelMsg{TransferID: transferID})
}
