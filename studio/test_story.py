"""Data-only motion, camera, diagnosis and compatibility checks. Run with unittest."""

from copy import deepcopy
import tempfile
import unittest
from pathlib import Path

import numpy as np

from story import ROOT, compile_story, fit_speech, read
from story_cast import PRESETS, persona
from story_motion import ACTIONS, make_path, animate
from story_camera import CAMERAS


def sample():
    return read(ROOT / 'films' / 'festival.story.json')


class StoryTests(unittest.TestCase):
    def test_two_films(self):
        coverage = set()
        cameras = set()
        roles = set()
        for file, seconds in [('festival', 60), ('secret', 30)]:
            data = read(ROOT / 'films' / (file + '.story.json'))
            film, cast, warnings = compile_story(data)
            self.assertEqual(warnings, [])
            self.assertEqual(sum(c['seconds'] for c in film['shots']), seconds)
            self.assertEqual(len(film['shots']), len(data['shots']))
            for src, cut in zip(data['shots'], film['shots']):
                cameras.add(src['camera']['preset'])
                for who, actor in src['people'].items():
                    roles.add(cast[who]['role'])
                    coverage.update(a['do'] for a in actor.get('actions', []))
                for actor in cut['people']:
                    self.assertEqual(len(actor['joints']), 16)
                    for track in list(actor['joints'].values()) + [actor['keys']]:
                        self.assertTrue(all(k['t'] < n['t'] for k, n in zip(track, track[1:])))
                        self.assertAlmostEqual(track[-1]['t'], cut['seconds'])
                    self.assertTrue(
                        all(0 <= k['value'] <= 1 for curve in actor['morphs'].values() for k in curve)
                    )
        self.assertEqual(set(PRESETS), roles)
        self.assertEqual(set(CAMERAS), cameras)
        self.assertEqual(ACTIONS, coverage)

    def test_all_roles_walk_sit_stand_and_support(self):
        times = np.linspace(0, 5, 81)
        for role in PRESETS:
            scale = persona({'role': role})['height'] / 2
            chair = {'kind': 'seat', 'pos': [0, 0.425 * scale, -0.362 * scale]}
            actor = dict(
                scale=scale,
                pos=[-0.95, 0, 0],
                yaw=90,
                actions=[
                    dict(do='walk', at=0, duration=1.5, to=[0, 0, 0]),
                    dict(do='turn', at=1.5, duration=0.65, yaw=0),
                    dict(do='sit', at=2.15, duration=1, target='seat'),
                    dict(do='stand-up', at=3.56, duration=1.15, target='seat'),
                    dict(do='stand', at=4.71, duration=0.29),
                ],
            )
            warnings = []
            path, steps = make_path(actor, times, {'seat': chair}, warnings.append)
            self.assertGreaterEqual(len(steps), 2)
            # At least one stance foot never slides, including heel transfer.
            for a, b in zip(path[:24], path[1:25]):
                self.assertLess(min(np.linalg.norm(x - y) for x, y in zip(a['feet'], b['feet'])), 0.005)
            self.assertAlmostEqual(path[54]['p'][1] + 0.677 * scale, chair['pos'][1])
            self.assertAlmostEqual(path[-1]['p'][1], 0.005 * scale, places=3)
            animate('p', {'p': actor}, {'p': path}, {}, {'seat': chair}, times, warnings.append)
            self.assertEqual(warnings, [], role)

    def test_shared_target_actions_on_all_cast_members(self):
        data = sample()
        for style in data['cast'].values():
            scale = persona(style)['height'] / 2
            for shot in data['shots']:
                if shot['id'] not in (
                    'alarm',
                    'upstairs',
                    'found',
                    'pass',
                    'threshold',
                    'shove',
                    'rolling',
                ):
                    continue
                with self.subTest(role=style['role'], cut=shot['id']):
                    cut = deepcopy(shot)
                    actor = next(iter(cut['people']))
                    story = dict(data, shots=[cut], cast={**data['cast'], actor: style})
                    if cut['id'] == 'shove':
                        cut['objects']['bus']['panel'] = scale * 1.15
                        cut['people'][actor]['pos'][0] = -1.95 - 0.474 * scale
                    if cut['id'] == 'threshold':
                        door = story['sets']['home']['objects']['door']
                        cut['objects']['door'] = dict(door, handle=scale * 1.25)
                        cut['people'][actor]['pos'] = [1.855 + 0.202 * scale, 0, -2.608 + 0.55 * scale]
                    if cut['id'] == 'rolling':
                        cut['camera'].update(distance=scale * 2.47, travel=scale * 0.47)
                    _, _, warnings = compile_story(story)
                    self.assertEqual(warnings, [])

    def test_warn_on_bad_contact_or_floating_prop(self):
        actor = dict(scale=0.9, pos=[0, 0, 0], actions=[])
        times = np.linspace(0, 1, 17)
        warnings = []
        path, _ = make_path(actor, times, {}, warnings.append)
        path[3]['p'] = path[3]['p'] + np.array([0.03, 0, 0])
        animate('p', {'p': actor}, {'p': path}, {}, {}, times, warnings.append)
        self.assertTrue(any('slide' in msg for msg in warnings))
        self.assertTrue(any('support' in msg for msg in warnings))
        data = sample()
        data['shots'][0]['objects']['balloon'] = dict(kind='parcel', pos=[1, 1, 1])
        self.assertTrue(any('floats' in m for m in compile_story(data, 'alarm')[2]))

    def test_targeted_retake_changes_only_requested_cut(self):
        data = sample()
        one, _, _ = compile_story(data, 'rolling')
        self.assertEqual(list(one['sets']), ['rolling'])
        steering = one['sets']['rolling']['objects'][0]['children']
        wheel = next(obj for obj in steering if obj.get('id') == 'column')
        self.assertEqual(max(key['rot'][2] for key in wheel['children'][0]['keys']), 17)
        self.assertEqual(set(p['id'] for p in one['shots'][0]['people']), {'arun'})
        with self.assertRaisesRegex(ValueError, 'Unknown shot'):
            compile_story(data, 'unknown')

    def test_camera_and_target_diagnostics(self):
        data = sample()
        data['shots'][0]['camera'].update(angle=90, distance=9)
        with self.assertRaisesRegex(ValueError, 'wall'):
            compile_story(data, 'alarm')
        data = sample()
        data['shots'][0]['camera'].update(distance=0.38)
        self.assertTrue(any('face' in m for m in compile_story(data, 'alarm')[2]))
        data = sample()
        data['shots'][2]['people']['tara']['pos'] = [1, 0, 0]
        with self.assertRaisesRegex(ValueError, 'must start'):
            compile_story(data, 'upstairs')
        data = sample()
        data['shots'][0]['people']['tara']['actions'][0]['do'] = 'fly'
        with self.assertRaisesRegex(ValueError, 'unknown action'):
            compile_story(data, 'alarm')

    def test_recorded_and_synthesised_voices_use_measured_span(self):
        for wav in (None, 'speech.wav'):
            line = {'speaker': 'tara', 'text': 'माँ, वो देखो!'}
            if wav:
                line['wav'] = wav
            actor = {'id': 'tara'}
            film = dict(shots=[dict(id='cut', dialogue=[line], people=[actor])])
            fit_speech(film, [dict(shot='cut', speaker='tara', start=0.123, duration=1.818)])
            keys = actor['visemes']
            self.assertEqual(keys[0], dict(t=0.123, shape=''))
            self.assertEqual(keys[-1], dict(t=1.941, shape=''))
            self.assertTrue({'mbp', 'fv', 'oh'}.issubset({k['shape'] for k in keys}))

    def test_duplicate_keys_and_nonfinite_values_fail(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / 'bad.json'
            for text in ('{"id":"x","id":"y"}', '{"seconds":NaN}'):
                path.write_text(text, encoding='utf8')
                with self.assertRaises(ValueError):
                    read(path)


if __name__ == '__main__':
    unittest.main()
