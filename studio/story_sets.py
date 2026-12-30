"""Cutaway sets, contact objects and camera clearance for the story data format."""

from math import cos, sin
from driver import Set, cockpit, street
from story_motion import V, steering, track


def palette(s):
    for name, rgb in dict(
        wall='eccda2',
        ochre='c87241',
        wainscot='387675',
        nightblue='20435b',
        timber='683d30',
        teak='ac653d',
        doorwood='954a2c',
        inset='78352d',
        limestone='ffe5b4',
        gold='df9b47',
        brass='ffcc63',
        fruit='ff7544',
        sage='80aa61',
        leaf='337959',
        deep='205944',
        mud='bd8353',
        roofred='a34032',
        clay='db6842',
        chalk='ffedc8',
        earth='ae6946',
        blue='477897',
        sea='328b9e',
        cloud='ffebc7',
        distant='86aba2',
        cement='b6aca1',
        green='40806d',
        floor='d29968',
        ash='424158',
        tyre='1a1c2b',
        hubcap='94b7be',
        steelblue='42628b',
        vanpaint='17888a',
        glazing='254863',
        wine='863f51',
        cream='f7dcad',
        linen='ead39f',
        rug='ac4540',
        bark='805437',
        paper='ffedbc',
        ink='313253',
        cord='43304b',
    ).items():
        s.material('s-' + name, rgb)
    for name, rgb, glow in [('lamp', 'ffbe50', 1.65), ('tail', 'ff4936', 0.61), ('sun', 'ffeda7', 1.4)]:
        s.material('s-' + name, rgb, glow)


class Stage(Set):
    def b(self, name, p, size, rot=(0, 0, 0), edge=0.04):
        self.box('s-' + name, p, size, rot, edge)

    def ball(self, name, p, size):
        self.add('sphere', 's-' + name, p, size)

    def rod(self, name, path, r):
        self.line('s-' + name, path, r)

    def group(self, first, **kwargs):
        self.objects[first:] = [dict(shape='group', children=self.objects[first:], **kwargs)]


def home(s, objects):
    # Open towards the lens. The wall is constructed around the real doorway.
    doors = [o for o in objects.values() if o['kind'] == 'door']
    if len(doors) > 1:
        raise ValueError('A home supports one hinged doorway')
    d = doors[0] if doors else dict(pos=[0.8, 0, -2.7])
    x, _, z = d['pos']
    w, h = d.get('width', 1.06), d.get('height', 2.18)
    s.b('floor', [0, -0.085, 0], [13, 0.17, 13])
    for i in range(18):
        s.b('mud', [0, -0.004, i * 0.56 - 3], [12, 0.009, 0.013])
    for left, right in ((-6.4, x), (x + w, 6.4)) if doors else ((-6.4, 6.4),):
        centre = (left + right) * 0.5
        for mat, cy, hh, dz in [
            ('wall', 2.4, 4.8, 0),
            ('wainscot', 0.48, 0.96, 0.045),
            ('gold', 0.97, 0.045, 0.055),
            ('timber', 0.077, 0.15, 0.065),
        ]:
            s.b(mat, [centre, cy, z - 0.105 + dz], [right - left, hh, 0.19], edge=0.001)
    for xwall in (-5.56, 5.56):
        s.b('wall', [xwall, 2.4, 1.52], [0.16, 4.8, 8.63], edge=0.001)
        s.b('wainscot', [xwall, 0.46, 1.52], [0.21, 0.92, 8.63], edge=0.001)
        s.b('gold', [xwall, 0.944, 1.52], [0.22, 0.053, 8.63])
    if doors:
        s.b('wall', [x + w / 2, (4.8 + h) * 0.5, z - 0.105], [w, 4.8 - h, 0.19], edge=0.001)
        for xx in (x - 0.048, x + w + 0.048):
            s.b('timber', [xx, h / 2, z], [0.115, h + 0.13, 0.23])
        s.b('timber', [x + w / 2, h + 0.068, z], [w + 0.26, 0.15, 0.24])
        s.b('gold', [x + w / 2, h + 0.17, z], [w + 0.34, 0.066, 0.25])
        s.b('sage', [0, -0.18, z - 5], [24, 0.31, 11])
        tree(s, x + w + 0.5, z - 3.7, 0.94)
    # Carved window, two curtains and a framed landscape.
    for xx in (-3.25, 3.65):
        s.b('teak', [xx, 1.89, z + 0.065], [1.53, 1.67, 0.11])
        s.b('blue', [xx, 1.89, z + 0.13], [1.34, 1.45, 0.09])
        for side in (-1, 1):
            s.b(
                'limestone',
                [xx + side * 0.56, 1.88, z + 0.24],
                [0.25, 1.58, 0.13],
                [0, 0, side * 3],
                0.18,
            )
            s.b('wine', [xx + side * 0.57, 1.65, z + 0.32], [0.29, 0.1, 0.06])
        s.b('timber', [xx, 1.89, z + 0.184], [0.055, 1.48, 0.05])
        s.b('timber', [xx, 1.89, z + 0.185], [1.39, 0.055, 0.05])
        s.b('teak', [xx, 1.03, z + 0.172], [1.71, 0.105, 0.37])
    for y, xx, r, mat in [
        (1.78, -0.68, 0.78, 'timber'),
        (1.78, -0.68, 0.68, 'gold'),
        (1.78, -0.68, 0.6, 'nightblue'),
    ]:
        s.add('cylinder', 's-' + mat, [xx, y, z + 0.16 - r * 0.12], [r, 0.058, r], [90, 0, 0])
    for j in range(12):
        s.ball(
            'chalk',
            [-0.68 + 0.244 * cos(0.524 * j), 1.78 + 0.244 * sin(0.524 * j), z + 0.14],
            [0.031] * 3,
        )
    s.rod('brass', [[-0.84, 1.89, z + 0.152], [-0.68, 1.78, z + 0.152], [-0.61, 1.96, z + 0.152]], 0.014)
    for j, mat in enumerate(('rug', 'gold', 'wine', 'rug')):
        s.b(mat, [0.65, 0.001 + j * 0.0015, 0.02], [3.0 - 0.14 * j, 0.002, 1.84 - 0.14 * j], edge=0)
    for x0 in (-4.65, 4.7):
        s.b('earth', [x0, 0.21, z + 0.88], [0.47, 0.43, 0.46], edge=0.28)
        for i in range(6):
            s.ball(
                'deep' if i % 2 else 'leaf',
                [x0 + 0.23 * cos(i * 2.3), 0.49 + i * 0.092, z + 0.88 + 0.16 * sin(2.3 * i)],
                [0.38, 0.35, 0.36],
            )


def tree(s, x, z, size):
    s.add('cylinder', 's-bark', [x, 1.35 * size, z], [0.33 * size, 2.7 * size, 0.33 * size])
    for i in (-1, 1):
        s.rod('bark', [[x, 1.3 * size, z], [x + i * 0.77 * size, 2.59 * size, z - 0.22]], 0.102 * size)
    for j, (dx, y, dz, scale) in enumerate(
        [
            (-0.81, 2.69, 0.03, 1.92),
            (0.75, 2.79, 0.12, 2.27),
            (0.28, 3.68, -0.28, 2.16),
            (-0.79, 3.43, 0.3, 1.64),
            (0.1, 2.86, 0.67, 1.42),
        ]
    ):
        s.ball(
            ('deep', 'leaf', 'sage', 'leaf', 'green')[j],
            [x + dx * size, y * size, z + dz * size],
            V([scale, scale * 0.82, scale]) * size,
        )


def village(s):
    s.b('sage', [0, -0.156, 0], [140, 0.286, 140], edge=0)
    s.b('mud', [0, -0.051, 0], [67, 0.101, 5.9], edge=0)
    for sign in (-1, 1):
        # Maintain a broad camera apron on the near side of the road.
        gap = 3.45 if sign == 1 else 0.0
        z = sign * (6.8 + gap)
        for i in range(-4, 5):
            x = i * 5.5 + 1.3 * sign
            y = 2.4 + 0.22 * (i % 3)
            house = ('ochre', 'cream', 'sea', 'clay', 'wall')[(i + sign) % 5]
            s.b(house, [x, y * 0.5, z], [3.95, y, 3.22])
            s.b('timber', [x, 0.95, z - 1.62 * sign], [0.95, 1.94, 0.12])
            for dx in (-1.24, 1.24):
                s.b('nightblue', [x + dx, 1.34, z - 1.632 * sign], [0.8, 0.96, 0.14])
                s.b('gold', [x + dx, 1.34, z - 1.73 * sign], [0.051, 0.96, 0.05])
                s.b('chalk', [x + dx, 0.84, z - 1.69 * sign], [0.99, 0.1, 0.29])
            for r in (-1, 1):
                s.b('roofred', [x, y + 0.34, z + 0.93 * r], [4.52, 0.215, 2.15], [r * 24, 0, 0])
                for j in range(9):
                    s.b(
                        'clay',
                        [x - 2.08 + j * 0.52, y + 0.447, z + 0.93 * r],
                        [0.061, 0.051, 2.14],
                        [r * 24, 0, 0],
                    )
            s.b('clay', [x, y + 0.816, z], [4.64, 0.19, 0.19], edge=0.35)
            s.b('ochre', [x, y - 0.1, z], [4.01, 0.16, 3.29])
            tree(s, x - 2.55, sign * (4.2 + gap + 0.4 * (i % 3)), 0.84 + (i % 4) * 0.105)
            s.ball('distant', [x, 0, sign * (14 + i % 4)], [13, 7 + i % 5, 11])
            s.ball('cloud', [x + 1, 6.5 + i % 3, sign * 18], [6, 1.5, 3.3])
        for i in range(-10, 11):
            s.b('earth', [i * 1.24, 0.42, sign * (3.42 + gap)], [0.12, 0.87, 0.12])
            for h in (0.36, 0.68):
                s.b('teak', [i * 1.24, h, sign * (3.42 + gap)], [1.26, 0.084, 0.066])
            s.ball('leaf', [i * 1.24 - 0.41, 0.134, sign * (3.17 + gap)], [0.62, 0.34, 0.47])
            for j in range(3):
                s.ball(
                    'gold' if j % 2 else 'fruit',
                    [i * 1.24 - 0.47 + 0.1 * j, 0.29 + 0.033 * j, sign * (3.13 + gap)],
                    [0.09] * 3,
                )
    for j in range(34):
        s.b(
            'earth',
            [j * 0.85 - 14, 0.001, 2.52 * sin(j * 5.13)],
            [0.22 + 0.24 * (j % 4), 0.003, 0.047],
            edge=0,
        )


def van(s, o):
    depth = o.get('depth', 3.9)
    half = depth / 2
    s.b('tyre', [0, 0.427, 0], [1.66, 0.22, depth - 0.19])
    s.b('vanpaint', [0, 0.88, 0], [1.88, 0.98, depth], edge=0.122)
    s.b('glazing', [0, 1.54, -0.12], [1.804, 0.83, depth - 0.42], edge=0.168)
    s.b('cream', [0, 1.987, -0.12], [1.94, 0.153, depth - 0.25], edge=0.29)
    for dz in (-half + 0.24, -0.45, half - 0.46):
        s.b('cream', [0, 1.56, dz], [1.849, 0.756, 0.097])
    for side in (-1, 1):
        x = side * 0.932
        s.b('cream', [x, 1.135, 0], [0.043, 0.079, depth - 0.16])
        s.b('brass', [x, 0.95, -0.37], [0.073, 0.051, 0.25])
        for z in (-half + 0.72, half - 0.72):
            for mat, dr, w, dx in [
                ('tyre', 0.736, 0.235, 0),
                ('hubcap', 0.43, 0.248, 0.02),
                ('ink', 0.219, 0.265, 0.04),
            ]:
                s.add('cylinder', 's-' + mat, [x + side * dx, 0.368, z], [dr, w, dr], [0, 0, 90])
        s.b('lamp', [x * 0.8, 0.863, half], [0.28, 0.178, 0.064], edge=0.32)
        s.b('tail', [x * 0.8, 0.814, -half], [0.181, 0.278, 0.06], edge=0.24)
    for z in (-half, half):
        s.b('ash', [0, 0.514, z], [1.9, 0.175, 0.12], edge=0.24)
        s.b('paper', [0, 0.736, z], [0.42, 0.142, 0.048])
    s.b('glazing', [0, 1.54, -half + 0.025], [1.57, 0.62, 0.118], edge=0.18)


def prop(s, o):
    kind = o['kind']
    if kind == 'seat':
        h = o['pos'][1] - o.get('floor', 0)
        # A child seat must leave room for the calf behind the ankle.
        # The declared position is the pelvis support, not the pan centre.
        depth = o.get('depth', min(0.47, 0.95 * h))
        width = o.get('width', min(0.635, 1.57 * h))
        centre = -0.12 * depth
        back = centre - 0.47 * depth
        post = 0.106 * h
        s.b('teak', [0, -0.228 * h, centre], [width, 0.156 * h, depth])
        s.b('wine', [0, -0.082 * h, centre], [width, 0.164 * h, depth], edge=0.23)
        for side in (-1, 1):
            for x in (-0.393 * width, 0.393 * width):
                s.b(
                    'timber',
                    [x, -0.636 * h, centre + side * 0.355 * depth],
                    [post * 1.6, 0.728 * h, post * 1.6],
                )
            s.b('teak', [side * 0.401 * width, 0.603 * h, back], [post * 1.5, 1.723 * h, post * 1.48])
        s.b('wine', [0, 1.029 * h, back], [0.88 * width, 0.78 * h, 0.202 * h], edge=0.17)
    elif kind == 'stairs':
        tread, rise, n = o['tread'], o['rise'], o['count']
        w = o.get('width', 1.24)
        for j in range(1, n + 1):
            s.b('teak', [0, (j * rise - 0.024) / 2, tread * j], [w, j * rise - 0.024, tread], edge=0.013)
            s.b('cream', [0, j * rise - 0.023, tread * j], [w + 0.045, 0.046, tread - 0.002])
            s.b('timber', [-w / 2, j * rise + 0.41, tread * j], [0.067, 0.82, 0.067])
        s.rod('gold', [[-w / 2, rise + 0.812, tread], [-w / 2, n * rise + 0.812, n * tread]], 0.047)
        s.b('teak', [0, n * rise / 2, n * tread + tread / 2 + 0.595], [w, n * rise, 1.19])
    elif kind == 'door':
        w, h = o.get('width', 1.06), o.get('height', 2.18)
        s.b('doorwood', [w / 2, h / 2, 0], [w, h, 0.094])
        for y in (0.54, 1.55):
            for x in (0.265, 0.735):
                s.b('inset', [x * w, y, 0.049], [w * 0.36, 0.81, 0.044])
                s.b('teak', [x * w, y, 0.073], [w * 0.29, 0.739, 0.026])
        s.ball('brass', [w - 0.105, o.get('handle', 1.02), 0.092], [0.12] * 3)
    elif kind == 'van':
        van(s, o)
    elif kind == 'parcel':
        # Handle at the advertised grip point, with the parcel hanging below.
        first = len(s.objects)
        s.b('paper', [0, 0, 0], [0.19, 0.137, 0.11])
        s.b('rug', [0, 0, 0], [0.038, 0.14, 0.114])
        s.b('rug', [0, 0, 0], [0.191, 0.028, 0.113])
        for q in (-1, 1):
            s.ball('fruit', [q * 0.033, 0.079, 0], [0.08, 0.034, 0.05])
        s.group(first, pos=[0, -0.138, 0])
        s.rod('rug', [[-0.062, -0.07, 0], [-0.051, 0, 0], [0.051, 0, 0], [0.062, -0.07, 0]], 0.012)
        s.rod('rug', [[0, -0.07, -0.039], [0, 0, -0.033], [0, 0, 0.033], [0, -0.07, 0.039]], 0.008)
    elif kind == 'lantern':
        s.b('lamp', [0, -0.185, 0], [0.158, 0.188, 0.156], edge=0.17)
        for y in (-0.077, -0.301):
            s.b('ink', [0, y, 0], [0.216, 0.052, 0.21], edge=0.16)
        s.rod(
            'cord', [[-0.08, -0.072, 0], [-0.06, 0.002, 0], [0.06, 0.002, 0], [0.08, -0.072, 0]], 0.011
        )
    elif kind == 'marker':
        return
    else:
        raise ValueError(f'Unknown prop {kind!r}')


def make_set(location, objects, motion, actors, times):
    s = Stage()
    palette(s)
    place = location['place']
    night = place == 'van'
    if place == 'home':
        home(s, objects)
    elif place == 'village':
        village(s)
    elif night:
        drivers = [
            (a, action) for a in actors.values() for action in a['actions'] if action['do'] == 'drive'
        ]
        if len(drivers) != 1:
            raise ValueError('Van interior requires one driver')
        a, drive = drivers[0]
        hub = V(objects[drive['target']]['pos'])
        turns = track(times, None, [[0, 0, -steering(drive, t)] for t in times])
        cockpit(s, steering=turns, hub=hub)
        speed = location.get('speed', 3.4)
        start = times[-1] * speed * 0.4

        def travel(z):
            return [
                dict(t=0, pos=[0, 0, z]),
                dict(t=float(times[-1]), pos=[0, 0, z - speed * times[-1]], ease='linear'),
            ]

        if location.get('time', 'night') == 'night':
            street(s, road_keys=travel(start), vehicle_keys=[travel(i) for i in (-3, 2, -5, 6)])
        else:
            scenery = len(s.objects)
            village(s)
            s.group(scenery, rot=[0, 90, 0], keys=travel(start))
        s.group(0, pos=a['pos'], rot=[0, a.get('yaw', 0), 0], scale=[a['scale']] * 3)
    else:
        raise ValueError(f'Unknown place {place!r}')
    for name, o in objects.items():
        if o['kind'] in ('marker', 'wheel'):
            continue
        first = len(s.objects)
        prop(s, o)
        points, angles = motion[name]
        s.group(first, id=name, keys=track(times, points, angles))
    night = night and location.get('time', 'night') == 'night'
    sky = dict(
        top='#040a20' if night else '#66b8da',
        bottom='#344c75' if night else '#ffdfa8',
        haze=0.015 if night else 0.023,
        key=dict(dir=[-0.7, 0.85, 1], color='#ffe6ca', power=1.12 if night else 1.47),
    )
    if night:
        sky['practicals'] = [
            dict(pos=[0.06, 1.08, 0.6], color='#ffbf8a', radius=0.44, power=1.22),
            dict(pos=[-0.9, 1.3, 0.9], color='#ffe4d6', radius=0.96, power=1.14),
        ]
    elif place == 'home':
        sky['practicals'] = [dict(pos=[1.45, 2.75, 1.5], color='#fff3d4', radius=1.65, power=0.58)]
    return s.materials, dict(sky=sky, objects=s.objects)
