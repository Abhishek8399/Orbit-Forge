# Orbit Forge Studio 2.0 preview verification

## Preview 3 · Windows x64

The Preview 2 review is the baseline. This unsigned developer preview was tested locally. The results do not cover a clean PC, a signed-in Claude session or production deployment.

### QA follow-up

| Review | Change and evidence |
|---|---|
| H1, H2 | Render replacement maps each clip back to its shot and source time. Local retake retained the split, clip ID, title, aspect ratio, trims and a custom dialogue level. Undo, redo and portable recovery worked. A fresh connector session recovered the trimmed generated movie with no missing footage. |
| H3, H4 | Missing media blocks delivery. Native MP4 pairing checks the video sample count and timescale. A 12-frame movie was refused for a 36-frame project. JSON and archive references now support content checks. A different blob of the same size failed the identity check. |
| H5, H6 | The browser regression edited Y at a prior X key and checked both saved values. The zoom envelope was continuous across the tested split. Picture trims use frame boundaries, sound-layer splits use the sample clock. |
| H7 | Native regression isolates gain zero on both speech and an effect and distinguishes omitted gain. |
| H8 | A 600-second CPU fixture with 200 simple shots, 14,400 frames and 28,800,000 stereo sample pairs at 96 × 64 opened from a 245,280,774-byte .orbit file. The browser sought to 597.5 seconds and enabled the final live 3D shot. A ten-minute high-detail production with unique models and dialogue has not been qualified. |
| M1–M3 | Aligned empty titles, stacked overlapping cues, recoverable out-of-range cues and a clear-solo control. Verified title geometry and distinct overlapping rows in Edge. |
| M4 | Frame-stepped MP4 delivery, cancellation and output-clock checks. An independent decoder counted 24 distinct frames at 1920 × 1080 and four at 3840 × 2160. This is a short encoder test. |
| M5, M6 | Preview receipts include the renderer and CPU sampling choice. A moved preview can be replaced. The native test catches coincident actors. Intersections are sampled warnings and do not solve general collisions. |
| M7, M8 | Timeline zoom scales with length. Waveforms enter and leave the visible region. The regression requires visible sound buttons and six rendered waveforms. Panel switching, monitor focus and resizing complement responsive layouts. Edge checked 390 through 1440 CSS pixels. |
| Further checks | Layered playback now retains a muted, running picture while using separate stems. The 1.125-second seek case was reproduced and fixed. The connector tracks acknowledgments, selection IDs and sequence conflicts. Eight commands were acknowledged in an emulated MCP host. |

### Render and sound evidence

- Intel Iris Xe, Windows x64. Independent decoding counted 358 distinct frames for First Rain (1920 × 1080 at 24 fps), 120 for Sky Harbor (2560 × 1440 at 30 fps) and 101 for Hindi Portrait (1080 × 1920 at 24 fps). AAC can include end padding. A separate GLB check verified the beacon is parented to the animated right wrist.
- The separate VoiceStudio-derived worker passed silence, exact bypass, leveling, chunk boundary, sample peak ceiling, length and preset differentiation checks. The supplied Hindi A/B WAVs each contain 201,660 samples with zero clipped samples. RMS measured −17.92 and −17.57 dBFS, respectively. Loudness and clipping metrics cannot establish listener preference. The built-in Hindi synthesizer ran in the local UI. The optional desktop profile route used a protocol fixture.
- LTX source extraction and checksum verification passed. A local MP4 fixture covered prompt-only and starting-frame inputs, insertion, embedding and Undo. The missing-model state was exercised in the real launcher. The tested machine had no installed LTX weights or CUDA GPU. Real Distilled and DFR renders, latency and audio quality remain unverified.

### Reproduction

Run `go test -count=1 -cover ./...`, `go vet ./...` and `bin/studio-pack/python.exe -I -B checks/voice.py`. The verification run passed 33 Go tests with 65.8% Go statement coverage. The browser checks require Playwright and Edge in the QA environment only. From an isolated directory with a writable out folder, run the Node scripts under checks. Use the six-clip standalone page for release and quality, the companion reel for the optional 200-shot quality case, the local executable for studio, master and retake, the extracted connector executable for bridge, and an empty editor with a short MP4 for generation. Use the five-shot flat page with editor and `--record`. The portrait and models tests expect the corresponding files in out.

Remaining work includes long-project memory and crash testing, cross-machine GPU and codec coverage, detailed human rigs and skin deformation, phoneme-based facial animation, physical contacts, accessibility testing with assistive devices, listener review and model-backed LTX inference. The following verification records describe older builds.

## Preview 2

The Windows x64 build passed 24 Go tests with 70.5% statement coverage and `go vet ./...`. The new tests exercise the local voice endpoint's Host and Origin restrictions, unknown fields, payload size and method boundaries, plus embedded animated geometry and separate voice and sound-effect samples.

The Edge test in `checks/studio.cjs` launched the local application, added a scene, changed a mesh, keyed a transform, switched a film shot into live 3D, and generated Hindi narration. It mixed two overlapping sounds, split a layer, toggled mute and solo, saved and reopened a project with a generated WAV and checked horizontal fit across desktop and phone layouts. The standalone six-clip browser test also passed with zero HTTP requests. The MCPB manifest passed schema validation. A signed-in Claude installation and a human voice-quality assessment remain unverified.

The extracted Preview 2 extension passed an MCP Apps host test with eight live operations, including creating a 3D scene, adding a sphere, moving it and setting a key. A separate GPU preview was rendered using the extracted executable.

## Preview 1

Test machine — Windows x64, Intel Core i7-1265U, Iris Xe Graphics, 12 logical processors. Local timings describe this machine and these inputs only.

- Go 1.22.0 ran 22 tests via `go test -count=1 -cover -v ./...` with 70.2% statement coverage. `go vet ./...` passed. The Windows tests include H.264 and AAC output. The non-Windows core was cross-compiled for Linux amd64. No Linux runtime or macOS checks were performed.
- **First Rain** rendered five shots, 358 frames at 1280 × 720 and 24 fps, three subtitle cues and stereo 48 kHz AAC. The first full render took 65.18 seconds. A second pass took 16.35 seconds using all 358 cached frames. Independent decoding yielded matching video and audio hashes. The encoded containers have different metadata.
- **Long-form test** decoded 14,400 frames at 320 × 180 and 24 fps. The ten-minute timeline repeats a five-shot fixture 40 times and has 28,800,000 audio samples per channel before AAC padding. Rendering took 149.1 seconds with 14,040 reused frames. This measures timeline stability and cache reuse. It cannot predict the cost of 10 minutes of unique HD animation.
- **Portrait** rendered 101 frames at 720 × 1280 and 24 fps with Hindi speech. A separate test synthesized all 12 selected voice styles into a 31.4-second audition. The score sheet is blank. Sound quality and pronunciation require human listening.
- **Edge** checks covered editing, undo, saving, browser capture, model imports, camera and expression controls, and layouts from 390 to 1440 pixels wide. `checks/release.cjs` opened the standalone six-clip file, exercised playback, expression undo and source selection with zero HTTP requests and zero uncaught page errors.
- **Claude extension** passed manifest validation using MCPB 2.1.2. On the extracted unsigned package, `checks/bridge.cjs` ran the MCP handshake, opened a sandboxed editor in a simulated host, loaded five shots, applied four edits and generated a new native GPU preview. No signed-in Claude client was available for installation or host-specific testing.

The browser tests used Playwright with Edge. The independent media checks used a separate FFmpeg decoder for quality assurance. Neither tool is needed to use the packaged editor or renderer.

# Orbit Forge 1.0 verification

The Windows x64 CLI was built from Go source using Go 1.22.0, with cgo off and build paths trimmed. The build used the Go standard library and Windows Media Foundation. The MP4 decoder and GLB validator mentioned below were separate test tools. The portable program does not require either of them.

## Automated checks

```powershell
go test -count=1 -cover ./...
go vet ./...
go build -trimpath -buildvcs=false -o bin/orbitforge.exe .
```

All 12 tests passed on Windows. Statement coverage was 85.4%. Static analysis passed and gofmt reported no unformatted Go files. The portable core also cross-compiled for Linux x64. The Linux binary was not executed.

The tests exercised scaled rays, nearest intersections, shared geometry, keyframe interpolation and cuts, invalid input, OBJ triangulation and bounds, deterministic worker counts, animated frames, GLB data bounds, output preservation, interruption and cache checks, four editing passes, example extraction, NV12 conversion and both native video paths.

## Clean extraction

The ZIP passed its CRC check. The extracted executable and eight companion files matched the release inputs. With the extracted program, a fresh project folder containing spaces was initialized. All four scenes and all four JSON blocks in the scene manual parsed. A storyboard and four editing passes rendered. An animated rocket and a posed robot were exported. A 12-frame sequence was rendered a second time with a different worker count and all original frame modification times were preserved. Both the assembled and directly rendered test movies decoded fully.

## Media checks

| Example | Result | Observed render time |
| --- | --- | --- |
| [Tavi](gallery/hello.mp4) | H.264, 960 × 540, 24 fps, 120 frames, 5 seconds | 191.9 s |
| [Aurora](gallery/launch-short.mp4) | H.264, 540 × 960, 24 fps, 144 frames, 6 seconds | 244.7 s |

Both demos used `-aa 2 -workers 9`. Each complete stream decoded without reported errors using a separate FFmpeg decoder. Representative decoded frames and contact sheets were visually inspected. Other work was running on the machine at the same time. These measurements are examples, not performance guarantees.

The [Khronos glTF Validator](https://github.com/KhronosGroup/glTF-Validator) version 2.0.0-dev.3.10 reported zero errors and zero warnings on the [animated demonstration](gallery/hello.glb), the animated rocket and a static robot pose. GLB structure was validated programmatically. Appearance in individual third-party viewers was not tested.

## Release boundaries

The portable build is unsigned. Workload and memory increase with resolution, sample count, geometry and exposure settings. Windows encoder limits vary by machine. H.264 output is silent. The program does not require an AI account or connect to a network. No Claude account was used in these tests and no token or credit savings were measured.
