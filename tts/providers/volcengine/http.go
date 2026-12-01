package volcengine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/NSObjects/go-speech/speecherr"
	"github.com/NSObjects/go-speech/tts"
)

type synthesisRequest struct {
	Text              string         `json:"text,omitempty"`
	SSML              string         `json:"ssml,omitempty"`
	ModelID           string         `json:"model_id"`
	LanguageCode      string         `json:"language_code"`
	OutputFormat      outputFormat   `json:"output_format"`
	VoiceSettings     *voiceSettings `json:"voice_settings,omitempty"`
	SessionID         string         `json:"session_id,omitempty"`
	SilenceDurationMS *float64       `json:"silence_duration,omitempty"`
	advancedRequest
}

// SynthesizeStream sends complete text and decodes HTTP JSONL incrementally.
func (c *Client) SynthesizeStream(ctx context.Context, req tts.Request) (tts.Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	format, data, err := c.prepareRequest(req)
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	request, err := http.NewRequestWithContext(runCtx, http.MethodPost, c.endpoint(req.Voice, "streaming", false), bytes.NewReader(data))
	if err != nil {
		cancel()
		return nil, err
	}
	request.Header.Set("X-Api-Key", c.cfg.APIKey)
	request.Header.Set("Content-Type", "application/json")
	timer := time.AfterFunc(c.cfg.StartTimeout, cancel)
	response, err := c.http.Do(request)
	started := timer.Stop()
	if err != nil || !started {
		cancel()
		if response != nil {
			_ = response.Body.Close()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !started {
			return nil, failure(speecherr.CodeTimeout, "request", context.DeadlineExceeded)
		}
		return nil, httpTransportFailure("request", err)
	}
	if response.StatusCode != http.StatusOK {
		defer cancel()
		defer func() { _ = response.Body.Close() }()
		// Bound diagnostic reads separately from the successful stream.
		bodyTimer := time.AfterFunc(c.cfg.StartTimeout, cancel)
		defer bodyTimer.Stop()
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if readErr == nil {
			if e, decodeErr := decodeEvent(raw); decodeErr == nil && e.Event == "error" {
				return nil, e.failure()
			}
		}
		return nil, httpFailure(response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	next := func() (event, error) {
		for {
			raw, err := readEventLine(reader)
			if err != nil {
				return event{}, err
			}
			if len(bytes.TrimSpace(raw)) > 0 {
				return decodeEvent(raw)
			}
		}
	}
	return newStream(ctx, format, next, func() {
		cancel()
		_ = response.Body.Close()
	}), nil
}

// readEventLine bounds each JSONL record independently, preserving transport
// errors rather than conflating them with malformed or oversized records.
// A final line without a newline is valid only on clean EOF.
func readEventLine(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		if len(part) > 0 && part[len(part)-1] == '\n' {
			part = part[:len(part)-1]
		}
		if len(part) > maxEventBytes-len(line) {
			return nil, protocol("JSON event exceeds read limit")
		}
		line = append(line, part...)
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case err == nil:
			return line, nil
		case errors.Is(err, io.EOF):
			if len(line) != 0 {
				return line, nil
			}
			return nil, io.EOF
		default:
			return nil, httpTransportFailure("receive", err)
		}
	}
}

func httpTransportFailure(op string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return failure(speecherr.CodeTimeout, op, err)
	}
	return failure(speecherr.CodeUnavailable, op, err)
}
