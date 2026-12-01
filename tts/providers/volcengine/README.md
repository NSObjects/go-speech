# Volcengine Seed-TTS 3.0

Complete-text HTTP JSONL synthesis and incremental-text WebSocket synthesis
using the Seed-TTS 3.0 protocol.

## Quick start

```go
client, err := volcengine.New(volcengine.Config{
    APIKey: os.Getenv("VOLCENGINE_API_KEY"),
})
if err != nil { return err }
defer client.Close()

req := tts.Request{
    Text: "你好，今天过得怎么样？",
    Voice: voiceID,
    Format: audio.Format{
        Encoding: audio.EncodingPCM16LE, SampleRate: 24000, Channels: 1,
    },
}
stream, err := client.SynthesizeStream(ctx, req)
if err != nil { return err }
defer stream.Close()
for {
    chunk, err := stream.Recv(ctx)
    if errors.Is(err, io.EOF) { break }
    if err != nil { return err }
    // Consume chunk.Data in receive order.
    _ = chunk
}
```

Import the provider from `github.com/NSObjects/go-speech/tts/providers/volcengine`,
with `tts` and `audio` from the same module. Alternatively, use
`speech.NewTTS(speech.VolcengineTTS{APIKey: apiKey})`.

The default HTTPS origin is `https://voice.cn-beijing.volces.com`.
ModelID defaults to `doubao-seed-tts-3.0`; LanguageCode defaults to
`auto`. Set an authorized Seed-TTS 3.0 voice ID on each request.
Voice enrollment and design are provided by `voice/providers/volcengine`.

Migration from 2.0: use ModelID instead of ResourceID, an HTTPS origin
instead of a complete request path, and an authorized 3.0 voice ID.

## Synthesis modes

| API | Input | Transport |
| --- | --- | --- |
| Synthesize | Complete text | HTTP JSONL, collected audio (64 MiB limit) |
| SynthesizeStream | Complete text | HTTP JSONL, streaming audio |
| OpenDuplex | Incremental text | WebSocket JSON events |
| tts.SynthesizeDetailed | Complete text | HTTP JSONL, audio and alignment |

Complete text and cumulative duplex text are limited to 10,000 Unicode
characters. Each received JSON event is limited to 8 MiB. Startup defaults
to 15 seconds; the caller context controls session lifetime.

For duplex, use one sender and one receiver concurrently. SendText submits
fragments; CloseSend finishes input. Drain the receiver to EOF and close
the stream. The SDK does not automatically reconnect or retry synthesis.

## Audio formats

| Encoding | Sample rates (Hz) | Bit rate (bps) |
| --- | --- | --- |
| PCM16LE | 8000, 16000, 22050, 24000, 32000, 44100, 48000 | Omit |
| MP3 | Same as PCM | 64000 or 160000; 8000 Hz requires 64000 |
| Ogg Opus | 48000 | 64000 or 160000 |

All output is mono. A zero Format selects MP3, 24000 Hz, 64000 bps.
EncodingOpus denotes Ogg Opus, not bare packets. The SDK forwards
decoded audio payload bytes unchanged without transcoding.

Individual chunks need not be independently playable. For ordinary
synthesis concatenate audio in receive order or use an incremental decoder.
For duplex MP3 with Flush, separate audio batches at EventBatchCompleted;
do not assume concatenated batches constitute one encoded file. Both
MP3 batches have been independently decoded in live integration tests.

## Native controls

Use tts.Options.Provider with volcengine.Options (value or non-nil pointer).
Optional pointer fields distinguish omission from explicit zero or false.

| Control | Field in tts.Options | Restriction |
| --- | --- | --- |
| Speed | Speed | 0.5–2 multiplier |
| Volume | Provider.Volume | 0.5–2 multiplier |
| Pitch | Provider.Pitch | -12 to +12 semitones |
| Instruction | Instruction or Provider.Instructions | Mutually exclusive; native list is ordered |
| Similarity | Provider.SimilarityBoost | Cloned voices |
| Dialect | Provider.DialectBoost | Requires instruction |
| Language | Provider.LanguageCode | Overrides Config.LanguageCode |
| Pronunciation | Provider.PronunciationTone | source/replacement or source/(pinyin) rules |
| Normalization | Provider.TextNormalization | Boolean |
| Markdown filter | Provider.EnableMarkdownFilter | Boolean |
| Alignment | Provider.EnableSubtitle | Event receive or detailed synthesis |
| Bit rate | Provider.BitRate | See audio formats |
| AIGC marker | Provider.Watermark | Native audible and embedded metadata settings |
| Context | Provider.SessionID | Serial requests in the same conversation |
| Trailing silence | Provider.SilenceDurationMS | HTTP only, 0–30000 ms |

Use Capabilities(), ValidateRequest(), ValidateSynthesize(), or
ValidateDuplex() for local discovery and validation. Capabilities are not
remote account entitlement checks. Expression support is model- and
voice-dependent; unknown model IDs retain unknown expression capabilities.

SessionID is caller-owned. Reuse it only for serial synthesis requests
in one conversation, never for unrelated or concurrent requests. Server
context lifetime and quality are not guaranteed.

## Text formats

Use tts.TextSSML for complete SSML input; OpenDuplex rejects SSML before
connecting. Use tts.TextInlineTag for native inline tags in complete or
incremental text. The SDK preserves the text unchanged and does not
interpret or rewrite tags. Split-tag transport has been tested with
the live fixture, but correct emotional delivery and the full set of
supported tags are not established by successful audio output.

## Alignment and Flush

Set Provider.EnableSubtitle and receive events through tts.EventReceiver,
or use tts.SynthesizeDetailed for complete text. Audio-only Synthesize
rejects enabled subtitles. Do not mix Recv and RecvEvent within a session.

Audio, alignment and batch completion events retain arrival order.
Alignment may arrive after FLUSHED; continue receiving until CLOSED/EOF.
Native phoneme objects are preserved as raw JSON in AlignmentDetails.

Duplex streams implement tts.Flusher. Flush submits buffered text without
closing input. EventBatchCompleted marks the batch audio boundary, not
the end of the session or necessarily the end of alignment metadata.

The native interrupt command is not exposed. Close locally terminates
the session and discards an unfinished socket; no synthetic interrupt
or automatic session restart is performed.

## Optional duplex connection reuse

```go
cfg := volcengine.Config{
    APIKey: apiKey,
    Pool: &transport.PoolConfig{MaxOpen: 4, MaxIdle: 2},
}
```

Import transport from the same module. Pooling is disabled when Pool is nil.
It applies only to OpenDuplex. Connections are keyed by voice-specific URL;
capacity is shared across voices. Use client.Warmup(ctx, voiceID, count)
to prepare idle WebSockets without initiating synthesis. Warmup is
synchronous, counts existing idle sockets and does not retry failed dials.

Only a task with completed input, audio and a valid CLOSED final can
return its socket to the pool. Errors, cancellation and premature Close
discard the socket. Close the client to release idle connections; HTTP
synthesis is unaffected. Pool.IdleTimeout defaults to 10 seconds and
must not exceed 15 seconds. This is a conservative SDK policy based on
live observations, not a guaranteed server idle timeout.

## Verification

The automatic paid Tencent and Volcengine TTS Integration workflow
requires VOLCENGINE_API_KEY and VOLCENGINE_TTS_VOICE; optionally set
VOLCENGINE_TTS_MODEL_ID. The tests use the configured authorized voice.

Verified live fixtures include:

- HTTP PCM synthesis and Ogg Opus, including WebSocket incremental Opus.
- MP3 at 24000 Hz and requested 160000 bps (reported 160000 bps).
- Ogg Opus at 48000 Hz with 160000 bps requested (actual average bit rate
  not reported by ffprobe).
- Independent MP3 batches at 64000 bps across FLUSHED and CLOSED.
- Speed, volume, pitch and actual word timing events.
- Multiple HTTP instructions; WebSocket instruction and split inline tags;
  basic SSML, pronunciation rules, normalization and Markdown filtering.
- Trailing silence request, audible watermark request and embedded MP3
  metadata request; serial HTTP/WS requests sharing a SessionID.
- Voice-specific prewarming, physical socket reuse and aborted socket discard.

The encoded tests inspect codec, rate and channels and decode output
with FFmpeg. The native control tests establish request acceptance and
valid audio, not perceptual quality, exact silence, pronunciation accuracy,
context effect, watermark authenticity or every voice/language combination.
Similarity and dialect enhancement have local mapping coverage; their
actual effect has not been established.

## Official references

- https://docs.volcengine.com/docs/doubao-voice/seed-tts-3-0-http-streaming?lang=zh
- https://docs.volcengine.com/docs/doubao-voice/seed-tts-3-0-websocket?lang=zh
