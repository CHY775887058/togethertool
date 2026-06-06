package transfer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"togethertool/internal/session"
	"togethertool/internal/store"
)

// FileEntry describes a single file inside a shared folder.
type FileEntry struct {
	Index        int32  `json:"index"`
	RelativePath string `json:"relative_path"`
	Size         int64  `json:"size"`
	IsDir        bool   `json:"is_dir"`
}

// SharedItem represents a single shared file or folder entry.
type SharedItem struct {
	ID           string      `json:"id"`
	Path         string      `json:"path"`
	Name         string      `json:"name"`
	Size         int64       `json:"size"`
	IsDir        bool        `json:"is_dir"`
	FileCount    int32       `json:"file_count,omitempty"`
	Files        []FileEntry `json:"files,omitempty"`
	TransferID   string      `json:"transfer_id,omitempty"` // ongoing transfer if any
}

// ShareUpdateMsg is the payload for MsgShareUpdate.
type ShareUpdateMsg struct {
	Action string       `json:"action"` // "add" or "remove"
	Items  []SharedItem `json:"items"`
}

// DownloadRequestMsg is the payload for MsgDownloadRequest.
type DownloadRequestMsg struct {
	Items []SharedItem `json:"items"` // items the peer wants to download
}

// DownloadRejectMsg is the payload for MsgDownloadReject.
type DownloadRejectMsg struct {
	ItemIDs []string `json:"item_ids"` // items that were rejected
	Reason  string   `json:"reason"`
}

// ShareList manages the list of files shared with a peer.
type ShareList struct {
	mu       sync.RWMutex
	items    map[string]*SharedItem // id -> item
	session  *session.Session
	sender   *Sender
	store    *store.Store

	// OnShareUpdate is called when the remote peer updates their share list.
	OnShareUpdate func(action string, items []SharedItem)
	// OnDownloadRejected is called when the remote peer rejects a download request.
	OnDownloadRejected func(itemIDs []string, reason string)
	// OnTransferStart is called when a transfer starts, mapping transferID to itemIDs.
	OnTransferStart func(transferID string, itemIDs []string)
}

// NewShareList creates a new ShareList.
func NewShareList(sess *session.Session, sender *Sender, s *store.Store) *ShareList {
	return &ShareList{
		items:   make(map[string]*SharedItem),
		session: sess,
		sender:  sender,
		store:   s,
	}
}

// Add adds items to the share list and notifies the peer.
func (sl *ShareList) Add(items []SharedItem) error {
	sl.mu.Lock()
	for i := range items {
		sl.items[items[i].ID] = &items[i]
	}
	sl.mu.Unlock()

	return sl.sendUpdate("add", items)
}

// Remove removes items from the share list, cancels ongoing transfers, and notifies the peer.
func (sl *ShareList) Remove(itemIDs []string) error {
	sl.mu.Lock()
	var removed []SharedItem
	for _, id := range itemIDs {
		if item, ok := sl.items[id]; ok {
			removed = append(removed, *item)
			delete(sl.items, id)
		}
	}
	sl.mu.Unlock()

	if len(removed) == 0 {
		return nil
	}

	return sl.sendUpdate("remove", removed)
}

// GetItems returns all currently shared items.
func (sl *ShareList) GetItems() []SharedItem {
	sl.mu.RLock()
	defer sl.mu.RUnlock()

	result := make([]SharedItem, 0, len(sl.items))
	for _, item := range sl.items {
		result = append(result, *item)
	}
	return result
}

// Contains checks if an item is still in the share list.
func (sl *ShareList) Contains(itemID string) bool {
	sl.mu.RLock()
	defer sl.mu.RUnlock()
	_, ok := sl.items[itemID]
	return ok
}

// HandleShareUpdate processes an incoming share update from the peer.
func (sl *ShareList) HandleShareUpdate(msg *session.Message) error {
	var update ShareUpdateMsg
	if err := json.Unmarshal(msg.Payload, &update); err != nil {
		return fmt.Errorf("unmarshaling share update: %w", err)
	}

	if sl.OnShareUpdate != nil {
		sl.OnShareUpdate(update.Action, update.Items)
	}
	return nil
}

// HandleDownloadRequest processes an incoming download request from the peer.
// It validates that all requested items are still shared, rejects any that aren't,
// and starts sending the valid ones.
func (sl *ShareList) HandleDownloadRequest(msg *session.Message) error {
	var req DownloadRequestMsg
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return fmt.Errorf("unmarshaling download request: %w", err)
	}

	// Validate items are still shared
	var validItems []SharedItem
	var rejectedIDs []string

	sl.mu.RLock()
	for _, item := range req.Items {
		if stored, ok := sl.items[item.ID]; ok {
			validItems = append(validItems, *stored)
		} else {
			rejectedIDs = append(rejectedIDs, item.ID)
		}
	}
	sl.mu.RUnlock()

	// Reject unavailable items
	if len(rejectedIDs) > 0 {
		rejectPayload, _ := json.Marshal(DownloadRejectMsg{
			ItemIDs: rejectedIDs,
			Reason:  "item no longer shared",
		})
		_ = sl.session.SendMessage(&session.Message{
			Type:    session.MsgDownloadReject,
			Payload: rejectPayload,
		})
	}

	// Start sending valid items
	if len(validItems) > 0 {
		transferID := generateShareTransferID()
		itemIDs := make([]string, 0, len(validItems))
		filePaths := make([]string, 0, len(validItems))
		for _, item := range validItems {
			itemIDs = append(itemIDs, item.ID)
			filePaths = append(filePaths, item.Path)
		}

		// Notify about transfer start (transferID -> itemIDs mapping)
		if sl.OnTransferStart != nil {
			sl.OnTransferStart(transferID, itemIDs)
		}

		go func() {
			_ = sl.sender.SendFiles(transferID, filePaths, "")
		}()
	}

	return nil
}

// HandleDownloadReject processes a download rejection from the peer.
func (sl *ShareList) HandleDownloadReject(msg *session.Message) error {
	var reject DownloadRejectMsg
	if err := json.Unmarshal(msg.Payload, &reject); err != nil {
		return fmt.Errorf("unmarshaling download reject: %w", err)
	}

	if sl.OnDownloadRejected != nil {
		sl.OnDownloadRejected(reject.ItemIDs, reject.Reason)
	}
	return nil
}

// RequestDownload sends a download request for the given items to the peer.
func (sl *ShareList) RequestDownload(items []SharedItem) error {
	payload, err := json.Marshal(DownloadRequestMsg{Items: items})
	if err != nil {
		return fmt.Errorf("marshaling download request: %w", err)
	}

	return sl.session.SendMessage(&session.Message{
		Type:    session.MsgDownloadRequest,
		Payload: payload,
	})
}

// sendUpdate sends a share update message to the peer.
func (sl *ShareList) sendUpdate(action string, items []SharedItem) error {
	payload, err := json.Marshal(ShareUpdateMsg{
		Action: action,
		Items:  items,
	})
	if err != nil {
		return fmt.Errorf("marshaling share update: %w", err)
	}

	return sl.session.SendMessage(&session.Message{
		Type:    session.MsgShareUpdate,
		Payload: payload,
	})
}

// generateShareTransferID generates a random transfer ID.
func generateShareTransferID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Fallback to timestamp-based ID on error
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
