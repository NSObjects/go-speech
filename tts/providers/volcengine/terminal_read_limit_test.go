package volcengine

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/speecherr"
	"github.com/NSObjects/go-speech/tts"
	"github.com/gorilla/websocket"
)

func TestStreamTerminalOrdering(t *testing.T) {
	for _, first := range []error{tts.ErrStreamClosed, io.EOF, errors.New("original failure")} {
		t.Run(first.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			releases := 0
			s := newStream(ctx, audio.Format{}, nil, func() { releases++ })
			if first == tts.ErrStreamClosed {
				_ = s.Close()
			} else {
				_ = s.terminate(first)
			}
			if got := s.terminate(io.EOF); got != first {
				t.Fatalf("late completion = %v, want %v", got, first)
			}
			_ = s.Close()
			if got := s.terminate(context.Canceled); got != first {
				t.Fatalf("late cancellation = %v, want %v", got, first)
			}
			for range 2 {
				if _, err := s.Recv(context.Background()); err != first {
					t.Fatalf("Recv = %v, want %v", err, first)
				}
			}
			if releases != 1 {
				t.Fatalf("released %d times", releases)
			}
		})
	}
}

func TestDuplexReadLimitIsProtocolFailure(t *testing.T) {
	for _, startup := range []bool{true, false} {
		name := "active"
		if startup {
			name = "startup"
		}
		t.Run(name, func(t *testing.T) {
			c := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				u := websocket.Upgrader{}
				ws, err := u.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.Close()
				var init clientEvent
				if err := ws.ReadJSON(&init); err != nil {
					t.Error(err)
					return
				}
				if !startup {
					if err := ws.WriteJSON(event{Event: "ready", SessionID: init.SessionID}); err != nil {
						t.Error(err)
						return
					}
				}
				_ = ws.WriteMessage(websocket.TextMessage, []byte(strings.Repeat("x", maxEventBytes+1)))
			}))
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			s, err := c.OpenDuplex(ctx, tts.DuplexRequest{Voice: fixtureVoice})
			if !startup {
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				_, err = s.Recv(ctx)
			}
			var classified *speecherr.Error
			if !errors.As(err, &classified) || classified.Code != speecherr.CodeProtocol ||
				classified.Retryable || !errors.Is(err, websocket.ErrReadLimit) {
				t.Fatalf("read limit classification = %v", err)
			}
			if !startup {
				if _, again := s.Recv(context.Background()); again != err {
					t.Fatalf("terminal error changed: %v", again)
				}
			}
		})
	}
}
