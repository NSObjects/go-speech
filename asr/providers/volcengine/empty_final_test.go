package volcengine

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/NSObjects/go-speech/asr"
)

func TestExplicitEmptyFinalPreserved(t *testing.T) {
	for _, mode := range []string{ResultFull, ResultSingle} {
		for _, details := range []bool{false, true} {
			s := &Stream{resultType: mode, details: details, finalSeen: make(map[string]struct{})}
			var r recognition
			if err := json.Unmarshal([]byte(`{"utterances":[{"text":"","definite":false},{"text":"","definite":true,"start_time":0,"end_time":250}]}`), &r); err != nil {
				t.Fatal(err)
			}
			s.addEvents([]recognition{{Text: "provisional"}}, false)
			s.queue = nil
			s.addEvents([]recognition{r}, false)
			if len(s.queue) != 1 || s.queue[0].Type != asr.EventFinal || s.queue[0].Text != "" {
				t.Fatalf("%s details=%v: empty final lost: %+v", mode, details, s.queue)
			}
			u := s.queue[0].Utterance
			if details {
				if u == nil || !u.Definite || u.ID == "" || u.StartTime == nil || *u.StartTime != 0 ||
					u.EndTime == nil || *u.EndTime != 250*time.Millisecond {
					t.Fatalf("empty final metadata: %+v", u)
				}
			} else if u != nil {
				t.Fatal("metadata returned without opt-in")
			}
			s.queue = nil
			s.addEvents([]recognition{r}, true)
			if len(s.queue) != 0 || s.pendingText != "" {
				t.Fatalf("replayed empty final or stale hypothesis: %+v pending=%q", s.queue, s.pendingText)
			}
		}
	}
}

func TestEmptyFinalDoesNotForgetLastConfirmedText(t *testing.T) {
	s := &Stream{resultType: ResultSingle, finalSeen: make(map[string]struct{})}
	s.addEvents([]recognition{{Utterances: []utterance{
		{Text: "hello", Definite: true, End: 100},
		{Definite: true, Start: 100, End: 200},
	}}}, false)
	if len(s.queue) != 2 {
		t.Fatalf("finals: %+v", s.queue)
	}
	s.queue = nil
	s.addEvents([]recognition{{Text: "hello"}}, true)
	if len(s.queue) != 0 {
		t.Fatalf("duplicate transcript after empty final: %+v", s.queue)
	}
}
