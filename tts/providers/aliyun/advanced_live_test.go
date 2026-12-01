//go:build integration

package aliyun

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/tts"
)

func TestAliyunLiveAdvanced(t *testing.T) {
	key, endpoint := os.Getenv("DASHSCOPE_API_KEY"), os.Getenv("DASHSCOPE_WS_ENDPOINT")
	if key == "" || endpoint == "" {
		t.Fatal("DASHSCOPE_API_KEY and DASHSCOPE_WS_ENDPOINT are required")
	}
	// The documented longanyang system voice on v3-flash supports SSML
	// and timestamps. Do not assume the application's configured voice does.
	c, err := New(Config{APIKey: key, Endpoint: endpoint, Model: "cosyvoice-v3-flash"})
	if err != nil {
		t.Fatal(err)
	}
	const voice = "longanyang"
	format := audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 22050, Channels: 1}
	t.Run("controls_and_alignment", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		on, speed, pitch, volume := true, 1.1, 1.05, 55
		r, err := tts.SynthesizeDetailed(ctx, c, tts.Request{
			Text: "今天我们来讲一个故事。", Voice: voice, Format: format,
			Options: tts.Options{Speed: &speed, Provider: Options{
				Pitch: &pitch, Volume: &volume, WordTimestampEnabled: &on,
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.Audio.Format != format {
			t.Fatalf("audio format = %+v", r.Audio.Format)
		}
		verifyAdvancedPCM(t, r.Audio.Data)
		n := 0
		for _, a := range r.Alignments {
			for _, w := range a.Words {
				if w.Text == "" || w.StartTime < 0 || w.EndTime < w.StartTime {
					t.Fatalf("invalid alignment: %+v", w)
				}
				if w.EndTime > w.StartTime {
					n++
				}
			}
		}
		if n == 0 {
			t.Fatal("subtitle requested but no positive-duration word timing returned")
		}
		t.Logf("provider returned %d timed words and %d PCM bytes", n, len(r.Audio.Data))
	})
	t.Run("ssml", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		r, err := c.Synthesize(ctx, tts.Request{
			Text: "<speak>你好。<break time=\"200ms\"/>今天见到你很高兴。</speak>",
			Voice: voice, Format: format, TextFormat: tts.TextSSML,
		})
		if err != nil {
			t.Fatal(err)
		}
		verifyAdvancedPCM(t, r.Data)
	})
	// Use the documented system voice and fixed instruction syntax, not an
	// application-specific clone or an arbitrary free-form instruction.
	on, seed := true, 42
	for _, tc := range []struct {
		name, text string
		textFormat tts.TextFormat
		options    tts.Options
	}{
		{"instruction", "太好了，我们终于成功了！", tts.TextPlain, tts.Options{Instruction: "你说话的情感是happy。"}},
		{"markdown", "**今天的计划**：先学习，再休息。", tts.TextPlain, tts.Options{Provider: Options{EnableMarkdownFilter: &on}}},
		{"seed", "今天我们来讲一个故事。", tts.TextPlain, tts.Options{Provider: Options{Seed: &seed}}},
		{"ssml_segments", `<speak rate="0.8" volume="40">请安静地听。<break time="200ms"/></speak><speak rate="1.3" volume="65">现在开始行动。</speak>`, tts.TextSSML, tts.Options{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			r, err := c.Synthesize(ctx, tts.Request{
				Text: tc.text, Voice: voice, Format: format,
				TextFormat: tc.textFormat, Options: tc.options,
			})
			if err != nil {
				t.Fatal(err)
			}
			if r.Format != format {
				t.Fatalf("audio format = %+v", r.Format)
			}
			verifyAdvancedPCM(t, r.Data)
			// Acceptance and non-silent audio only; this is not an acoustic
			// assertion about emotion, markdown interpretation or speed.
			t.Logf("advanced control accepted: %s, PCM bytes=%d", tc.name, len(r.Data))
		})
	}
	t.Run("aigc_mp3", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		on := true
		mp3 := audio.Format{Encoding: audio.EncodingMP3, SampleRate: 22050, Channels: 1}
		r, err := c.Synthesize(ctx, tts.Request{
			Text: "这是一段语音合成测试。", Voice: voice, Format: mp3,
			Options: tts.Options{Provider: Options{EnableAIGCTag: &on,
				AIGCPropagator: "go-speech-ci", AIGCPropagateID: "cosyvoice-test"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.Format != mp3 || len(r.Data) < 1024 {
			t.Fatal("invalid tagged MP3 output")
		}
		path := filepath.Join(t.TempDir(), "tagged.mp3")
		if err := os.WriteFile(path, r.Data, 0600); err != nil {
			t.Fatal(err)
		}
		info, err := exec.CommandContext(ctx, "ffprobe", "-v", "error",
			"-select_streams", "a:0", "-show_entries", "stream=codec_name,sample_rate,channels",
			"-of", "default=noprint_wrappers=1", path).CombinedOutput()
		if err != nil {
			t.Fatalf("ffprobe: %v (%s)", err, info)
		}
		for _, want := range []string{"codec_name=mp3", "sample_rate=22050", "channels=1"} {
			if !strings.Contains(string(info), want) {
				t.Fatalf("tagged audio format mismatch: %s", info)
			}
		}
		// A successful request and valid audio do not prove the hidden
		// watermark's presence or authenticity.
		t.Logf("AIGC request accepted: MP3 bytes=%d", len(r.Data))
	})
	t.Run("latex_text", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		r, err := c.Synthesize(ctx, tts.Request{
			Text: "请朗读公式：$x^2+2x+1=0$。", Voice: voice, Format: format,
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.Format != format {
			t.Fatalf("audio format = %+v", r.Format)
		}
		verifyAdvancedPCM(t, r.Data)
		t.Logf("LaTeX-containing text accepted: PCM bytes=%d", len(r.Data))
	})
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		s, err := c.OpenDuplex(ctx, tts.DuplexRequest{Voice: voice, Format: format})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := s.SendText(ctx, "这是第一句话，接下来我们还有很多故事要讲。"); err != nil {
			t.Fatal(err)
		}
		// Cancel an actual active synthesis, not just an empty task.
		if chunk, err := s.Recv(ctx); err != nil || len(chunk.Data) == 0 {
			t.Fatalf("initial audio: %v", err)
		}
		if err := s.(tts.Canceler).Cancel(ctx); err != nil {
			t.Fatal(err)
		}
		for {
			_, err := s.Recv(ctx)
			if errors.Is(err, tts.ErrSynthesisCanceled) {
				break
			}
			if err != nil {
				t.Fatalf("cancel confirmation: %v", err)
			}
		}
		if _, err := s.Recv(ctx); !errors.Is(err, tts.ErrSynthesisCanceled) {
			t.Fatalf("cancellation not stable: %v", err)
		}
	})
}

func verifyAdvancedPCM(t *testing.T, data []byte) {
	t.Helper()
	if len(data) < 1024 || len(data)%2 != 0 {
		t.Fatalf("invalid PCM length: %d", len(data))
	}
	for _, b := range data {
		if b != 0 {
			return
		}
	}
	t.Fatal("PCM is entirely zero")
}
