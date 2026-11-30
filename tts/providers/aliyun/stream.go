package aliyun

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/internal/connpool"
	"github.com/NSObjects/go-speech/speecherr"
	"github.com/NSObjects/go-speech/tts"
	"github.com/gorilla/websocket"
)

// Stream is one synthesized audio result. Only one concurrent Recv is
// supported. Cancellation/Close release the connection; io.EOF and terminal
// failures remain stable across subsequent Recv calls.
type Stream struct {
	conn        *websocket.Conn
	pool        *connpool.Pool
	parent      context.Context
	taskID      string
	format      audio.Format
	done        chan struct{}
	closeOnce   sync.Once
	readMu      sync.Mutex
	writeMu     sync.Mutex
	inputClosed bool
	textSent    bool
	textRunes   int
	finished    bool
	audioSeen   bool
	terminalMu  sync.Mutex
	terminalErr error
	receiveMode uint8
	cancelSent  atomic.Bool
}

var (
	_ tts.Stream        = (*Stream)(nil)
	_ tts.EventReceiver = (*Stream)(nil)
	_ tts.Canceler      = (*Stream)(nil)
)

const (
	receiveAudio uint8 = iota + 1
	receiveEvents
)

func newStream(conn *websocket.Conn, ctx context.Context, id string, format audio.Format, pools ...*connpool.Pool) *Stream {
	s := &Stream{conn: conn, parent: ctx, taskID: id, format: format, done: make(chan struct{})}
	if len(pools) != 0 {
		s.pool = pools[0]
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = s.fail(ctx.Err())
		case <-s.done:
		}
	}()
	return s
}
func (s *Stream) Close() error {
	if s == nil {
		return nil
	}
	// Commit the close cause before releasing transport ownership. A
	// buffered task-finished event must not turn an explicit close into EOF.
	_ = s.recordTerminal(s.closeError(context.Background()))
	s.release(false)
	return nil
}
// release resolves ownership once. Old context callbacks cannot close a
// connection after this stream has returned it to the pool.
func (s *Stream) release(reusable bool) {
	s.closeOnce.Do(func() {
		close(s.done)
		if reusable {
			reusable = s.conn.SetReadDeadline(time.Time{}) == nil && s.conn.SetWriteDeadline(time.Time{}) == nil
		}
		s.pool.Release(s.conn, reusable)
	})
}

func (s *Stream) closed() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}
func (s *Stream) closeError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.parent.Err(); err != nil {
		return err
	}
	return tts.ErrStreamClosed
}

// recordTerminal commits the first terminal result.
func (s *Stream) recordTerminal(err error) error {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	if s.terminalErr == nil {
		s.terminalErr = err
	}
	return s.terminalErr
}

// fail records the first terminal result before closing the socket.
func (s *Stream) fail(err error) error {
	first := s.recordTerminal(err)
	s.release(false)
	return first
}

// complete arbitrates the first terminal result and only reuses a socket
// after the final writer has stopped. Called under readMu.
func (s *Stream) complete(ctx context.Context, result error) error {
	if s.pool != nil {
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
	}
	first := s.recordTerminal(result)
	s.release(s.pool != nil && first == result && s.inputClosed && ctx.Err() == nil && s.parent.Err() == nil)
	return first
}

func (s *Stream) terminalFailure() error {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	return s.terminalErr
}

// A sender never reports EOF as a successful write.
func (s *Stream) failWrite(err error) error {
	if first := s.fail(err); !errors.Is(first, io.EOF) {
		return first
	}
	return err
}

func (s *Stream) networkError(ctx context.Context, op string, err error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if e := s.parent.Err(); e != nil {
		return e
	}
	var ne net.Error
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) &&
		errors.As(err, &ne) && ne.Timeout() {
		return context.DeadlineExceeded
	}
	if s.closed() {
		return tts.ErrStreamClosed
	}
	if errors.Is(err, websocket.ErrReadLimit) {
		return &speecherr.Error{Code: speecherr.CodeProtocol, Provider: "aliyun", Operation: op, Err: err}
	}
	code := speecherr.CodeUnavailable
	if errors.As(err, &ne) && ne.Timeout() {
		code = speecherr.CodeTimeout
	}
	return &speecherr.Error{
		Code: code, Provider: "aliyun", Operation: op, Err: err,
		Retryable: true,
	}
}

func (s *Stream) sendJSON(ctx context.Context, event any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.parent.Err(); err != nil {
		return err
	}
	if s.closed() {
		return s.closeError(ctx)
	}
	b, err := json.Marshal(event)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = s.fail(ctx.Err()) })
	defer stop()
	deadline := time.Now().Add(defaultWriteTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := s.conn.SetWriteDeadline(deadline); err != nil {
		return s.networkError(ctx, "write", err)
	}
	if err := s.conn.WriteMessage(websocket.TextMessage, b); err != nil {
		return s.networkError(ctx, "write", err)
	}
	return nil
}
func command(action, id string, payload any) any {
	return map[string]any{
		"header":  map[string]any{"action": action, "task_id": id, "streaming": "duplex"},
		"payload": payload,
	}
}

func (s *Stream) startSession(ctx context.Context, model string, req tts.Request, encoding string, voice map[string]any, timeout time.Duration) error {
	params := map[string]any{
		"text_type": "PlainText", "voice": req.Voice,
		"format": encoding, "sample_rate": req.Format.SampleRate,
	}
	for key, value := range voice {
		params[key] = value
	}
	if req.TextFormat == tts.TextSSML {
		params["enable_ssml"] = true
	}
	start := command("run-task", s.taskID, map[string]any{
		"task_group": "audio", "task": "tts", "function": "SpeechSynthesizer",
		"model": model, "parameters": params, "input": map[string]any{},
	})
	if err := s.sendJSON(ctx, start); err != nil {
		return err
	}

	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := s.conn.SetReadDeadline(deadline); err != nil {
		return s.networkError(ctx, "task-started", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = s.fail(ctx.Err()) })
	typ, data, err := s.conn.ReadMessage()
	stop()
	if err != nil {
		return s.networkError(ctx, "task-started", err)
	}
	if typ != websocket.TextMessage {
		return protocol("expected task-started text event")
	}
	ev, err := decodeEvent(data, s.taskID)
	if err != nil {
		return err
	}
	switch ev.Event {
	case "task-failed":
		return classifyTaskFailure(ev)
	case "task-started":
		// All subsequent audio reads honor their caller's deadline instead.
	default:
		return protocol("unexpected response to run-task")
	}
	if err := s.conn.SetReadDeadline(time.Time{}); err != nil {
		return s.networkError(ctx, "task-started", err)
	}
	return nil
}

// SendText adds one text fragment to the active synthesis task.
func (s *Stream) SendText(ctx context.Context, text string) error {
	if s == nil {
		return tts.ErrStreamClosed
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed() {
		return s.closeError(ctx)
	}
	if s.inputClosed {
		return tts.ErrInputClosed
	}
	count := utf8.RuneCountInString(text)
	if !utf8.ValidString(text) || strings.TrimSpace(text) == "" || count > maxTextRunes {
		return invalid("text fragment must contain 1–20000 valid UTF-8 characters")
	}
	if count > maxSessionTextRunes-s.textRunes {
		return invalid("session text limit of 200000 characters exceeded")
	}
	if err := s.sendJSON(ctx, command("continue-task", s.taskID, map[string]any{
		"input": map[string]any{"text": text},
	})); err != nil {
		return s.failWrite(err)
	}
	s.textSent = true
	s.textRunes += count
	return nil
}

// CloseSend completes text input while Recv continues to receive audio.
func (s *Stream) CloseSend(ctx context.Context) error {
	if s == nil {
		return tts.ErrStreamClosed
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed() {
		return s.closeError(ctx)
	}
	if s.inputClosed {
		return tts.ErrInputClosed
	}
	if !s.textSent {
		return invalid("at least one text fragment is required")
	}
	if err := s.sendJSON(ctx, command("finish-task", s.taskID, map[string]any{
		"input": map[string]any{},
	})); err != nil {
		return s.failWrite(err)
	}
	s.inputClosed = true
	return nil
}

// Cancel sends the documented finish-task cancel directive. It is only
// available before normal CloseSend; the receiver observes task-finished.
func (s *Stream) Cancel(ctx context.Context) error {
	if s == nil {
		return tts.ErrStreamClosed
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.closed() {
		return s.closeError(ctx)
	}
	if s.inputClosed {
		return tts.ErrInputClosed
	}
	// Publish before writing: task-finished can arrive immediately after the
	// server receives the frame, while WriteMessage is still returning.
	s.cancelSent.Store(true)
	if err := s.sendJSON(ctx, command("finish-task", s.taskID, map[string]any{
		"input": map[string]any{"directive": "cancel"},
	})); err != nil {
		return s.failWrite(err)
	}
	s.inputClosed = true
	return nil
}

// Recv returns the provider's raw binary audio frame, preserving the actual
// output format. Control events contain no audio and are not exposed as chunks.
func (s *Stream) Recv(ctx context.Context) (audio.Chunk, error) {
	if s == nil {
		return audio.Chunk{}, tts.ErrStreamClosed
	}
	s.readMu.Lock()
	defer s.readMu.Unlock()
	if s.receiveMode == receiveEvents {
		return audio.Chunk{}, tts.ErrReceiveMode
	}
	s.receiveMode = receiveAudio
	for {
		e, err := s.recvEvent(ctx)
		if err != nil {
			return audio.Chunk{}, err
		}
		if e.Type == tts.EventAudio {
			return *e.Audio, nil
		}
	}
}

// RecvEvent exposes audio and native alignment events in wire order.
func (s *Stream) RecvEvent(ctx context.Context) (tts.Event, error) {
	if s == nil {
		return tts.Event{}, tts.ErrStreamClosed
	}
	s.readMu.Lock()
	defer s.readMu.Unlock()
	if s.receiveMode == receiveAudio {
		return tts.Event{}, tts.ErrReceiveMode
	}
	s.receiveMode = receiveEvents
	return s.recvEvent(ctx)
}

// recvEvent is the sole protocol reader; readMu must be held.
func (s *Stream) recvEvent(ctx context.Context) (tts.Event, error) {
	if s.finished {
		return tts.Event{}, io.EOF
	}
	if err := s.terminalFailure(); err != nil {
		return tts.Event{}, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return tts.Event{}, s.fail(err)
		}
		if err := s.parent.Err(); err != nil {
			return tts.Event{}, s.fail(err)
		}
		if s.closed() {
			return tts.Event{}, s.fail(s.closeError(ctx))
		}
		stop := context.AfterFunc(ctx, func() { _ = s.fail(ctx.Err()) })
		deadline := time.Time{}
		if d, ok := ctx.Deadline(); ok {
			deadline = d
		}
		if err := s.conn.SetReadDeadline(deadline); err != nil {
			stop()
			return tts.Event{}, s.fail(s.networkError(ctx, "recv", err))
		}
		typ, data, err := s.conn.ReadMessage()
		stop()
		if cause := s.terminalFailure(); cause != nil {
			return tts.Event{}, cause
		}
		if err != nil {
			return tts.Event{}, s.fail(s.networkError(ctx, "recv", err))
		}
		switch typ {
		case websocket.BinaryMessage:
			if len(data) != 0 {
				s.audioSeen = true
				return tts.Event{Type: tts.EventAudio, Audio: &audio.Chunk{Data: data, Format: s.format}}, nil
			}
		case websocket.TextMessage:
			ev, err := decodeEvent(data, s.taskID)
			if err != nil {
				return tts.Event{}, s.fail(err)
			}
			switch ev.Event {
			case "task-failed":
				return tts.Event{}, s.fail(classifyTaskFailure(ev))
			case "task-finished":
				if s.cancelSent.Load() {
					return tts.Event{}, s.complete(ctx, tts.ErrSynthesisCanceled)
				}
				if !s.audioSeen {
					return tts.Event{}, s.fail(protocol("synthesis completed without audio"))
				}
				err := s.complete(ctx, io.EOF)
				s.finished = errors.Is(err, io.EOF)
				return tts.Event{}, err
			case "result-generated":
				if s.receiveMode == receiveEvents {
					a, err := decodeAlignment(data)
					if err != nil {
						return tts.Event{}, s.fail(err)
					}
					if a != nil {
						return tts.Event{Type: tts.EventAlignment, Alignment: a}, nil
					}
				}
			case "task-started":
			default:
				// Future optional notifications carry no audio; ignore them.
			}
		default:
			return tts.Event{}, s.fail(protocol("unexpected WebSocket message type"))
		}
	}
}
