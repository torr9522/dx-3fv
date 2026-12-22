package socket

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	speedtestMagic     = "DX3FVST1"
	speedtestChunkSize = 128 * 1024 // 128 KiB reusable incompressible buffer
	speedtestOpData    = byte(1)
	speedtestOpEnd     = byte(2)
	speedtestOpResult  = byte(3)
	speedtestOpProg    = byte(4)
)

var (
	speedtestRandBufOnce sync.Once
	speedtestRandBuf     []byte
)

func getSpeedtestPayloadBuf() []byte {
	speedtestRandBufOnce.Do(func() {
		buf := make([]byte, speedtestChunkSize)
		_, _ = rand.Read(buf)
		speedtestRandBuf = buf
	})
	return speedtestRandBuf
}

type PortProbeRequest struct {
	Ports []int `json:"ports"`
}

type PortProbeResponse struct {
	BusyPorts []int `json:"busyPorts"`
}

type SpeedtestListenRequest struct {
	TaskID         string `json:"taskId"`
	AuthToken      string `json:"authToken"`
	Port           int    `json:"port"`
	DurationSec    int    `json:"durationSec"`
	HardTimeoutSec int    `json:"hardTimeoutSec"`
}

type SpeedtestRunRequest struct {
	TaskID         string `json:"taskId"`
	AuthToken      string `json:"authToken"`
	TargetIP       string `json:"targetIp"`
	TargetPort     int    `json:"targetPort"`
	DurationSec    int    `json:"durationSec"`
	HardTimeoutSec int    `json:"hardTimeoutSec"`
	Swapped        bool   `json:"swapped"`
}

type SpeedtestStopRequest struct {
	TaskID string `json:"taskId"`
}

type speedtestDirStats struct {
	Bytes      int64   `json:"bytes"`
	DurationMs int64   `json:"durationMs"`
	AvgMbps    float64 `json:"avgMbps"`
	PeakMbps   float64 `json:"peakMbps"`
}

type speedtestProgressEvent struct {
	TaskID        string             `json:"taskId"`
	State         string             `json:"state"` // connecting | phase1 | phase2 | completed | canceled | failed
	Phase         string             `json:"phase,omitempty"`
	Swapped       bool               `json:"swapped"`
	ConnectMs     float64            `json:"connectMs,omitempty"`
	CurrentMbps   float64            `json:"currentMbps,omitempty"`
	Bytes         int64              `json:"bytes,omitempty"`
	ElapsedMs     int64              `json:"elapsedMs,omitempty"`
	Phase1        *speedtestDirStats `json:"phase1,omitempty"`
	Phase2        *speedtestDirStats `json:"phase2,omitempty"`
	Error         string             `json:"error,omitempty"`
	TimestampMs   int64              `json:"timestampMs"`
	StreamMode    string             `json:"streamMode"`
}

type agentSpeedtestState struct {
	mu     sync.Mutex
	taskID string
	cancel context.CancelFunc
	ln     net.Listener
	conn   net.Conn
}

func (s *agentSpeedtestState) startNew(taskID string, timeout time.Duration) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil && s.taskID != "" && s.taskID != taskID {
		return nil, fmt.Errorf("当前主机正在执行测速任务 (%s)，请等待结束或先停止", s.taskID)
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.ln != nil {
		_ = s.ln.Close()
		s.ln = nil
	}
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.taskID = taskID
	s.cancel = cancel
	return ctx, nil
}

func (s *agentSpeedtestState) setListener(taskID string, ln net.Listener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taskID == taskID {
		s.ln = ln
	}
}

func (s *agentSpeedtestState) setConn(taskID string, c net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taskID == taskID {
		s.conn = c
	}
}

func (s *agentSpeedtestState) clear(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if taskID == "" || s.taskID == taskID {
		if s.cancel != nil {
			s.cancel()
			s.cancel = nil
		}
		if s.ln != nil {
			_ = s.ln.Close()
			s.ln = nil
		}
		if s.conn != nil {
			_ = s.conn.Close()
			s.conn = nil
		}
		s.taskID = ""
	}
}

func (s *agentSpeedtestState) stop(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if taskID != "" && s.taskID != "" && s.taskID != taskID {
		return
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.ln != nil {
		_ = s.ln.Close()
		s.ln = nil
	}
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	s.taskID = ""
}

func calcMbps(bytes int64, dur time.Duration) float64 {
	sec := dur.Seconds()
	if sec <= 0 || bytes <= 0 {
		return 0
	}
	v := (float64(bytes) * 8.0) / sec / 1_000_000.0
	return math.Round(v*100) / 100
}

func writeFrame(w io.Writer, op byte, payload []byte) error {
	var hdr [5]byte
	hdr[0] = op
	binary.BigEndian.PutUint32(hdr[1:5], uint32(len(payload)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func readFrame(r io.Reader, scratch []byte) (byte, []byte, error) {
	var hdr [5]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	op := hdr[0]
	n := int(binary.BigEndian.Uint32(hdr[1:5]))
	if n < 0 || n > 4*1024*1024 {
		return 0, nil, fmt.Errorf("invalid frame size: %d", n)
	}
	if n == 0 {
		return op, nil, nil
	}
	var dst []byte
	if n <= len(scratch) {
		dst = scratch[:n]
	} else {
		dst = make([]byte, n)
	}
	if _, err := io.ReadFull(r, dst); err != nil {
		return 0, nil, err
	}
	return op, dst, nil
}

func writeHandshake(w io.Writer, token string, durationSec int) error {
	tb := []byte(token)
	if len(tb) == 0 || len(tb) > 256 {
		return errors.New("invalid speedtest token")
	}
	buf := make([]byte, 8+2+len(tb)+4)
	copy(buf[0:8], speedtestMagic)
	binary.BigEndian.PutUint16(buf[8:10], uint16(len(tb)))
	copy(buf[10:10+len(tb)], tb)
	binary.BigEndian.PutUint32(buf[10+len(tb):], uint32(durationSec))
	_, err := w.Write(buf)
	return err
}

func readAndVerifyHandshake(r io.Reader, expectedToken string) (int, error) {
	var head [10]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, err
	}
	if string(head[0:8]) != speedtestMagic {
		return 0, errors.New("invalid magic")
	}
	tlen := int(binary.BigEndian.Uint16(head[8:10]))
	if tlen <= 0 || tlen > 256 {
		return 0, errors.New("invalid token length")
	}
	rest := make([]byte, tlen+4)
	if _, err := io.ReadFull(r, rest); err != nil {
		return 0, err
	}
	gotToken := rest[:tlen]
	if subtle.ConstantTimeCompare(gotToken, []byte(expectedToken)) != 1 {
		return 0, errors.New("unauthorized speedtest token")
	}
	dur := int(binary.BigEndian.Uint32(rest[tlen:]))
	if dur < 1 || dur > 30 {
		dur = 5
	}
	return dur, nil
}

// runSpeedtestReceive reads opData frames until opEnd, computing authoritative receiver-side throughput.
func runSpeedtestReceive(ctx context.Context, r io.Reader, progWriter io.Writer, onProgress func(curMbps float64, totalBytes int64, elapsedMs int64)) (speedtestDirStats, error) {
	scratch := make([]byte, speedtestChunkSize)
	start := time.Now()
	lastTick := start
	var totalBytes int64
	var intervalBytes int64
	var peakMbps float64

	for {
		if ctx.Err() != nil {
			return speedtestDirStats{}, ctx.Err()
		}
		op, payload, err := readFrame(r, scratch)
		if err != nil {
			return speedtestDirStats{}, err
		}
		switch op {
		case speedtestOpData:
			n := int64(len(payload))
			totalBytes += n
			intervalBytes += n
			now := time.Now()
			if dt := now.Sub(lastTick); dt >= 400*time.Millisecond {
				cur := calcMbps(intervalBytes, dt)
				if cur > peakMbps {
					peakMbps = cur
				}
				elapsedMs := now.Sub(start).Milliseconds()
				if onProgress != nil {
					onProgress(cur, totalBytes, elapsedMs)
				}
				if progWriter != nil {
					pb, _ := json.Marshal(map[string]interface{}{
						"currentMbps": cur,
						"bytes":       totalBytes,
						"elapsedMs":   elapsedMs,
					})
					_ = writeFrame(progWriter, speedtestOpProg, pb)
				}
				intervalBytes = 0
				lastTick = now
			}
		case speedtestOpEnd:
			dur := time.Since(start)
			if dur < time.Millisecond {
				dur = time.Millisecond
			}
			avg := calcMbps(totalBytes, dur)
			if avg > peakMbps {
				peakMbps = avg
			}
			return speedtestDirStats{
				Bytes:      totalBytes,
				DurationMs: dur.Milliseconds(),
				AvgMbps:    avg,
				PeakMbps:   peakMbps,
			}, nil
		default:
			return speedtestDirStats{}, fmt.Errorf("unexpected opcode %d during receive", op)
		}
	}
}

// runSpeedtestSend blasts incompressible random frames unthrottled for durationSec, then sends opEnd.
func runSpeedtestSend(ctx context.Context, w io.Writer, duration time.Duration) error {
	payload := getSpeedtestPayloadBuf()
	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := writeFrame(w, speedtestOpData, payload); err != nil {
			return err
		}
	}
	return writeFrame(w, speedtestOpEnd, nil)
}

func (w *WebSocketReporter) handlePortProbe(data interface{}) (PortProbeResponse, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return PortProbeResponse{}, err
	}
	var req PortProbeRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return PortProbeResponse{}, err
	}
	busy := make([]int, 0)
	for i, p := range req.Ports {
		if i >= 64 {
			break
		}
		if p <= 0 || p > 65535 {
			continue
		}
		ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", p))
		if err != nil {
			busy = append(busy, p)
			continue
		}
		_ = ln.Close()
	}
	return PortProbeResponse{BusyPorts: busy}, nil
}

func (w *WebSocketReporter) emitSpeedtestEvent(ev speedtestProgressEvent) {
	ev.TimestampMs = time.Now().UnixMilli()
	ev.StreamMode = "single_tcp_v4"
	payload, err := json.Marshal(map[string]interface{}{
		"type": "speedtest_progress",
		"data": ev,
	})
	if err != nil {
		return
	}
	w.sendRawMessage(payload)
}

func (w *WebSocketReporter) handleSpeedtestListen(data interface{}) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	var req SpeedtestListenRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return err
	}
	if strings.TrimSpace(req.TaskID) == "" || strings.TrimSpace(req.AuthToken) == "" {
		return errors.New("测速任务参数缺失")
	}
	if req.Port < 1024 || req.Port > 65535 {
		return fmt.Errorf("无效测速端口: %d", req.Port)
	}
	if req.DurationSec < 1 || req.DurationSec > 30 {
		req.DurationSec = 5
	}
	hardTimeout := time.Duration(req.HardTimeoutSec) * time.Second
	if hardTimeout < 15*time.Second || hardTimeout > 90*time.Second {
		hardTimeout = time.Duration(req.DurationSec*2+25) * time.Second
	}

	ctx, err := w.speedtest.startNew(req.TaskID, hardTimeout)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", req.Port))
	if err != nil {
		w.speedtest.clear(req.TaskID)
		return fmt.Errorf("无法开启临时测速监听端口 %d: %v", req.Port, err)
	}
	w.speedtest.setListener(req.TaskID, ln)

	go func() {
		defer w.speedtest.clear(req.TaskID)
		defer ln.Close()
		go func() {
			<-ctx.Done()
			_ = ln.Close()
		}()

		var conn net.Conn
		if tcpLn, ok := ln.(*net.TCPListener); ok {
			_ = tcpLn.SetDeadline(time.Now().Add(15 * time.Second))
		}
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			durSec, herr := readAndVerifyHandshake(c, req.AuthToken)
			if herr != nil {
				_ = c.Close()
				continue
			}
			// Immediately close listener after accepting the single authorized task connection.
			_ = ln.Close()
			conn = c
			req.DurationSec = durSec
			break
		}
		if conn == nil {
			return
		}
		w.speedtest.setConn(req.TaskID, conn)
		defer conn.Close()
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		deadline, _ := ctx.Deadline()
		_ = conn.SetDeadline(deadline)

		br := bufio.NewReaderSize(conn, speedtestChunkSize+1024)
		// Phase 1: Receive from initiator (unthrottled) and stream progress back on conn.
		p1Stats, err := runSpeedtestReceive(ctx, br, conn, nil)
		if err != nil {
			return
		}
		resBytes, _ := json.Marshal(p1Stats)
		if err := writeFrame(conn, speedtestOpResult, resBytes); err != nil {
			return
		}

		// Phase 2: Send back to initiator on the exact same TCP connection (unthrottled).
		if err := runSpeedtestSend(ctx, conn, time.Duration(req.DurationSec)*time.Second); err != nil {
			return
		}
		// Wait briefly for client to finish reading Phase 2 end frame cleanly.
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _, _ = readFrame(br, make([]byte, 64))
	}()
	return nil
}

func (w *WebSocketReporter) handleSpeedtestRun(data interface{}) (string, func(), error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", nil, err
	}
	var req SpeedtestRunRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(req.TaskID) == "" || strings.TrimSpace(req.AuthToken) == "" || strings.TrimSpace(req.TargetIP) == "" {
		return "", nil, errors.New("测速目标参数不完整")
	}
	if req.TargetPort < 1024 || req.TargetPort > 65535 {
		return "", nil, fmt.Errorf("无效目标测速端口: %d", req.TargetPort)
	}
	if req.DurationSec < 1 || req.DurationSec > 30 {
		req.DurationSec = 5
	}
	hardTimeout := time.Duration(req.HardTimeoutSec) * time.Second
	if hardTimeout < 15*time.Second || hardTimeout > 90*time.Second {
		hardTimeout = time.Duration(req.DurationSec*2+25) * time.Second
	}

	ctx, err := w.speedtest.startNew(req.TaskID, hardTimeout)
	if err != nil {
		return "", nil, err
	}

	startFn := func() {
		select {
		case <-ctx.Done():
			w.speedtest.clear(req.TaskID)
			return
		case <-time.After(35 * time.Millisecond):
		}
		defer w.speedtest.clear(req.TaskID)
		w.emitSpeedtestEvent(speedtestProgressEvent{
			TaskID:  req.TaskID,
			State:   "connecting",
			Swapped: req.Swapped,
		})

		dialStart := time.Now()
		dialer := net.Dialer{Timeout: 8 * time.Second}
		conn, derr := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(strings.TrimSpace(req.TargetIP), strconv.Itoa(req.TargetPort)))
		if derr != nil {
			state := "failed"
			if ctx.Err() == context.Canceled {
				state = "canceled"
			}
			w.emitSpeedtestEvent(speedtestProgressEvent{
				TaskID:  req.TaskID,
				State:   state,
				Swapped: req.Swapped,
				Error:   fmt.Sprintf("TCP 连接测速端口 %s:%d 失败: %v", req.TargetIP, req.TargetPort, derr),
			})
			return
		}
		connectMs := math.Round(float64(time.Since(dialStart).Microseconds())/100.0) / 10.0
		w.speedtest.setConn(req.TaskID, conn)
		defer conn.Close()
		go func() {
			<-ctx.Done()
			_ = conn.Close()
		}()
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		deadline, _ := ctx.Deadline()
		_ = conn.SetDeadline(deadline)

		if err := writeHandshake(conn, req.AuthToken, req.DurationSec); err != nil {
			w.emitSpeedtestEvent(speedtestProgressEvent{TaskID: req.TaskID, State: "failed", Swapped: req.Swapped, Error: "测速握手失败: " + err.Error()})
			return
		}

		// Phase 1: Dialer sends unthrottled while concurrently reading receiver's progress + authoritative summary!
		w.emitSpeedtestEvent(speedtestProgressEvent{
			TaskID:    req.TaskID,
			State:     "phase1",
			Phase:     "phase1",
			Swapped:   req.Swapped,
			ConnectMs: connectMs,
		})
		br := bufio.NewReaderSize(conn, speedtestChunkSize+1024)
		p1Done := make(chan struct {
			stats speedtestDirStats
			err   error
		}, 1)
		go func() {
			scratch := make([]byte, 4096)
			for {
				op, payload, rerr := readFrame(br, scratch)
				if rerr != nil {
					p1Done <- struct {
						stats speedtestDirStats
						err   error
					}{err: rerr}
					return
				}
				switch op {
				case speedtestOpProg:
					var m struct {
						CurrentMbps float64 `json:"currentMbps"`
						Bytes       int64   `json:"bytes"`
						ElapsedMs   int64   `json:"elapsedMs"`
					}
					if json.Unmarshal(payload, &m) == nil {
						w.emitSpeedtestEvent(speedtestProgressEvent{
							TaskID:      req.TaskID,
							State:       "phase1",
							Phase:       "phase1",
							Swapped:     req.Swapped,
							ConnectMs:   connectMs,
							CurrentMbps: m.CurrentMbps,
							Bytes:       m.Bytes,
							ElapsedMs:   m.ElapsedMs,
						})
					}
				case speedtestOpResult:
					var st speedtestDirStats
					if uerr := json.Unmarshal(payload, &st); uerr != nil {
						p1Done <- struct {
							stats speedtestDirStats
							err   error
						}{err: uerr}
						return
					}
					p1Done <- struct {
						stats speedtestDirStats
						err   error
					}{stats: st}
					return
				}
			}
		}()

		sendErr := runSpeedtestSend(ctx, conn, time.Duration(req.DurationSec)*time.Second)
		p1Res := <-p1Done
		if sendErr != nil || p1Res.err != nil {
			state := "failed"
			msg := "第一方向传输中断"
			if ctx.Err() == context.Canceled {
				state = "canceled"
				msg = "测速已手动停止"
			} else if p1Res.err != nil {
				msg = fmt.Sprintf("第一方向接收端结果异常: %v", p1Res.err)
			} else if sendErr != nil {
				msg = fmt.Sprintf("第一方向发送异常: %v", sendErr)
			}
			w.emitSpeedtestEvent(speedtestProgressEvent{TaskID: req.TaskID, State: state, Swapped: req.Swapped, ConnectMs: connectMs, Error: msg})
			return
		}
		p1Copy := p1Res.stats

		// Phase 2: Dialer receives unthrottled from Listener on the exact same TCP connection!
		w.emitSpeedtestEvent(speedtestProgressEvent{
			TaskID:    req.TaskID,
			State:     "phase2",
			Phase:     "phase2",
			Swapped:   req.Swapped,
			ConnectMs: connectMs,
			Phase1:    &p1Copy,
		})
		p2Stats, p2Err := runSpeedtestReceive(ctx, br, nil, func(curMbps float64, totalBytes int64, elapsedMs int64) {
			w.emitSpeedtestEvent(speedtestProgressEvent{
				TaskID:      req.TaskID,
				State:       "phase2",
				Phase:       "phase2",
				Swapped:     req.Swapped,
				ConnectMs:   connectMs,
				CurrentMbps: curMbps,
				Bytes:       totalBytes,
				ElapsedMs:   elapsedMs,
				Phase1:      &p1Copy,
			})
		})
		if p2Err != nil {
			state := "failed"
			msg := fmt.Sprintf("反方向接收异常: %v", p2Err)
			if ctx.Err() == context.Canceled {
				state = "canceled"
				msg = "测速已手动停止"
			}
			w.emitSpeedtestEvent(speedtestProgressEvent{TaskID: req.TaskID, State: state, Swapped: req.Swapped, ConnectMs: connectMs, Phase1: &p1Copy, Error: msg})
			return
		}
		_ = writeFrame(conn, speedtestOpEnd, nil)
		p2Copy := p2Stats
		w.emitSpeedtestEvent(speedtestProgressEvent{
			TaskID:    req.TaskID,
			State:     "completed",
			Swapped:   req.Swapped,
			ConnectMs: connectMs,
			Phase1:    &p1Copy,
			Phase2:    &p2Copy,
		})
	}
	return req.TaskID, startFn, nil
}

func (w *WebSocketReporter) handleSpeedtestStop(data interface{}) error {
	raw, _ := json.Marshal(data)
	var req SpeedtestStopRequest
	_ = json.Unmarshal(raw, &req)
	w.speedtest.stop(strings.TrimSpace(req.TaskID))
	return nil
}
