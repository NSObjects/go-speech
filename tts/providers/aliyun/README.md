# Aliyun CosyVoice TTS

Alibaba Cloud Model Studio CosyVoice synthesis over the DashScope WebSocket task protocol.

## Quick start

```go
client, err := aliyun.New(aliyun.Config{
    APIKey: os.Getenv("DASHSCOPE_API_KEY"),
    Model: aliyun.ModelCosyVoiceV3Flash,
})
if err != nil { return err }
defer client.Close()

req := tts.Request{
    Text: "你好，今天过得怎么样？",
    Voice: "longanyang",
    Format: audio.Format{
        Encoding: audio.EncodingPCM16LE,
        SampleRate: 22050,
        Channels: 1,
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

Import the provider from `github.com/NSObjects/go-speech/tts/providers/aliyun`,
with the shared `audio` and `tts` packages from the same module.

The default endpoint is `wss://dashscope.aliyuncs.com/api-ws/v1/inference`
and the default model is `cosyvoice-v3-flash`. Set Endpoint and WorkspaceID
as appropriate for your region and account. Voice IDs are provider-issued
and must match the model. Voice enrollment and design are separate APIs
in `voice/providers/aliyun`.

## Synthesis modes

| API | Text input | Result |
| --- | --- | --- |
| Synthesize | Complete text | audio.Buffer (64 MiB limit) |
| SynthesizeStream | Complete text | Streaming audio |
| OpenDuplex | Incremental plain text | Streaming audio |
| tts.SynthesizeDetailed | Complete text | Audio and available alignment |

For duplex sessions, use one sender and one receiver concurrently.
Send text with SendText, then CloseSend; drain the receiver to EOF.
Each text message accepts up to 20,000 Unicode characters, and a task
accepts up to 200,000 characters in total. The SDK does not automatically
split text or keep a synthesis task alive during idle input.

## Audio formats

PCM16LE, WAV, MP3 and Ogg Opus are mapped to the native WebSocket formats.
The coarse sample-rate list is 8000, 16000, 22050, 24000, 44100 and 48000 Hz,
mono only. A zero Format selects MP3, 22050 Hz, mono. This list is not a
guarantee that every format/rate/model/voice combination is supported remotely.

Encoded chunks are successive fragments of one bitstream, not independent
audio files. Concatenate them in receive order or use an incremental decoder.
EncodingOpus denotes Ogg Opus, not bare Opus packets. Opus decoding uses a
48 kHz timeline even when the requested synthesis rate is 24 kHz.
No resampling, transcoding or remuxing is performed.

## Request options

Set shared controls on tts.Options and native controls on
tts.Options.Provider using aliyun.Options (value or non-nil pointer).
Pointer-valued settings distinguish omission from an explicit zero or false.

| Control | Field | Local validation / restriction |
| --- | --- | --- |
| Speed | Options.Speed | 0.5–2 |
| Pitch | Options.Provider.Pitch | 0.5–2 |
| Volume | Options.Provider.Volume | 0–100 |
| Instruction / emotion | Options.Instruction | Valid UTF-8, max 100 weighted characters; Han counts twice; rejected on V2 |
| Seed | Options.Provider.Seed | 0–65535 |
| Alignment | Options.Provider.WordTimestampEnabled | Use event receiver or detailed synthesis |
| Bit rate | Options.Provider.BitRateKbps | 6–510 kbps, MP3 or Ogg Opus |
| Language hint | Options.Provider.LanguageHint | One supported native language code |
| Markdown filtering | Options.Provider.EnableMarkdownFilter | Enabling on V2 is rejected |
| AIGC tagging | Options.Provider.EnableAIGCTag | V2/V3 Flash/V3 Plus, WAV/MP3/Ogg Opus |
| AIGC metadata | AIGCPropagator, AIGCPropagateID | Requires enabled AIGC tagging |

Instruction support depends on the selected model and voice. Eligible
V3 system voices can require fixed-format instructions; cloned/designed
voices may support natural-language instructions. Consult the provider's
voice list rather than assuming all voices accept the same controls.

Call Capabilities(), ValidateRequest(), ValidateSynthesize() or
ValidateDuplex() for local capability discovery and validation. These
methods do not contact the service or establish account entitlements.

## SSML and alignment

Set TextFormat to tts.TextSSML with complete text input:

```go
req.TextFormat = tts.TextSSML
req.Text = `<speak rate="0.8">你好。<break time="200ms"/></speak><speak rate="1.2">再见。</speak>`
```

Native SSML can express pronunciation, pauses and segment-level rate
controls for eligible voices. The SDK passes markup unchanged; the
service interprets it. Incremental SSML input is rejected by OpenDuplex.

Use either Recv for audio only or RecvEvent for audio and alignment in
one session, not both. To collect audio with word timings, enable
WordTimestampEnabled and call tts.SynthesizeDetailed or receive events
from SynthesizeStream. Audio-only Synthesize rejects enabled timestamps.

LaTeX-containing text may be passed unchanged as plain text. Formula
interpretation is not verified; FeatureLatex remains Unknown.

## Connection reuse and termination

Pooling is disabled when Config.Pool is nil. To enable serial task reuse
on a physical WebSocket, set:

```go
// Import github.com/NSObjects/go-speech/transport.
cfg.Pool = &transport.PoolConfig{MaxOpen: 4, MaxIdle: 2}
```

Call client.Warmup(ctx, "", 2) after creating a pooled client to prepare
idle connections. Warmup is voice-independent for CosyVoice. Inspect
Capabilities().Pool for local configuration and operation support.

Each active task owns its connection exclusively. Successful completion
or acknowledged native cancellation can return the socket to the pool
when eligible; failed or prematurely closed tasks discard it. Always
close streams and close the client when finished.

Duplex streams implement tts.Canceler. Call Cancel before CloseSend and
drain until tts.ErrSynthesisCanceled or another terminal error. Already
queued audio may still arrive. After normal CloseSend, use Close for
local termination instead of sending a second finish-task directive.

Successful completion returns stable io.EOF. Terminal failures retain
their original cause. Context cancellation and deadline errors are
preserved. WebSocket messages exceeding 8 MiB produce a nonretryable
protocol error.

## Verification

The automatic paid Aliyun CosyVoice TTS Integration workflow runs on
relevant pushes. It requires DASHSCOPE_API_KEY and DASHSCOPE_WS_ENDPOINT;
DASHSCOPE_TTS_MODEL and DASHSCOPE_TTS_VOICE optionally select the general
test fixtures. Advanced tests use V3 Flash and longanyang explicitly.

Verified integration coverage includes:

- PCM synthesis and incremental duplex input.
- MP3 streaming and batch; WAV streaming at 22050 Hz, inspected with ffprobe.
- Ogg Opus streaming and batch requested at 24000 Hz, inspected with
  ffprobe and decoded with ffmpeg.
- Speed, volume, pitch, word timestamps, basic and multi-segment SSML,
  instruction, Markdown filtering and seed request acceptance.
- Native cancellation, prewarming, serial connection reuse, and reuse
  after acknowledged cancellation.

The advanced controls test confirms accepted requests and valid non-silent
PCM; it does not establish perceptual emotion, markup interpretation,
seed reproducibility or speech quality. AIGC metadata mapping is covered
locally; embedded watermark authenticity is not verified. Tests cover
specific fixtures, not all model, voice, region and sample-rate combinations.

## Official references

- https://help.aliyun.com/en/model-studio/cosyvoice-websocket-api
- https://help.aliyun.com/en/model-studio/cosyvoice-client-events
- https://help.aliyun.com/en/model-studio/cosyvoice-server-events
