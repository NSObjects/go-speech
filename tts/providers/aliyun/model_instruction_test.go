package aliyun

import (
	"strings"
	"testing"

	"github.com/NSObjects/go-speech/capability"
	"github.com/NSObjects/go-speech/speecherr"
	"github.com/NSObjects/go-speech/tts"
)

func TestInstructionWeightedLength(t *testing.T) {
	for _, tc := range []struct {
		text string
		ok   bool
	}{
		{strings.Repeat("a", 100), true},
		{strings.Repeat("汉", 50), true},
		{strings.Repeat("漢", 49) + "ab", true},
		{strings.Repeat("a", 101), false},
		{strings.Repeat("漢", 50) + "a", false},
		{"\xff", false},
	} {
		_, err := voiceParameters(tts.Options{Instruction: tc.text})
		if (err == nil) != tc.ok {
			t.Fatalf("instruction %q: %v", tc.text, err)
		}
	}
}

func TestDocumentedModelInstructionAndAlignment(t *testing.T) {
	for _, tc := range []struct {
		model string
		instruction, alignment capability.Status
	}{
		{"cosyvoice-v2", capability.Unsupported, capability.Supported},
		{"cosyvoice-v3-flash", capability.Supported, capability.Supported},
		{"cosyvoice-v3-plus", capability.Supported, capability.Supported},
		{"cosyvoice-v3.5-flash", capability.Supported, capability.Supported},
		{"cosyvoice-v3.5-plus", capability.Supported, capability.Supported},
		{"future-model", capability.Unknown, capability.Unknown},
	} {
		c, err := New(Config{APIKey: "test", Model: tc.model})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		f := c.Capabilities().Features
		if f.Get(tts.FeatureInstruction).Status != tc.instruction ||
			f.Get(tts.FeatureEmotion).Status != tc.instruction ||
			f.Get(tts.FeatureAlignment).Status != tc.alignment {
			t.Fatalf("%s: unexpected capabilities", tc.model)
		}
		req := testRequest()
		req.Options.Instruction = "温柔"
		err = c.ValidateRequest(req)
		if tc.instruction == capability.Unsupported {
			if !speecherr.IsCode(err, speecherr.CodeUnsupported) {
				t.Fatalf("%s: expected unsupported: %v", tc.model, err)
			}
		} else if err != nil {
			t.Fatalf("%s: %v", tc.model, err)
		}
	}
}
