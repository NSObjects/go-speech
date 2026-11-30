package volcengine

import (
	"encoding/json"
	"testing"

	"github.com/NSObjects/go-speech/asr"
)

func TestAgeDetectionOptionAndMetadata(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		req := make(map[string]any)
		_, details, err := (Config{ResultType: ResultFull}).applyOptions(asr.Options{
			Provider: Options{EnableAgeDetection: &enabled},
		}, req)
		if err != nil || details != enabled || req["enable_age_detection"] != enabled {
			t.Fatalf("enabled=%v details=%v request=%v err=%v", enabled, details, req, err)
		}
	}
	for _, tc := range []struct {
		raw  string
		want *float64
	}{
		{`"28.5"`, agePointer(28.5)},
		{`28.5`, agePointer(28.5)},
		{`null`, nil},
		{`"invalid"`, nil},
		{`"NaN"`, nil},
	} {
		u := utterance{Additions: map[string]json.RawMessage{"age": json.RawMessage(tc.raw)}}
		a := u.metadata()
		native := a.Provider.(UtteranceDetails)
		if (native.EstimatedAge == nil) != (tc.want == nil) ||
			(tc.want != nil && *native.EstimatedAge != *tc.want) {
			t.Fatalf("age %s: %+v", tc.raw, native)
		}
		if native.EstimatedAge != nil {
			copy := cloneUtterance(a).Provider.(UtteranceDetails)
			*copy.EstimatedAge = 99
			if *native.EstimatedAge != *tc.want {
				t.Fatal("partial metadata aliases pending age estimate")
			}
		}
	}
}

func agePointer(v float64) *float64 { return &v }
