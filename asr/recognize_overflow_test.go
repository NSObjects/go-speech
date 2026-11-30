package asr

import (
	"context"
	"errors"
	"testing"
)

func TestRecognizeStreamRejectsOverflowingPCMFormat(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	for _, tc := range []struct {
		rate, channels int
	}{
		{16000, maxInt/2 + 1},
		{16000, maxInt},
		{maxInt, 1},
		{maxInt/2 + 1, 1},
	} {
		input := validBuffer(4)
		input.Format.SampleRate = tc.rate
		input.Format.Channels = tc.channels
		c := &fakeShortRecognizer{err: errors.New("must not open")}
		if _, err := RecognizeStream(context.Background(), c, input, Config{}); !errors.Is(err, ErrInvalidShortAudio) {
			t.Fatalf("rate=%d channels=%d: got %v", tc.rate, tc.channels, err)
		}
	}
}
