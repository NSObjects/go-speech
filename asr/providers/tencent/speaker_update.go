package tencent

import "github.com/NSObjects/go-speech/asr"

// appendSentenceFinal runs under readMu. Only speaker enrichment is applied;
// previously confirmed text and timing are not revised.
func (s *Stream) appendSentenceFinal(r sentence) {
	if _, already := s.finalSeen[r.ID]; !already {
		s.finalSeen[r.ID] = struct{}{}
		if r.Text == "" {
			return
		}
		s.queue = append(s.queue, s.sentenceEvent(asr.EventFinal, r))
		if s.details {
			if s.finalSpeakers == nil {
				s.finalSpeakers = make(map[int]sentence)
			}
			// Do not share pointer fields with events delivered to callers.
			if r.SpeakerID != nil {
				v := *r.SpeakerID
				r.SpeakerID = &v
			}
			s.finalSpeakers[r.ID] = r
		}
		return
	}
	prev, ok := s.finalSpeakers[r.ID]
	if !ok || prev.Text != r.Text || r.SpeakerID == nil || *r.SpeakerID < 0 ||
		(prev.SpeakerID != nil && *prev.SpeakerID == *r.SpeakerID) {
		return
	}
	// A missing or pending speaker cannot erase an already known label.
	// Preserve the original timing even if the update omits it.
	v := *r.SpeakerID
	prev.SpeakerID = &v
	s.finalSpeakers[r.ID] = prev
	event := s.sentenceEvent(asr.EventFinal, prev)
	event.Type = asr.EventUtteranceUpdate
	event.Text = ""
	// Detach the stored speaker pointer from the emitted event.
	stored := v
	prev.SpeakerID = &stored
	s.finalSpeakers[r.ID] = prev
	s.queue = append(s.queue, event)
}
