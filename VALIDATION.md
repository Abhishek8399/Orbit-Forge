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
