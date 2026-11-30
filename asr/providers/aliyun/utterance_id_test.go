package aliyun

import (
	"testing"

	"github.com/NSObjects/go-speech/asr"
)

func TestAliyunUtteranceID(t *testing.T) {
	zero, negative, first, second := int64(0), int64(-1), int64(1), int64(2)
	for _, tc := range []struct {
		name string
		id   *int64
		want string
	}{
		{"missing", nil, ""},
		{"zero", &zero, ""},
		{"negative", &negative, ""},
		{"first", &first, "1"},
		{"second", &second, "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Stream{details: true}
			for _, kind := range []asr.EventType{asr.EventSpeechStart, asr.EventPartial, asr.EventFinal} {
				e := s.sentenceEvent(kind, responseSentence{SentenceID: tc.id, SentenceEnd: kind == asr.EventFinal})
				if e.Utterance == nil || e.Utterance.ID != tc.want {
					t.Fatalf("%s: unexpected utterance %+v", kind, e.Utterance)
				}
				if d := e.Utterance.Provider.(UtteranceDetails); d.SentenceID != tc.id {
					t.Fatalf("native ID changed: %+v", d)
				}
			}
			s.details = false
			if e := s.sentenceEvent(asr.EventFinal, responseSentence{SentenceID: tc.id}); e.Utterance != nil {
				t.Fatal("metadata returned without opt-in")
			}
		})
	}
}
