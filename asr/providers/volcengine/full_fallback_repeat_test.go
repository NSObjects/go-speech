package volcengine

import (
	"reflect"
	"testing"

	"github.com/NSObjects/go-speech/asr"
)

func TestFullFallbackRepeatedSentence(t *testing.T) {
	for _, terminalOnly := range []bool{false, true} {
		s := &Stream{resultType: ResultFull, finalSeen: make(map[string]struct{})}
		s.addEvents([]recognition{{Utterances: []utterance{
			{Text: "你好", Definite: true, End: 1000},
		}}}, false)
		if !reflect.DeepEqual(s.queue, []asr.Event{{Type: asr.EventFinal, Text: "你好"}}) {
			t.Fatalf("first final: %#v", s.queue)
		}
		s.queue = nil
		if !terminalOnly {
			s.addEvents([]recognition{{Text: "你好你好"}}, false)
			if !reflect.DeepEqual(s.queue, []asr.Event{{Type: asr.EventPartial, Text: "你好"}}) {
				t.Fatalf("repeated partial: %#v", s.queue)
			}
			s.queue = nil
			s.addEvents([]recognition{{Text: "你好你好"}}, false)
			if len(s.queue) != 0 {
				t.Fatalf("duplicate partial: %#v", s.queue)
			}
		}
		s.addEvents([]recognition{{Text: "你好你好"}}, true)
		if !reflect.DeepEqual(s.queue, []asr.Event{{Type: asr.EventFinal, Text: "你好"}}) {
			t.Fatalf("terminalOnly=%v: repeated final lost: %#v", terminalOnly, s.queue)
		}
	}
}
