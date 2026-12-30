"""Bake a metre-based story into the renderer's root, joint and face tracks."""

from math import atan2, ceil, cos, degrees, pi, sin
import numpy as np

from avir import V, unit
from driver import align, rx, solve_arm, xyz, WHEEL, RADIUS
from drive_shot import rotation

SIDES = ((1, 'L'), (-1, 'R'))
UP = V([0.0, 1.0, 0.0])
TRAVEL = ('walk', 'run', 'climb', 'descend', 'turn', 'sit', 'stand-up', 'push', 'open-door', 'drive')
ACTIONS = set(TRAVEL) | {'stand', 'hold', 'give', 'point', 'look-at', 'talk', 'fear', 'anger', 'joy'}


def ease(x):
    x = max(0.0, min(1.0, x))
    return x * x * (3 - 2 * x)


def yaw_matrix(yaw):
    return rotation(0, yaw, 0)


def heading(delta):
    return degrees(atan2(delta[0], delta[2]))


def delta_angle(a, b):
    return (b - a + 180) % 360 - 180


def phase(action, t):
    return max(0.0, min(1.0, (t - action['at']) / action['duration']))


def envelope(u):
    return ease(u / 0.23) * ease((1 - u) / 0.23)


def track(times, points, angles=None):
    result = []
    if angles is not None:
        angles = np.unwrap(V(angles), period=360, axis=0)
    for i, t in enumerate(times):
        k = dict(t=round(float(t), 7), ease='linear')
        if points is not None:
            k['pos'] = V(points[i]).round(6).tolist()
        if angles is not None:
            k['rot'] = angles[i].round(5).tolist()
        result.append(k)

    # Collapse constant channels, while preserving both ends of every hold.
    def value(k):
        return k.get('pos'), k.get('rot')

    return [
        k
        for i, k in enumerate(result)
        if i == 0
        or i == len(result) - 1
        or value(result[i - 1]) != value(k)
        or value(k) != value(result[i + 1])
    ]


def scalar(times, values):
    v = np.round(values, 5)
    return [
        dict(t=round(float(t), 7), value=float(v[i]))
        for i, t in enumerate(times)
        if i == 0 or i == len(times) - 1 or v[i - 1] != v[i] or v[i] != v[i + 1]
    ]


def leg(side, ankle):
    """Solve the actual hip/knee/ankle chain, retaining a level sole."""
    h = V([side * 0.10, 0.83, 0.0])
    a = V([side * 0.014, -0.38, 0.015])
    b = V([side * 0.006, -0.35, -0.015])
    axis = unit(ankle - h)
    distance = np.linalg.norm(ankle - h)
    if distance < 0.035 or distance > np.linalg.norm(a) + np.linalg.norm(b) + 0.0001:
        raise ValueError(f'Ankle is out of reach at {distance:.3f} m')
    along = (a @ a - b @ b + distance**2) / (2 * distance)
    pole = V([side * 0.047, 0.0, 1.0])
    knee = along * axis + np.sqrt(max(0, a @ a - along**2)) * unit(pole - axis * (pole @ axis))
    thigh = align(a, knee)
    shin = align(b, ankle - h - knee)
    return xyz(thigh), xyz(thigh.T @ shin), xyz(shin.T)


def door_handle(obj, angle):
    width = obj.get('width', 1.06)
    return V(obj['pos']) + yaw_matrix(obj.get('yaw', 0) + angle) @ V(
        [width - 0.105, obj.get('handle', 1.02), 0.092]
    )


def step_path(a, start, target, scale, objects):
    kind = a['do']
    if kind in ('climb', 'descend'):
        stair = objects[a['target']]
        direction = yaw_matrix(stair.get('yaw', 0))[:, 2]
        points = [
            V(stair['pos']) + i * (direction * stair['tread'] + UP * stair['rise'])
            for i in range(stair['count'] + 1)
        ]
        if kind == 'descend':
            points.reverse()
        if np.linalg.norm(start - points[0]) > 0.025:
            raise ValueError(f"{kind} must start at {points[0].round(3).tolist()}")
        return points
    length = np.linalg.norm(target - start)
    if abs(target[1] - start[1]) > 0.001 or length < 0.015:
        raise ValueError(f'{kind} needs a different target on the same floor')
    count = ceil(length / (scale * (0.77 if kind == 'run' else 0.54)))
    return np.linspace(start, target, count + 1)


def gait(points, u, kind, scale):
    """A step moves only the swing foot. Planted contacts stay in world space."""
    n = len(points)
    step = min(n - 1, int(u * n))
    f = u * n - step
    near = points[step]
    a, b = points[max(0, step - 1)], points[min(step + 1, n - 1)]
    if kind in ('climb', 'descend'):
        k = ease((f - 0.16) / 0.68)
        swing = a + (b - a) * k
        clearance = max(a[1], b[1]) + 0.09 * scale
        swing[1] = (
            a[1] + (clearance - a[1]) * ease(f / 0.25) + (b[1] - clearance) * ease((f - 0.75) / 0.25)
        )
    else:
        swing = a + (b - a) * ease(f)
        swing = swing + UP * scale * (0.18 if kind == 'run' else 0.095) * sin(pi * f) ** 2
    flight = 0.065 * scale * sin(pi * max(0.0, (f - 0.64) / 0.36)) ** 2 if kind == 'run' else 0.0
    feet = [swing, near] if not step % 2 else [near, swing]
    feet = [foot + UP * flight for foot in feet]
    middle = (near + a + (b - a) * ease(f)) * 0.5 + UP * flight
    swing_angle = (1 if step % 2 == 0 else -1) * (2 * ease(f) - 1)
    swing_angle *= min(1.0, u * n, (1 - u) * n)
    return middle, feet, swing_angle, step


def seat_pose(obj, scale):
    # The centre of the seated trouser surface sits below the car-pose
    # envelope. Account for knee flexion and the shared 5 mm sole offset.
    centre = V(obj['pos'], dtype=float)
    ground = centre.copy()
    ground[1] = obj.get('floor', 0.0)
    return centre - UP * 0.682 * scale, ground + yaw_matrix(obj.get('yaw', 0))[:, 2] * (0.362 * scale)


def make_path(actor, times, objects, warn):
    scale = actor['scale']
    foot0 = V(actor['pos'], dtype=float)
    yaw0 = actor.get('yaw', 0)
    seat = actor.get('seated')
    root0 = foot0.copy()
    if seat:
        root0, foot0 = seat_pose(objects[seat], scale)
        yaw0 = objects[seat].get('yaw', 0)
    moves = sorted((x for x in actor['actions'] if x['do'] in TRAVEL), key=lambda a: a['at'])
    for first, second in zip(moves, moves[1:]):
        if first['at'] + first['duration'] > second['at'] + 1e-7:
            raise ValueError('Locomotion intervals overlap')
    poses = []
    steps = []
    last_contact = {}
    for i, t in enumerate(times):
        p, foot, yaw, ratio = root0.copy(), foot0.copy(), yaw0, float(bool(seat))
        swing = lean = run = turn = 0.0
        soles = [foot, foot]
        drive = None
        for j, a in enumerate(moves):
            if t < a['at']:
                break
            u = phase(a, t)
            kind = a['do']
            obj = objects.get(a.get('target'), {})
            if kind in ('walk', 'run', 'climb', 'descend', 'push'):
                if ratio:
                    raise ValueError('Stand up before moving')
                if kind == 'push':
                    end = p + yaw_matrix(obj.get('yaw', 0))[:, 2] * a.get('distance', 0.8)
                else:
                    end = V(a['to']) if 'to' in a else V(obj['pos'])
                points = step_path(a, p, end, scale, objects)
                new_yaw = heading(points[-1] - points[0])
                yaw += delta_angle(yaw, new_yaw) * ease(u * 8)
                p, soles, swing, step = gait(points, u, kind, scale)
                foot = p.copy()
                active = envelope(u)
                lean = (24 if kind == 'push' else 13 if kind == 'run' else 5) * active
                run = active if kind == 'run' else 0.0
                if step != last_contact.get(j) and u < 1:
                    if j in last_contact:
                        steps.append(round(float(t), 5))
                    last_contact[j] = step
                if u == 1:
                    p = foot = points[-1].copy()
                    soles = [foot, foot]
            elif kind == 'turn':
                angle = delta_angle(yaw, a['yaw'])
                yaw += angle * ease(u)
                turn = angle * envelope(u) * 0.14
                # Two short repositioning steps while turning on the spot.
                soles = [
                    foot + UP * 0.049 * scale * sin(pi * min(1, 2 * u)) ** 2,
                    foot + UP * 0.049 * scale * sin(pi * max(0, 2 * u - 1)) ** 2,
                ]
            elif kind in ('sit', 'stand-up'):
                seated, standing = seat_pose(obj, scale)
                if kind == 'sit' and np.linalg.norm(p - standing) > 0.18 * scale:
                    raise ValueError(f"Approach seat at {standing.round(3).tolist()} before sitting")
                if (kind == 'sit') == bool(ratio):
                    raise ValueError('Sit from standing and stand up from a seat')
                if kind == 'stand-up' and np.linalg.norm(p - seated) > 0.01:
                    raise ValueError('Stand up from the occupied seat')
                yaw += delta_angle(yaw, obj.get('yaw', 0)) * ease(4 * u)
                ratio = ease(u) if kind == 'sit' else 1 - ease(u)
                foot = standing
                soles = [foot, foot]
                p = standing * (1 - ratio) + seated * ratio
                lean = 26 * sin(pi * u) ** 2
            elif kind == 'open-door':
                # Step backwards along the handle arc as the door clears.
                arc = [
                    p + door_handle(obj, theta) - door_handle(obj, 0)
                    for theta in np.linspace(0, obj.get('angle', -78), 6)
                ]
                p, soles, swing, _ = gait(arc, ease((u - 0.24) / 0.54), 'walk', scale)
                foot = p.copy()
                lean = 7 * envelope(u)
            elif kind == 'drive':
                drive = a
        basis = yaw_matrix(yaw)
        contacts = [soles[k] + basis[:, 0] * sign * 0.12 * scale for k, (sign, _) in enumerate(SIDES)]
        if not drive:
            requested_y = p[1]
            # Lower the pelvis as necessary rather than stretching the supporting knee.
            for (sign, _), ground in zip(SIDES, contacts):
                d = basis.T @ (ground - p) / scale
                room = 0.7306**2 - (d[0] - 0.10 * sign) ** 2 - d[2] ** 2
                if room < 0:
                    raise ValueError('Step exceeds leg reach')
                p = p.copy()
                p[1] = min(p[1], ground[1] + (0.10 + np.sqrt(room) - 0.83) * scale)
            if ratio == 1 and abs(p[1] - requested_y) > 0.02:
                warn('seat too high to plant both feet')
            p = p + UP * 0.005 * scale
            ankles = [basis.T @ (g + UP * 0.105 * scale - p) / scale for g in contacts]
        else:
            ankles = []
        poses.append(
            dict(
                p=p,
                basis=basis,
                yaw=yaw,
                feet=contacts,
                ankles=ankles,
                lean=lean,
                sit=ratio,
                swing=swing,
                run=run,
                turn=turn,
                drive=drive,
            )
        )
    return poses, steps


def head_at(pose, scale):
    return pose['p'] + scale * (UP * 1.67 + pose['basis'][:, 2] * (0.11 if pose['drive'] else 0.03))


def anchor(pose, scale, sign):
    return pose['p'] + scale * (pose['basis'] @ V([sign * 0.224, 1.08, 0.458]))


def steering(a, t):
    return a.get('turn', 14) * sin(2 * pi * phase(a, t))


def prop_paths(actors, paths, objects, times):
    """One world path per prop. Both hands refer to it during a handoff."""
    result = {}
    for name, obj in objects.items():
        keys = [
            (who, a)
            for who, actor in actors.items()
            for a in actor['actions']
            if a.get('target') == name and a['do'] in ('open-door', 'push', 'hold', 'give', 'drive')
        ]
        keys.sort(key=lambda pair: pair[1]['at'])
        pos = V(obj['pos'], dtype=float)
        y = obj.get('yaw', 0)
        points = []
        angles = []
        for i, t in enumerate(times):
            p = pos
            yaw = y
            for who, a in keys:
                if t < a['at']:
                    break
                u = phase(a, t)
                kind = a['do']
                if kind == 'open-door':
                    yaw += obj.get('angle', -78) * ease((u - 0.24) / 0.54)
                if kind == 'push':
                    own = paths[who]
                    start = own[round(a['at'] * (len(times) - 1) / times[-1])]
                    p = p + yaw_matrix(y)[:, 2] * (yaw_matrix(y)[:, 2] @ (own[i]['p'] - start['p']))
                if kind in ('hold', 'give'):
                    sign = 1 if a.get('hand', 'R') == 'L' else -1
                    p = anchor(paths[who][i], actors[who]['scale'], sign)
                    if kind == 'give':
                        other = a['to']
                        other_sign = 1 if a.get('receive', 'R') == 'L' else -1
                        q = anchor(paths[other][i], actors[other]['scale'], other_sign)
                        mid = (p + q) * 0.5
                        if u < 0.5:
                            p = p + (mid - p) * ease(u * 2)
                        else:
                            p = mid + (q - mid) * ease((u - 0.5) * 2)
            points.append(p)
            angles.append([0, yaw, 0])
        result[name] = (V(points), angles)
    return result


def hand_chain(sign, shoulder, wrist, palm, torso, warn):
    length = np.linalg.norm(wrist - shoulder)
    if length > 0.505 or length < 0.076:
        if length > 0.522 or length < 0.061:
            warn(f'hand target beyond reach ({length:.2f} m in bind space)')
        wrist = shoulder + unit(wrist - shoulder) * max(0.077, min(0.504, length))
    return solve_arm(sign, shoulder, wrist, V([sign * 0.67, -1.0, -0.06]), palm, torso)


def animate(who, actors, paths, props, objects, times, warn):
    actor = actors[who]
    scale = actor['scale']
    actions = list(actor['actions'])
    for giver, other in actors.items():
        for a in other['actions']:
            if a['do'] == 'give' and a['to'] == who:
                actions.append(dict(a, do='receive', hand=a.get('receive', 'R')))
    rotations = {}
    face = []
    roots = []
    last_feet = {}
    for i, (t, p) in enumerate(zip(times, paths[who])):
        pos, basis = p['p'], p['basis']
        roots.append(pos)

        def aim(target):
            if isinstance(target, list):
                return V(target)
            if target in paths:
                return head_at(paths[target][i], actors[target]['scale'])
            return props[target][0][i]

        def joint(name, r):
            rotations.setdefault(name, []).append(r)

        breath = sin(2.9 * t + 0.43 * len(who))
        blink = 1 - ease(abs((t + 0.31 * len(who)) % 3.07 - 1.61) / 0.116)
        expression = {'blink': blink}
        lean = p['lean'] + 1.1 * breath + 3.7 * p['sit']
        twist = 4.7 * p['swing'] + p['turn'] * 0.4
        nod = breath * 0.85
        glance = p['turn']
        bend = 0.0
        tasks = {}
        drive = p['drive']
        if drive:
            lean = 20.5 + 0.85 * breath
        for a in actions:
            u = phase(a, t)
            if not 0 <= t - a['at'] <= a['duration'] + 1e-7:
                continue
            k = a['do']
            w = envelope(u)
            if k in ('look-at', 'point', 'give'):
                target = aim(a['to'] if k == 'give' else a['target'])
                delta = basis.T @ (target - head_at(p, scale))
                theta = delta_angle(0, heading(delta))
                glance += np.clip(theta, -65, 65) * w
                nod += np.clip(-degrees(atan2(delta[1], np.linalg.norm(delta[[0, 2]]))), -23, 26) * w
                expression['lookRight' if theta > 0 else 'lookLeft'] = min(0.7, abs(theta) / 84) * w
            if k in ('point', 'hold', 'give', 'receive', 'open-door'):
                if k == 'hold':
                    w = 1.0
                if k == 'give':
                    w = ease((0.69 - u) / 0.19)
                if k == 'receive':
                    w = ease((u - 0.27) / 0.23)
                tasks[a.get('hand', 'R')] = (k, a, w)
            elif k == 'push':
                tasks = {side: (k, a, 1.0) for _, side in SIDES}
            elif k == 'talk':
                nod += w * (2.8 * sin(13 * t) + 1.7 * cos(8 * t))
                twist += w * 3 * sin(t * 4)
                expression['archLeft'] = 0.38 * w
            elif k == 'fear':
                hit = ease(u / 0.16) * (1 - 0.45 * ease((u - 0.21) / 0.48)) * ease((1 - u) / 0.16)
                lean -= 13 * hit
                nod -= 5 * hit
                bend += 6 * hit
                expression.update(
                    worry=0.87 * hit,
                    browsUp=0.75 * hit,
                    eyesWide=0.91 * hit,
                    contract=0.74 * hit,
                    fear=0.82 * hit,
                )
            elif k == 'joy':
                expression.update(smile=w, browsUp=0.45 * w)
                nod += 4.2 * w * sin(t * 11)
                bend -= 6 * w
                lean -= 4 * w
            elif k == 'anger':
                expression.update(browsDown=0.93 * w, frown=0.91 * w)
                lean += 11 * w
                nod += 5 * w
                twist += 4 * w * sin(t * 8)
        if drive:
            lean = float(np.clip(lean, 19, 23))
            twist = float(np.clip(twist, -3, 3))
        pitch = 0.734 * lean
        chest = [lean - pitch, twist, 1.7 * p['swing'] + 0.35 * bend]
        torso = rx(pitch) @ rotation(*chest)
        joint('spine', [pitch, 0, 0])
        joint('chest', chest)
        joint('neck', [-0.31 * lean, 0.29 * glance, 0])
        joint('head', [nod - 0.53 * lean, 0.71 * glance, bend])
        for side, (sign, suffix) in enumerate(SIDES):
            if drive:
                legs = [[-81, sign * 5, 0], [71, 0, 0], [8, 0, 0]]
            else:
                legs = leg(sign, p['ankles'][side])
                # Measure actual FK contacts in world space rather than
                # treating every moving ankle as a planted foot.
                r = rotation(*legs[0])
                ankle = V([sign * 0.10, 0.83, 0]) + r @ V([sign * 0.014, -0.38, 0.015])
                ankle += r @ rotation(*legs[1]) @ V([sign * 0.006, -0.35, -0.015])
                sole = pos + scale * (basis @ ankle - 0.105 * UP)
                if np.linalg.norm(sole - p['feet'][side]) > 0.005:
                    warn(f'{suffix} foot misses support by over 5 mm')
                if suffix in last_feet:
                    prev, planted = last_feet[suffix]
                    if (
                        planted
                        and abs(sole[1] - prev[1]) < 0.0005
                        and np.linalg.norm(sole - prev) > 0.005
                    ):
                        warn(f'{suffix} foot may slide at {t:.2f} s')
                # A planted interval has one stable target. A declared still
                # or chair pose also lets us catch drift of both feet together.
                fixed = (
                    i + 1 < len(times)
                    and np.linalg.norm(paths[who][i + 1]['feet'][side] - p['feet'][side]) < 1e-5
                )
                last_feet[suffix] = (sole, fixed)
            for name, r in zip(('thigh', 'shin', 'foot'), legs):
                joint(name + '.' + suffix, r)
            swing = sign * p['swing'] * (28 + 14 * p['run'])
            rest = [
                [-2 + swing - 21 * p['sit'] - 0.36 * max(0, lean), 0, -sign * 14],
                [-11 - 55 * p['run'] - 36 * p['sit'] - 6 * abs(p['swing']), 0, sign * 4],
                [0, 0, sign * 6],
            ]
            shoulder = V([0, 1.01, 0]) + rx(pitch) @ V([0, 0.18, 0]) + torso @ V([sign * 0.22, 0.08, 0])
            palm = rx(-90.0)
            relax = 'relaxLeft' if sign > 0 else 'relaxRight'
            expression[relax] = 0.86
            if drive:
                angle = np.radians((41 if sign == 1 else -45) + steering(drive, t))
                across = WHEEL @ V([cos(angle), -sin(angle), 0])
                radial = WHEEL @ V([sin(angle), cos(angle), 0])
                hub = V(objects[drive['target']]['pos'])
                wrist = hub + radial * (RADIUS + 0.0397) - sign * 0.0185 * across - 0.111 * WHEEL[:, 2]
                palm = np.column_stack([across, -WHEEL[:, 2], radial])
                rest = hand_chain(sign, shoulder, wrist, palm, torso, warn)
                expression[relax] = 0.06
            elif suffix in tasks:
                kind, a, w = tasks[suffix]
                name = a['target']
                obj = objects.get(name, {}) if isinstance(name, str) else {}
                world = aim(name)
                # Aim at the exchange point while approaching / withdrawing.
                # Never chase an object after the other actor takes ownership.
                if kind in ('give', 'receive'):
                    exchange = round((a['at'] + 0.5 * a['duration']) * (len(times) - 1) / times[-1])
                    handoff = props[name][0][exchange]
                    if (kind == 'give' and i > exchange) or (kind == 'receive' and i < exchange):
                        world = handoff
                if kind == 'open-door':
                    world = door_handle(obj, props[name][1][i][1] - obj.get('yaw', 0))
                target = basis.T @ (world - pos) / scale
                if kind == 'point':
                    out = unit(target - shoulder)
                    across = unit(np.cross(UP, out))
                    if np.linalg.norm(across) < 0.01:
                        across = V([1.0, 0.0, 0.0])
                    palm = np.column_stack([across, -out, np.cross(across, -out)])
                    wrist = shoulder + out * 0.49
                    expression['point' + suffix] = w
                elif kind == 'push':
                    wrist = V(
                        [
                            sign * 0.208,
                            (world[1] + obj.get('panel', 1.0) - pos[1]) / scale - 0.10,
                            target[2] - (obj.get('depth', 3.9) / 2 + 0.039 * scale) / scale,
                        ]
                    )
                    palm = rx(180.0)
                    expression['open' + suffix] = w
                else:
                    wrist = target - palm @ V([sign * 0.0185, -0.111, -0.04])
                desired = hand_chain(sign, shoulder, wrist, palm, torso, warn)
                rest = [V(r) + w * delta_angle(V(r), V(goal)) for r, goal in zip(rest, desired)]
                expression[relax] = 0.86 * (1 - w)
            for name, r in zip(('upperArm', 'forearm', 'hand'), rest):
                joint(name + '.' + suffix, r)
        face.append(expression)
    morphs = {
        name: scalar(times, [frame.get(name, 0) for frame in face])
        for name in sorted(set().union(*face))
    }
    return dict(
        id=who,
        file=who + '.glb',
        scale=[scale] * 3,
        keys=track(times, roots, [[0, p['yaw'], 0] for p in paths[who]]),
        joints={name: track(times, None, values) for name, values in rotations.items()},
        morphs=morphs,
    )
