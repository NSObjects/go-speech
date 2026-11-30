package tencent

import (
	"testing"

	"github.com/NSObjects/go-speech/asr"
	"github.com/NSObjects/go-speech/speecherr"
)

func TestTencentResultIdentity(t *testing.T) {
	for _, details := range []bool{false, true} {
		for _, raw := range []string{
			`{"code":0,"voice_id":"v","result":{"slice_type":2}}`,
			`{"code":0,"voice_id":"v","result":{"slice_type":2,"index":null}}`,
			`{"code":0,"voice_id":"v","result":{"slice_type":2,"index":-1}}`,
			`{"code":0,"voice_id":"v","sentences":{"sentence_list":[{"sentence_type":1}]}}`,
			`{"code":0,"voice_id":"v","sentences":{"sentence_list":[{"sentence_type":1,"sentence_id":null}]}}`,
			`{"code":0,"voice_id":"v","sentences":{"sentence_list":[{"sentence_type":1,"sentence_id":-1}]}}`,
		} {
			if _, err := decodeResponse([]byte(raw), "v", details); !speecherr.IsCode(err, speecherr.CodeProtocol) {
				t.Fatalf("details=%t accepted invalid identity: %s: %v", details, raw, err)
			}
		}
		for _, raw := range []string{
			`{"code":0,"voice_id":"v","result":{"slice_type":2,"index":0}}`,
			`{"code":0,"voice_id":"v","sentences":{"sentence_list":[{"sentence_type":1,"sentence_id":0}]}}`,
		} {
			r, err := decodeResponse([]byte(raw), "v", details)
			if err != nil {
				t.Fatal(err)
			}
			s := Stream{details: details}
			for _, kind := range []asr.EventType{asr.EventPartial, asr.EventFinal} {
				var e asr.Event
				if r.Result != nil {
					e = s.segmentEvent(kind, r.Result)
				} else {
					e = s.sentenceEvent(kind, r.Sentences.SentenceList[0])
				}
				if details && (e.Utterance == nil || e.Utterance.ID != "0") {
					t.Fatalf("zero ID not preserved: %+v", e)
				}
				if !details && e.Utterance != nil {
					t.Fatal("unexpected details")
				}
			}
		}
	}
}
