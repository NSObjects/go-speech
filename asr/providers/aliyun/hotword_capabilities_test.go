package aliyun

import (
	"slices"
	"testing"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/capability"
)

func TestHotwordCapabilitiesMatchValidator(t *testing.T) {
	for _, tc := range []struct {
		model   string
		rate    int
		instant bool
	}{
		{ModelQwenAudio31Streaming, 16000, true},
		{ModelQwenAudio31Message, 16000, true},
		{ModelFunASRRealtime, 16000, false},
		{ModelParaformerRealtime, 16000, false},
		{ModelParaformerRealtime8K, 8000, false},
	} {
		t.Run(tc.model, func(t *testing.T) {
			c, err := New(Config{APIKey: "test", Model: tc.model})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			feature := c.Capabilities().Features.Get(asr.FeatureHotwords)
			if feature.Status != capability.Supported {
				t.Fatalf("hotwords status = %s", feature.Status)
			}
			var fields []string
			for _, p := range feature.Parameters {
				fields = append(fields, p.Field)
			}
			id := "vocabulary-test"
			for _, p := range []struct {
				field   string
				options Options
				hints   []string
				want    bool
			}{
				{"Options.Provider.VocabularyID", Options{VocabularyID: &id}, nil, true},
				{"Options.Provider.Vocabulary", Options{Vocabulary: map[string]int{"Eino": 3}}, nil, tc.instant},
				{"Hints", Options{}, []string{"Eino"}, tc.instant},
			} {
				cfg := asr.Config{
					Format: audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: tc.rate, Channels: 1},
					Hints:  p.hints,
					Options: asr.Options{Provider: p.options},
				}
				if slices.Contains(fields, p.field) != p.want {
					t.Errorf("%s advertised incorrectly: %v", p.field, fields)
				}
				if err := c.ValidateConfig(cfg); (err == nil) != p.want {
					t.Errorf("%s validator mismatch: %v", p.field, err)
				}
			}
			feature.Parameters[0].Field = "changed"
			if c.Capabilities().Features.Get(asr.FeatureHotwords).Parameters[0].Field != "Options.Provider.VocabularyID" {
				t.Fatal("capability snapshots share mutable parameters")
			}
		})
	}
}
