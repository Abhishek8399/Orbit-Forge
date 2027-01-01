# Orbit Forge Studio

**Turn a script into an animated film on your own computer.** Build and pose a 3D scene, generate Hindi or English dialogue, edit the cut, and export an MP4 or an animated GLB. The Windows app includes its own editor, renderer and offline speech engine.

**[Download Preview 3 for Windows x64](https://github.com/Abhishek8399/Orbit-Forge/releases/download/v2.0.0-preview.3/Orbit-Forge-Studio-Windows.zip)** · [Claude Desktop extension](https://github.com/Abhishek8399/Orbit-Forge/releases/download/v2.0.0-preview.3/Orbit-Forge.mcpb) · [Checksums](https://github.com/Abhishek8399/Orbit-Forge/releases/download/v2.0.0-preview.3/SHA256SUMS.txt) · [All release files](https://github.com/Abhishek8399/Orbit-Forge/releases/tag/v2.0.0-preview.3)

![Orbit Forge timeline with six shots, voice waveforms and the 3D portrait inspector](gallery/cut-room.png)

### Direct a story from JSON · source build

Start with [ACTIONS.md](ACTIONS.md). It covers local setup, every action and camera preset, actor measurements, contact targets, Hindi recordings, native frame sheets, retakes and resume. The [60-second festival story](films/festival.story.json) and [30-second birthday scene](films/secret.story.json) use the same renderer and rig. Edit the story JSON to direct a new film. The source build uses the existing studio pack and Python with NumPy.

```powershell
go build -trimpath -buildvcs=false -o bin/orbitforge-story.exe .
python -B studio/story.py films/festival.story.json --sheet
python -B studio/story.py films/festival.story.json
```

The last command requests a complete local render and uses its own preview receipt. Use `--sheet` to stop before that step. Takes go under `out/stories/`. Downloadable Preview 3 predates this workflow.

### Native speaking character · source build

Use the [Avir guide](films/AVIR.md) to render a five-second Hindi close-up, a twelve-expression reel and a full-body turntable. The new character importer needs a local build of this checkout. The published Preview 3 predates it.

## Start here

1. Download the **Windows ZIP** above. GitHub’s **Code → Download ZIP** contains source files and requires a build. The Windows preview is unsigned. Compare `Get-FileHash .\Orbit-Forge-Studio-Windows.zip -Algorithm SHA256` with the release checksum before opening it.
2. Extract the **whole** archive to a short, writable path. Open the folder containing **Open-Studio.cmd**. Keep the executable, `studio-pack`, HTML and media together.
3. Double-click **Open-Studio.cmd**. Keep the terminal open. If the browser stays closed, open the printed loopback address in Edge or Chrome. Press **Space** to play. Use **Ctrl+C** in the terminal when finished.
4. Try one edit. Select **Arrival**, press **S** inside the shot, then **Ctrl+Z**. Open **Mixer → Voice**, audition a line, insert it and listen. Choose **Collect project** for a portable `.orbit` file. Open **Review**, resolve the warnings and choose **Export → Render master** for a frame-stepped MP4.

The full app targets Windows x64. Use WebGL 2 for interactive 3D, OpenGL 3.3 for GPU film rendering and Windows Media Foundation for native MP4. Run `.\orbitforge.exe doctor` from the extracted folder for a capability report. The CPU renderer can produce stills and frame sequences without GPU acceleration.

## Choose how to work with Claude

| Where you start | What to do | What you can use |
| --- | --- | --- |
| **Claude Code** | Start the session in the extracted folder or the repository root. [CLAUDE.md](CLAUDE.md) gives the local workflow. Grant command access only where appropriate. | Write and validate JSON, build scenes, generate voice, render films and export models. A checkout needs a [source build](STUDIO.md#build-from-source). |
| **Claude Desktop** | Install the included `Orbit-Forge.mcpb` in a compatible Windows client. Follow [Open inside Claude](STUDIO.md#open-inside-claude). | Open an interactive timeline and apply acknowledged edits. The host controls extension availability and permissions. |
| **Local Studio** | Run `Open-Studio.cmd`. | Full local editor, voice generation, shot retakes, MP4 masters and optional LTX video generation. |
| **Standalone HTML or web chat** | Open `Orbit-Studio.html` locally to edit the demo. In chat, share only the relevant JSON or a review image. | The HTML works offline with embedded or imported media. A text-only chat can prepare a project for you to run locally. |

Claude Code reads [project instructions](https://code.claude.com/docs/en/memory) when opening the project. A separate Desktop chat uses the enabled extension. Choose a prompt for your setup.

**Claude Code**

> Make a four-second shot based on films/sky-harbor.json. Change the balloon to indigo and have the pilot raise the beacon earlier. Keep the original. Run the checks, show me a storyboard and a short preview, and export the animated launch GLB. Wait for my review before the full render.

**Claude Desktop**

> Open the Orbit Forge editor. Select Arrival in the sample film and add the caption बारिश आ गई. Confirm each edit through orbit_status, then pause so I can review the frame.

## Paper Studio

Run `orbitforge paper`, or **Open-Paper-Studio.cmd** in the Windows folder. It draws inked 3D films in Chrome on this computer, follows Hindi voices with the lips, makes outdoor sound, checks the movement and joins whole episodes up to 4K. See [Paper Studio](paper/README.md).

## Pick the right starting point

| Goal | Start here | Deliverable |
| --- | --- | --- |
| Tell a story with recurring people, sets, dialogue and subtitles | [First Rain](films/home.json) and [Direct a film](STUDIO.md#direct-a-film) | Film JSON, preview, MP4, SRT and audio stems |
| Animate a wrist, attach a prop or move the camera | [Sky Harbor](films/sky-harbor.json) and [custom performance](STUDIO.md#create-a-custom-performance) | Keyed 3D shot and animated GLB |
| Model an object or export a transparent image | [Scene format](SCENE.md) and [examples](#learn-from-the-examples) | PNG passes, GLB or silent animation |
| Edit a vertical short or import a face | [Timeline and portrait guide](STUDIO.md#watch-the-first-edit) | Edited master and portable project |
| Make narration or improve a recording | [Mixer](STUDIO.md#mixer), [Hindi example](films/voice.json) and [VoiceStudio filter](studio/voicestudio/README.md) | Raw, Studio, Warm or Clear WAV |
| Generate a new video clip from a prompt or a frame | **Edit → LTX** in the local launcher and [LTX setup](studio/ltx/README.md) | A video take with audio. Keep the native project for editable geometry. |

![Scene workspace with editable geometry, materials and animation controls](gallery/scene.png)

[Watch First Rain](gallery/first-rain.mp4) · [Hindi portrait](gallery/portrait.mp4) · [Sky Harbor at 1440p](https://github.com/Abhishek8399/Orbit-Forge/releases/download/v2.0.0-preview.3/Sky-Harbor-QHD.mp4) · [Animated Sky Harbor GLB](https://github.com/Abhishek8399/Orbit-Forge/releases/download/v2.0.0-preview.3/Sky-Harbor.glb)

### What ships in Preview 3

Native 3D, built-in narration and voice finishing work without a paid account or a separate modeling application. Optional VoiceStudio profiles require a running local service and permission to use that voice. Optional LTX-2.5 inference requires additional software, compatible hardware and roughly 66 GiB of separately licensed model files. No model download starts when you open Studio.

This is a developer preview. The [verification report](VALIDATION.md) distinguishes the rendered examples from short 4K encoder tests, a lightweight ten-minute timeline, and simulated integrations. Real LTX inference and a signed-in Claude Desktop session still need hardware and host verification. For known problems and recovery, see [Troubleshooting](STUDIO.md#troubleshooting).

## Original single-scene renderer

![Tavi, a small amber robot waving at a ringed planet](gallery/tavi.png)

[Legacy Windows x64 build](https://github.com/Abhishek8399/Orbit-Forge/raw/v2.0.0-preview.3/downloads/orbitforge-windows-x64.zip) · [SHA-256](https://github.com/Abhishek8399/Orbit-Forge/blob/v2.0.0-preview.3/downloads/SHA256SUMS) · [Watch the robot](gallery/hello.mp4) · [Animated GLB](gallery/hello.glb) · [Vertical rocket launch](gallery/launch-short.mp4)

### Run a single scene

The following commands work in the extracted Studio folder as well as the older standalone renderer. Open PowerShell there. The legacy build only covers the original single-scene commands. Use Preview 3 for film, editor and narration workflows.

```powershell
.\orbitforge.exe catalog
.\orbitforge.exe check examples\hello.json
.\orbitforge.exe render examples\hello.json -size 640x360 -at 1.04 -o out\preview.png
.\orbitforge.exe model examples\hello.json -o out\robot.glb
.\orbitforge.exe render examples\hello.json -aa 2 -o out\movie.mp4
```

The last command renders 120 frames. Start with a small preview on a laptop. Creation is local, outputs never replace existing files and each successful operation prints a short JSON result. A copy of the executable alone can unpack the bundled scenes with `orbitforge.exe init my-project`. Use a new directory name.

### Example prompt for a silent short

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
go build -trimpath -buildvcs=false -o bin/orbitforge-studio.exe .
.\bin\orbitforge-studio.exe check examples\launch.json
```

For the speech and GPU pack, local launcher, optional LTX and connector, follow the [Windows Studio build](STUDIO.md#build-from-source). The Go build alone gives you the engine and embedded editor code.

On Linux or macOS, use `go build -trimpath -buildvcs=false -o bin/orbitforge .` and run `./bin/orbitforge`. The renderer performs no network requests. Only open trusted scene and geometry files, especially when using large meshes or high sample counts.

The [validation notes](VALIDATION.md) describe the tested build and the checks on the supplied demos.
