package aliyun

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/speecherr"
	"github.com/gorilla/websocket"
)

func assertReadLimitError(t *testing.T, err error) {
	t.Helper()
	var detail *speecherr.Error
	if !errors.Is(err, websocket.ErrReadLimit) || !errors.As(err, &detail) ||
		detail.Code != speecherr.CodeProtocol || detail.Retryable {
		t.Fatalf("expected non-retryable protocol read-limit error, got %v", err)
	}
}

func TestAliyunASROversizedStartResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer ws.Close()
		if _, _, err := ws.ReadMessage(); err != nil {
			t.Error(err)
			return
		}
		// The client may close the connection while this message is being written.
		_ = ws.WriteMessage(websocket.TextMessage, make([]byte, maxResponseMessageBytes+1))
	}))
	defer server.Close()
	c, err := New(Config{APIKey: "test", Endpoint: "ws" + strings.TrimPrefix(server.URL, "http") + "/api-ws/v1/inference"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := c.OpenStream(ctx, asr.Config{
		Format: audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 16000, Channels: 1},
	})
	if s != nil {
		s.Close()
		t.Fatal("oversized start response returned a stream")
	}
	assertReadLimitError(t, err)
}

func TestAliyunASROversizedResultResponse(t *testing.T) {
	endpoint := lifecycleEndpoint(t, func(ws *websocket.Conn, _ string) {
		_ = ws.WriteMessage(websocket.TextMessage, make([]byte, maxResponseMessageBytes+1))
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := openLifecycleSession(t, ctx, endpoint)
	_, first := s.Recv(ctx)
	assertReadLimitError(t, first)
	if _, err := s.Recv(context.Background()); err != first {
		t.Fatalf("terminal failure changed: %v, want %v", err, first)
	}
	if err := s.Send(ctx, []byte{0, 0}); !errors.Is(err, asr.ErrStreamClosed) {
		t.Fatalf("oversized response did not close stream: %v", err)
	}
}
