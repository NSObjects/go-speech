package tts

import (
	"context"
	"errors"
	"testing"

	"github.com/NSObjects/go-speech/audio"
)

type nilRegistryClient struct{}

func (*nilRegistryClient) Synthesize(context.Context, Request) (audio.Buffer, error) {
	panic("unexpected call")
}

func (*nilRegistryClient) SynthesizeStream(context.Context, Request) (Stream, error) {
	panic("unexpected call")
}

func TestRegistryRejectsTypedNilCapabilities(t *testing.T) {
	var missing *nilRegistryClient
	valid := &nilRegistryClient{}
	r := NewRegistry()
	for _, p := range []Provider{
		{Batch: missing},
		{Stream: missing},
		{Batch: missing, Stream: missing},
		{Batch: valid, Stream: missing},
		{Batch: missing, Stream: valid},
	} {
		if err := r.Register("test", p); !errors.Is(err, ErrInvalidProvider) {
			t.Fatalf("typed nil accepted: %v", err)
		}
	}
	if len(r.Names()) != 0 {
		t.Fatal("invalid providers registered")
	}
	if err := r.Register("batch", Provider{Batch: valid}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("stream", Provider{Stream: valid}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("both", Provider{Batch: valid, Stream: valid}); err != nil {
		t.Fatal(err)
	}
}
