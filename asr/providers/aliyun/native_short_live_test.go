//go:build integration

package aliyun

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

// TestAliyunLiveNativeShortFormats exercises the public Recognize method
// with original container bytes, without decoding or remuxing in the SDK.
func TestAliyunLiveNativeShortFormats(t *testing.T) {
	if os.Getenv("DASHSCOPE_ASR_MODEL") != ModelFunASRRealtime {
		t.Skip("native short-audio probe is scoped to Fun-ASR")
	}
	dir := os.Getenv("ASR_TEST_NATIVE_DIR")
	opusPath := os.Getenv("ASR_TEST_OPUS_FILE")
	if dir == "" || opusPath == "" {
		t.Fatal("native audio fixtures are required")
	}
	c, err := New(Config{
		APIKey: os.Getenv("DASHSCOPE_API_KEY"), Endpoint: os.Getenv("DASHSCOPE_WS_ENDPOINT"),
		Model: ModelFunASRRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, tc := range []struct {
		encoding audio.Encoding
		path     string
		rate     int
	}{
		{audio.EncodingWAV, filepath.Join(dir, "speech.wav"), 16000},
		{audio.EncodingMP3, filepath.Join(dir, "speech.mp3"), 16000},
		{audio.EncodingAAC, filepath.Join(dir, "speech.aac"), 16000},
		{audio.EncodingOpus, opusPath, 48000},
		{audio.EncodingSpeex, filepath.Join(dir, "speech.spx"), 16000},
		{audio.EncodingAMR, filepath.Join(dir, "speech.amr"), 8000},
	} {
		t.Run(string(tc.encoding), func(t *testing.T) {
			raw, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			result, err := c.Recognize(ctx, audio.Buffer{
				Data: raw,
				Format: audio.Format{Encoding: tc.encoding, SampleRate: tc.rate, Channels: 1},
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
