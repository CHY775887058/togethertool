package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	mathrand "math/rand"
	"net"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"togethertool/internal/card"
	"togethertool/internal/config"
	"togethertool/internal/crypto"
	"togethertool/internal/network"
	"togethertool/internal/session"
	"togethertool/internal/store"
	"togethertool/internal/transfer"
)

// App is the main application struct exposed to the Wails frontend.
type App struct {
	ctx context.Context

	config   *config.Config
	keys     *crypto.LongTermKeys
	netInfo  *network.NetworkInfo
	listener *network.Listener
	store    *store.Store

	mu                  sync.RWMutex
	sessions            map[string]*session.Session          // active sessions keyed by session ID hex
	managers            map[string]*transfer.Manager          // active transfer managers keyed by session ID
	reverseMgrs         map[string]*transfer.ReverseManager   // reverse managers keyed by session ID
	speedMgrs           map[string]*transfer.SpeedTestManager // speed test managers keyed by session ID
	shareLists          map[string]*transfer.ShareList        // share lists keyed by session ID
	peerInfo            map[string]*PeerInfo                  // peer info keyed by session ID
	connInfo            map[string]*ConnInfo                  // connection info keyed by session ID
	activeCard          *card.ConnectionCard                   // current active connection card for sharing
	pendingReverseOffer *transfer.ReverseOffer                 // pending reverse share offer from peer
	ready               bool                                  // true after async initialization completes

	// 重连支持：保存对方的连接码
	peerCards        map[string]string // sessionID -> 对方的连接码字符串
	disconnectedPeers map[string]*DisconnectedPeer // sessionID -> 断开连接的 peer 信息
}

// DisconnectedPeer holds info about a previously connected peer for reconnection.
type DisconnectedPeer struct {
	SessionID  string `json:"session_id"`
	DeviceName string `json:"device_name"`
	CardStr    string `json:"card_str"`
	ConnInfo   *ConnInfo `json:"conn_info"`
}

// PeerInfo holds information about a connected peer, exchanged after handshake.
type PeerInfo struct {
	DeviceName string `json:"device_name"`
	CardStr    string `json:"card_str"` // 对方的连接码，用于重连
}

// ConnInfo holds connection metadata for a session.
type ConnInfo struct {
	RemoteAddr string `json:"remote_addr"`
	Network    string `json:"network"`  // "LAN" or "WAN"
	Protocol   string `json:"protocol"` // "TCP" or "QUIC"
}

// NewApp creates a new App with only config loaded (lightweight).
// Heavy initialization (keys, network, listener) happens in startup().
func NewApp(cfg *config.Config) *App {
	return &App{
		config:            cfg,
		sessions:          make(map[string]*session.Session),
		managers:          make(map[string]*transfer.Manager),
		reverseMgrs:       make(map[string]*transfer.ReverseManager),
		speedMgrs:         make(map[string]*transfer.SpeedTestManager),
		shareLists:        make(map[string]*transfer.ShareList),
		peerInfo:          make(map[string]*PeerInfo),
		connInfo:          make(map[string]*ConnInfo),
		peerCards:         make(map[string]string),
		disconnectedPeers: make(map[string]*DisconnectedPeer),
	}
}

// startup is called when the Wails app starts. The context is saved
// so we can call the runtime methods. Heavy init runs asynchronously.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// 异步执行重量级初始化，窗口已秒开
	go a.initialize()
}

// initialize performs all heavy initialization asynchronously.
func (a *App) initialize() {
	// 1. 生成/加载密钥
	keys, err := crypto.GenerateOrLoadKeys(a.config.DataDir)
	if err != nil {
		runtime.EventsEmit(a.ctx, "app:error", map[string]interface{}{
			"message": "密钥初始化失败: " + err.Error(),
		})
		return
	}
	a.keys = keys

	// 2. 网络探测
	netInfo, err := network.Probe(a.config.ListenPort)
	if err != nil {
		netInfo = &network.NetworkInfo{
			ListenPort: a.config.ListenPort,
		}
	}
	a.netInfo = netInfo

	// 3. 启动监听器
	listener, err := network.NewListener(a.config.ListenPort, keys.TLSCert, keys.TLS.PrivateKey)
	if err != nil {
		runtime.EventsEmit(a.ctx, "app:error", map[string]interface{}{
			"message": "监听器启动失败: " + err.Error(),
		})
		return
	}
	a.listener = listener

	// 更新实际端口
	actualPort := listener.Port()
	a.config.ListenPort = actualPort
	a.netInfo.ListenPort = actualPort

	// 4. 初始化存储
	s, err := store.NewStore(a.config.DataDir)
	if err != nil {
		runtime.EventsEmit(a.ctx, "app:error", map[string]interface{}{
			"message": "存储初始化失败: " + err.Error(),
		})
		return
	}
	a.store = s

	// 5. 标记就绪
	a.mu.Lock()
	a.ready = true
	a.mu.Unlock()

	// 6. 启动连接接受循环
	go a.acceptLoop()

	// 7. 自动生成 activeCard，确保随时可以接受连接
	a.mu.Lock()
	var pubKey [32]byte
	copy(pubKey[:], a.keys.ECDH.PublicKey)
	a.activeCard = &card.ConnectionCard{
		Version:        card.CardVersion,
		ListenPort:     a.listener.Port(),
		LANAddrs:       a.netInfo.LANAddrs,
		PublicAddr:     a.netInfo.PublicAddr,
		TLSFingerprint: a.keys.TLSFingerprint(),
		PublicKey:      pubKey,
	}
	a.mu.Unlock()

	// 8. 通知前端初始化完成
	runtime.EventsEmit(a.ctx, "app:ready", nil)
}

// shutdown cleans up resources on app exit.
func (a *App) shutdown() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.listener != nil {
		a.listener.Close()
	}
	if a.store != nil {
		a.store.Close()
	}
}

// IsReady returns whether the app has finished initialization.
func (a *App) IsReady() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ready
}

// acceptLoop accepts incoming connections and performs server-side handshake.
func (a *App) acceptLoop() {
	for {
		conn, err := a.listener.Accept()
		if err != nil {
			return
		}

		go a.handleIncoming(conn)
	}
}

// handleIncoming performs the server handshake and registers the session.
func (a *App) handleIncoming(conn net.Conn) {
	a.mu.RLock()
	activeCard := a.activeCard
	a.mu.RUnlock()

	if activeCard == nil {
		conn.Close()
		return
	}

	// Perform server-side handshake (lenient policy: no fingerprint check).
	sess, err := session.ServerHandshake(conn, a.keys.ECDH.PrivateKey)
	if err != nil {
		conn.Close()
		return
	}

	sessID := generateSessionID()

	a.registerSession(sessID, sess)

	// 发送本机信息（含连接码）给对方
	a.sendPeerInfo(sessID)
}

// registerSession registers a new session with all its managers and starts the receive loop.
func (a *App) registerSession(sessID string, sess *session.Session) {
	mgr := transfer.NewManager(sess, a.store, a.config.DownloadDir)

	// Wire up transfer manager callbacks to emit events to frontend.
	mgr.OnProgress = func(transferID string, fileIndex int32, progress float64, speedBps int64) {
		runtime.EventsEmit(a.ctx, "transfer:progress", map[string]interface{}{
			"session_id":  sessID,
			"transfer_id": transferID,
			"file_index":  fileIndex,
			"progress":    progress,
			"speed_bps":   speedBps,
		})
	}
	mgr.OnComplete = func(transferID string) {
		runtime.EventsEmit(a.ctx, "transfer:complete", map[string]interface{}{
			"session_id":  sessID,
			"transfer_id": transferID,
		})
	}
	mgr.OnError = func(transferID string, err error) {
		runtime.EventsEmit(a.ctx, "transfer:error", map[string]interface{}{
			"session_id":  sessID,
			"transfer_id": transferID,
			"error":       err.Error(),
		})
	}

	rm := transfer.NewReverseManager(sess, a.netInfo, a.keys.ECDH.PrivateKey, a.keys.TLSFingerprint())
	sm := transfer.NewSpeedTestManager(sess)

	// 设置测速回调
	sm.OnResult = func(result *transfer.SpeedTestResult) {
		runtime.EventsEmit(a.ctx, "speedtest:result", map[string]interface{}{
			"direction":  result.Direction,
			"speed_bps":  result.SpeedBps,
			"total_bytes": result.TotalBytes,
			"duration_ms": result.DurationMs,
		})
	}
	sm.OnProgress = func(bytesTransferred int64, elapsedMs int64) {
		runtime.EventsEmit(a.ctx, "speedtest:progress", map[string]interface{}{
			"bytes":      bytesTransferred,
			"elapsed_ms": elapsedMs,
		})
	}

	// 创建共享清单
	sl := transfer.NewShareList(sess, mgr.GetSender(), a.store)

	// 共享清单回调：对方更新了共享
	sl.OnShareUpdate = func(action string, items []transfer.SharedItem) {
		runtime.EventsEmit(a.ctx, "share:update", map[string]interface{}{
			"session_id": sessID,
			"action":     action,
			"items":      items,
		})
	}

	// 共享清单回调：对方拒绝了下载请求
	sl.OnDownloadRejected = func(itemIDs []string, reason string) {
		runtime.EventsEmit(a.ctx, "share:rejected", map[string]interface{}{
			"session_id": sessID,
			"item_ids":   itemIDs,
			"reason":     reason,
		})
	}

	// 共享清单回调：传输开始，关联 transferID 和 itemIDs
	sl.OnTransferStart = func(transferID string, itemIDs []string) {
		runtime.EventsEmit(a.ctx, "transfer:start", map[string]interface{}{
			"session_id":  sessID,
			"transfer_id": transferID,
			"item_ids":    itemIDs,
		})
	}

	// Wire up reverse manager callback to store the pending offer.
	rm.OnReverseRequest = func(offer *transfer.ReverseOffer) {
		a.mu.Lock()
		a.pendingReverseOffer = offer
		a.mu.Unlock()
	}

	// Wire up reverse result callback to register the new session.
	rm.OnReverseResult = func(success bool, newSess *session.Session) {
		if !success || newSess == nil {
			return
		}
		newSessID := generateSessionID()
		a.registerSession(newSessID, newSess)
	}

	a.mu.Lock()
	a.sessions[sessID] = sess
	a.managers[sessID] = mgr
	a.reverseMgrs[sessID] = rm
	a.speedMgrs[sessID] = sm
	a.shareLists[sessID] = sl

	// Determine connection info from the session's remote address.
	ci := determineConnInfo(sess)
	a.connInfo[sessID] = ci

	a.mu.Unlock()

	// Set up session close handler.
	sess.SetOnClose(func() {
		a.mu.Lock()
		// 保存断开连接的 peer 信息
		peerName := "未知设备"
		if pi, ok := a.peerInfo[sessID]; ok {
			peerName = pi.DeviceName
		}
		cardStr := a.peerCards[sessID]
		ci := a.connInfo[sessID]

		a.disconnectedPeers[sessID] = &DisconnectedPeer{
			SessionID:  sessID,
			DeviceName: peerName,
			CardStr:    cardStr,
			ConnInfo:   ci,
		}

		delete(a.sessions, sessID)
		delete(a.managers, sessID)
		delete(a.reverseMgrs, sessID)
		delete(a.speedMgrs, sessID)
		delete(a.shareLists, sessID)
		delete(a.peerInfo, sessID)
		delete(a.connInfo, sessID)
		a.mu.Unlock()

		runtime.EventsEmit(a.ctx, "session:disconnected", map[string]interface{}{
			"session_id":  sessID,
			"device_name": peerName,
		})
	})

	// Start heartbeat.
	sess.StartHeartbeat()

	// Notify frontend (device_name will be updated when PeerInfo arrives).
	runtime.EventsEmit(a.ctx, "session:connected", map[string]interface{}{
		"session_id":  sessID,
		"device_name": "连接中...",
	})

	// Emit connection info event.
	runtime.EventsEmit(a.ctx, "session:info", map[string]interface{}{
		"session_id":  sessID,
		"remote_addr": ci.RemoteAddr,
		"network":     ci.Network,
		"protocol":    ci.Protocol,
	})

	// Start message receive loop.
	go a.receiveLoop(sessID, sess, mgr, rm, sm, sl)
}

// receiveLoop reads messages from a session and dispatches them to the appropriate handler.
func (a *App) receiveLoop(sessID string, sess *session.Session, mgr *transfer.Manager, rm *transfer.ReverseManager, sm *transfer.SpeedTestManager, sl *transfer.ShareList) {
	for {
		msg, err := sess.ReceiveMessage()
		if err != nil {
			sess.Close()
			return
		}

		switch msg.Type {
		case session.MsgPeerInfo:
			var info PeerInfo
			if err := json.Unmarshal(msg.Payload, &info); err == nil {
				a.mu.Lock()
				a.peerInfo[sessID] = &info
				// 保存对方的连接码，用于重连
				if info.CardStr != "" {
					a.peerCards[sessID] = info.CardStr
				}
				a.mu.Unlock()

				runtime.EventsEmit(a.ctx, "peer:info", map[string]interface{}{
					"session_id":  sessID,
					"device_name": info.DeviceName,
				})
			}

		case session.MsgShareUpdate:
			_ = sl.HandleShareUpdate(msg)

		case session.MsgDownloadRequest:
			_ = sl.HandleDownloadRequest(msg)

		case session.MsgDownloadReject:
			_ = sl.HandleDownloadReject(msg)

		case session.MsgTransferOffer:
			// 分发给 receiver 处理（自动接受）
			if err := mgr.GetReceiver().HandleMessage(msg); err != nil {
				log.Printf("[receiveLoop] transfer offer error: %v", err)
			}

		case session.MsgChunkData:
			// 分发给 receiver 处理
			if err := mgr.GetReceiver().HandleMessage(msg); err != nil {
				log.Printf("[receiveLoop] chunk data error: %v", err)
			}

		case session.MsgChunkAck:
			// 分发给 sender 处理
			mgr.GetSender().DeliverMessage(msg)

		case session.MsgTransferAccept, session.MsgTransferReject:
			// 分发给 sender 处理
			mgr.GetSender().DeliverMessage(msg)

		case session.MsgTransferVerify:
			// 分发给 sender 处理
			mgr.GetSender().DeliverMessage(msg)

		case session.MsgTransferComplete:
			// 分发给 receiver 处理
			if err := mgr.GetReceiver().HandleMessage(msg); err != nil {
				log.Printf("[receiveLoop] transfer complete error: %v", err)
				runtime.EventsEmit(a.ctx, "transfer:error", map[string]interface{}{
					"session_id": sessID,
					"error":      err.Error(),
				})
			}

		case session.MsgTransferCancel:
			// 分发给 sender 和 receiver 处理
			mgr.GetSender().DeliverMessage(msg)
			if err := mgr.GetReceiver().HandleMessage(msg); err != nil {
				log.Printf("[receiveLoop] transfer cancel error: %v", err)
			}

		case session.MsgReverseOffer:
			if err := rm.HandleReverseOffer(msg); err == nil {
				runtime.EventsEmit(a.ctx, "reverse:request", map[string]interface{}{
					"session_id": sessID,
				})
			}

		case session.MsgSpeedTestRequest:
			_ = sm.HandleSpeedTestRequest(msg)

		case session.MsgSpeedTestAccept:
			_ = sm.HandleSpeedTestAccept(msg)

		case session.MsgSpeedTestData:
			_ = sm.HandleSpeedTestData(msg)

		case session.MsgSpeedTestAck:
			_ = sm.HandleSpeedTestAck(msg)

		case session.MsgSpeedTestResult:
			_ = sm.HandleSpeedTestResult(msg)

		case session.MsgHeartbeat, session.MsgHeartbeatAck:
			// Already handled by session.
		}
	}
}

// sendPeerInfo sends our device name and connection card to the peer after connection.
func (a *App) sendPeerInfo(sessID string) {
	a.mu.RLock()
	sess, ok := a.sessions[sessID]
	activeCard := a.activeCard
	a.mu.RUnlock()

	if !ok {
		return
	}

	// 编码当前连接码，发给对方用于重连
	var cardStr string
	if activeCard != nil {
		if encoded, err := card.EncodeCard(activeCard); err == nil {
			cardStr = encoded
		}
	}

	info := PeerInfo{
		DeviceName: a.config.DeviceName,
		CardStr:    cardStr,
	}
	payload, err := json.Marshal(info)
	if err != nil {
		return
	}

	_ = sess.SendMessage(&session.Message{
		Type:    session.MsgPeerInfo,
		Payload: payload,
	})
}

// GetNetworkStatus returns the current network status information.
func (a *App) GetNetworkStatus() map[string]interface{} {
	a.mu.RLock()
	defer a.mu.RUnlock()

	status := "green"
	if a.netInfo.NATType == card.NATSymmetric {
		status = "red"
	} else if a.netInfo.NATType >= card.NATAddrRestricted {
		status = "yellow"
	}

	result := map[string]interface{}{
		"status":      status,
		"device_name": a.config.DeviceName,
		"listen_port": a.listener.Port(),
		"lan_addrs":   a.netInfo.LANAddrs,
		"public_addr": a.netInfo.PublicAddr,
		"nat_type":    natTypeName(a.netInfo.NATType),
	}

	if a.netInfo.UPnPPort != 0 {
		result["upnp_port"] = a.netInfo.UPnPPort
	}

	return result
}

// GenerateConnectionCard generates a new ConnectionCard with current network info
// and keys, encodes it, and returns the string. It also stores the card as
// activeCard for handshake verification.
func (a *App) GenerateConnectionCard() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	var pubKey [32]byte
	copy(pubKey[:], a.keys.ECDH.PublicKey)

	c := &card.ConnectionCard{
		Version:        card.CardVersion,
		ListenPort:     a.listener.Port(),
		LANAddrs:       a.netInfo.LANAddrs,
		PublicAddr:     a.netInfo.PublicAddr,
		TLSFingerprint: a.keys.TLSFingerprint(),
		PublicKey:      pubKey,
	}

	// Store as active card.
	a.activeCard = c

	// Encode and return.
	encoded, err := card.EncodeCard(c)
	if err != nil {
		return "", fmt.Errorf("encoding connection card: %w", err)
	}

	return encoded, nil
}

// CancelShare closes all active sessions but keeps the listener active
// so new connections can still be accepted.
func (a *App) CancelShare() error {
	a.mu.Lock()

	// Close all sessions.
	for id, sess := range a.sessions {
		sess.Close()
		delete(a.sessions, id)
		delete(a.managers, id)
		delete(a.reverseMgrs, id)
		delete(a.speedMgrs, id)
		delete(a.shareLists, id)
		delete(a.peerInfo, id)
		delete(a.connInfo, id)
	}
	a.mu.Unlock()

	return nil
}

// GetDisconnectedPeers returns the list of previously connected peers
// that are available for reconnection.
func (a *App) GetDisconnectedPeers() []*DisconnectedPeer {
	a.mu.RLock()
	defer a.mu.RUnlock()

	result := make([]*DisconnectedPeer, 0, len(a.disconnectedPeers))
	for _, dp := range a.disconnectedPeers {
		result = append(result, dp)
	}
	return result
}

// Reconnect attempts to reconnect to a previously connected peer
// using the stored connection card string.
func (a *App) Reconnect(sessionID string) error {
	a.mu.RLock()
	dp, ok := a.disconnectedPeers[sessionID]
	a.mu.RUnlock()

	if !ok {
		return fmt.Errorf("no disconnected peer found for session: %s", sessionID)
	}

	if dp.CardStr == "" {
		return fmt.Errorf("no connection card available for reconnection")
	}

	// Remove from disconnected peers before reconnecting.
	a.mu.Lock()
	delete(a.disconnectedPeers, sessionID)
	a.mu.Unlock()

	return a.ConnectByCard(dp.CardStr)
}

// ConnectByCard decodes the given card string, connects to the peer,
// performs the client-side handshake, and creates a transfer Manager.
func (a *App) ConnectByCard(cardStr string) error {
	// Decode the card.
	c, err := card.DecodeCard(cardStr)
	if err != nil {
		return fmt.Errorf("%s", friendlyCardError(err))
	}

	// Dial the peer.
	conn, err := network.DialParallel(c, a.keys.TLSFingerprint())
	if err != nil {
		return fmt.Errorf("connecting to peer: %w", err)
	}

	// Perform client-side handshake (lenient policy: no fingerprint check needed).
	sess, err := session.ClientHandshake(conn, a.keys.ECDH.PrivateKey, nil)
	if err != nil {
		conn.Close()
		return fmt.Errorf("handshake failed: %w", err)
	}

	sessID := generateSessionID()

	a.registerSession(sessID, sess)

	// 保存对方的连接码，用于重连
	a.mu.Lock()
	a.peerCards[sessID] = cardStr
	a.mu.Unlock()

	// 发送本机信息给对方
	a.sendPeerInfo(sessID)

	return nil
}

// SelectFiles opens a file dialog for selecting multiple files.
func (a *App) SelectFiles() ([]string, error) {
	result, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择文件",
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// SelectFolder opens a directory dialog for selecting a folder.
func (a *App) SelectFolder() (string, error) {
	result, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择文件夹",
	})
	if err != nil {
		return "", err
	}
	return result, nil
}

// AddShare adds files/folders to the share list for a specific peer session.
// Returns the actual shared items with scanned file info.
// This method runs scanning in a goroutine to avoid blocking the UI.
func (a *App) AddShare(sessID string, filePaths []string) ([]transfer.SharedItem, error) {
	a.mu.RLock()
	sl, ok := a.shareLists[sessID]
	a.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("no active session: %s", sessID)
	}

	var items []transfer.SharedItem
	for i, p := range filePaths {
		files, size, err := transfer.ScanFolder(p)
		if err != nil {
			return nil, fmt.Errorf("scanning %s: %w", p, err)
		}
		name := p
		// Extract just the base name for display
		for len(name) > 0 && name[len(name)-1] == '/' || name[len(name)-1] == '\\' {
			name = name[:len(name)-1]
		}
		for j := len(name) - 1; j >= 0; j-- {
			if name[j] == '/' || name[j] == '\\' {
				name = name[j+1:]
				break
			}
		}

		isDir := len(files) > 1 || (len(files) == 1 && files[0].RelativePath != "")

		itemID := generateTransferID() + fmt.Sprintf("-%d", i)

		// Populate file entries for folders
		var fileEntries []transfer.FileEntry
		if isDir {
			fileEntries = make([]transfer.FileEntry, 0, len(files))
			for _, f := range files {
				fileEntries = append(fileEntries, transfer.FileEntry{
					Index:        f.FileIndex,
					RelativePath: f.RelativePath,
					Size:         f.Size,
					IsDir:        f.IsDir,
				})
			}
		}

		items = append(items, transfer.SharedItem{
			ID:        itemID,
			Path:      p,
			Name:      name,
			Size:      size,
			IsDir:     isDir,
			FileCount: int32(len(files)),
			Files:     fileEntries,
		})
	}

	if err := sl.Add(items); err != nil {
		return nil, err
	}

	return items, nil
}

// RemoveShare removes items from the share list for a specific peer session.
func (a *App) RemoveShare(sessID string, itemIDs []string) error {
	a.mu.RLock()
	sl, ok := a.shareLists[sessID]
	a.mu.RUnlock()

	if !ok {
		return fmt.Errorf("no active session: %s", sessID)
	}

	return sl.Remove(itemIDs)
}

// GetShareList returns the current share list for a specific peer session.
func (a *App) GetShareList(sessID string) []transfer.SharedItem {
	a.mu.RLock()
	sl, ok := a.shareLists[sessID]
	a.mu.RUnlock()

	if !ok {
		return nil
	}

	return sl.GetItems()
}

// RequestDownload requests to download shared items from the peer.
func (a *App) RequestDownload(sessID string, itemIDs []string) error {
	a.mu.RLock()
	sl, ok := a.shareLists[sessID]
	a.mu.RUnlock()

	if !ok {
		return fmt.Errorf("no active session: %s", sessID)
	}

	// We need the items from the peer's share list that we received.
	// The frontend should pass the items it wants to download.
	var items []transfer.SharedItem
	for _, id := range itemIDs {
		items = append(items, transfer.SharedItem{ID: id})
	}

	return sl.RequestDownload(items)
}

// SendFiles creates a transfer ID and starts sending files through the active session.
func (a *App) SendFiles(filePaths []string) error {
	a.mu.RLock()
	if len(a.managers) == 0 {
		a.mu.RUnlock()
		return fmt.Errorf("no active session")
	}

	// Get the first (and typically only) manager.
	var mgr *transfer.Manager
	for _, m := range a.managers {
		mgr = m
		break
	}
	a.mu.RUnlock()

	// Generate a transfer ID.
	transferID := generateTransferID()

	return mgr.StartSend(transferID, filePaths)
}

// AcceptTransfer accepts an incoming file transfer offer.
func (a *App) AcceptTransfer(transferID string, fileIndices []int32, downloadDir string) error {
	a.mu.RLock()
	if len(a.managers) == 0 {
		a.mu.RUnlock()
		return fmt.Errorf("no active session")
	}

	var mgr *transfer.Manager
	for _, m := range a.managers {
		mgr = m
		break
	}
	a.mu.RUnlock()

	return mgr.AcceptReceive(transferID, fileIndices, downloadDir)
}

// RejectTransfer rejects an incoming file transfer offer.
func (a *App) RejectTransfer(transferID string) error {
	a.mu.RLock()
	if len(a.managers) == 0 {
		a.mu.RUnlock()
		return fmt.Errorf("no active session")
	}

	var mgr *transfer.Manager
	for _, m := range a.managers {
		mgr = m
		break
	}
	a.mu.RUnlock()

	return mgr.RejectReceive(transferID)
}

// RequestReverseShare sends a reverse share request to the peer.
func (a *App) RequestReverseShare() error {
	a.mu.RLock()
	if len(a.reverseMgrs) == 0 {
		a.mu.RUnlock()
		return fmt.Errorf("no active session")
	}

	var rm *transfer.ReverseManager
	for _, r := range a.reverseMgrs {
		rm = r
		break
	}
	a.mu.RUnlock()

	return rm.RequestReverse()
}

// AcceptReverseShare accepts a reverse share request from the peer.
func (a *App) AcceptReverseShare() error {
	a.mu.Lock()
	if len(a.reverseMgrs) == 0 {
		a.mu.Unlock()
		return fmt.Errorf("no active session")
	}

	var rm *transfer.ReverseManager
	for _, r := range a.reverseMgrs {
		rm = r
		break
	}

	offer := a.pendingReverseOffer
	a.pendingReverseOffer = nil
	a.mu.Unlock()

	if offer == nil {
		return fmt.Errorf("no pending reverse share request")
	}

	return rm.AcceptReverse(offer)
}

// RejectReverseShare rejects a reverse share request from the peer.
func (a *App) RejectReverseShare() error {
	a.mu.RLock()
	if len(a.reverseMgrs) == 0 {
		a.mu.RUnlock()
		return fmt.Errorf("no active session")
	}

	var rm *transfer.ReverseManager
	for _, r := range a.reverseMgrs {
		rm = r
		break
	}
	a.mu.RUnlock()

	return rm.RejectReverse()
}

// StartSpeedTest sends a speed test request to the peer.
// The test is bidirectional: upload + download, each 3 seconds.
func (a *App) StartSpeedTest() error {
	a.mu.RLock()
	if len(a.speedMgrs) == 0 {
		a.mu.RUnlock()
		return fmt.Errorf("no active session")
	}

	var sm *transfer.SpeedTestManager
	for _, s := range a.speedMgrs {
		sm = s
		break
	}
	a.mu.RUnlock()

	return sm.RequestSpeedTest("both")
}

// GetConfig returns the current configuration as a map.
func (a *App) GetConfig() map[string]interface{} {
	return map[string]interface{}{
		"device_name":  a.config.DeviceName,
		"listen_port":  a.config.ListenPort,
		"download_dir": a.config.DownloadDir,
	}
}

// SaveConfig updates and saves the configuration.
func (a *App) SaveConfig(deviceName string, listenPort uint16, downloadDir string) error {
	a.config.DeviceName = deviceName
	a.config.ListenPort = listenPort
	a.config.DownloadDir = downloadDir
	return a.config.Save()
}

// helper functions

func natTypeName(natType uint8) string {
	switch natType {
	case card.NATPublic:
		return "public"
	case card.NATFullCone:
		return "full_cone"
	case card.NATAddrRestricted:
		return "addr_restricted"
	case card.NATPortRestricted:
		return "port_restricted"
	case card.NATSymmetric:
		return "symmetric"
	default:
		return "unknown"
	}
}

func generateTransferID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", mathrand.Int63())
	}
	return hex.EncodeToString(b)
}

func generateSessionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", mathrand.Int63())
	}
	return hex.EncodeToString(b)
}

// friendlyCardError translates raw card decoding errors into user-friendly Chinese messages.
func friendlyCardError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "invalid base58 character"):
		return "连接码包含无效字符，请检查是否完整复制"
	case strings.Contains(msg, "empty"):
		return "连接码为空"
	case strings.Contains(msg, "zstd decompress"):
		return "连接码格式错误，请重新获取"
	case strings.Contains(msg, "unmarshal") || strings.Contains(msg, "card data too short"):
		return "连接码版本不兼容或已损坏"
	default:
		return "无法解析连接码：" + msg
	}
}

// determineConnInfo extracts connection metadata from a session.
func determineConnInfo(sess *session.Session) *ConnInfo {
	remoteAddr := sess.RemoteAddr().String()
	protocol := "TCP"
	netType := "WAN"

	// Detect QUIC by checking if the underlying connection is a QuicStreamConn.
	if network.IsQUICConn(sess.Conn()) {
		protocol = "QUIC"
	}

	// Determine LAN vs WAN from the remote IP.
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		ip := net.ParseIP(host)
		if ip != nil && isPrivateIP(ip) {
			netType = "LAN"
		}
		// Prefer IPv4 display: if it's an IPv6 address, try to find IPv4 from the address
		if ip != nil && ip.To4() == nil {
			// IPv6 address - try to extract a shorter display
			// For link-local or ULA, just show the scope
			if isPrivateIP(ip) {
				netType = "LAN"
			}
		}
	}

	// Format display address: prefer IPv4
	displayAddr := remoteAddr
	if host != "" {
		ip := net.ParseIP(host)
		if ip != nil && ip.To4() == nil {
			// IPv6 - try to find if there's a better IPv4 to show
			// For now, just abbreviate long IPv6 addresses
			if len(host) > 30 {
				displayAddr = host[:12] + "..." + host[len(host)-8:]
			}
		}
	}

	return &ConnInfo{
		RemoteAddr: displayAddr,
		Network:    netType,
		Protocol:   protocol,
	}
}

// isPrivateIP checks if an IP address is in a private/LAN range.
func isPrivateIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		// 10.0.0.0/8
		if ip4[0] == 10 {
			return true
		}
		// 172.16.0.0/12
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		// 192.168.0.0/16
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
		// 127.0.0.0/8 (loopback)
		if ip4[0] == 127 {
			return true
		}
		// 169.254.0.0/16 (link-local)
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		return false
	}
	// IPv6
	if ip.IsLoopback() {
		return true
	}
	if ip.IsLinkLocalUnicast() {
		return true
	}
	if ip.IsLinkLocalMulticast() {
		return true
	}
	// ULA fc00::/7
	if len(ip) == 16 && (ip[0]&0xfe) == 0xfc {
		return true
	}
	return false
}

// isIPv4 checks if an IP string is an IPv4 address.
func isIPv4(addr string) bool {
	return net.ParseIP(addr) != nil && net.ParseIP(addr).To4() != nil
}
