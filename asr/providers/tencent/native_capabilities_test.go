package tencent

import (
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/capability"
)

func TestNativeCapabilitiesMatchLocalValidation(t *testing.T) {
	on := true
	silence, maxSpeak := 500*time.Millisecond, 5*time.Second
	one := 1
	for _, engine := range []string{"8k_zh", "8k_zh_finance", "8k_en", "8k_zh_large", "16k_zh", "16k_zh_en", "16k_en", "16k_en_large", "16k_ja", "16k_zh_en_2.0", "16k_zh_en_speaker_2.0", "Hy-ASR-3.0-preview"} {
		t.Run(engine, func(t *testing.T) {
			c, err := New(Config{AppID: "123", SecretID: "id", SecretKey: "key", EngineModel: engine})
			if err != nil {
				t.Fatal(err)
			}
			caps := c.Capabilities()
			format := audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: caps.Audio.SampleRates[0], Channels: 1}
			for _, tc := range []struct {
				key, field string
				opts       Options
			}{
				{"need_vad", "NeedVAD", Options{NeedVAD: &on}},
				{"vad_silence_time", "VADSilenceTime", Options{NeedVAD: &on, VADSilenceTime: &silence}},
				{"max_speak_time", "MaxSpeakTime", Options{MaxSpeakTime: &maxSpeak}},
				{"customization_id", "CustomizationID", Options{CustomizationID: "custom"}},
				{"replace_text_id", "ReplaceTextID", Options{ReplaceTextID: "replace"}},
				{"return_empty_results", "ReturnEmptyResults", Options{ReturnEmptyResults: &on}},
				{"domain", "Domain", Options{Domain: &one}},
				{"sentence_strategy", "SentenceStrategy", Options{SentenceStrategy: &one}},
			} {
				f, ok := caps.Features[tc.key]
				err := c.ValidateConfig(asr.Config{Format: format, Options: asr.Options{Provider: tc.opts}})
				if !ok || f.Status != capability.FromBool(err == nil) || len(f.Parameters) != 1 ||
					f.Parameters[0].Field != "Options.Provider."+tc.field {
					t.Errorf("%s: capability=%+v validation=%v", tc.key, f, err)
				}
			}
			delete(caps.Features, "need_vad")
			if !c.Capabilities().Features.Supports("need_vad") {
				t.Fatal("capability snapshots share state")
			}
		})
	}
}
