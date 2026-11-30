package aliyun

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

func TestCosyVoiceReadLimitClassification(t *testing.T) {
	for _, phase := range []string{"handshake", "audio", "event"} {
		t.Run(phase, func(t *testing.T) {
			endpoint := mockTTS(t, func(ws *websocket.Conn, _ *http.Request) {
				run, err := readTTSCommand(ws, "run-task", "")
				if err != nil {
					t.Error(err)
					return
				}
				id := run["__task_id"].(string)
				kind := websocket.TextMessage
				if phase != "handshake" {
					if err := sendTTSControl(ws, "task-started", id, ""); err != nil {
						t.Error(err)
						return
					}
					if _, err := readTTSCommand(ws, "continue-task", id); err != nil {
						t.Error(err)
						return
					}
					if _, err := readTTSCommand(ws, "finish-task", id); err != nil {
						t.Error(err)
						return
					}
					if phase == "audio" {
						kind = websocket.BinaryMessage
					}
				}
				// The peer may close while this oversized message is being written.
				_ = ws.WriteMessage(kind, bytes.Repeat([]byte{'x'}, (8<<20)+1))
			})
			c, err := New(Config{APIKey: "k", Endpoint: endpoint})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			stream, err := c.SynthesizeStream(ctx, testRequest())
			if phase == "handshake" {
				if stream != nil {
					_ = stream.Close()
					t.Fatal("oversized handshake accepted")
				}
				assertCosyVoiceReadLimit(t, err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			_, first := stream.Recv(ctx)
			assertCosyVoiceReadLimit(t, first)
			_, second := stream.Recv(ctx)
			if second != first {
				t.Fatalf("terminal error changed: %v -> %v", first, second)
			}
		})
	}
}

func assertCosyVoiceReadLimit(t *testing.T, err error) {
	t.Helper()
	var detail *speecherr.Error
	if !errors.As(err, &detail) || detail.Code != speecherr.CodeProtocol ||
		detail.Retryable || !errors.Is(err, websocket.ErrReadLimit) {
		t.Fatalf("expected nonretryable protocol error retaining read limit cause: %v", err)
	}
}
