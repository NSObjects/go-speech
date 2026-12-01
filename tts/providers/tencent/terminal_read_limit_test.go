package tencent

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/speecherr"
	"github.com/NSObjects/go-speech/tts"
	"github.com/gorilla/websocket"
)

func TestTTSRejectsZeroAppID(t *testing.T) {
	for _, id := range []string{"0", "000"} {
		if _, err := New(Config{AppID: id, SecretID: "id", SecretKey: "key"}); !speecherr.IsCode(err, speecherr.CodeInvalidArgument) {
			t.Fatalf("AppID %q: %v", id, err)
		}
	}
}

func TestTTSTerminalOrdering(t *testing.T) {
	for _, first := range []error{tts.ErrStreamClosed, io.EOF, errors.New("original failure")} {
		t.Run(first.Error(), func(t *testing.T) {
			endpoint := mockServer(t, func(ws *websocket.Conn, r *http.Request) {
				_ = sendControl(ws, r.URL.Query().Get("SessionId"), 0, 1, 0)
				_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
				_, _, _ = ws.ReadMessage()
			})
			c, err := New(Config{AppID: "1", SecretID: "id", SecretKey: "key", Endpoint: endpoint})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5 * time.Second)
			defer cancel()
			raw, err := c.OpenDuplex(ctx, tts.DuplexRequest{Voice: "101001"})
			if err != nil {
				t.Fatal(err)
			}
			s := raw.(*Stream)
			defer s.Close()
			if first == tts.ErrStreamClosed {
				_ = s.Close()
			} else {
				_ = s.fail(first)
			}
			if got := s.fail(io.EOF); got != first {
				t.Fatalf("late completion = %v, want %v", got, first)
			}
			_ = s.Close()
			if got := s.fail(context.Canceled); got != first {
				t.Fatalf("late cancellation = %v, want %v", got, first)
			}
			for range 2 {
				if _, err := s.Recv(context.Background()); err != first {
					t.Fatalf("Recv = %v, want %v", err, first)
				}
			}
		})
	}
}

func TestTTSReadLimitClassification(t *testing.T) {
	for _, tc := range []struct {
		name    string
		startup bool
		typ     int
	}{
		{"startup_text", true, websocket.TextMessage},
		{"active_text", false, websocket.TextMessage},
		{"active_binary", false, websocket.BinaryMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := mockServer(t, func(ws *websocket.Conn, r *http.Request) {
				_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
				if !tc.startup {
					if err := sendControl(ws, r.URL.Query().Get("SessionId"), 0, 1, 0); err != nil {
						t.Error(err)
						return
					}
				}
				_ = ws.WriteMessage(tc.typ, []byte(strings.Repeat("x", (8<<20)+1)))
			})
			c, err := New(Config{AppID: "1", SecretID: "id", SecretKey: "key", Endpoint: endpoint})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5 * time.Second)
			defer cancel()
			s, err := c.OpenDuplex(ctx, tts.DuplexRequest{Voice: "101001"})
			if !tc.startup {
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				_, err = s.Recv(ctx)
			}
			var detail *speecherr.Error
			if !errors.As(err, &detail) || detail.Code != speecherr.CodeProtocol || detail.Retryable ||
				!errors.Is(err, websocket.ErrReadLimit) {
				t.Fatalf("read limit: %v", err)
			}
			if !tc.startup {
				if _, again := s.Recv(context.Background()); again != err {
					t.Fatalf("terminal changed: %v", again)
				}
			}
		})
	}
}
