package volcengine

import (
	"testing"

	"github.com/NSObjects/go-speech/capability"
	"github.com/NSObjects/go-speech/tts"
)

func TestSeed3DocumentedExpressionCapabilities(t *testing.T) {
	for _, model := range []string{defaultModel, "future-model"} {
		c, err := New(Config{APIKey: fixtureKey, ModelID: model})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		want := capability.Unknown
		if model == defaultModel {
			want = capability.Supported
		}
		f := c.Capabilities().Features
		for _, key := range []string{tts.FeatureEmotion, tts.FeatureInstruction, tts.FeatureAlignment, tts.FeatureSimilarityBoost, tts.FeatureDialectBoost} {
			if got := f.Get(key).Status; got != want {
				t.Fatalf("%s %s: got %v, want %v", model, key, got, want)
			}
		}
	}
}
