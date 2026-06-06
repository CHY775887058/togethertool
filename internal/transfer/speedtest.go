package transfer

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"togethertool/internal/session"
)

const (
	speedTestDurationMs int32 = 3000
	speedTestChunkSize  int32 = 32768 // 32KB chunks
	speedTestAckEvery   int32 = 8     // ACK every 8 chunks for flow control
)

// SpeedTestRequest is sent to request a speed test.
type SpeedTestRequest struct {
	Direction  string `json:"direction"`
	DurationMs int32  `json:"duration_ms"`
	ChunkSize  int32  `json:"chunk_size"`
}

// SpeedTestAccept is the response to a speed test request.
type SpeedTestAccept struct {
	Accepted   bool  `json:"accepted"`
	DurationMs int32 `json:"duration_ms"`
	ChunkSize  int32 `json:"chunk_size"`
}

// SpeedTestData carries a chunk of data during the speed test.
type SpeedTestData struct {
	Sequence int32  `json:"sequence"`
	DataLen  int32  `json:"data_len"`
	Data     string `json:"data"`
}

// SpeedTestAck acknowledges received speed test data chunks.
type SpeedTestAck struct {
	LastSequence int32 `json:"last_sequence"`
	TotalBytes   int64 `json:"total_bytes"`
}

// SpeedTestResult carries the final measurement results.
type SpeedTestResult struct {
	Direction  string `json:"direction"`
	TotalBytes int64  `json:"total_bytes"`
	DurationMs int64  `json:"duration_ms"`
	SpeedBps   int64  `json:"speed_bps"` // bytes per second (与传输进度一致)
}

// SpeedTestManager handles connection speed testing.
//
// 核心原理：只有接收端能准确测量速度（基于实际收到的字节数 / 实际接收时间）。
//
// 完整流程（direction="both"）：
//
//	1. Initiator 发 MsgSpeedTestRequest
//	2. Responder 发 MsgSpeedTestAccept
//	3. Initiator 发数据 3 秒 → Responder 接收并计数
//	   Responder 算出 download 速度 → 发 MsgSpeedTestResult("download")
//	   Initiator 收到后翻转为 "upload"
//	4. Responder 发数据 3 秒 → Initiator 接收并计数
//	   Initiator 算出 download 速度 → 发 MsgSpeedTestResult("download")
//	   Responder 收到后翻转为 "upload"
type SpeedTestManager struct {
	session *session.Session

	// OnResult 报告最终测速结果（SpeedBps 单位：bytes/s）
	OnResult func(result *SpeedTestResult)
	// OnProgress 报告实时进度（bytesTransferred 单位：bytes，elapsedMs 单位：ms）
	OnProgress func(bytesTransferred int64, elapsedMs int64)

	mu sync.Mutex

	// 接收端状态
	recvActive  bool
	recvBytes   int64
	firstRecvAt time.Time
	lastRecvAt  time.Time

	// 发送端 ACK channel
	ackCh chan *SpeedTestAck

	// 预编码测试数据
	preEncodedData string
}

// NewSpeedTestManager creates a new SpeedTestManager.
func NewSpeedTestManager(sess *session.Session) *SpeedTestManager {
	sm := &SpeedTestManager{
		session: sess,
		ackCh:   make(chan *SpeedTestAck, 64),
	}
	testData := make([]byte, speedTestChunkSize)
	rand.Read(testData)
	sm.preEncodedData = base64.StdEncoding.EncodeToString(testData)
	return sm
}

// RequestSpeedTest sends a MsgSpeedTestRequest to the peer.
func (sm *SpeedTestManager) RequestSpeedTest(direction string) error {
	req := &SpeedTestRequest{
		Direction:  direction,
		DurationMs: speedTestDurationMs,
		ChunkSize:  speedTestChunkSize,
	}

	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshaling speed test request: %w", err)
	}

	if err := sm.session.SendMessage(&session.Message{
		Type:    session.MsgSpeedTestRequest,
		Payload: payload,
	}); err != nil {
		return fmt.Errorf("sending speed test request: %w", err)
	}

	return nil
}

// HandleSpeedTestRequest auto-accepts and starts the test.
func (sm *SpeedTestManager) HandleSpeedTestRequest(msg *session.Message) error {
	var req SpeedTestRequest
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return fmt.Errorf("parsing speed test request: %w", err)
	}

	if req.DurationMs <= 0 {
		req.DurationMs = speedTestDurationMs
	}
	if req.ChunkSize <= 0 {
		req.ChunkSize = speedTestChunkSize
	}

	accept := &SpeedTestAccept{
		Accepted:   true,
		DurationMs: req.DurationMs,
		ChunkSize:  req.ChunkSize,
	}
	acceptPayload, _ := json.Marshal(accept)
	if err := sm.session.SendMessage(&session.Message{
		Type:    session.MsgSpeedTestAccept,
		Payload: acceptPayload,
	}); err != nil {
		return fmt.Errorf("sending speed test accept: %w", err)
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				sm.mu.Lock()
				sm.recvActive = false
				sm.mu.Unlock()
			}
		}()
		sm.startReceivePhase(req.DurationMs)
		sm.runSendPhase(req.DurationMs, req.ChunkSize)
	}()

	return nil
}

// HandleSpeedTestAccept starts the initiator's test.
func (sm *SpeedTestManager) HandleSpeedTestAccept(msg *session.Message) error {
	var accept SpeedTestAccept
	if err := json.Unmarshal(msg.Payload, &accept); err != nil {
		return fmt.Errorf("parsing speed test accept: %w", err)
	}

	if !accept.Accepted {
		return nil
	}

	if accept.DurationMs <= 0 {
		accept.DurationMs = speedTestDurationMs
	}
	if accept.ChunkSize <= 0 {
		accept.ChunkSize = speedTestChunkSize
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				sm.mu.Lock()
				sm.recvActive = false
				sm.mu.Unlock()
			}
		}()
		sm.runSendPhase(accept.DurationMs, accept.ChunkSize)
		sm.startReceivePhase(accept.DurationMs)
	}()

	return nil
}

// startReceivePhase receives data for durationMs + grace period, then computes download speed.
func (sm *SpeedTestManager) startReceivePhase(durationMs int32) {
	sm.drainAcks()

	sm.mu.Lock()
	sm.recvActive = true
	sm.recvBytes = 0
	sm.firstRecvAt = time.Time{}
	sm.lastRecvAt = time.Time{}
	sm.mu.Unlock()

	// 接收 durationMs + 300ms grace period for in-flight data
	time.Sleep(time.Duration(durationMs)*time.Millisecond + 300*time.Millisecond)

	sm.mu.Lock()
	sm.recvActive = false
	totalBytes := sm.recvBytes
	firstAt := sm.firstRecvAt
	lastAt := sm.lastRecvAt
	sm.mu.Unlock()

	// 计算实际接收时间：从第一个 chunk 到最后一个 chunk
	var actualMs int64
	if !firstAt.IsZero() && !lastAt.IsZero() && lastAt.After(firstAt) {
		actualMs = lastAt.Sub(firstAt).Milliseconds()
	} else {
		actualMs = int64(durationMs)
	}

	if actualMs <= 0 {
		actualMs = 1
	}

	// SpeedBps = bytes per second (与传输进度单位一致)
	speedBps := totalBytes * 1000 / actualMs

	result := &SpeedTestResult{
		Direction:  "download",
		TotalBytes: totalBytes,
		DurationMs: actualMs,
		SpeedBps:   speedBps,
	}

	if sm.OnResult != nil {
		sm.OnResult(result)
	}

	_ = sm.sendResult(result)
}

// runSendPhase sends data for durationMs. Does NOT compute upload speed.
func (sm *SpeedTestManager) runSendPhase(durationMs int32, chunkSize int32) error {
	sm.drainAcks()

	start := time.Now()
	deadline := time.After(time.Duration(durationMs) * time.Millisecond)

	var totalBytes int64
	var seq int32
	var unackedSeq int32

	dataLen := int32(speedTestChunkSize)

	for {
		select {
		case <-deadline:
			sm.drainAcks()
			return nil

		default:
		}

		// 流控：每 speedTestAckEvery 个 chunk 等一次 ACK
		if seq-unackedSeq >= speedTestAckEvery {
			sm.waitForAck(3 * time.Second)
			unackedSeq = seq
		}

		dataMsg := &SpeedTestData{
			Sequence: seq,
			DataLen:  dataLen,
			Data:     sm.preEncodedData,
		}

		payload, err := json.Marshal(dataMsg)
		if err != nil {
			return fmt.Errorf("marshaling speed test data: %w", err)
		}

		if err := sm.session.SendMessage(&session.Message{
			Type:    session.MsgSpeedTestData,
			Payload: payload,
		}); err != nil {
			return fmt.Errorf("sending speed test data: %w", err)
		}

		totalBytes += int64(dataLen)
		seq++

		// 每 8 个 chunk 报告一次进度（降低频率）
		if seq%8 == 0 && sm.OnProgress != nil {
			elapsed := time.Since(start).Milliseconds()
			if elapsed > 0 {
				sm.OnProgress(totalBytes, elapsed)
			}
		}
	}
}

// HandleSpeedTestData processes an incoming speed test data chunk.
func (sm *SpeedTestManager) HandleSpeedTestData(msg *session.Message) error {
	var data SpeedTestData
	if err := json.Unmarshal(msg.Payload, &data); err != nil {
		return fmt.Errorf("parsing speed test data: %w", err)
	}

	// 快速路径：先更新状态，再决定是否发 ACK 和回调
	sm.mu.Lock()
	active := sm.recvActive
	if !active {
		sm.mu.Unlock()
		return nil
	}

	sm.recvBytes += int64(data.DataLen)
	now := time.Now()
	if sm.firstRecvAt.IsZero() {
		sm.firstRecvAt = now
	}
	sm.lastRecvAt = now

	// 快照值用于锁外回调
	totalBytes := sm.recvBytes
	firstAt := sm.firstRecvAt
	shouldAck := (data.Sequence+1)%speedTestAckEvery == 0
	shouldProgress := sm.OnProgress != nil && (data.Sequence+1)%8 == 0
	sm.mu.Unlock()

	// 流控 ACK（锁外发送）
	if shouldAck {
		ack := &SpeedTestAck{
			LastSequence: data.Sequence,
			TotalBytes:   totalBytes,
		}
		ackPayload, _ := json.Marshal(ack)
		_ = sm.session.SendMessage(&session.Message{
			Type:    session.MsgSpeedTestAck,
			Payload: ackPayload,
		})
	}

	// 实时进度回调（锁外，避免死锁）
	if shouldProgress {
		elapsed := now.Sub(firstAt).Milliseconds()
		if elapsed > 0 {
			sm.OnProgress(totalBytes, elapsed)
		}
	}

	return nil
}

// HandleSpeedTestAck processes an ACK from the peer.
func (sm *SpeedTestManager) HandleSpeedTestAck(msg *session.Message) error {
	var ack SpeedTestAck
	if err := json.Unmarshal(msg.Payload, &ack); err != nil {
		return nil
	}

	select {
	case sm.ackCh <- &ack:
	default:
	}

	return nil
}

// HandleSpeedTestResult processes a speed test result from the peer.
// 对方的 "download" = 我方的 "upload"。
func (sm *SpeedTestManager) HandleSpeedTestResult(msg *session.Message) error {
	var result SpeedTestResult
	if err := json.Unmarshal(msg.Payload, &result); err != nil {
		return fmt.Errorf("parsing speed test result: %w", err)
	}

	if result.Direction == "download" && result.SpeedBps > 0 {
		result.Direction = "upload"
	}

	if sm.OnResult != nil {
		sm.OnResult(&result)
	}

	return nil
}

func (sm *SpeedTestManager) waitForAck(timeout time.Duration) {
	select {
	case <-sm.ackCh:
	case <-time.After(timeout):
	}
}

func (sm *SpeedTestManager) drainAcks() {
	for {
		select {
		case <-sm.ackCh:
		default:
			return
		}
	}
}

func (sm *SpeedTestManager) sendResult(result *SpeedTestResult) error {
	payload, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshaling speed test result: %w", err)
	}

	if err := sm.session.SendMessage(&session.Message{
		Type:    session.MsgSpeedTestResult,
		Payload: payload,
	}); err != nil {
		return fmt.Errorf("sending speed test result: %w", err)
	}

	return nil
}
