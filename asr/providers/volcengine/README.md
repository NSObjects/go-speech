# Volcengine Streaming ASR

Seed-ASR V3 optimized bidirectional WebSocket adapter (`bigmodel_async`).
Implements `asr.Client`, including streaming and complete short-audio recognition.

- Endpoint: `wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async`
- Default resource: `volc.seedasr.sauc.duration` (Seed-ASR 2.0)
- Concurrent billing resource: `volc.seedasr.sauc.concurrent`
- Authentication: new-console API key, using `X-Api-Key` and `X-Api-Resource-Id`.
- [Official API reference](https://docs.volcengine.com/docs/doubao-voice/bidirectional-streaming-automatic-speech-recognition-websocket?lang=zh)

## Quick start

```go
import (
    "github.com/NSObjects/go-speech/asr"
    "github.com/NSObjects/go-speech/audio"
    "github.com/NSObjects/go-speech/asr/providers/volcengine"
)

client, err := volcengine.New(volcengine.Config{
    APIKey: apiKey,
})
if err != nil { return err }

format := audio.Format{
    Encoding: audio.EncodingPCM16LE,
    SampleRate: 16000,
    Channels: 1,
}

stream, err := client.OpenStream(ctx, asr.Config{Format: format})
if err != nil { return err }
defer stream.Close()

// Send audio and receive events from separate goroutines.
// Send(ctx, chunk) uploads consecutive audio chunks.
// CloseSend(ctx) finishes audio input.
// Recv(ctx) reads events until io.EOF or a terminal error.
```

For complete short audio, call `client.Recognize(ctx, audio.Buffer{Data: raw, Format: format}, asr.Config{})`. This uses the same WebSocket protocol and collects final text and optional metadata.

## Audio formats

| Encoding | Wire format / codec |
| --- | --- |
| PCM16LE | pcm / raw |
| WAV (PCM16) | wav / raw |
| MP3 | mp3 / raw |
| Ogg Opus | ogg / opus |

The adapter accepts a 16 kHz request sample rate and one or two channels.
Use `SupportedAudio()`, `Capabilities()` and `ValidateConfig()` to inspect and validate configuration. Audio bytes are not implicitly converted. PCM chunks must contain complete sample frames.

Opus requires an Ogg container. For complete raw Opus codec packets, use the optional `audio/codec/opus.OggMuxer`; supply the encoder's actual pre-skip in 48 kHz timeline units, write headers, mux each packet and write EOS before closing audio input. Use a fresh muxer per session.

## Streaming semantics

- `ResultFull` (default): cumulative provider snapshots; confirmed segments are deduplicated, and text-only fallback removes the confirmed prefix.
- `ResultSingle`: current utterance updates; timed finals are deduplicated by interval. Consecutive identical untimed finals remain ambiguous and are deduplicated conservatively.
- `EventPartial` is provisional text. Explicit definite empty-text finals are retained; an explicit no-speech response does not promote a provisional hypothesis.
- When a terminal response omits utterance metadata, pending text may be emitted as a final.
- Missing timestamps remain nil; explicit zero timestamps are preserved.
- `CloseSend` finishes audio input without closing result reception. `Recv` preserves stable EOF or the first terminal error.

Each stream uses its own WebSocket. A completed-session reuse probe was rejected by the provider; completed connections are not pooled. The adapter does not silently retry or fail over. Protocol payloads and inflated gzip payloads are bounded; oversized WebSocket responses are nonretryable protocol errors.

## Recognition controls

Common options include punctuation, ITN, disfluency removal and utterance details. Use `volcengine.Options` in `asr.Config.Options.Provider` for native per-request controls.

| Native option | Description |
| --- | --- |
| EnableNonStream | Second-pass recognition |
| ResultType | full or single |
| EndWindowSize | Provider silence threshold; Seed-ASR 2.0: 300–5000 ms, zero uses service default |
| EnableEmotionDetection | Emotion label |
| ShowSpeechRate / ShowVolume | Speech rate and volume |
| EnableLID / EnableGenderDetection / EnableAgeDetection | Provider-estimated labels |
| EnableSpeakerInfo | Speaker clustering; requires second pass |
| EnableAccelerateText / AccelerateScore | First-character acceleration; score 0–20 requires acceleration |
| OutputZHVariant | traditional, tw or hk |
| VADSegmentDuration | Positive whole milliseconds; conflicts with explicit EndWindowSize |
| ForceToSpeechTime | Nonnegative whole milliseconds |
| EnablePOIFC / EnableMusicFC | Require second pass when enabled |
| Corpus / SensitiveWords | Context, dictionaries and filtering |

Pointer options override defaults only when supplied. Known legacy or unknown resource IDs retain the historical 200 ms minimum for EndWindowSize. Language selection via `asr.Config.Language` is unsupported on this endpoint.

Detection options enable detailed utterance results automatically. `Event.Utterance` and `Result.Utterances` contain available metadata. Native `UtteranceDetails` preserves language, gender, speaker label, optional `EstimatedAge` and raw additions. These labels are estimates, not verified personal attributes. Numeric canonical speaker labels are mapped to shared speaker IDs.

With details enabled, a changed metadata snapshot for the same valid timed final and unchanged text may emit `EventUtteranceUpdate`. Its text is empty and its ID matches the earlier final; it replaces metadata without appending transcript text. Missing or changed timing cannot be safely correlated. Updates after EOF cannot be received.

## Corpus

`Options.Corpus` selects hotword, correction and regex correction tables by ID or name (ID takes precedence). Ordered `ContextItem` values and optional city context are serialized together with `asr.Config.Hints`.

Context and hotwords share the provider's 100-token budget in normal bidirectional mode. Second-pass recognition uses the unidirectional service limits. The SDK does not estimate or truncate tokens.

One HTTP(S) image URL is accepted with second pass and Seed-ASR 2.0. The caller must supply an accessible JPEG/PNG image within 500 KB; the SDK does not fetch it. Known legacy resources reject image context locally; unknown resources defer entitlement to the service.

## Verification

Offline tests:

```sh
go test -race ./asr/providers/volcengine
go vet ./...
```

The automatic paid GitHub Actions workflow uses a pinned recorded PCM fixture and FFmpeg-generated derivatives. It requires successful native PCM and Ogg Opus streaming and short-audio PCM, WAV and MP3 recognition with nonempty final text. The native format checks use mono 16 kHz request configuration.

The short PCM test also checks word/segment timing (allowing the observed first-segment missing start timestamp), speech rate, volume and emotion. Age, language, gender and speaker labels are observed diagnostically; all have been returned in real cloud runs, but are not guaranteed on every sample.

Other integration tests remain available in the package, including continuous sessions, synthetic Mandarin, longer audio and raw Opus packet ingestion. They are not all invoked by the current automatic workflow. Local regression tests cover protocol validation, lifecycle, snapshot deduplication and metadata updates.

These checks establish API transport and parsing, not recognition accuracy, demographic-label accuracy, multi-speaker diarization quality, production concurrency or latency. Corpus and other optional controls have local protocol tests but are not individually cloud-verified.

For repository integration tests, set `VOLCENGINE_API_KEY` as a secret. Optional variables are `VOLCENGINE_RESOURCE_ID` and `VOLCENGINE_WS_ENDPOINT`. HTTP 401 indicates handshake rejection; check the new-console API key and matching resource entitlement. Errors retain HTTP status and the provider log ID when available.

The old AppID/token authentication and separate nonstream or Agent Plan endpoints are not implemented.
