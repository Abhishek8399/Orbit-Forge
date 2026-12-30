"""Licensed original story cast. Reuse Avir's rest skeleton, surface and facial controls."""

import re
import numpy as np

import avir as a
import avir_driver as driver

# Stature is a uniform world transform. Joint offsets stay in the same bind space.
PRESETS = {
    'elder': (1.69, 'hm_psi', 'ab7155', 'efe3be', '934428', 'dad4c5'),
    'woman': (1.63, 'hf_alpha', 'b97f61', '933d64', 'f0a742', '261829'),
    'man': (1.78, 'hm_omega', 'b47d65', '21696b', 'b75135', '362431'),
    'girl': (1.26, 'hf_beta', 'bb8062', 'eea434', 'a6235b', '392333'),
}


def persona(options):
    role = options['role']
    if role not in PRESETS:
        raise ValueError(f'Unknown cast role {role!r}')
    height, voice, skin, coat, trim, hair = PRESETS[role]
    values = dict(role=role, height=height, voice=voice, skin=skin, coat=coat, trim=trim, hair=hair)
    if options.keys() - values.keys():
        raise ValueError(f'Unknown cast fields {sorted(options.keys()-values.keys())}')
    values.update(options)
    if not 1.0 <= values['height'] <= 2.1:
        raise ValueError('Use a character height between 1.0 and 2.1 metres')
    for field in ('skin', 'coat', 'trim', 'hair'):
        if not re.fullmatch('[0-9a-fA-F]{6}', values[field]):
            raise ValueError(f'Use six hexadecimal digits for {field}')
    return values


def tint(rgb, factor):
    return ''.join(f'{min(255,round(c*factor)):02x}' for c in bytes.fromhex(rgb))


class Player(driver.Driver):
    """One bind pose. The hand deltas affect the selected fingers of one hand only."""

    def __init__(self, style):
        super().__init__(both=True)
        self.style = style
        self.target_names += ('pointL', 'pointR', 'openL', 'openR')
        self.eye_scale = {'elder': 0.83, 'woman': 0.92, 'girl': 0.98, 'man': 0.90}[style['role']]

    def part(self, name, color, v, f, rig='head', *args, **kwargs):
        s = self.style
        if name == 'jawline' and s['role'] != 'man':
            return
        if name in ('nape lock', 'swept lock', 'root layer', 'hair fibre'):
            color = tint(
                s['hair'],
                {
                    'root layer': 0.66,
                    'hair fibre': 1.37,
                    'swept lock': 0.83 + int(color[:2], 16) / 285,
                }.get(name, 0.8),
            )
        if name in ('upper lip stubble', 'fine whisker') and s['role'] == 'elder':
            color = tint(s['hair'], 0.91 if name.startswith('upper') else 0.68)
        if name in ('folded collar', 'brick undershirt', 'cuff seam', 'collar stitch'):
            color = s['trim']
        if name in (
            'coat',
            'sleeve pleat',
            'neck band',
            'cuff',
            'turned cuff',
            'button placket',
            'crease',
        ):
            color = tint(s['coat'], 1 if name == 'coat' else 0.78)
        if name == 'pants':
            color = dict(elder='5b4352', girl='75304c', woman='423353', man='263849')[s['role']]
        super().part(name, color, v, f, rig, *args, **kwargs)
        if name in ('continuous skin', 'ear', 'upper lid', 'lower lid', 'brow'):
            rgb = tint(s['hair'], 0.64) if name == 'brow' else s['skin']
            self.materials[-1]['pbrMetallicRoughness']['baseColorFactor'] = [
                (c / 255) ** 2.2 for c in bytes.fromhex(rgb)
            ] + [1.0]
        if name != 'continuous skin':
            return
        # Remove the baked steering curl for pointing or an open palm. Preserve
        # webbing and the thumb by authoring a delta relative to the closed pose.
        closed = driver.shape(v, True)
        x, y, _ = v.T
        width = (abs(x) - 41.85) / (1 + 0.015 * np.maximum(68.5 - y, 0))
        for side, sign in [('L', 1), ('R', -1)]:
            for gesture in ('open', 'point'):
                mask = (sign * x > 33.8) & (y < 68.7) & (width >= -6.72)
                if gesture == 'point':
                    mask &= width < -3.30
                delta = np.zeros_like(closed)
                delta[mask, 1:] = v[mask, 1:] - closed[mask, 1:]
                delta *= a.smooth((68.7 - y) / 2.8)[:, None]
                target = self.target_names.index(gesture + side)
                normals = a.normals(closed + delta, f) - a.normals(closed, f)
                self.primitives[-1]['targets'][target] = dict(
                    POSITION=self.buffer((delta / 100).astype('<f4'), 'VEC3', True),
                    NORMAL=self.buffer(normals.astype('<f4'), 'VEC3'),
                )


def details(m, depth):
    role, hair, trim = (m.style[x] for x in ('role', 'hair', 'trim'))
    if role in ('man', 'elder'):
        driver.whiskers(m, depth)
    if role == 'elder':
        # Round brass frames, temples and a bridge in front of the moving lids.
        for sign in (1, -1):

            def frame(u, v, k):
                theta, phi = u * 2 * a.PI, v * 2 * a.PI
                x = sign * 9.34 + (7.78 + 0.32 * np.cos(phi)) * np.cos(theta)
                y = 171.2 + (6.54 + 0.32 * np.cos(phi)) * np.sin(theta)
                return x, y, depth(x, y) + 2.22 + 0.32 * np.sin(phi)

            a.patch(m, 'spectacle frame', '684333', frame, cols=52, rows=8)
            a.sweep(
                m,
                'temple',
                '694334',
                [[sign * 17, 171, 18], [sign * 20, 173, 13], [sign * 21, 171, 9], [sign * 22, 170, 4]],
                0.33,
                0.32,
            )
        a.sweep(
            m,
            'bridge',
            '8b6241',
            [[-1.68, 171, 24.3], [-0.6, 172.2, 25.2], [0.6, 172.2, 25.2], [1.68, 171, 24.3]],
            0.42,
            0.38,
        )
    if role == 'woman':
        a.oval(m, 'bun', hair, [0, 177, -20], [14, 13, 12])
        a.oval(m, 'bindi', 'be2735', [0, 181, 22.4], [1.1, 1.38, 0.6])
        for sign in (1, -1):
            a.oval(m, 'earring', 'ffc14f', [sign * 22.5, 161, 4], [1.38, 1.87, 1.2])
    if role == 'girl':
        for sign in (1, -1):
            a.oval(m, 'hair tie', trim, [21 * sign, 181, -7], [4.6, 5.3, 5.2])
            a.sweep(
                m,
                'pigtail',
                hair,
                [
                    [20 * sign, 182, -6],
                    [32 * sign, 193, -11],
                    [33 * sign, 170, -11],
                    [29 * sign, 162, -5],
                ],
                6.3,
                6.9,
            )
            a.oval(m, 'ribbon', trim, [23 * sign, 185, -2], [4.3, 2.4, 2.1], sign * 0.62)


def build(path, style):
    m = Player(style)
    v, faces, tags = a.body()
    depth = a.cheek_depth(v)
    lining = a.smooth((v[:, 1] - 88) / 11) * a.smooth((139 - v[:, 1]) / 4)
    body = v - a.normals(v, faces) * (0.9 * lining)[:, None]
    m.part('continuous skin', a.SKIN, body, faces, 'body', bind=v)
    driver.tailoring(m, v, faces, tags)
    if style['role'] == 'man':
        a.beard(m, v)
    a.eyes(m, depth)
    a.mouth(m, depth, layered=True)
    driver.hair(m)
    details(m, depth)
    m.write(path)
