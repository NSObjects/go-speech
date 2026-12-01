package aliyun

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/tts"
	"github.com/gorilla/websocket"
)

// Exercise both terminal orderings directly, without relying on scheduler
// timing to place Close between a socket read and completion.
func TestCosyVoiceTerminalOrdering(t *testing.T) {
	for _, tc := range []struct {
		name string
		first error
	}{
		{"close-first", tts.ErrStreamClosed},
		{"completion-first", io.EOF},
		{"cancel-first", tts.ErrSynthesisCanceled},
		{"failure-first", errors.New("original failure")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := mockTTS(t, func(ws *websocket.Conn, _ *http.Request) {
				if _, err := mockReady(ws); err != nil {
					return
				}
				_, _, _ = ws.ReadMessage()
			})
			client, err := New(Config{APIKey: "k", Endpoint: endpoint})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			stream, err := client.SynthesizeStream(ctx, testRequest())
			if err != nil {
				t.Fatal(err)
			}
			s := stream.(*Stream)
			defer s.Close()
			switch tc.name {
			case "close-first":
				_ = s.Close()
			case "completion-first", "cancel-first":
				s.readMu.Lock()
				got := s.complete(ctx, tc.first)
				s.readMu.Unlock()
				if got != tc.first {
					t.Fatalf("initial completion = %v", got)
				}
			default:
				_ = s.fail(tc.first)
			}
			s.readMu.Lock()
			got := s.complete(ctx, io.EOF)
			s.readMu.Unlock()
			if got != tc.first {
				t.Fatalf("late completion = %v, want %v", got, tc.first)
			}
			_ = s.Close()
			_ = s.fail(context.Canceled)
			for range 2 {
				if _, err := s.Recv(context.Background()); err != tc.first {
					t.Fatalf("terminal result = %v, want %v", err, tc.first)
				}
			}
		})
	}
}
