package tencent

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/speecherr"
	"github.com/gorilla/websocket"
)

func TestTencentOversizedResponseIsProtocolError(t *testing.T) {
	for _, phase := range []string{"handshake", "recv"} {
		t.Run(phase, func(t *testing.T) {
			client := testClient(t, func(ws *websocket.Conn, req *http.Request) {
				if phase == "recv" {
					if err := sendResponse(ws, req.URL.Query().Get("voice_id"), 0, 0, nil); err != nil {
						return
					}
					if _, _, err := ws.ReadMessage(); err != nil {
						return
					}
				}
				// The actual connection has a 1 MiB read limit.
				_ = ws.WriteMessage(websocket.TextMessage, bytes.Repeat([]byte("x"), (1<<20)+1))
			})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			stream, err := client.OpenStream(ctx, pcmConfig())
			if phase == "handshake" {
				if stream != nil {
					_ = stream.Close()
					t.Fatal("oversized handshake accepted")
				}
				assertTencentReadLimitError(t, err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			if err := stream.Send(ctx, []byte{1, 0}); err != nil {
				t.Fatal(err)
			}
			_, first := stream.Recv(ctx)
			assertTencentReadLimitError(t, first)
			_, second := stream.Recv(ctx)
			if second != first {
				t.Fatalf("terminal error changed: %v -> %v", first, second)
			}
		})
	}
}

func assertTencentReadLimitError(t *testing.T, err error) {
	t.Helper()
	var se *speecherr.Error
	if !errors.As(err, &se) || se.Code != speecherr.CodeProtocol || se.Retryable ||
		!errors.Is(err, websocket.ErrReadLimit) {
		t.Fatalf("expected nonretryable protocol error preserving read limit cause, got %v", err)
	}
}
