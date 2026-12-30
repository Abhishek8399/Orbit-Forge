# Orbit Forge Studio · Windows x64 preview

## Start the complete local app

Extract the full Windows x64 ZIP. Run **Open-Studio.cmd** from the extracted directory. It launches the included executable and opens the editor in your browser. You can also run `.\orbitforge.exe studio` in PowerShell. The speech service binds to an ephemeral port on 127.0.0.1 only. Keep the window open and press Ctrl+C to stop it when finished. The local page only accepts voice requests from its own browser origin. Studio has no upload, library browsing or remote desktop endpoint.

### Scene

1. Select **Scene** in the top bar. Use **New scene** for an animated example or select **Reply** on the timeline and choose **Edit this shot in 3D**. The switch keeps the source audio. The live materials and lighting can differ from the rendered movie. Choose **Camera & lights → Use original footage** to switch back.
2. Use **+ Add** for a box, sphere, cylinder, cone, ring, knot or crystal. Select the part in the tree or click it in the viewport. Drag to move it. Shift-drag or select the camera to orbit. Adjust position, rotation and scale. Shape controls provide twist, taper and rounded box corners. Material controls include color, roughness, metallic response, emission and wireframe.
3. Select **Add key**. Scrub to another time in the same clip. Changing a transform records the next key. Choose smooth, linear or hold interpolation. Select a diamond to return to a key. Camera angle, zoom, lighting and expression strength also support keys. Click the play button to review. Splitting keeps the original animation clock.
4. Imported models retain embedded animation and shape controls where present. Use mesh search to isolate or recolor surfaces. The editor operates on objects and materials. It does not provide arbitrary topology editing, skeletal rig construction, sculpt brushes or general physics simulation.

### Mixer

Select **Mixer → Voice**. Enter one line, pick a Hindi or English voice, delivery and pace, then generate. The clip begins at the playhead and is trimmed to the remaining picture duration. Use **Voice → Save** for the complete WAV. New speech is available in the local launcher and the compatible desktop connector. The standalone HTML can play, import and mix existing recordings without a service.

Click a video, image or recording in Media to place it at the playhead. Drag the layer to reposition it or drag either end to trim. Use Tracks for level, pan, fades, mute, solo, overlay positioning and splitting. Choose the active layer by name when clips overlap. Extra layers use absolute timeline times. If the underlying picture is shortened, run Review for layers outside the cut. **Levels** adjusts the included film's dialogue and effects separately from the extra tracks.

Save edit embeds up to 9 MB of referenced generated WAVs. Larger generated takes are downloaded separately. Preserve the original media and all separate WAVs alongside the project. Saved live film shots require the same layered HTML for reopening.

To prepare a custom interactive shot, use `.\orbitforge.exe editor -movie out\review.mp4 -film films\home.json -layers -o out\editable.html` after rendering its matching preview. The optional layer data contains animated shot meshes and two stereo stems. It has a 128 MiB source budget. Use shorter sequences for long films. The lightweight chat demo starts with ordinary footage. Scene creation and GLB import also work in that view.

## Watch the first edit

Extract the complete Windows ZIP to a short, writable path. Open **Orbit-Studio.html** in Edge or Chrome with WebGL 2 enabled. It opens on a talking 3D portrait. Press Space and try **3D → Orbit** while it speaks. Scrub to the beginning for a five-shot Hindi short. The portrait and the five-shot film are separate demonstrations. The standalone file embeds its own media and works offline.

1. Pick a thumbnail or click the ruler. Use the frame arrows for precise positioning. **S** splits, **I** and **O** trim to the playhead. The arrows beside Trim reorder clips. Ctrl+Z undoes and Ctrl+Y redoes.
2. Switch between a vertical reel and a landscape film above the preview. Check safe areas before placing text. Adjust framing, motion and color per clip. Add a title, a background color or image, a foreground image and recorded sound. The timeline shows picture, titles and audio.
3. Use **Import** for your own footage, photos, audio or self-contained GLB files. Check the selected take in **3D** for available motion and expression controls. A model needs matching animation tracks or morph targets for those features. The supplied portrait has 26 shape controls, simulated blinks and audio-driven mouth movement. It has no body skeleton. Mouth amplitude approximates speech. It does not resolve individual phonemes.
4. **Review** checks the cut for common problems. Play through the transitions with headphones. Verify pronunciation, subtitle timing, crop, gaze and seats. The camera icon saves a PNG. **Export** records the current edit in real time using the browser's MP4 or WebM capability. Keep the window visible. Busy hardware can drop frames.
5. **Save edit** downloads a JSON project. Preserve your original media with unchanged, unique filenames. Reopen it by importing the originals together with the JSON. Files embedded in this HTML are already available. The project file contains editing decisions and references, without copies of your footage.

**Acting** changes the source performance in a film project. Changes to a filmed gesture, camera or line require rendering again. In the connected editor use the preview action. In the standalone editor choose **Save 3D project**, render the resulting film with the commands below and create a new linked editor. Preserve a copy of the existing cut before changing shot durations. A film render exports the 3D shots. Use the editor export to include your timeline cuts, titles and added layers.

## Open inside Claude

Use [Claude Desktop extensions](https://github.com/anthropics/mcpb) on Windows x64 in a host that supports local binary extensions and [interactive connectors](https://support.claude.com/en/articles/13454812-use-interactive-connectors-in-claude). Review the unsigned package before installing. In Claude Desktop settings, look for Extensions, then the option to install a local extension. Choose **Orbit-Forge.mcpb**, inspect the permissions and enable it if allowed. Keep any organization security policy in place. Installing a connector is a separate step from opening the standalone HTML file.

Try this request in a new conversation with the extension enabled.

> Open the Orbit Forge editor with open_editor. Select the arrival shot. Set a Hindi caption saying बारिश आ गई. Leave the timeline paused so I can watch the change. Wait for me to review it before exporting.

The local server exposes a single active edit session over standard input and output. A compatible host displays the editor in chat. It starts with the five-shot film. Import **portrait.glb** and **hindi.wav** from the Windows ZIP to work with the detailed face. The mesh stays out of the model's conversation. An edit requested with `orbit_edit` is queued. Pause playback and check **Activity** for confirmation. Opening a fresh session replaces the old one. Only share a review frame when you intend the host to receive it. Your chat request, tool arguments and shared frame are subject to the host's data practices.

If the client only shows text, blocks local packages or lacks interactive views, open **Orbit-Studio.html** separately. A local Claude Code session with permission to run commands in the extracted folder can use **CLAUDE.md** and the same renderer. A browser-only chat cannot launch this Windows executable on its own.

## Direct a film

Run PowerShell in the extracted folder. Keep **orbitforge.exe**, **studio-pack** and **first-rain.mp4** together. The pack runs local Kokoro speech through ONNX Runtime on CPU and an OpenGL 3.3 rasterizer on the graphics driver. No online rendering or voice account is needed. Run the diagnostic before a long job.

```powershell
.\orbitforge.exe doctor
.\orbitforge.exe film check films\home.json
.\orbitforge.exe film board films\home.json -o out\board.png
.\orbitforge.exe film preview films\home.json -o out\review.mp4
.\orbitforge.exe editor -film films\home.json -movie out\review.mp4 -reel -o out\cut.html
```

Check synthesizes uncached lines to establish real timings. Inspect the storyboard, the reduced-size movie and its subtitle file. Copy the complete revision printed by preview. Only after accepting this take, replace REVIEWED_REVISION with that value.

```powershell
.\orbitforge.exe film render films\home.json -approve REVIEWED_REVISION -o out\master.mp4
.\orbitforge.exe film model films\home.json -shot sit -o out\seat.glb
.\orbitforge.exe film audio films\home.json -o out\stems
```

Use a new output name for each version. Keep the reviewed preview and the same cache. For interrupted work, use `film resume` with the reviewed revision and a new MP4 name. Check free disk space first. Cached PNG frames for a long high-resolution movie can occupy many gigabytes. Choose `-cache PATH` consistently to switch drives, or `-stream` for one-pass video without reusable frames. Use `-backend gpu` or `-backend cpu` when comparing renderers. Their lighting and shadows differ. Use the same renderer for review and final delivery.

### Make a new story

Copy **films/home.json**. Name recurring actors in `cast`, locations in `sets`, then build `shots` from short beats using existing IDs. Set width, height and fps for the delivery format. Start with a few representative shots. Reuse locations and let the engine generate the intervening frames. For a long film, review scene groups before committing to the full timeline.

- **Blocking** uses metres with Y up. Walk and run follow local +Z. Use `travel`, `until`, timed `cues` and `look` for direction. A seated actor references a named, level, unscaled chair or sofa in the set. Place one actor on each seat. The built-in actors use procedural joints and seated leg positioning. Inspect intersections with unrelated furniture, clothing and other people yourself.
- **Dialogue** uses a speaker ID and text. Use `spoken` to change pronunciation without changing the displayed transcript. An optional `wav` is a neighboring PCM16 recording, mono or stereo, at 48 kHz. Omit the shot duration for automatic dialogue fitting. Control pacing, pauses, pitch, gain and pan per line. Subtitles are separate SRT files. For visible titles in a browser export, use the Title panel.
- **Voices** include Hindi hf_alpha, hf_beta, hm_omega and hm_psi, US English af_heart, af_bella, af_sarah, am_michael, am_adam and am_echo, and UK English bf_emma and bm_george. Listen to **Voice-audition.wav** with the matching SRT. The Listening folder contains a 120-prompt evaluation project, blank scores and an answer key. Rate pronunciation, consistency and emotional delivery before choosing a voice.
- **Models and sets** use the original [scene controls](SCENE.md) and the film examples. The native people, houses, vehicles and trees are stylized. Use self-contained, licensed GLB assets for higher-detail subjects in the browser. External model resources, Draco and KTX2 are unsupported. The native renderer does not convert an imported portrait into a rigged full-body actor.

## Build from source

Use Go 1.22 or compatible on Windows x64. The Go build embeds the checked-in editor bundle. For a new studio pack use Python 3.10+ and internet access during assembly. The builder verifies pinned inputs. The preview runtime then works offline.

```powershell
go test ./...
go vet ./...
go build -trimpath -buildvcs=false -o bin/orbitforge-studio.exe .
python -B studio/build_pack.py
python -B studio/portrait.py
.\bin\orbitforge-studio.exe doctor
```

For the connector, render **films/home.json** to **out/check-preview.mp4** with `film preview` before running `python -B studio/package.py bridge out/release`. For a direct `mcp` run place a copy of that movie beside the executable as **first-rain.mp4**. The separate `release` stage packages the reviewed gallery, audition and standalone assets from the paths listed in **studio/package.py**. The source ZIP omits build outputs, the legacy binary download and the studio runtime. Use the Windows ZIP for a ready-to-run copy.

To rebuild the browser renderer after editing **editor/model.mjs**, install the build-only dependencies into **out/editor-build** with `npm install --prefix out/editor-build --ignore-scripts --no-audit --no-fund --save-exact three@0.180.0 esbuild@0.25.12`, then run `node studio/bundle.cjs`. The browser checks in **checks** require Playwright and Edge. See [verification](VALIDATION.md) for the scope of the checks.

## Credits and distribution

The editor bundles [Three.js](https://github.com/mrdoob/three.js/tree/r180) and [meshoptimizer](https://github.com/zeux/meshoptimizer) under their MIT licenses. The portrait uses the CC0 Vitruvian character assets by Sean Buckley, Olaf Delgado-Friedrichs and CharMorph contributors from [VitruvianGodot](https://github.com/ibrews/VitruvianGodot/blob/2465c56979d6d6bcd172c9f08ab1cf016c7f6714/NOTICE.md), with a locally constructed high collar. The studio pack includes third-party notices and license texts. Read **studio/NOTICES.md** in the source or **studio-pack/NOTICES.md** in the Windows edition before redistributing any bundled runtime, including its eSpeak NG components. Both native packages are unsigned developer previews.
