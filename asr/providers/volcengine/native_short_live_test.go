//go:build integration

package volcengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
)

// TestVolcengineLiveNativeShortFormats sends original container bytes using
// the public Recognize API. It does not decode or transcode in the adapter.
func TestVolcengineLiveNativeShortFormats(t *testing.T) {
	dir := os.Getenv("VOLCENGINE_TEST_NATIVE_DIR")
	if dir == "" {
		t.Fatal("VOLCENGINE_TEST_NATIVE_DIR is required")
	}
	client, err := New(Config{
		APIKey:     os.Getenv("VOLCENGINE_API_KEY"),
		ResourceID: os.Getenv("VOLCENGINE_RESOURCE_ID"),
		Endpoint:   os.Getenv("VOLCENGINE_WS_ENDPOINT"),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		encoding audio.Encoding
		file     string
	}{
		{audio.EncodingWAV, "speech.wav"},
		{audio.EncodingMP3, "speech.mp3"},
	} {
		t.Run(string(tc.encoding), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
			defer cancel()
			result, err := client.Recognize(ctx, audio.Buffer{
				Data: raw,
				Format: audio.Format{Encoding: tc.encoding, SampleRate: 16000, Channels: 1},
			}, asr.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(result.Text) == "" {
				t.Fatal("native short audio returned no final transcript")
			}
			t.Logf("native short audio: encoding=%s bytes=%d characters=%d", tc.encoding, len(raw), len([]rune(result.Text)))
		})
	}
}
