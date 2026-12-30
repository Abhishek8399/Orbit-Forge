# Orbit Forge

**Write a scene once. Render images, animation and editable 3D models on your computer.**

**[Download Orbit Forge Studio for Windows x64](https://github.com/Abhishek8399/Orbit-Forge/releases/download/v2.0.0-preview.2/Orbit-Forge-Studio-Windows.zip)** · [All downloads and checksums](https://github.com/Abhishek8399/Orbit-Forge/releases/tag/v2.0.0-preview.2)

Extract the ZIP and launch **Open-Studio.cmd** for the complete local editor with voice generation. To try the editor without launching an executable, open **Orbit-Studio.html**. The **Edit**, **Scene** and **Mixer** workspaces share a single timeline and undo history.

![Orbit Forge Scene workspace with editable geometry and material controls](gallery/scene.png)

Choose **Scene → New scene** to build with seven mesh primitives. Move the playhead between keyframes and edit a transform for live animation. Choose **Mixer → Voice** for Hindi or English narration. The renderer and editing workspaces run inside Orbit Forge without a separate modeling or video application.

The **2.0 preview** adds an interactive video and 3D editor, an MCP Apps connector, a multi-shot film compiler, local Hindi and English speech, a GPU rasterizer and native stereo MP4 delivery. The original Go CPU renderer and scene commands still work. The optional Windows studio pack supplies offline speech and GPU support.

![Orbit Forge Cut Room showing a detailed 3D portrait, six shots, controls and a sound waveform](gallery/cut-room.png)

**Start with [the Studio guide](STUDIO.md).** Watch [the Hindi portrait](gallery/portrait.mp4) or [First Rain](gallery/first-rain.mp4). The [five-shot source project](films/home.json) demonstrates set reuse, standing, sitting, camera changes, dialogue and sound effects.

## Original single-scene renderer

![Tavi, a small amber robot waving at a ringed planet](gallery/tavi.png)

[Windows x64 portable build](downloads/orbitforge-windows-x64.zip) · [SHA-256](downloads/SHA256SUMS) · [Watch the robot](gallery/hello.mp4) · [Animated GLB](gallery/hello.glb) · [Vertical rocket launch](gallery/launch-short.mp4)

## Start on Windows with the version 1 download

Extract the portable ZIP to a writable folder. Open PowerShell in that folder. No administrator rights, paid service, graphics driver setup or package manager is required to run the portable build. The downloadable executable is unsigned. Verify its archive against the checksum or build it yourself from source.

```powershell
.\orbitforge.exe catalog
.\orbitforge.exe check examples\hello.json
.\orbitforge.exe render examples\hello.json -size 640x360 -at 1.04 -o out\preview.png
.\orbitforge.exe model examples\hello.json -o out\robot.glb
.\orbitforge.exe render examples\hello.json -aa 2 -o out\movie.mp4
```

The last command renders 120 frames. Start with a small preview on a laptop. Creation is local, outputs never replace existing files and each successful operation prints a short JSON result. A copy of the executable alone can unpack the bundled scenes with `orbitforge.exe init my-project`. Use a new directory name.

## Use it with Claude

Give a local coding assistant access to the extracted folder and the ability to run the program. [CLAUDE.md](CLAUDE.md) is a short command reference. The engine works independently of any assistant. A hosted chat without local command access can still write JSON for you to save locally.

> Create a 5-second vertical 3D short with Orbit Forge. Use a teal robot that notices the camera, waves and looks surprised. Start from examples/robot.json and save my version separately. Frame the hands as well as the head. Check a four-panel preview and fix any clipping. Return a silent MP4 and animated GLB. Keep the engine code unchanged.

For a new custom prop, ask for a small scene using [the scene format](SCENE.md). Give the assistant a file path or the compact JSON and a low-resolution preview. Avoid pasting renderer source or frame data into a conversation. The renderer handles geometry, visibility, light, shading and all the frames locally. Actual model usage depends on the assistant, the prompt and revisions.

## Learn from the examples

| Scene | What to change |
| --- | --- |
| [Robot](examples/robot.json) | Start with one line. Change the action, coat, expression or lens. |
| [Hello](examples/hello.json) | Time a performance with cues, keyframed camera motion and an orbiting moon. |
| [Launch](examples/launch.json) | Modify the custom radial hull, external [fin](examples/fin.obj), repeated fasteners, lens and timed launch. |
| [Spin](examples/spin.json) | Build an object with nested rotations and a continuous camera orbit. |

<img src="gallery/aurora.png" alt="Red and ivory miniature rocket designed from a lathed profile, imported fins and arrays of rivets" width="400">

## Choose the output

```powershell
# Four low-cost views of the animation. Each panel is 360 by 202.
.\orbitforge.exe render examples\hello.json -size 360x202 -sheet 4 -o out\shots.png
# High quality still, 16 rays per pixel before shadows and reflections
.\orbitforge.exe render examples\launch.json -at 0.17 -aa 4 -o out\rocket.png
# Isolated art for compositing
.\orbitforge.exe render examples\robot.json -at 0.42 -pass cutout -aa 3 -o out\sticker.png
# Static, editable 3D object at a selected pose
.\orbitforge.exe model examples\robot.json -static -at 0.42 -o out\sticker.glb
# 9:16 video excerpt
.\orbitforge.exe render examples\launch.json -size 540x960 -from 2 -to 4 -aa 2 -o out\launch.mp4
```

### Resume an expensive shot

```powershell
.\orbitforge.exe render examples\hello.json -size 960x540 -aa 2 -workers 6 -o out\take.frames
.\orbitforge.exe encode out\take.frames -o out\take.mp4
```

Repeat the render command after interruption. Matching frames are checked and reused. The scene, local OBJ inputs, renderer executable and render settings identify a take. A worker-count change is safe. For a new scene or quality setting choose another directory. A modified frame stops reuse. Move that PNG and its matching receipt aside together to regenerate it. Use one writer per output directory and keep source assets stable during a render. Only the frame-directory workflow resumes. Direct MP4 writes restart from the beginning.

## Single-scene performance and scope

- The renderer uses a two-level bounding volume hierarchy. Mesh acceleration data is shared while instance transforms change. Primary, visibility and reflection rays run on CPU workers. Contact shading is screen-space. The key light casts shadows and the fill and rim are analytic studio lights.
- Preview with `-aa 1 -bounces 0 -ao=false`. Final stills often benefit from `-aa 3` or `-aa 4`. Doubling both dimensions quadruples pixel work. Doubling the AA value also quadruples primary samples. Use `-workers 4` to leave CPU capacity for other tasks. Use the separate `gpu` or `film` commands for OpenGL.
- For very large images, allow about 60 bytes per pixel for contact shading plus geometry and encoder buffers. Switch off AO to lower memory use. Test the target video dimensions and frame rate with a short segment first. The installed encoder decides which combinations it supports.
- Windows x64 uses [Microsoft Media Foundation](https://learn.microsoft.com/en-us/windows/win32/medfound/tutorial--using-the-sink-writer-to-encode-video) for silent H.264 MP4. Systems without the media components can still export models, PNGs and frame sequences. Other platforms can compile the portable core.
- GLB output uses [glTF 2.0](https://registry.khronos.org/glTF/specs/2.0/glTF-2.0.html) with rigid transform animation, hierarchy, camera pose and PBR material factors. A viewer supplies its own lighting. The procedural sky, reflections, contact shading, motion blur and changing field of view are native render effects. OBJ input provides geometry and normals. The editor additionally plays textured and skinned GLBs. The film workflow handles audio.

## Build and verify from source

Use a supported Go toolchain compatible with Go 1.22 or later. There are no third-party Go modules.

```powershell
go test -count=1 ./...
go vet ./...
go build -trimpath -buildvcs=false -o bin/orbitforge.exe .
.\bin\orbitforge.exe check examples\launch.json
```

On Linux or macOS, use `go build -trimpath -buildvcs=false -o bin/orbitforge .` and run `./bin/orbitforge`. The renderer performs no network requests. Only open trusted scene and geometry files, especially when using large meshes or high sample counts.

The [validation notes](VALIDATION.md) describe the tested build and the checks on the supplied demos.
