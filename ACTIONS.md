# Direct an Orbit Forge story

Edit a UTF-8 story file to choose the cast, places, blocking, dialogue and shots. The compiler creates licensed local models, solves poses and builds an ordinary Orbit Forge v2 project. The renderer makes the picture, mixes audio, writes H.264/AAC and saves a Hindi SRT sidecar. Use [The Festival Light](films/festival.story.json) for a four-person, 60-second example. [A Little Secret](films/secret.story.json) tells a different 30-second story with an orbit, a gift, a handoff and a seated reaction.

## First run on Windows x64

Use a source checkout, Go 1.22 or later, Python 3.10 or later, and NumPy with `unwrap(period=...)` support. Use the matching [local studio pack](STUDIO.md#build-from-source) for offline Hindi speech and GPU rendering. An existing compatible pack at `bin/studio-pack` can be reused. Initial pack setup downloads the pinned runtime components. The story command needs no paid API, DCC application, online model call or FFmpeg installation. This workflow uses the existing Windows Media Foundation encoder.

```powershell
go build -trimpath -buildvcs=false -o bin/orbitforge-story.exe .
if ($LASTEXITCODE) { throw 'Native build failed' }
python -B -c "import numpy as np; print(np.__version__)"
if (!(Test-Path bin/studio-pack/pack.lock.json)) { python -B studio/build_pack.py }
.\bin\orbitforge-story.exe doctor
```

Run one command to check and render the complete story.

```powershell
python -B studio/story.py films/festival.story.json
```

The full command checks the scene and speech, measures real audio spans, fits mouth keys, renders a frame sheet and a preview, then passes that preview's revision to the native master render. It verifies the frame counts and revision. It does not pause for a manual review. For review before committing GPU time, start with `--sheet`.

| Need | Command |
| --- | --- |
| Validate the cast, actions, cameras, recordings and native film | `python -B studio/story.py films/festival.story.json --check` |
| Sample both sides of every cut and every whole second | `python -B studio/story.py films/festival.story.json --sheet` |
| Render only the named cut in a new take | `python -B studio/story.py films/festival.story.json --shot rolling` |
| Recover after interruption | `python -B studio/story.py films/festival.story.json --resume` |
| Use the same cache to recover a single cut | `python -B studio/story.py films/festival.story.json --shot rolling --resume` |
| Make another story | `python -B studio/story.py films/secret.story.json` |
| Use an explicit output root | `python -B studio/story.py films/secret.story.json --out out/my-reel` |

Every run creates a new numbered take under `out/stories/<input stem>/` or the chosen output root. Keep the sibling `cache/` folder for local speech, casts, receipts and frame reuse. Preview and master sizes have separate frame caches. Resume rebuilds the timeline and re-encodes from verified cached PNGs, rendering missing or changed frames. It does not append to a partial MP4. Use the same renderer, source assets, output root and settings. A long film may consume several gigabytes. Use a different root for an intentional cold render. Use `--backend cpu` with a compatible local build if necessary. CPU lighting differs.

A complete take contains `film.json`, the sibling GLBs, any supplied WAVs, `frames.png`, `sheet.json`, `preview.mp4`, `story.mp4` and subtitles when there is speech. A selected cut uses its ID as the movie filename. `blocking.json` is the intermediate timing pass. `check.json` gives the speech spans. In `sheet.json`, `sample_frames` lists zero-based indices in reading order, at most five columns. Blank end cells are padding. The sheet is rendered from the same shot data at a smaller size. The native sheet limit is 512 samples and 32 megapixels. Split longer productions into reels. `report.json` records warnings, full workflow wall time and master elapsed seconds divided by actual film duration. Compare like-for-like cache hits using `reused_frames`.

## A complete small film

Save the following as `my-story.json` and run `python -B studio/story.py my-story.json`. The `orbit-story-1` source goes through this compiler. Native `film check` expects the compiled v2 file.

```json
{
  "format": "orbit-story-1",
  "title": "घर वापसी",
  "width": 1280, "height": 720, "fps": 16, "detail": 18,
  "cast": {"kaka": {"role": "elder", "height": 1.69}},
  "sets": {
    "hall": {
      "place": "home",
      "objects": {"bench": {"kind": "seat", "pos": [0, 0.39, 0]}}
    }
  },
  "shots": [{
    "id": "welcome", "set": "hall", "seconds": 6,
    "people": {"kaka": {
      "pos": [0, 0, 0.306], "yaw": 0,
      "actions": [
        {"do": "sit", "target": "bench", "at": 0.2, "duration": 1.35},
        {"do": "joy", "at": 1.7, "duration": 3.9},
        {"do": "talk", "at": 2, "duration": 2.9}
      ]
    }},
    "camera": {"preset": "push-in", "target": "kaka", "angle": 21, "distance": 2.75},
    "dialogue": [{"speaker": "kaka", "at": 2, "text": "आओ, घर आ गए।", "emotion": "warm"}]
  }]
}
```

Use unique ASCII identifiers starting with a letter, then letters, digits, hyphens or underscores, up to 48 characters. Hindi is welcome in the title and dialogue. Coordinates are metres in `[x,y,z]`, up is +Y and forward is +Z. Positive yaw in degrees turns towards +X. Times are shot-local seconds. Use positive durations ending inside the shot. Actions default to time zero and the remaining shot length. Shots last 0.25 to 60 seconds and contain a whole number of frames. Use 8 to 60 fps, even dimensions and 1 to 128 shots within the native 16 MiB project limit. The examples use 1280 × 720 at 16 fps for local iteration. Increase frame rate for smoother movement. Rendering and sheet sampling both use the selected timeline.

## Cast and continuity

| JSON member of `cast` | Default stature | Local Hindi voice | Visual cues |
| --- | --- | --- | --- |
| `"kaka":{"role":"elder"}` | 1.69 m | hm_psi | Shyam Kaka, silver hair, moustache and round glasses |
| `"meera":{"role":"woman"}` | 1.63 m | hf_alpha | Bun, bindi and earrings |
| `"arun":{"role":"man"}` | 1.78 m | hm_omega | Swept locks and shaded beard |
| `"tara":{"role":"girl"}` | 1.26 m | hf_beta | Pigtails and ribbons |

Override `height` from 1.0 to 2.1 m, `voice`, and `skin`, `coat`, `trim` or `hair` with six hexadecimal digits without a hash. For example, use `{"role":"woman","height":1.65,"coat":"466ab0","trim":"f4bb55"}`. Every preset uses 27 shared named joints and 36 shared morph channels. Stature scales the entire bind pose. The face rigs share topology and proportions. These are stylized actors with one bone per digit and authored hand shapes. They cannot replicate every person's face or grip an arbitrary object.

The keys under `people` reference `cast`. Set `pos` at the floor point between the feet. To begin seated use `{"seated":"bench","actions":[]}`. Every shot has independent starting poses. Repeat the previous shot's endpoint, held object, costume and eye line when you want continuity. A voice can be heard from off camera. There is no automatic state transfer across cuts.

## Places and targets

Put named locations under `sets`. Add targets under the location's `objects` or under the shot's `objects` to add or replace an entire target for only one cut. A target never needs Python code.

| Set or target | Example | Limits and placement |
| --- | --- | --- |
| Home | `{"place":"home","objects":{"stairs":{"kind":"stairs","pos":[-2,0,-1],"tread":0.35,"rise":0.13,"count":5},"door":{"kind":"door","pos":[0.9,0,-2.7]}}}` | Cutaway room with an open camera side, a single working rear doorway and separate staircase. Keep the lens between the side walls. |
| Village road | `{"place":"village","objects":{"bus":{"kind":"van","pos":[0,0,0],"yaw":90}}}` | Road along X with homes, roofs, trees and fences. Keep the camera inside the clear road corridor. No autonomous traffic. |
| Van interior | `{"place":"van","speed":3.6,"time":"day","objects":{"wheel":{"kind":"wheel","pos":[0,1.074,0.545]}}}` | One driver for the full cut. Omit `time` for night. The cabin follows the driver's origin, yaw and scale. Wheel hub coordinates are in cabin bind space. Positive road speed scrolls scenery. |
| Van exterior | `{"kind":"van","pos":[0,0,0],"yaw":90,"depth":3.9,"panel":1.04}` | Ground centre, 3.2 to 5.5 m long. Push from the rear. This is a separate exterior model. Wheel spin and vehicle dynamics are not simulated. |
| Seat | `{"kind":"seat","pos":[0,0.39,0],"yaw":0,"floor":0}` | Position is the cushion top. Match its height to the actor. A 0.28 m seat suits the girl. The pan depth and width scale with seat height. Override them with `depth` and `width` only after checking shin clearance. Approximate starting foot centre is the seat centre at floor level plus 0.181 times actor height in the seat's forward direction. |
| Stairs | `{"kind":"stairs","pos":[-2,0,-1],"count":5,"rise":0.13,"tread":0.35,"yaw":0,"width":1.24}` | Start at the lower approach. The upper approach is `count` times the tread forward and the rise upward. Use 1 to 32 steps, rise 0.06 to 0.23 m and tread 0.26 to 0.48 m. |
| Door | `{"kind":"door","pos":[0.9,0,-2.7],"width":1.06,"height":2.18,"handle":1.02,"angle":-78}` | Position is the lower left hinge. Back-wall door only. Width 0.65 to 1.8 m. Angle from −115 to 0 degrees. Leave space for the pull. |
| Lamp | `{"kind":"lantern","pos":[0,0.327,0]}` | The position is the handle. A carried lamp follows one hand. Emissive glass does not cast dynamic shadows. |
| Gift | `{"kind":"parcel","pos":[0,0.207,0]}` | Small handled parcel. Set `floor` for a raised support, such as a shelf. |
| Named mark | `{"kind":"marker","pos":[1,0,0]}` | Invisible point for a walk, gaze or pointing gesture. |

## Action reference

Each entry is one object in a person's `actions` list. Locomotion actions cannot overlap each other. Facial expressions, gestures, gaze and speech can overlap movement. Use one hand task per hand at a time. The right hand is the default. Set `"hand":"L"` for the left.

| Action | JSON | Behaviour and limits |
| --- | --- | --- |
| Stand | `{"do":"stand","duration":1}` | Idle posture, blinking and breathing. Use stand-up to leave a chair. |
| Walk | `{"do":"walk","to":[1,0,0],"duration":2}` | Alternating world-space plants and arm swing. A named floor mark via `target` also works. Use intermediate waypoints around obstacles. |
| Run | `{"do":"run","to":[3,0,0],"duration":1.5}` | Longer steps, flight and forward lean. Use the same floor level. Timing determines speed. |
| Turn | `{"do":"turn","yaw":90,"at":1,"duration":0.8}` | Shortest yaw change with two foot lifts. The pivot is approximate. |
| Sit | `{"do":"sit","target":"bench","duration":1.35}` | Start near the calculated foot centre, within 0.09 times stature. The pelvis moves to the cushion, with feet planted. |
| Stand up | `{"do":"stand-up","target":"bench","duration":1.2}` | Start on that seat. The torso leans before the hips rise. |
| Climb stairs | `{"do":"climb","target":"stairs","duration":3.6}` | Start within 25 mm of the bottom approach. Feet alternate on the treads. |
| Descend stairs | `{"do":"descend","target":"stairs","duration":3.6}` | Start at the upper approach, facing down the flight. No automatic handrail grip. |
| Open door | `{"do":"open-door","target":"door","hand":"L","duration":3.6}` | Hand reaches the knob, actor backs along the arc. For the example hinge use Meera at `[2.02,0,-2.16]` with yaw 180. Adjust height and reach for other actors. |
| Hold | `{"do":"hold","target":"lamp","hand":"L"}` | Begin with a parcel or lantern in hand. End the hold at a handoff or the cut. Floor pickup and release physics are outside this version. |
| Give | `{"do":"give","target":"lamp","to":"kaka","receive":"L","at":1.1,"duration":2.3}` | The nearest hands meet halfway. Place the actors facing one another within reach. Start a hold on the receiving hand after the exchange. See `pass` in the festival story. |
| Point | `{"do":"point","target":[1,1.6,2],"duration":1.5}` | Extends the index finger along a target direction. A person or prop ID also works. |
| Push | `{"do":"push","target":"bus","distance":1.79,"duration":5}` | Two palms follow the rear panel. Face the same way as the van. Start about 0.42 m behind its rear face for an adult. No force or wheel simulation. |
| Drive | `{"do":"drive","target":"wheel","turn":17}` | Both wrists follow one steering cycle. Use the full van shot and up to ±24 degrees. Radius is 0.209 m in cabin space. |
| Look at | `{"do":"look-at","target":"tara","duration":2}` | Eyes, neck and head aim at a person, mark, prop or coordinate. Head yaw is limited. Turn the body for a target behind the actor. |
| Talk | `{"do":"talk","at":0.35,"duration":2.6}` | Adds brow, chest and head motion. Add a dialogue entry to supply the actual voice and lip motion. |
| Fear | `{"do":"fear","at":2,"duration":1.4}` | Recoil, lifted brows, contracted pupils and open mouth. |
| Joy | `{"do":"joy","duration":2.5}` | Smile, head tilt and rhythmic nod. |
| Anger | `{"do":"anger","duration":2}` | Forward pitch, brow compression and frown. Avoid competing strong expressions on the same frames. |

## Camera reference

The camera tracks a named subject unless it is an insert. Use `angle` in world degrees measured from +Z, `distance` in metres, `rise` above the aim point, a vertical `fov` in degrees, and optional `offset` in world coordinates. Use `"include":["kaka","tara"]` to aim between faces and check each one. Distance is still an artistic choice. The solver smooths movement, keeps the lens behind the home wall boundary on the room side and rejects impossible paths. It samples the actors' head centres and approximate face sizes. Hands, hair and backgrounds need visual review.

| Lens | Example for the `camera` field | Limits |
| --- | --- | --- |
| Close-up | `{"preset":"close-up","target":"tara","angle":-14,"distance":0.87}` | Set the angle to match the face. The shoulders can be cropped. |
| Over shoulder | `{"preset":"over-shoulder","from":"arun","target":"tara","shoulder":-1.36,"fov":39}` | Use two actors. Change shoulder sign for the reverse angle. The near actor may be cropped deliberately. |
| Wide | `{"preset":"wide","target":"kaka","include":["kaka","tara"],"distance":4}` | Tracks the group centre. Move back or widen the lens for a large group. |
| High | `{"preset":"high","target":"tara","angle":66,"rise":1.72,"distance":2.72}` | Looks down. The home has an open ceiling. |
| Low | `{"preset":"low","target":"tara","rise":-0.37,"distance":2.13}` | Camera height stays at least 0.15 m above world zero. |
| Point of view | `{"preset":"pov","from":"tara","target":"arun","fov":48}` | Starts at the observer's eyes. The observer's own body is omitted to avoid filming the inside of the head. |
| Insert | `{"preset":"insert","target":"gift","distance":0.71,"travel":0.145}` | Tracks the prop. The native checker may correctly report an off-camera head. Inspect the object and grip. |
| Full orbit | `{"preset":"orbit","target":"arun","angle":-36,"distance":3.04}` | One complete turn in the cut. Use an open area. The compiler rejects an orbit through a wall. |
| Push-in | `{"preset":"push-in","target":"kaka","distance":3.1,"travel":0.92}` | Eases forward in metres. Stops with an error if the requested travel crosses the actor. |
| Follow | `{"preset":"follow","target":"tara","angle":26,"distance":2.72}` | Tracks the subject from a fixed world bearing. Plan the path so scenery stays clear. |

## Voice and sound

Add dialogue at shot level. A line may have a custom `voice`, `pace`, `pitch`, `gain`, `pan`, `emotion` and `mastering`. The `text` appears in the SRT. Optional `spoken` gives the voice a pronunciation override. Do not overlap two lines from the same speaker. Keep the line and its complete audio tail within the cut.

```json
{
  "dialogue": [
    {"speaker":"kaka","text":"देखो, उजाला हो गया!","at":0.25,"emotion":"warm","pace":1.03},
    {"speaker":"tara","text":"हाँ, काका!","at":3.2,"wav":"tara.wav"}
  ],
  "effects": [{"kind":"knock","at":2.9,"gain":0.15,"pan":-0.3}],
  "ambience": "room"
}
```

Use your own or licensed recordings. Place each WAV beside the story JSON. Use an ASCII base name with letters, digits, spaces, dashes or underscores. Supply PCM16 at 48,000 Hz, mono or stereo, below 24 MiB per recording. The compiler copies it into the take. Filename traversal is rejected. When the WAV field is absent the studio pack generates a local voice. The girl uses a stock female voice. No child voice model is included.

The compiler distributes Hindi vowel, consonant and closure shapes across measured speech spans. The renderer follows the audio envelope to close the jaw during pauses. These approximate timings follow written characters and can miss a specific spoken phoneme. For frame-accurate editorial timing adjust the native `visemes` in a copy of the generated v2 project using [the Avir guide](films/AVIR.md). Speech emotion primarily controls delivery parameters. Pair it with body actions.

`step`, `knock`, `door`, `seat` and `swoosh` are short native effects. The compiler adds walking contacts, a seat sound and the door sound when they fit the shot. The default ambience is `room`, `village` or `engine` for each corresponding location. Use `"ambience":""` for silence between lines and effects. If specifying ambience as an effect, include a `duration` from 0.1 to 60 seconds. It must fit the shot. Adjust `gain` between 0 and 2 and `pan` between −1 and 1.

## Review and failure handling

1. Start with the sheet. Read every row and the frame indices in the matching JSON. Check each cut's first and last frame, each second, the eyeline, contact points, the visible support under feet and held props and the Hindi line breaks.
2. Read warnings from `report.json`. Look for missed foot targets, more than 5 mm of stance drift, poor seat support, unreachable wrists, free props away from their declared support, intersecting actors and faces leaving the frame. Adjust JSON placement, approach, reach or camera. An insert or near shoulder can produce a deliberate framing warning.
3. Listen to the preview. Check the voice against the mouth at normal speed and inspect handoffs between samples. The check is geometric and approximate. It does not simulate cloth, solve arbitrary collisions, predict obstacles or test for every occluder. A closed gap at a wrist does not guarantee the entire hand is clear.
4. Use `--shot ID` to re-render a cut and then render the full input to update the movie. Keep the previous take. The selected shot starts at local time zero. Its SRT is local to that movie.
5. Keep the source JSON, supplied media, generated film, GLBs, preview, revision and timing report together. If the compiler rejects a target, fix the input or document a missing capability. Do not substitute a different action silently.

### Reproduce the checks

```powershell
python -B studio/test_story.py -v
go test ./...
go vet ./...
.\bin\orbitforge-story.exe film check films/home.json
.\bin\orbitforge-story.exe film check films/blue-signal.json
```

For a mesh check on the birthday scene, point the test at its actual compiled take, for example `go test . -v -count=1 -run TestStorySeatClearance -args -story-seat-film out/stories/secret.story/take001/film.json`. It samples the fully deformed trousers against the seat pan at every frame, including the seated hold.

### Moving driver checkpoint

The separate six-second Blind Bend example uses the two-handed Avir and a hand-timed line. Build above, then use a fresh directory.

```powershell
$take = 'out/blind-bend-01'
python -B studio/drive_shot.py $take
go test . -run TestMovingGrip -count=1 -v -args -drive-film "$take/blind-bend.json"
$of = '.\bin\orbitforge-story.exe'
$preview = & $of film preview "$take/blind-bend.json" -backend gpu -o "$take/preview.mp4" | ConvertFrom-Json
if ($LASTEXITCODE -or !$preview.revision) { throw 'Preview failed' }
```

After reviewing that preview, use `& $of film render "$take/blind-bend.json" -backend gpu -stream -approve $preview.revision -o "$take/Blind-Bend.mp4"`. The optional test measures the deformed vertices of both gripping hands throughout 180 frames. Its result applies to this particular steering column and driver.

### Sources and rights

All cast geometry, sets, story dialogue, motion and procedural effects in these examples are authored locally. The original example asset content is dedicated under [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/) to the extent permitted, consistent with [Avir](films/AVIR.md#provenance-and-reuse). No images or recordings from the reference PDF or videos are included. The bundled Kokoro Hindi voices, phonemizer and processing software have separate terms. See [runtime notices](studio/NOTICES.md) and [the studio pack lock](studio/pack.lock.json). The dedication does not extend to third-party code, model weights or user recordings.

## Local reference run

Windows x64, Intel Iris Xe Graphics, native GPU rendering and local Hindi voices. The two story renders overlapped on the same hardware. These are observations from one computer. The elapsed values come from the native master stage, including encoding. The separate preview, sampling and preparation stages take additional time.

| Film | Output | First full master, no reused frames | Final master after seat correction |
| --- | --- | --- | --- |
| Blind Bend | 6 s, 1920 × 1080, 30 fps | 38.87 s, 6.48 s per film second | Driver checkpoint retained |
| The Festival Light | 60 s, 1280 × 720, 16 fps | 314.13 s, 5.24 s per film second | 151.81 s, 2.53 s per film second, 560 of 960 frames reused |
| A Little Secret | 30 s, 1280 × 720, 16 fps | 160.73 s, 5.36 s per film second | 89.00 s, 2.97 s per film second, 400 of 480 frames reused |

The two final story files decoded to 960 and 480 distinct frames with stereo 48 kHz AAC and 12 and 6 matching Hindi subtitle cues. Inspection covered 72 and 36 encoded frames at every whole second and both ends of each cut, with additional checks on the seat, grip and handoff. An insert deliberately frames the gift and leaves Arun's head out of view. The supplied recording path was checked with a local 48 kHz Hindi take. A selected five-second retake recovered 80 cached frames.

Unverified areas include a second computer, other GPUs, CPU visual parity, perceptual review of all narration, power-loss recovery, arbitrary actor and prop arrangements, and sustained multi-minute performance. Lip timing is approximate. Contact checks cover the documented fixtures and sampled constraints. They cannot prove universal collision freedom.
