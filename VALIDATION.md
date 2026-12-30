# Orbit Forge Studio 2.0 preview verification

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
