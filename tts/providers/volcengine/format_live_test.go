//go:build integration

package volcengine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/tts"
)

func TestVolcengineLiveEncodedFormats(t *testing.T) {
	key, voice := os.Getenv("VOLCENGINE_API_KEY"), os.Getenv("VOLCENGINE_TTS_VOICE")
	if key == "" || voice == "" {
		t.Fatal("VOLCENGINE_API_KEY and VOLCENGINE_TTS_VOICE are required")
	}
	c, err := New(Config{APIKey: key, ModelID: os.Getenv("VOLCENGINE_TTS_MODEL_ID"), LanguageCode: "zh"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	mp3 := audio.Format{Encoding: audio.EncodingMP3, SampleRate: 24000, Channels: 1}
	opus := audio.Format{Encoding: audio.EncodingOpus, SampleRate: 48000, Channels: 1}
	for _, tc := range []struct {
		name   string
		format audio.Format
		codec  string
	}{
		{"mp3_high_bitrate", mp3, "mp3"},
		{"opus_high_bitrate", opus, "opus"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			out, err := c.Synthesize(ctx, tts.Request{
				Text: "你好，欢迎使用语音合成。今天我们来讲一个故事。",
				Voice: voice, Format: tc.format,
				Options: tts.Options{Provider: Options{BitRate: highBitRate}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if out.Format != tc.format {
				t.Fatalf("format = %+v", out.Format)
			}
			verifyLiveEncodedBatch(t, ctx, out.Data, tc.codec, tc.format.SampleRate)
		})
	}
	t.Run("mp3_flush_batches", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		s, err := c.OpenDuplex(ctx, tts.DuplexRequest{Voice: voice, Format: mp3,
			Options: tts.Options{Provider: Options{BitRate: standardBitRate}}})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		receiver := s.(tts.EventReceiver)
		for i, text := range []string{"你好，欢迎来到这里。", "今天我们来讲一个新的故事。"} {
			if err := s.SendText(ctx, text); err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				err = s.(tts.Flusher).Flush(ctx)
			} else {
				err = s.CloseSend(ctx)
			}
			if err != nil {
				t.Fatal(err)
			}
			var data []byte
			for {
				e, err := receiver.RecvEvent(ctx)
				if errors.Is(err, io.EOF) && i == 1 {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if e.Type == tts.EventBatchCompleted {
					if i != 0 {
						t.Fatal("unexpected FLUSHED event after CloseSend")
					}
					break
				}
				if e.Type == tts.EventAudio {
					if e.Audio.Format != mp3 {
						t.Fatalf("format changed: %+v", e.Audio.Format)
					}
					data = append(data, e.Audio.Data...)
				}
			}
			verifyLiveEncodedBatch(t, ctx, data, "mp3", mp3.SampleRate)
			t.Logf("MP3 batch %d: %d bytes", i+1, len(data))
		}
		if _, err := receiver.RecvEvent(ctx); !errors.Is(err, io.EOF) {
			t.Fatalf("terminal EOF changed: %v", err)
		}
	})
}

func verifyLiveEncodedBatch(t *testing.T, ctx context.Context, data []byte, codec string, rate int) {
	t.Helper()
	if len(data) < 100 {
		t.Fatalf("insufficient encoded audio: %d bytes", len(data))
	}
	path := filepath.Join(t.TempDir(), "audio")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=codec_name,sample_rate,channels,bit_rate", "-of", "json", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe: %v: %s", err, raw)
	}
	var probe struct {
		Streams []struct {
			Codec    string `json:"codec_name"`
			Rate     string `json:"sample_rate"`
			Channels int    `json:"channels"`
			BitRate  string `json:"bit_rate"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil || len(probe.Streams) != 1 {
		t.Fatalf("invalid probe output: %s, %v", raw, err)
	}
	p := probe.Streams[0]
	if p.Codec != codec || p.Rate != strconv.Itoa(rate) || p.Channels != 1 {
		t.Fatalf("unexpected encoded audio: %+v", p)
	}
	if raw, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-xerror", "-i", path,
		"-f", "null", "-").CombinedOutput(); err != nil {
		t.Fatalf("decode: %v: %s", err, raw)
	}
	t.Logf("decoded %s: rate=%s channels=%d reported_bitrate=%s bytes=%d", p.Codec, p.Rate, p.Channels, p.BitRate, len(data))
}
