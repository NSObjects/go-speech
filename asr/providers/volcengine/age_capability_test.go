package volcengine

import (
	"testing"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/audio"
	"github.com/NSObjects/go-speech/capability"
)

func TestAgeDetectionCapability(t *testing.T) {
	c, err := New(Config{APIKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := c.Capabilities()
	f, ok := snapshot.Features[asr.FeatureAgeDetection]
	if !ok || f.Status != capability.Supported || len(f.Parameters) != 1 ||
		f.Parameters[0].Field != "Options.Provider.EnableAgeDetection" ||
		f.Parameters[0].Kind != capability.Bool {
		t.Fatalf("age detection capability: %+v", f)
	}
	on := true
	if err := c.ValidateConfig(asr.Config{
		Format: audio.Format{Encoding: audio.EncodingPCM16LE, SampleRate: 16000, Channels: 1},
		Options: asr.Options{Provider: Options{EnableAgeDetection: &on}},
	}); err != nil {
		t.Fatal(err)
	}
	delete(snapshot.Features, asr.FeatureAgeDetection)
	if c.Capabilities().Features[asr.FeatureAgeDetection].Status != capability.Supported {
		t.Fatal("capability snapshots share mutable state")
	}
}
