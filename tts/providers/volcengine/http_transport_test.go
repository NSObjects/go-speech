package volcengine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/speecherr"
	"github.com/NSObjects/go-speech/tts"
)

func TestHTTPTransportTruncation(t *testing.T) {
	c := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readyJSON + "\n" + audioJSON + "\n"
		w.Header().Set("Content-Length", fmt.Sprint(len(body)+100))
		_, _ = io.WriteString(w, body)
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := c.SynthesizeStream(ctx, tts.Request{Text: "hello", Voice: fixtureVoice})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Recv(ctx); err != nil {
		t.Fatal(err)
	}
	_, first := s.Recv(ctx)
	if !speecherr.IsCode(first, speecherr.CodeUnavailable) || !errors.Is(first, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated HTTP body: %v", first)
	}
	if _, err := s.Recv(ctx); err != first {
		t.Fatalf("terminal error changed: %v", err)
	}
}

func TestHTTPJSONLReadLimit(t *testing.T) {
	c := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, readyJSON+"\n")
		_, _ = io.WriteString(w, strings.Repeat("x", maxEventBytes+1)+"\n")
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := c.SynthesizeStream(ctx, tts.Request{Text: "hello", Voice: fixtureVoice})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Recv(ctx); !speecherr.IsCode(err, speecherr.CodeProtocol) {
		t.Fatalf("oversized JSONL record: %v", err)
	}
}

func TestHTTPStartupTimeoutClassification(t *testing.T) {
	release := make(chan struct{})
	c := fixtureClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Consume the request before waiting: a server may not observe peer
		// disconnect while an unread request body remains buffered.
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}))
	defer close(release)
	c.cfg.StartTimeout = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := c.SynthesizeStream(ctx, tts.Request{Text: "hello", Voice: fixtureVoice})
	if !speecherr.IsCode(err, speecherr.CodeTimeout) || !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatalf("startup timeout: %v", err)
	}
}
