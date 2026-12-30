"""Data-only story compiler and local production runner for Orbit Forge."""

import argparse
import hashlib
import json
import math
from pathlib import Path
import re
import shutil
import subprocess
import time

import numpy as np

import story_cast
from story_camera import camera
from story_motion import ACTIONS, animate, make_path, prop_paths
from story_sets import make_set

ROOT = Path(__file__).resolve().parent.parent
NAMES = re.compile(r'[A-Za-z][A-Za-z0-9_-]{0,47}')
KINDS = {'door', 'stairs', 'seat', 'marker', 'parcel', 'lantern', 'van', 'wheel'}


def fields(data, allowed):
    if not isinstance(data, dict):
        raise ValueError('Expected a JSON object')
    unknown = data.keys() - set(allowed.split())
    if unknown:
        raise ValueError(f'Unknown field(s): {sorted(unknown)}')


def name(key):
    if not isinstance(key, str) or not NAMES.fullmatch(key):
        raise ValueError(f'Use a short ASCII identifier beginning with a letter, got {key!r}')
    return key


def vector(value):
    if (
        not isinstance(value, list)
        or len(value) != 3
        or not all(type(x) in (int, float) and math.isfinite(x) and abs(x) < 10000 for x in value)
    ):
        raise ValueError(f'Expected three finite coordinates in metres, got {value!r}')
    return value


def read(path):
    def unique(pairs):
        values = {}
        for k, v in pairs:
            if k in values:
                raise ValueError(f'Duplicate JSON key {k!r}')
            values[k] = v
        return values

    if path.stat().st_size > 16 * 1024**2:
        raise ValueError('Story input exceeds 16 MiB')
    data = json.loads(path.read_text(encoding='utf-8-sig'), object_pairs_hook=unique)
    # Reject the non-standard Infinity and NaN values accepted by json.loads.
    json.dumps(data, allow_nan=False)
    return data


def dump(path, data):
    def numbers(x):
        if isinstance(x, np.ndarray):
            return x.round(7).tolist()
        if isinstance(x, np.generic):
            return x.item()
        raise TypeError(type(x))

    text = json.dumps(data, ensure_ascii=False, allow_nan=False, separators=(',', ':'), default=numbers)
    with path.open('x', encoding='utf8') as f:
        f.write(text)


def validate_objects(objects):
    for key, o in objects.items():
        name(key)
        fields(o, 'kind pos yaw width height depth floor handle angle panel tread count rise')
        vector(o['pos'])
        kind = o['kind']
        if kind not in KINDS:
            raise ValueError(f'Unknown object {kind!r}')
        if kind == 'stairs' and not (
            isinstance(o['count'], int)
            and 1 <= o['count'] <= 32
            and 0.06 <= o['rise'] <= 0.23
            and 0.26 <= o['tread'] <= 0.48
        ):
            raise ValueError('Use 1..32 steps, rise 0.06-0.23 m and tread 0.26-0.48 m')
        if kind == 'seat' and not 0.18 <= o['pos'][1] - o.get('floor', 0) <= 0.74:
            raise ValueError('Seat height must be 0.18-0.74 m')
        if kind == 'seat' and not (
            0.15 <= o.get('depth', 0.35) <= 0.68 and 0.25 <= o.get('width', 0.5) <= 1.2
        ):
            raise ValueError('Use seat depth 0.15-0.68 m and width 0.25-1.2 m')
        if kind == 'door' and (
            o.get('yaw', 0) != 0
            or not 0.65 <= o.get('width', 1.06) <= 1.8
            or not -115 <= o.get('angle', -78) <= 0
        ):
            raise ValueError('Use a back-wall door .65 to 1.8 m wide that opens towards the room')
        if kind == 'van' and not 3.2 <= o.get('depth', 3.9) <= 5.5:
            raise ValueError('Van length must be 3.2 to 5.5 m')


def validate_actions(people, objects, seconds):
    kinds = {
        'climb': 'stairs',
        'descend': 'stairs',
        'sit': 'seat',
        'stand-up': 'seat',
        'open-door': 'door',
        'drive': 'wheel',
        'push': 'van',
    }
    for who, p in people.items():
        if 'seated' in p and objects[p['seated']]['kind'] != 'seat':
            raise ValueError('seated needs a seat')
        vector(p['pos'])
        for a in p['actions']:
            fields(a, 'do at duration to target hand receive distance turn yaw')
            k = a['do']
            if k not in ACTIONS:
                raise ValueError(f'{who}: unknown action {k!r}')
            a.setdefault('at', 0)
            a.setdefault('duration', seconds - a['at'])
            if a['at'] < 0 or a['duration'] <= 0 or a['at'] + a['duration'] > seconds + 1e-7:
                raise ValueError(f'{who}: {k} falls outside the shot')
            if a.get('hand', 'R') not in ('L', 'R') or a.get('receive', 'R') not in ('L', 'R'):
                raise ValueError('Choose hand L or R')
            if k in kinds and objects[a['target']]['kind'] != kinds[k]:
                raise ValueError(f'{k} requires {kinds[k]}')
            if k in ('walk', 'run'):
                if 'to' in a:
                    vector(a['to'])
                elif a['target'] not in objects:
                    raise ValueError(f'{k} needs to or target')
            if k in ('hold', 'give') and objects[a['target']]['kind'] not in ('parcel', 'lantern'):
                raise ValueError('hold/give needs a parcel or lantern')
            if k == 'give' and (a['to'] not in people or a['to'] == who):
                raise ValueError('give needs a different visible recipient')
            if k in ('point', 'look-at'):
                if isinstance(a['target'], list):
                    vector(a['target'])
                elif a['target'] not in people and a['target'] not in objects:
                    raise ValueError(f'No target {a["target"]!r}')
            if k == 'drive' and (a['at'] or a['duration'] != seconds or abs(a.get('turn', 14)) > 24):
                raise ValueError('Drive for the entire shot, turn within 24 degrees')


def compile_cut(shot, cast, location, fps, aspect, warnings):
    fields(shot, 'id set seconds people camera objects dialogue effects ambience')
    sid = name(shot['id'])
    seconds = shot['seconds']
    if not 0.25 <= seconds <= 60 or abs(seconds * fps - round(seconds * fps)) > 1e-6:
        raise ValueError('Use .25 to 60 seconds and a whole number of frames per shot')
    times = np.linspace(0, seconds, round(seconds * fps) + 1)
    fields(location, 'place objects speed time')
    objects = {**location.get('objects', {}), **shot.get('objects', {})}
    validate_objects(objects)
    actors = {}
    for who, spec in shot['people'].items():
        fields(spec, 'pos yaw seated actions')
        actors[who] = dict(
            spec,
            scale=cast[who]['height'] / 2.0,
            pos=spec.get('pos', [0, 0, 0]),
            actions=[dict(a) for a in spec.get('actions', [])],
        )
    if not actors or len(actors) > 8 or objects.keys() & actors.keys():
        raise ValueError('Use 1..8 people and distinct object and character names')
    validate_actions(actors, objects, seconds)

    def warning(message):
        issue = sid + ' / ' + message
        if not any(w.split(' at ')[0] == issue.split(' at ')[0] for w in warnings):
            warnings.append(issue)

    paths = {}
    effects = list(shot.get('effects', []))
    for who, actor in actors.items():

        def warn(msg):
            warning(who + ' ' + msg)

        paths[who], steps = make_path(actor, times, objects, warn)
        effects.extend(dict(kind='step', at=t, gain=0.10) for t in steps if t + 0.28 <= seconds)
        for a in actor['actions']:
            if a['do'] in ('sit', 'open-door'):
                kind = 'seat' if a['do'] == 'sit' else 'door'
                at = a['at'] + a['duration'] * (0.68 if kind == 'seat' else 0.26)
                if at + 0.6 <= seconds:
                    effects.append(dict(kind=kind, at=round(at, 6), gain=0.11))
    props = prop_paths(actors, paths, objects, times)
    for key, o in objects.items():
        if o['kind'] in ('lantern', 'parcel'):
            carried = any(
                a['do'] in ('give', 'hold') and a['target'] == key
                for p in actors.values()
                for a in p['actions']
            )
            floor = o.get('floor', 0)
            bottom = o['pos'][1] - (0.327 if o['kind'] == 'lantern' else 0.207)
            if not carried and abs(bottom - floor) > 0.025:
                warning(f'{key} floats or clips its support by {bottom-floor:.3f} m')
    cam = shot['camera']
    fields(cam, 'preset target from include angle distance rise fov offset shoulder travel')
    lens = camera(cam, actors, paths, objects, props, times, location['place'], aspect, warning)
    people = []
    for who in actors:
        if cam['preset'] == 'pov' and cam['from'] == who:
            continue
        people.append(
            animate(who, actors, paths, props, objects, times, lambda m: warning(who + ' ' + m))
        )
    materials, stage = make_set(location, objects, props, actors, times)
    bed = shot.get('ambience', dict(home='room', village='village', van='engine')[location['place']])
    if bed:
        effects.append(dict(kind=bed, at=0, duration=seconds, gain=0.071 if bed == 'engine' else 0.115))
    lines = []
    for line in shot.get('dialogue', []):
        fields(line, 'speaker text at wav voice emotion pace pitch gain pan mastering spoken')
        if line['speaker'] not in cast:
            raise ValueError('Unknown speaker')
        lines.append(dict({'at': 0, 'mastering': 'clear'}, **line))
    return (
        materials,
        stage,
        dict(
            id=sid, set=sid, seconds=seconds, camera=lens, people=people, dialogue=lines, effects=effects
        ),
    )


def phones(text, start, length):
    """Approximate vowel nuclei and closures, gated by the real waveform in skin.go."""
    groups = {
        'mbp': 'बभपफमmpb',
        'fv': 'वफvf',
        'aa': 'आाअa',
        'oh': 'ोौओऑऔo',
        'oo': 'ुूउऊu',
        'ee': 'िीइईेैएऐei',
        'sh': 'सशषचछजझशज़szh',
        'tdn': 'तथदधनटठडढणरलरtdlnr',
    }
    poses = {k: v for v, letters in groups.items() for k in letters}
    units = []
    for c in text.lower():
        if c == '्' or c.isspace():
            continue
        if c in ',।?!…':
            if units:
                units.append(('', 0.6))
            continue
        shape = poses.get(c, 'ih')
        units.append((shape, 1.23 if shape in ('aa', 'oh', 'oo', 'ee') else 0.78))
    if not units:
        units = [('ih', 1)]
    weights = sum(w for _, w in units)
    keys = [(0, '')]
    cursor = 0.0
    for shape, weight in units:
        keys.append((0.015 + 0.926 * (cursor + weight * 0.5) / weights, shape))
        cursor += weight
    keys.append((1.0, ''))
    return [dict(t=round(start + length * f, 7), shape=shape) for f, shape in keys]


def fit_speech(film, spans):
    for shot in film['shots']:
        timings = [a for a in spans if a['shot'] == shot['id']]
        if len(timings) != len(shot['dialogue']):
            raise ValueError('Missing timing report. Rebuild the current native story executable.')
        for person in shot['people']:
            keys = {}
            for line, span in zip(shot['dialogue'], timings):
                if span['speaker'] != line['speaker']:
                    raise ValueError('Unexpected speaker order in timing report')
                if person['id'] == span['speaker']:
                    for key in phones(line.get('spoken', line['text']), span['start'], span['duration']):
                        keys[key['t']] = key
            if keys:
                person['visemes'] = [keys[t] for t in sorted(keys)]


def compile_story(data, selected=None):
    fields(data, 'format title width height fps detail cast sets shots')
    if data['format'] != 'orbit-story-1':
        raise ValueError('Expected orbit-story-1 JSON')
    width, height, fps = data.get('width', 1280), data.get('height', 720), data.get('fps', 24)
    if not all(type(v) is int for v in (width, height, fps)) or not (
        64 <= width <= 8192 and 64 <= height <= 8192 and width % 2 == height % 2 == 0 and 8 <= fps <= 60
    ):
        raise ValueError('Provide even dimensions from 64 to 8192 and 8..60 fps')
    cast = {name(key): story_cast.persona(v) for key, v in data['cast'].items()}
    film = dict(
        version=2,
        title=data['title'],
        width=width,
        height=height,
        fps=fps,
        detail=data.get('detail', 20),
        cast={k: dict(voice=v['voice'], language='hi') for k, v in cast.items()},
        sets={},
        materials={},
        shots=[],
    )
    warnings = []
    ids = set()
    if not isinstance(data['shots'], list) or not 1 <= len(data['shots']) <= 128:
        raise ValueError('Use 1..128 shots per reel')
    for shot in data['shots']:
        sid = name(shot['id'])
        if sid in ids:
            raise ValueError(f'Duplicate shot {sid}')
        ids.add(sid)
        if selected and sid != selected:
            continue
        try:
            mats, stage, cut = compile_cut(
                shot, cast, data['sets'][shot['set']], fps, width / height, warnings
            )
        except (ValueError, KeyError, IndexError, TypeError, ArithmeticError) as error:
            raise ValueError(f'Shot {sid}: {error}') from error
        film['sets'][sid] = stage
        film['materials'].update(mats)
        film['shots'].append(cut)
    if not film['shots']:
        raise ValueError(f'Unknown shot {selected!r}')
    return film, cast, warnings


def assets(film, cast, source, take, cache):
    cache.mkdir(parents=True, exist_ok=True)
    # Include generator source and configuration in the asset identity.
    stamp = hashlib.sha256()
    for filename in ('avir.py', 'avir_driver.py', 'story_cast.py'):
        stamp.update(Path(__file__).with_name(filename).read_bytes())
    for who in sorted({p['id'] for sh in film['shots'] for p in sh['people']}):
        key = stamp.copy()
        key.update(json.dumps(cast[who], sort_keys=True).encode())
        model = cache / (key.hexdigest() + '.glb')
        if not model.exists():
            story_cast.build(take / (who + '.glb'), cast[who])
            shutil.copyfile(take / (who + '.glb'), model)
        else:
            shutil.copyfile(model, take / (who + '.glb'))
    for shot in film['shots']:
        for line in shot['dialogue']:
            if 'wav' in line:
                filename = line['wav']
                if (
                    not re.fullmatch(r'[A-Za-z0-9_ -]+\.[Ww][Aa][Vv]', filename)
                    or (source / filename).resolve().parent != source.resolve()
                ):
                    raise ValueError('Recordings must be sibling WAV files')
                if not (take / filename).exists():
                    shutil.copyfile(source / filename, take / filename)


def run(args):
    start = time.perf_counter()
    source = args.story.resolve()
    exe = args.exe.resolve()
    if not exe.is_file():
        raise ValueError(f'Missing {exe}. Build the local story executable as described in ACTIONS.md.')
    film, cast, warnings = compile_story(read(source), args.shot)
    output = (args.out or ROOT / 'out' / 'stories' / source.stem).resolve()
    cache = output / 'cache'
    output.mkdir(parents=True, exist_ok=True)
    take = next(
        output / f'take{i:03d}' for i in range(1, 10000) if not (output / f'take{i:03d}').exists()
    )
    take.mkdir()
    print('Output:', take, flush=True)
    assets(film, cast, source.parent, take, cache / 'cast')

    def native(mode, path, *flags):
        cmd = [
            str(exe),
            'film',
            mode,
            str(path),
            '-cache',
            str(cache),
            '-backend',
            args.backend,
            *map(str, flags),
        ]
        print('Orbit Forge', mode, flush=True)
        proc = subprocess.run(cmd, capture_output=True, encoding='utf8', errors='replace')
        if proc.returncode:
            raise ValueError(f'{mode}: {proc.stderr.strip() or proc.stdout.strip()}')
        report = json.loads(proc.stdout)
        for warning in report.get('warnings') or []:
            if warning not in warnings:
                warnings.append(warning)
        dump(take / (mode + '.json'), report)
        return report

    temp = take / 'blocking.json'
    final = take / 'film.json'
    dump(temp, film)
    measured = native('check', temp)
    fit_speech(film, measured.get('speech', []))
    dump(final, film)
    movie = 'story' if not args.shot else name(args.shot)
    summary = dict(
        source=source.name, shots=len(film['shots']), seconds=measured['seconds'], warnings=warnings
    )
    if args.check:
        # Validate the final viseme tracks as well as the source audio and scene.
        verified = subprocess.run(
            [str(exe), 'film', 'check', str(final), '-cache', str(cache)],
            capture_output=True,
            encoding='utf8',
            errors='replace',
        )
        if verified.returncode:
            raise ValueError(verified.stderr.strip())
        dump(take / 'checked-film.json', json.loads(verified.stdout))
    else:
        sheet = native('sheet', final, '-o', take / 'frames.png')
        summary['samples'] = len(sheet['sample_frames'])
        if not args.sheet:
            preview = native('preview', final, '-o', take / 'preview.mp4')
            if not preview.get('revision') or preview['frames'] != measured['frames']:
                raise ValueError('Preview did not complete for every frame')
            mode = 'resume' if args.resume else 'render'
            master = native(mode, final, '-approve', preview['revision'], '-o', take / (movie + '.mp4'))
            if master['revision'] != preview['revision'] or master['frames'] != preview['frames']:
                raise ValueError('Preview and master do not match')
            summary.update(
                movie=master['output'],
                renderer=master['renderer'],
                render_seconds=master['elapsed_seconds'],
                reused_frames=master['reused_frames'],
                seconds_per_second=master['elapsed_seconds'] / master['seconds'],
            )
    summary['wall_seconds'] = time.perf_counter() - start
    dump(take / 'report.json', summary)
    print(json.dumps(summary, ensure_ascii=True, indent=2))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('story', type=Path)
    p.add_argument('--exe', type=Path, default=ROOT / 'bin' / 'orbitforge-story.exe')
    p.add_argument(
        '--out', type=Path, help='Production folder. Each invocation creates a numbered take.'
    )
    p.add_argument('--backend', choices=('cpu', 'gpu', 'auto'), default='gpu')
    p.add_argument('--shot', help='Select a single shot id before compiling or rendering')
    mode = p.add_mutually_exclusive_group()
    mode.add_argument('--check', action='store_true', help='Compile and check without rendering')
    mode.add_argument(
        '--sheet', action='store_true', help='Check and sample every second and both sides of each cut'
    )
    mode.add_argument(
        '--resume', action='store_true', help='Use verified cached frames and a fresh output name'
    )
    try:
        run(p.parse_args())
    except (OSError, ValueError, KeyError, TypeError, IndexError) as error:
        p.exit(1, f'Story failed: {error}\n')


if __name__ == '__main__':
    main()
