package volcengine

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/speecherr"
	"github.com/gorilla/websocket"
)

func TestServerFrameFlags(t *testing.T) {
	for _, kind := range []byte{messageFullResponse, messageServerError} {
		for flags := byte(0); flags < 16; flags++ {
			payload := []byte("{}")
			extended := kind == messageServerError || flags&1 != 0
			pos := 4
			if extended {
				pos += 4
			}
			frame := make([]byte, pos+4+len(payload))
			frame[0], frame[1], frame[2] = 0x11, kind<<4|flags, 0x10
			if extended {
				binary.BigEndian.PutUint32(frame[4:8], 1)
			}
			binary.BigEndian.PutUint32(frame[pos:pos+4], uint32(len(payload)))
			copy(frame[pos+4:], payload)
			_, err := parseFrame(frame)
			want := flags <= 3 && (kind != messageServerError || flags == 0)
			if (err == nil) != want || (!want && !speecherr.IsCode(err, speecherr.CodeProtocol)) {
				t.Errorf("kind=%d flags=%d: %v", kind, flags, err)
			}
		}
	}
}

func TestOversizedWebSocketResponseIsProtocolFailure(t *testing.T) {
	endpoint := mockEndpoint(t, func(ws *websocket.Conn, _ *http.Request) {
		if _, _, err := ws.ReadMessage(); err != nil {
			t.Error(err)
			return
		}
		// The client rejects the oversized message as soon as it reads its
		// header; the server may therefore observe a closed connection.
		_ = ws.WriteMessage(websocket.BinaryMessage, make([]byte, maxWirePayload+129))
	})
	client, err := New(Config{APIKey: "test", Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := client.OpenStream(ctx, asr.Config{
		Format: audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 16000, Channels: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, first := s.Recv(ctx)
	var e *speecherr.Error
	if !errors.Is(first, websocket.ErrReadLimit) || !errors.As(first, &e) || e.Code != speecherr.CodeProtocol || e.Retryable {
		t.Fatalf("oversized response classification: %v", first)
	}
	if _, second := s.Recv(ctx); second != first {
		t.Fatalf("terminal error changed: %v vs %v", first, second)
	}
	if err := s.Send(ctx, []byte{0, 0}); !errors.Is(err, asr.ErrStreamClosed) {
		t.Fatalf("send after failure: %v", err)
	}
}
