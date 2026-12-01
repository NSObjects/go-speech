package aliyun

import (
	"testing"

	"github.com/NSObjects/go-speech/capability"
	"github.com/NSObjects/go-speech/tts"
)

func TestSSMLFeatureCapabilities(t *testing.T) {
	for _, model := range []string{"cosyvoice-v2", "cosyvoice-v3-flash", "cosyvoice-v3-plus", "cosyvoice-v3.5-flash", "cosyvoice-v3.5-plus", "future-model"} {
		t.Run(model, func(t *testing.T) {
			c, err := New(Config{APIKey: "test", Model: model})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			caps := c.Capabilities()
			want := capability.Supported
			if model == "future-model" {
				want = capability.Unknown
			}
			for _, key := range []string{tts.FeaturePronunciation, tts.FeatureSilence, tts.FeatureSegmentRate} {
				f := caps.Features.Get(key)
				if f.Status != want || len(f.Parameters) != 1 || f.Parameters[0].Field != "TextFormat" ||
					len(f.Parameters[0].StringValues) != 1 || f.Parameters[0].StringValues[0] != string(tts.TextSSML) {
					t.Fatalf("%s = %+v", key, f)
				}
			}
			markdown := want
			if model == "cosyvoice-v2" {
				markdown = capability.Unsupported
			}
			if caps.Features.Get(tts.FeatureMarkdownFilter).Status != markdown ||
				caps.Features.Get(tts.FeatureSeed).Status != capability.Supported ||
				caps.Features.Get(tts.FeatureLatex).Status != capability.Unknown {
				t.Fatal("unexpected native capability status")
			}
			req := testRequest()
			req.TextFormat = tts.TextSSML
			req.Text = "<speak rate=\"0.8\">你好<break time=\"200ms\"/></speak><speak rate=\"1.5\">再见</speak>"
			if err := c.ValidateRequest(req); err != nil {
				t.Fatal(err)
			}
			if err := c.ValidateSynthesize(req); err != nil {
				t.Fatal(err)
			}
			if err := c.ValidateDuplex(tts.DuplexRequest{Voice: req.Voice, TextFormat: tts.TextSSML}); err == nil {
				t.Fatal("SSML accepted for incremental text input")
			}
		})
	}
}
