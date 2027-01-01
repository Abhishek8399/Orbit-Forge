# Paper Studio

Draws the Paper Thrill films on this computer. Start it with **Open-Paper-Studio.cmd** and keep its windows open.

- `films/NAME/main.js` is a film: cast, set, acting, cameras, voices and sound.
- `engine/` is shared by all films: pencil look, people, faces, acting, checks and the sound desk.
- `jobs/` is where Claude leaves work. One JSON file is one job. Each job runs once, results go to `results/JOB/`.
- `out/` has finished videos. Nothing there is overwritten.
- `notes.jsonl` has the notes written in the studio window.

## Jobs

Every job has `film` and `do`. Optional `w` sets the picture width (16:9).

| do | options | result |
|---|---|---|
| `info` | | length, shots, lines |
| `sheet` | `per`, `from`, `to`, `shots`, `times`, `cols`, `rows`, `tile`, `crop` [x, y, w, h as 0 to 1] | numbered picture sheets |
| `sheet` with `cams` | list of `pos`, `tgt`, `fov`, `t` | free camera: walk round and look at any object |
| `still` | `times`, `w` | full pictures |
| `check` | `from`, `to` | faults in hands, feet, heads, jolts, camera, and vehicles touching anything |
| `steady` | `times` | share of the picture that flickers with a locked camera |
| `speed` | `w` | milliseconds per picture |
| `sound` | | mixed WAV at -13.5 LUFS |
| `lips` | `only` (line ids), `per`, `tile` | how well each mouth follows its voice, and close-up faces |
| `review` | `what` from `sound`, `lips`, `check`, `sheet`; `only` (scene numbers), `shots` | everything at once for a whole episode, in `review.json` |
| `episode` | `w`, `name` | all scenes of `films/NAME/episode.json`, joined into one video. Ten-second pieces are kept, so it continues after a power cut |
| `video` | `w` 1920, 2560 or 3840, `from`, `to`, `mbps`, `name`, `silent` | MP4 in `out/` |

Jobs can only choose from this list. They cannot start programs or reach other folders.

## Updates

Put a zip with `app/`, `engine/`, `lib/` or `films/` inside into `inbox/`. It is unpacked between jobs. Programs and other folders are refused.

## Sound

`engine/worldsound.js` makes every outdoor sound itself: wind, rustling crops, crickets, frogs, dogs, owl, train, temple bell, crowd, scooty, cycle, sizzling oil, fire, footsteps on five surfaces, buffalo, horse, fireworks, phone. `place('field' | 'bazaar' | 'lane' | 'wedding')` mixes a whole location. `polish()` cleans a voice recording.

## Lips

`engine/lips.js` reads the Hindi text, finds each sound in the real recording and moves the mouth from that.
