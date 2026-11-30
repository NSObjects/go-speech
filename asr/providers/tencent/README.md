# Tencent Cloud Streaming ASR

Tencent Cloud real-time ASR WebSocket V2 (`/asr/v2/<appid>`), implementing `asr.Client` and `asr.Stream`.

- Endpoint: `wss://asr.cloud.tencent.com`
- Default engine: `16k_zh`
- Authentication: numeric AppID, SecretID and SecretKey; sorted-query HMAC-SHA1 signature.
- [Legacy protocol](https://cloud.tencent.com/document/product/1093/48982)
- [Large-model 2.0 protocol](https://cloud.tencent.com/document/product/1093/131127)

## Usage

```go
client, err := tencent.New(tencent.Config{
    AppID: appID, SecretID: secretID, SecretKey: secretKey,
    EngineModel: "16k_zh",
    NeedVAD: true,
})
if err != nil { return err }

format := audio.Format{
    Encoding: audio.EncodingPCM16LE,
    SampleRate: 16000, Channels: 1,
}
stream, err := client.OpenStream(ctx, asr.Config{
    Format: format,
    Hints: []string{"悟空", "游戏"},
})
if err != nil { return err }
defer stream.Close()

// Send audio at approximately real-time cadence and call CloseSend.
// Concurrently consume Recv events until io.EOF or a terminal error.
```

For complete short audio, use `client.Recognize(ctx, audio.Buffer{Data: raw, Format: format}, asr.Config{})`. It uses the same WebSocket protocol.

## Audio formats

| Encoding | Wire voice_format | Local restrictions |
| --- | --- | --- |
| PCM16LE | 1 | Mono, engine rate |
| WAV (PCM16) | 12 | Mono, engine rate |
| MP3 | 8 | 16k_zh; mono 16 kHz MPEG-2 Layer III |
| AAC | 16 | 16k_zh; mono 16 kHz MPEG-4 AAC-LC ADTS |
| Tencent Opus | 10 | 16k_zh; mono 40 ms native frames |

The native rate is 8 kHz for `8k_*` engines and 16 kHz otherwise. `Hy-ASR-3.0-preview` is PCM-only. Set `Config.InputSampleRate = 8000` to accept 8 kHz PCM on a 16 kHz engine; Tencent handles upsampling. Use `Capabilities()` and `ValidateConfig()` for concrete combinations. Local format support does not guarantee remote model availability.

The SDK does not decode, transcode or resample audio. Send continuous WAV, MP3 or ADTS bytes in order, paced by the caller. Complete short-audio recognition validates WAV metadata and paces PCM/WAV at 40 ms intervals. MP3 short recognition accepts bounded leading ID3v2 and trailing ID3v1 tags and sends 576-sample frames every 36 ms; free-format bitrates are rejected. AAC short recognition requires one 1024-sample raw block per ADTS frame and sends frames every 64 ms. Short PCM/WAV and framed compressed audio are limited to 60 seconds and 16 MiB.

Tencent Opus is **not Ogg Opus**. Use `tencent.EncodingOpusFrames` and frame each externally encoded mono 40 ms packet (640 samples at 16 kHz):

```go
frame, err := tencent.FrameOpusPacket(packet)
if err != nil { return err }
if err := stream.Send(ctx, frame); err != nil { return err }
```

The native header is ASCII "opus", a little-endian uint16 payload length, then the unchanged packet. Each Send accepts exactly one frame. Recognize accepts concatenated native frames and sends them at 40 ms intervals. Shared `audio.EncodingOpus` (Ogg), Speex and M4A are not supported.

## Session and event semantics

Each stream creates a fresh voice ID, nonce and signature. Do not log signed URLs. Sessions are not pooled or resumed; reconnecting requires a new stream. Audio is not automatically replayed or retried.

- Legacy `result.slice_type`: speech start (0), partial (1), final (2).
- Large-model 2.0 `sentences.sentence_list`: partial (0), final (1).
- Final segments are deduplicated by native index or sentence ID. Missing, null or negative IDs are protocol errors; zero is valid.
- With `UtteranceDetails`, `Utterance.ID` is the decimal native ID, local to the session.
- Legacy empty final slices are optional via `ReturnEmptyResults`.
- `CloseSend` sends the end message; `Recv` drains queued final events before stable EOF. Cancellation and write failures preserve the first terminal error.
- The 1 MiB WebSocket receive limit produces a nonretryable protocol error when exceeded.

Optional `Config.ReadIdleTimeout` bounds a receive wait without a message (zero disables it). An idle timeout terminates the session with a retryable timeout error; caller context deadlines take precedence. Retryable errors do not imply safe audio replay.

## Recognition controls

Use `asr.Config.Options.Provider = tencent.Options{...}` for request-local overrides. Nil pointers preserve defaults. Per-request Language is unsupported; select the engine in Config.

| Option | Local constraints |
| --- | --- |
| NeedVAD | Server VAD |
| VADSilenceTime | 500–2000 ms, requires NeedVAD |
| MaxSpeakTime | 5000–90000 ms |
| HotwordID / Hotwords | Table and temporary hints are mutually exclusive |
| CustomizationID / ReplaceTextID | Native table identifiers |
| FilterDirty / FilterModal | 0, 1, 2; documented Mandarin engines |
| FilterPunctuation | Legacy Mandarin engines; sentence-final full stop |
| ReturnEmptyResults | Legacy result layout only |
| ConvertNumMode | 0, 1, 3; documented Mandarin engines |
| WordInfo | Model-specific 0, 1, 2; 100 only for 16k_zh_en |
| NoiseThreshold | -2 to 2 |
| EmotionRecognition | 0, 1, 2; billable, enabled modes require NeedVAD; cloud availability unverified |
| Domain | 0–3 |
| SentenceStrategy | 0, 1; large-model 2.0 |
| EnableSpeakerContext / SpeakerContextID | Dedicated speaker 2.0 engine |

VADSilenceTime supports 8k_zh, 8k_zh_finance, 16k_zh, 16k_zh_en, 8k_zh_large, 16k_en and 16k_en_large. MaxSpeakTime supports 8k_zh, 16k_zh, 16k_zh_en and 8k_zh_large. Both are whole-millisecond Go time.Duration values; zero omits the parameter. They are not local VAD settings.

Common Punctuation and TextNormalization are rejected rather than approximated; use native FilterPunctuation and ConvertNumMode. Common DisfluencyRemoval maps to filter_modal=0/1 and cannot be combined with FilterModal.

Hints are limited to 128 entries, 1–30 Unicode characters per word, at most 10 Han characters, with no whitespace, control characters, commas or pipes. Common hints use weight 5 and are deduplicated. Native Hotwords can override common weights; weights 1–11 are accepted, with 100 restricted to 8k_zh, 16k_zh and the two 2.0 engines.

## Speaker and utterance metadata

Use `16k_zh_en_speaker_2.0` for diarization. Only this engine sends result_mod=1 and speaker_diarization=1 (default sentence_strategy=1); ordinary 16k_zh_en_2.0 previously rejected result_mod=1.

SpeakerID is optional: nil means missing, -1 means pending, and zero is a valid label. These are provider labels, not verified identities or globally stable IDs.

With UtteranceDetails enabled, repeated V2 finals with the same ID and text and a changed nonnegative speaker label can emit EventUtteranceUpdate. The event has empty Text and preserves original confirmed timing. Missing/pending labels do not erase a known speaker, and changed text does not replace committed text. Recognize applies the update without duplicating transcript text. Real late-final update sequences have not been established; this behavior is locally tested.

Read issued speaker context via `asr.SessionMetadataReceiver` or `Result.Provider` (tencent.SessionDetails). Context reuse is caller-managed; the documented lifetime is 24 hours.

WordInfo and enabled EmotionRecognition also enable detailed results. Legacy UtteranceDetails.RawResult preserves native metadata without assuming an undocumented emotion schema.

## Verification

```sh
go test -race ./asr/providers/tencent
go vet ./...
```

Automatic paid GitHub Actions tests require TENCENT_APP_ID (variable), TENCENT_SECRET_ID and TENCENT_SECRET_KEY (secrets). Optional model overrides: TENCENT_ASR_MODEL and TENCENT_V2_ASR_MODEL. The pinned recorded PCM fixture and derived formats verify:

- PCM streaming and complete short audio; native WAV, MP3, AAC and framed Opus on the tested model configurations.
- Temporary hotwords, concurrent sessions and 8 kHz PCM input to a 16 kHz engine.
- Ordinary large-model 2.0 and concurrent streams.
- Speaker 2.0 labels, context issuance and reuse.

Offline tests cover signatures, protocol validation, lifecycle, deduplication, metadata updates and native packet parsing. Longer sessions, VAD comparisons and labeled corpus benchmarks exist as separate integration tests, not current automatic gates.

The real emotion probe returned 4001 on 16k_zh, 16k_zh_en, 8k_zh and 8k_zh_large. This is account/service-specific, not proof of global unavailability. Capabilities reports Unknown for those models. Re-probe only via explicit workflow_dispatch with emotion_engine selected; default is disabled.

These tests verify transport and parsing, not recognition accuracy, diarization quality, all model/parameter combinations or production latency.

## Optional local evaluations

With Tencent credentials configured, run any of these paid diagnostics using private mono 16 kHz PCM16LE recordings:

| Environment variable (JSON manifest path) | Integration test |
| --- | --- |
| TENCENT_VAD_EVAL_MANIFEST | TestTencentLiveLabeledVAD |
| TENCENT_V2_EVAL_MANIFEST | TestTencentLiveLabeledV2 |
| TENCENT_V2_CORPUS_MANIFEST | TestTencentLiveV2Corpus |

```sh
TENCENT_V2_EVAL_MANIFEST=/path/to/eval.json \
  go test -tags=integration -run '^TestTencentLiveLabeledV2$' \
  -count=1 -v -timeout 10m ./asr/providers/tencent
```

Single-recording manifest:

```json
{
  "pcm_file": "conversation.pcm",
  "reference_text": "你好今天的天气怎么样",
  "speech_intervals": [{"start_ms": 200, "end_ms": 2600}]
}
```

For corpus evaluation, wrap entries in a "cases" array and add unique "id" and nonempty "condition" fields to each entry. Relative PCM paths resolve against the manifest directory. Corpus limits are 200 clips, 32 MiB per clip and 200 MiB total. V2 evaluations require ordinary 16k_zh_en_2.0. The VAD test compares 700, 1000 and 1500 ms thresholds. Logs report aggregate metrics; recordings are sent to Tencent Cloud, not GitHub. Unset manifests skip the corresponding evaluation. No accuracy threshold or production-quality claim is implied.
