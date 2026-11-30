package volcengine

import (
	"testing"

	"github.com/NSObjects/go-speech/asr"
)

func TestSingleUntimedFinalAfterInterveningSegment(t *testing.T) {
	for _, timedMiddle := range []bool{false, true} {
		s := &Stream{resultType: ResultSingle, finalSeen: make(map[string]struct{})}
		middle := utterance{Text: "world", Definite: true}
		if timedMiddle {
			middle.Start, middle.End = 100, 200
		}
		first := utterance{Text: "hello", Definite: true}
		for i, u := range []utterance{first, first, middle, first, first} {
			s.addEvents([]recognition{{Utterances: []utterance{u}}}, false)
			want := i != 1 && i != 4
			if want {
				if len(s.queue) != 1 || s.queue[0].Type != asr.EventFinal || s.queue[0].Text != u.Text {
					t.Fatalf("timedMiddle=%v step=%d: missing final: %+v", timedMiddle, i, s.queue)
				}
			} else if len(s.queue) != 0 {
				t.Fatalf("timedMiddle=%v step=%d: replay emitted: %+v", timedMiddle, i, s.queue)
			}
			s.queue = nil
		}
	}
}

func TestFullUntimedHistoryStillDeduplicated(t *testing.T) {
	s := &Stream{resultType: ResultFull, finalSeen: make(map[string]struct{})}
	a := utterance{Text: "hello", Definite: true}
	b := utterance{Text: "world", Definite: true}
	s.addEvents([]recognition{{Utterances: []utterance{a, b}}}, false)
	if len(s.queue) != 2 {
		t.Fatalf("initial finals: %+v", s.queue)
	}
	s.queue = nil
	s.addEvents([]recognition{{Utterances: []utterance{a, b}}}, true)
	if len(s.queue) != 0 {
		t.Fatalf("replayed history: %+v", s.queue)
	}
}
