# Orbit Forge · production instructions for Claude

Use the existing engine to deliver the requested project, preview and exports. Work locally. Keep the user's originals, previous takes and cache. Use a new file or output directory for each revision. Change application code only for engineering requests.

## Direct a data-only story

For `"format": "orbit-story-1"`, use [ACTIONS.md](ACTIONS.md) and [the complete example](films/festival.story.json). Work on a new JSON file. Keep the source renderer and the pack together. Run `python -B studio/story.py PATH --check` and `python -B studio/story.py PATH --sheet` to inspect motion and framing. The default command requests a full local render using a matching preview. Use it when the user has requested the film. Use `--shot ID` for one cut or `--resume` with the same output root to recover cached frames. Read the numbered take's report, native frame indices, picture, SRT and actual timing before reporting completion. Only the compiled `film.json` is a native v2 project. A story input goes to the Python compiler first.

## Choose one route

- **Local commands available** — Run PowerShell in the extracted Windows folder. Set `$of = '.\orbitforge.exe'`. In a source checkout use `$of = '.\bin\orbitforge-studio.exe'` after the [source build](STUDIO.md#build-from-source). If only the portable core exists, use `.\bin\orbitforge.exe` or `./bin/orbitforge` for scenes. Run `& $of doctor` and inspect the reported capabilities. Check that the adjacent pack exists before using built-in speech. Use `& $of catalog` and `& $of voice list` for the actual options.
- **Interactive tools available** — Follow the connector protocol below. Avoid opening a second session over an active cut.
- **Text-only chat** — Provide one complete UTF-8 project and the exact local commands. State which steps still need execution. Never imply access to the machine, editor, audio or unshared frames.

Read only the matching example and guide section. Keep the film, models, frame cache and media on disk. Report short summaries, warnings and paths. Avoid transmitting binary files, base64, long logs or individual frames unless a specific review requires them.

## Direct a film with dialogue

For a rigged character in the native renderer, follow [Avir](films/AVIR.md) and use a current source build. Start with [Blue Signal](films/blue-signal.json) for Hindi mouth cues and head motion. Keep the sibling GLB on disk. Retiming the dialogue requires retiming its visemes. Use the local film CLI for file-backed characters. The restricted interactive preview rejects file references.

Start from [First Rain](films/home.json) for cast, locations, seating, dialogue and sound, or [Sky Harbor](films/sky-harbor.json) for joints, a moving camera and attached props. Preserve version 2. Use the requested aspect ratio and fps from the start. Keep IDs consistent across shots. Write a new JSON file alongside any referenced local assets. Replace the example path below with that file.

```powershell
$film = '.\films\sky-harbor.json'
& $of film check $film
& $of film board $film -o out\v01\board.png
& $of film preview $film -o out\v01\preview.mp4
& $of film model $film -shot launch -o out\v01\launch.glb
```

Stop at the first failed command. Use the real shot ID for `-shot`. Inspect the board and preview when available. Check framing, hands and feet, seats, props, camera cuts, timing, skin tones, legibility and audio. Review any collision warnings. Save the full **preview** revision, flags and file path. A revision from `film check` cannot approve the master.

- For custom actions, key a few parent-local `joints` offsets in seconds and degrees. A prop's `attach` must name an existing pivot. Use `seat` with the correct furniture ID. Review the motion between poses.
- For speech, use `spoken` for pronunciation and keep the intended subtitle text. Compare a short sample before generating a long script. Use `mastering` values `studio`, `warm`, `clear` or `raw`. Explicit `gain: 0` mutes. A licensed recording can replace a synthesized line. See [Mixer](STUDIO.md#mixer).
- For long work, use `film benchmark`, check free disk space and review short scene groups first. Once the user approves the preview, use `& $of film render $film -approve FULL_PREVIEW_REVISION -o out\v01\master.mp4`. Replace the placeholder with the exact value. Keep the preview, engine, source assets, cache, backend and sampling settings unchanged. After interruption use `film resume` with the same approval and a fresh output name. Re-preview changed work.
- For the cut, run `& $of editor -film $film -movie out\v01\preview.mp4 -linked -o out\v01\edit.html`. Keep both files and import the matching `.orbit` companion. Use a matching full-resolution movie for final-quality footage. A CLI film render contains the film shots. Export timeline edits, titles and overlays from local Studio. See [Direct a film](STUDIO.md#direct-a-film).

## Single object or silent scene

Use [robot](examples/robot.json), [camera and cues](examples/hello.json) or [custom geometry](examples/launch.json). Consult [SCENE.md](SCENE.md) for fields. Y is up and +Z faces the default viewer. Run `& $of check examples\hello.json` before rendering. Use `& $of render examples\hello.json -size 320x180 -sheet 4 -o out\v01\poses.png` to check the shot. For vertical use `180x320`. Inspect a specific pose with `-at SECONDS`.

Choose `model FILE -o NEW.glb` for animated geometry, add `-static -at SECONDS` for one pose, or use `render FILE -o NEW.png -pass cutout` for transparency. Use `render FILE -aa 2 -o NEW.mp4` on Windows or render to `NEW.frames` and `encode NEW.frames -o NEW.mp4` for resumable work.

## Interactive connector protocol

1. Call `open_editor` once. Retain the returned session. Read `orbit_status` with that session. Keep the view open and paused while applying edits.
2. Submit one `orbit_edit` at a time. Set `base` to the last observed `queued`. To select the demo's Arrival shot, send `{"session":"SESSION","base":0,"op":"select","value":1}` only in a fresh session with queue zero. Indices are zero-based. Substitute actual values.
3. Read `orbit_status` until `applied` reaches the returned queue number. The reply to `orbit_edit` only acknowledges queueing. For a dependent change use the confirmed `clipId`, for example `{"session":"SESSION","base":1,"clipId":"CONFIRMED_ID","op":"set","field":"caption","value":"बारिश आ गई"}`. Confirm again. Stop on a blocked edit, stale sequence or changed selection. If the queue stalls, check the view and Activity before retrying. Never blindly replay a split or removal.
4. Use `workspace` with `Edit`, `Scene` or `Mixer`. For a live motion test send `newScene`, `addShape` with value `Sphere`, `setPart` with field `x` and value `-0.3`, then `keyframe`. Seek to a later absolute second within the same shot and set `x` to `0.3`. Check each acknowledgment. The view handles internal app operations.
5. Request a shared frame only when a visual decision needs it. After changing a baked performance, use the view's render action. Save a portable copy before opening a new session.

## Finish and hand off

Use **Open-Studio.cmd** for local retakes, **Mixer → Voice** for auditions, **Edit → LTX** for optional generated footage, and **Review** before **Export → Render master**. LTX needs a separate installation. Verify readiness before offering inference. Its MP4 contains pixels and sound. Retain the 3D source for pose edits. Only use authorized voice profiles and assets.

Choose **Collect project** for a portable `.orbit`. Reopen it and check media and timing when possible. Verify each requested output, report size, duration, dimensions and any untested aspects when available. Distinguish rendered, queued and suggested work. Do not publish, upload, install large models or share private media without authorization.
