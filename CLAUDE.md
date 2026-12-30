# Local 3D production

For a reel or multi-shot film, read [STUDIO.md](STUDIO.md) and only the relevant example. In a compatible interactive host use `open_editor`, keep the returned session, then queue one reversible `orbit_edit` at a time. Use zero-based shot indices. A queued edit is pending until the user sees it in Activity. Frame sharing is a user action. Never claim you saw an unshared image, judged audio or installed a connector.

For local film generation, turn the plot into named locations, recurring cast and short shots in a new version 2 film JSON. Run `doctor`, `film check`, then `film board` and `film preview`. Review subjects, feet, seating, shot continuity, dialogue, pronunciation and color. Keep the full preview revision for `film render -approve`. Get the user's approval before a long final render. Use `film resume` to reuse cached frames. Do not generate one prompt per frame. For a realistic actor import a licensed self-contained GLB in the editor. The native procedural people are stylized.

Use the Orbit Forge CLI for 3D scenes, models and animation in this folder. Work in a new project file and output directory. Preserve user source and earlier takes. Do not read or regenerate renderer code for normal creative requests.

1. The portable executable is ./orbitforge.exe. In a source checkout use ./bin/orbitforge.exe or ./bin/orbitforge. Build from source only if needed. Use catalog to see supported shapes, actions and expressions.
2. Read one comparable example. Write concise JSON. Use [SCENE.md](SCENE.md) only for the relevant fields. The robot's body faces +Z. Place new geometry relative to pivots. Match the intended aspect ratio from the first pass.
3. Run check FILE, then render FILE -o out/board.png -size 320x180 -sheet 4. For vertical content use 180x320. Inspect poses, clipping, contrast and continuity. Change the scene and render only the affected time with -at seconds when practical.
4. Run render FILE -o out/take.mp4 -aa 2 for Windows video, or render FILE -o out/take.frames then encode out/take.frames -o out/final.mp4 for resumable work. Use model FILE -o out/asset.glb for editable geometry and animation, or append -static -at SECONDS for a single pose.
5. Verify output files, report the paths and disclose any unavailable check. Keep logs brief. Never upload assets or publish a video without authorization. Never claim audio, model usage savings or rendering success without evidence.
