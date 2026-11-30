package tencent

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/gorilla/websocket"
)

func TestTencentSpeakerFinalUpdateWire(t *testing.T) {
	for _, mode := range []string{"stream", "batch", "plain"} {
		t.Run(mode, func(t *testing.T) {
			c := testClient(t, func(ws *websocket.Conn, req *http.Request) {
				id := req.URL.Query().Get("voice_id")
				if err := sendResponse(ws, id, 0, 0, nil); err != nil {
					return
				}
				for {
					typ, _, err := ws.ReadMessage()
					if err != nil {
						return
					}
					if typ == websocket.TextMessage {
						break
					}
				}
				send := func(final int, entries []map[string]any) {
					t.Helper()
					if err := ws.WriteJSON(map[string]any{
						"code": 0, "voice_id": id, "final": final,
						"sentences": map[string]any{"sentence_list": entries},
					}); err != nil {
						t.Error(err)
					}
				}
				send(0, []map[string]any{
					{"sentence_id": 0, "sentence_type": 1, "sentence": "hello", "speaker_id": -1, "start_time": 0, "end_time": 500},
				})
				send(1, []map[string]any{
					{"sentence_id": 0, "sentence_type": 1, "sentence": "hello", "speaker_id": 1},
					{"sentence_id": 0, "sentence_type": 1, "sentence": "hello", "speaker_id": 1},
					{"sentence_id": 0, "sentence_type": 1, "sentence": "hello", "speaker_id": -1},
					{"sentence_id": 0, "sentence_type": 1, "sentence": "hello"},
					{"sentence_id": 0, "sentence_type": 1, "sentence": "revised", "speaker_id": 2},
					{"sentence_id": 1, "sentence_type": 1, "sentence": "hello", "speaker_id": 2},
				})
			})
			c.cfg.EngineModel = "16k_zh_en_speaker_2.0"
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cfg := pcmConfig()
			cfg.Options.UtteranceDetails = mode != "plain"
			if mode == "batch" {
				result, err := c.Recognize(ctx, audio.Buffer{Data: []byte{1, 0}, Format: cfg.Format}, cfg)
				if err != nil {
					t.Fatal(err)
				}
				if result.Text != "hellohello" || len(result.Utterances) != 2 ||
					result.Utterances[0].SpeakerID == nil || *result.Utterances[0].SpeakerID != 1 ||
					result.Utterances[0].EndTime == nil || *result.Utterances[0].EndTime != 500*time.Millisecond {
					t.Fatalf("batch update = %+v", result)
				}
				return
			}
			stream, err := c.OpenStream(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			if err := stream.Send(ctx, []byte{1, 0}); err != nil {
				t.Fatal(err)
			}
			if err := stream.CloseSend(ctx); err != nil {
				t.Fatal(err)
			}
			first, err := stream.Recv(ctx)
			if err != nil || first.Type != asr.EventFinal || first.Text != "hello" ||
				first.SpeakerID == nil || *first.SpeakerID != -1 {
				t.Fatalf("first = %+v, %v", first, err)
			}
			*first.SpeakerID = 1 // must not suppress the real update
			if mode == "stream" {
				update, err := stream.Recv(ctx)
				if err != nil || update.Type != asr.EventUtteranceUpdate || update.Text != "" ||
					update.Utterance == nil || update.Utterance.ID != "0" || !update.Utterance.Definite ||
					update.Utterance.Text != "hello" || update.SpeakerID == nil || *update.SpeakerID != 1 ||
					update.Utterance.EndTime == nil || *update.Utterance.EndTime != 500*time.Millisecond {
					t.Fatalf("update = %+v, %v", update, err)
				}
			}
			last, err := stream.Recv(ctx)
			if err != nil || last.Type != asr.EventFinal || last.Text != "hello" ||
				last.SpeakerID == nil || *last.SpeakerID != 2 {
				t.Fatalf("last = %+v, %v", last, err)
			}
			if _, err := stream.Recv(ctx); !errors.Is(err, io.EOF) {
				t.Fatalf("EOF = %v", err)
			}
			s := stream.(*Stream)
			s.readMu.Lock()
			defer s.readMu.Unlock()
			if s.finalSpeakers != nil {
				t.Fatal("speaker history retained after completion")
			}
		})
	}
}
