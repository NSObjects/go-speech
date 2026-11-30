package aliyun

import (
	"reflect"
	"testing"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/speecherr"
)

func TestLanguageHintsModelLimits(t *testing.T) {
	for _, tc := range []struct {
		model string
		hints []string
		valid bool
	}{
		{ModelFunASRRealtime, []string{"zh"}, true},
		{ModelFunASRRealtime, []string{"zh", "en"}, false},
		{ModelFunASRRealtime, []string{}, false},
		{ModelQwenAudio31Streaming, []string{"zh", "en", "ja", "ko"}, true},
		{ModelQwenAudio31Message, []string{"zh", "en", "ja", "ko"}, true},
		{ModelQwenAudio31Message, []string{"zh", "en", "ja", "ko", "fr"}, false},
	} {
		t.Run(tc.model+"/"+string(rune('0'+len(tc.hints))), func(t *testing.T) {
			cfg := asr.Config{
				Format: audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 16000, Channels: 1},
				Options: asr.Options{Provider: Options{LanguageHints: tc.hints}},
			}
			p, err := (Config{Model: tc.model}).parameters(cfg, "pcm")
			if !tc.valid {
				if !speecherr.IsCode(err, speecherr.CodeInvalidArgument) {
					t.Fatalf("expected invalid argument, got %v", err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(p["language_hints"], tc.hints) {
				t.Fatalf("parameters = %v, error = %v", p, err)
			}
		})
	}
}
