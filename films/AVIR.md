# Avir · native character guide

[Blue Signal](blue-signal.json) is a five-second, 1920 × 1080, 30 fps shot. An adult man spots a light, turns and asks in Hindi “सुनो… वो नीली रोशनी, तुम्हें भी दिख रही है?” The eye movement starts before the head follows. The second blink leads into a question. The final look holds in silence.

## Run the shot locally

Use a Windows x64 build from this checkout. The older downloadable Preview 3 executable predates this importer. The [studio pack](../STUDIO.md#build-from-source) supplies the local OpenGL and speech workers. Keep it beside the new executable. With an existing pack, skip the pack builder. No network, CUDA or paid account is needed to render.

From the repository root, build only if the new executable is missing or out of date. Use fresh output names for each take.

```powershell
go build -trimpath -buildvcs=false -o bin/orbitforge-character.exe .
$of = '.\bin\orbitforge-character.exe'
& $of doctor
$film = 'films/blue-signal.json'
& $of film check $film
if ($LASTEXITCODE) { throw 'Fix the film check first' }
$preview = & $of film preview $film -backend gpu -o out/avir-take01-preview.mp4 | ConvertFrom-Json
if ($LASTEXITCODE -or !$preview.revision) { throw 'Preview failed' }
$preview | Select-Object output, revision, warnings
```

Review the preview and SRT. After approval in the same shell, render the same revision with the same executable and backend.

```powershell
& $of film render $film -backend gpu -approve $preview.revision -stream -o out/avir-take01.mp4
```

`-stream` skips the frame cache. Omit it to retain frames for resume. Use a new preview after any edit to the project, GLB or renderer. `film check` gives the base revision. Use the revision from **preview** for the chosen backend. For CPU rendering, choose `-backend cpu` for both passes. The stylized GPU lighting and background blur differ from the ray tracer.

| Other project | What to inspect |
| --- | --- |
| [Expression reel](avir-expressions.json) | Twelve silent one-second beats at 720 × 720. In order they show neutral, happy, surprised, scared, terrified, angry, suspicious, sad, thinking, shouting, whispering and closed eyes. Compare 3.5 s and 7.5 s with the labels hidden. |
| [Turntable](avir-turntable.json) | One eight-second spin at 600 × 900. Sample at whole seconds for eight views. The shot scales the source to 1.70 m, including hair, and places the soles at y = 0. This is a stationary model inspection. |

## Direct a different performance

Keep the character file beside the film and use its filename on an entry in `shots[].people`. Each person needs a matching cast ID. For a standalone scene use an object with `"shape":"glb"` and the same file and tracks. The original procedural person remains available when the file field is absent.

```json
{
  "id": "avir",
  "file": "avir.glb",
  "joints": {"head": [{"t":0,"rot":[0,0,0]},{"t":0.5,"rot":[-3,-18,2]}]},
  "morphs": {
    "lookLeft": [{"t":0,"value":0},{"t":0.1,"value":0.8},{"t":0.55,"value":0.15}],
    "blink": [{"t":0.7,"value":0},{"t":0.767,"value":1},{"t":0.8,"value":1},{"t":0.9,"value":0}]
  },
  "visemes": [{"t":0,"shape":""},{"t":0.15,"shape":"mbp"},{"t":0.25,"shape":"aa"},{"t":0.55,"shape":""}]
}
```

- Times are increasing shot-local seconds. Joint keys are deltas in local bind space. Rotations use degrees. Use the object's own keys for world motion.
- Morph keys use 0–1 weights and interpolate smoothly. Each named target affects real vertex positions, with normal deltas or recalculated normals. Avoid mixing mutually exclusive expressions at full strength.
- Each speech key names the mouth pose to reach at that time. Enclose the line with empty shapes to close the mouth. Author timings for the actual recording. Adjacent poses crossfade. The speaker's audio envelope gates opening through pauses. There is no automatic Hindi phoneme recognizer. A morph track and a viseme cannot drive the same target.
- For another performance, change the script, render or import the new speech, and retime the mouth keys. Use the dialogue `wav` field for a permitted sibling recording. Avoid carrying these timings to a different take.
- Avir's raw vertical extent is approximately 2.055 m including shoes and hair. For a 1.70 m set use the scale and vertical offset in the turntable project. The two face studies retain their authored camera coordinates.

| Controls | Target names |
| --- | --- |
| Lip closure, open vowels, front vowels, rounded vowels | `mbp`, `aa`, `ee`, `ih`, `oh`, `oo` |
| Teeth against lip, tongue contact, sibilants | `fv`, `tdn`, `sh` |
| Eyes and gaze | `blink`, `eyesWide`, `contract`, `lookLeft`, `lookRight`, `lookUp`, `lookDown` |
| Brows and distress | `browsUp`, `browsDown`, `archLeft`, `worry`, `sweat` |
| Mouth expressions | `smile`, `frown`, `grin`, `gasp`, `fear`, `clench`, `shout`, `aside`, `whisper` |

## Asset and renderer limits

The [model](avir.glb) contains 27 weighted joints, one closed body surface with individual fingers, plus clothing, hair and facial overlays. Each digit has one bone. The 68 primitives total 237,816 triangles, including hidden surfaces. This high-detail model exceeds the suggested 15,000–25,000 triangle character budget. A lower-detail version and crowd benchmarks are still needed before planning a populated highway.

The native importer covers a subset of [glTF 2.0](https://registry.khronos.org/glTF/specs/2.0/glTF-2.0.html). It supports one skinned mesh and one skin, an embedded GLB buffer or a base64 octet-stream in a sibling .gltf, opaque material factors, indexed triangles, position and normal attributes, up to four joint weights, inverse bind matrices, and position or normal morph deltas. Use `mesh.extras.targetNames` for named poses. Missing names default to `target0`, `target1` and so on. Use separate film tracks for animation. Sparse accessors, external buffers, texture rendering, animation clip playback, IK and skinned re-export are outside this implementation. File-backed characters use the local native film route. The restricted interactive preview does not open asset files.

## Provenance and reuse

- **Geometry and animation.** [studio/avir.py](../studio/avir.py) procedurally constructs the original Avir geometry, rig, face targets, hair, clothes and materials using NumPy. The buildings, parapet, moon, stars, lantern, palette, script, camera and motion are original numeric or text assets in the three project files. The original asset content created for these examples is dedicated under [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/), to the extent permitted. This dedication excludes third-party software, weights, user materials and references. No downloaded meshes, photos, textures, logos or frames were incorporated. Rebuild to a new path with `python -B studio/avir.py out/avir-rebuilt.glb`.
- **Speech.** Offline Hindi [hm_omega](https://huggingface.co/hexgrad/Kokoro-82M/blob/main/voices/hm_omega.pt) from [Kokoro-82M](https://huggingface.co/hexgrad/Kokoro-82M), Apache 2.0. The [v1.0 quantized ONNX model and style archive](https://github.com/thewh1teagle/kokoro-onnx/releases/tag/model-files-v1.0) are pinned in [pack.lock.json](../studio/pack.lock.json). The line is synthesized locally with the curious setting, pace 0.96 and warm mastering. No voice cloning or reference recording.
- **Processing.** [eSpeak NG](https://github.com/espeak-ng/espeak-ng) supplies phonemization under GPL-3.0-or-later. The separate [VoiceStudio-derived mastering filter](../studio/voicestudio/README.md) is under AGPL v3. See [runtime notices](../studio/NOTICES.md) for dependencies and redistribution obligations. The native Windows Media Foundation encoder writes H.264 and AAC.
- **Other media.** No music, ambient recordings, other sound effects or embedded fonts. The Hindi SRT contains plain UTF-8 text. The player selects its font. The two diagnostic films have silent tracks.

## One matched night-driving shot

[Driver generator](../studio/driver.py) recreates the cockpit and street, applies one forward lean and solves the two arm chains. [Revised model](../studio/avir_driver.py) reshapes the original control surface and clothes, curves the fingers around the selected rim and sculpts a swept hairline and a graded jaw. The original GLB is copied byte for byte. Both JSON scenes share every value except the GLB filename. This is a still comparison with one hand on the wheel. The earlier Hindi film uses the original model.

Build from this checkout with the existing local studio pack. Use a new destination for every run. NumPy is the same dependency used by the original character authoring script.

```powershell
go build -trimpath -buildvcs=false -o bin/orbitforge-driver-local.exe .
if ($LASTEXITCODE) { throw 'Renderer build failed' }
$take = 'out/driver-review-01'
python -B studio/driver.py $take
if ($LASTEXITCODE) { throw 'Scene generation failed' }
go test . -v -count=1 -run TestDriverContact -args -driver-shot "$take/after.json"
if ($LASTEXITCODE) { throw 'Fix contact before rendering' }
foreach ($model in 'before','after') {
    & .\bin\orbitforge-driver-local.exe gpu "$take/$model.json" -at 0 -o "$take/$model.png"
    if ($LASTEXITCODE) { throw "Render failed for $model" }
}
```

- The GPU reads the optional mesh flag `extras.orbitSoftToon` and uses a wrapped two-step diffuse ramp, a subdued cool rim and authored eye glints. The original shader stays available for unmarked actors. CPU lighting differs.
- `sky.practicals` accepts up to four diffuse bounce sources with a position in metres, a hex RGB colour, a half-power radius and a positive power. These model nearby illumination without individual shadow maps. The dashboard and passing headlights illuminate this shot. Focus and aperture soften the street behind the face.
- The optional contact test measures deformed vertices in this generated scene. It checks the five gripping digits, wheel tube, central cushion and both shoe soles with a 2 mm tolerance. It assumes the generated model's part order, world-aligned floor and cushion. It does not certify continuous collisions, cloth physics, arbitrary targets or moving frames.
- Source assets for the revised actor, pose, vehicle, street, and lights are original to these scripts, under the same CC0 1.0 dedication as the character above. The still is silent. All background elements are geometry. No reference photo, downloaded mesh or video frame is baked into the image.

See [Story readiness](STORY-READINESS.md) for the proposed next test and the distinction between a posed example and reusable acting.
