package aliyun

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/gorilla/websocket"
)

func TestAliyunEmptyFinalPreserved(t *testing.T) {
	for _, tc := range []struct {
		name    string
		details bool
	}{
		{"text-only", false},
		{"details", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := lifecycleEndpoint(t, func(ws *websocket.Conn, id string) {
				send := func(sentence map[string]any) {
					if err := ws.WriteJSON(map[string]any{
						"header": map[string]any{"event": "result-generated", "task_id": id},
						"payload": map[string]any{"output": map[string]any{"sentence": sentence}},
					}); err != nil {
						t.Error(err)
					}
				}
				send(map[string]any{"heartbeat": true})
				send(map[string]any{"sentence_end": true, "text": "", "sentence_id": 0, "begin_time": 10, "end_time": 250})
				send(map[string]any{"sentence_end": true, "text": "hello", "sentence_id": 1})
				if _, _, err := ws.ReadMessage(); err != nil {
					t.Error(err)
					return
				}
				if _, _, err := ws.ReadMessage(); err != nil {
					t.Error(err)
					return
				}
				if err := ws.WriteJSON(map[string]any{"header": map[string]any{"event": "task-finished", "task_id": id}}); err != nil {
					t.Error(err)
				}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			c, err := New(Config{APIKey: "test", Endpoint: endpoint})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			s, err := c.OpenStream(ctx, asr.Config{
				Format: audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 16000, Channels: 1},
				Options: asr.Options{UtteranceDetails: tc.details},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.Send(ctx, []byte{0, 0}); err != nil {
				t.Fatal(err)
			}
			if err := s.CloseSend(ctx); err != nil {
				t.Fatal(err)
			}
			e, err := s.Recv(ctx)
			if err != nil || e.Type != asr.EventFinal || e.Text != "" {
				t.Fatalf("empty final lost: %+v, %v", e, err)
			}
			if tc.details {
				u := e.Utterance
				if u == nil || !u.Definite || u.EndTime == nil || *u.EndTime != 250*time.Millisecond {
					t.Fatalf("missing final metadata: %+v", u)
				}
				d, ok := u.Provider.(UtteranceDetails)
				if !ok || d.SentenceID == nil || *d.SentenceID != 0 {
					t.Fatalf("missing native sentence ID: %+v", d)
				}
			} else if e.Utterance != nil {
				t.Fatal("details returned without opt-in")
			}
			e, err = s.Recv(ctx)
			if err != nil || e.Type != asr.EventFinal || e.Text != "hello" {
				t.Fatalf("following final = %+v, %v", e, err)
			}
			if _, err := s.Recv(ctx); !errors.Is(err, io.EOF) {
				t.Fatalf("completion = %v", err)
			}
		})
	}
}
