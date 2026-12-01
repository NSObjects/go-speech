//go:build integration

package volcengine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/tts"
)

func TestVolcengineLiveNativeControls(t *testing.T) {
	key, voice := os.Getenv("VOLCENGINE_API_KEY"), os.Getenv("VOLCENGINE_TTS_VOICE")
	if key == "" || voice == "" {
		t.Fatal("VOLCENGINE_API_KEY and VOLCENGINE_TTS_VOICE are required")
	}
	c, err := New(Config{APIKey: key, ModelID: os.Getenv("VOLCENGINE_TTS_MODEL_ID"), LanguageCode: "zh"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	pcm := audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 24000, Channels: 1}
	on, off, silence := true, false, 500.0
	for _, tc := range []struct {
		name, text string
		options    Options
	}{
		{"pronunciation", "北京，今天是个好日子。", Options{PronunciationTone: []string{"北京/(bei3)(jing1)"}}},
		{"normalization", "今天是12月1日。", Options{TextNormalization: &off}},
		{"markdown", "**你好**，今天见到你很高兴。", Options{EnableMarkdownFilter: &on}},
		{"silence", "你好。", Options{SilenceDurationMS: &silence}},
		{"audible_watermark", "你好，欢迎使用语音合成。", Options{Watermark: &Watermark{AIGCWatermark: &on}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			out, err := c.Synthesize(ctx, tts.Request{
				Text: tc.text, Voice: voice, Format: pcm,
				Options: tts.Options{Provider: tc.options},
			})
			if err != nil {
				t.Fatal(err)
			}
			if out.Format != pcm {
				t.Fatalf("audio format = %+v", out.Format)
			}
			verifyAdvancedPCM(t, out.Data)
			// Acceptance alone does not establish the perceptual effect.
			t.Logf("native control %s accepted: PCM bytes=%d", tc.name, len(out.Data))
		})
	}
	t.Run("embedded_watermark", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		mp3 := audio.Format{Encoding: audio.EncodingMP3, SampleRate: 24000, Channels: 1}
		out, err := c.Synthesize(ctx, tts.Request{
			Text: "这是一段合成语音。", Voice: voice, Format: mp3,
			Options: tts.Options{Provider: Options{Watermark: &Watermark{
				AIGCMetadata: &AIGCMetadata{Enable: &on, ContentProducer: "go-speech-ci", ProduceID: "fixture"},
			}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Format != mp3 {
			t.Fatalf("audio format = %+v", out.Format)
		}
		verifyLiveEncodedBatch(t, ctx, out.Data, "mp3", 24000)
		// Decodable output is not proof of embedded watermark authenticity.
	})
	t.Run("serial_context", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			t.Fatal(err)
		}
		session := hex.EncodeToString(id[:])
		opts := tts.Options{Provider: Options{SessionID: session}}
		out, err := c.Synthesize(ctx, tts.Request{
			Text: "我们来讲一个故事。", Voice: voice, Format: pcm, Options: opts,
		})
		if err != nil {
			t.Fatal(err)
		}
		verifyAdvancedPCM(t, out.Data)
		s, err := c.OpenDuplex(ctx, tts.DuplexRequest{Voice: voice, Format: pcm, Options: opts})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := s.SendText(ctx, "故事从这里开始。"); err != nil {
			t.Fatal(err)
		}
		if err := s.CloseSend(ctx); err != nil {
			t.Fatal(err)
		}
		var data []byte
		for {
			chunk, err := s.Recv(ctx)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, chunk.Data...)
		}
		verifyAdvancedPCM(t, data)
		t.Logf("serial HTTP and WS requests accepted with same session ID: %d / %d bytes", len(out.Data), len(data))
	})
}
