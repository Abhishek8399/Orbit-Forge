"""Generate camera keys in world space and check each projected facial envelope."""

from math import radians, tan
import numpy as np
from story_motion import UP, V, head_at, yaw_matrix, unit, ease

CAMERAS = (
    'close-up',
    'over-shoulder',
    'wide',
    'high',
    'low',
    'pov',
    'insert',
    'orbit',
    'push-in',
    'follow',
)


def camera(spec, actors, paths, objects, props, times, place, aspect, warn):
    kind = spec['preset']
    if kind not in CAMERAS:
        raise ValueError(f'Unknown camera {kind!r}')
    who = spec['target']
    subject = actors.get(who)
    if kind == 'insert':
        if who not in objects:
            raise ValueError('Insert requires an object')
    elif who not in actors:
        raise ValueError(f'Camera requires a visible target, got {who!r}')
    if kind in ('over-shoulder', 'pov') and (spec.get('from') not in actors or spec['from'] == who):
        raise ValueError(f'{kind} requires a different "from" actor')
    scale = subject['scale'] if subject else 1.0
    members = spec.get('include', [who])
    if kind != 'insert' and (who not in members or any(x not in actors for x in members)):
        raise ValueError('include must contain the subject and only visible actors')
    frames = []
    if place == 'home':
        wall = next((o['pos'][2] for o in objects.values() if o['kind'] == 'door'), -2.7)
    defaults = {
        'close-up': (1.24, 31, 0.04, 0.10),
        'wide': (4.55, 36, 0.49, 0.68),
        'high': (3.52, 41, 0.59, 2.61),
        'low': (3.27, 38, 0.46, -0.86),
        'follow': (3.79, 38, 0.55, 0.56),
        'orbit': (3.63, 39, 0.48, 0.51),
        'push-in': (2.35, 32, 0.24, 0.18),
        'pov': (1, 52, 0, 0),
        'insert': (0.72, 30, 0, 0.1),
        'over-shoulder': (1, 35, 0.12, 0.12),
    }
    distance, fov, drop, rise = defaults[kind]
    fov = spec.get('fov', fov)
    if not 12 <= fov <= 110:
        raise ValueError('Use a vertical field of view of 12..110 degrees')
    d = spec.get('distance', distance * scale)
    if d <= 0.1:
        raise ValueError('Camera distance must exceed 0.1 m')
    yaw = spec.get('angle', 0.0)
    for i, t in enumerate(times):
        u = t / times[-1]
        if kind == 'insert':
            focus = props[who][0][i].copy()
            if objects[who]['kind'] in ('lantern', 'parcel'):
                focus = focus - UP * (0.16 if objects[who]['kind'] == 'lantern' else 0.134)
        else:
            heads = [head_at(paths[name][i], actors[name]['scale']) for name in members]
            focus = np.mean(heads, axis=0) - UP * drop * scale
        focus = focus + V(spec.get('offset', [0, 0, 0]))
        angle = yaw + (360 * u if kind == 'orbit' else 0)
        forward = yaw_matrix(angle)[:, 2]
        radius = d
        if kind == 'push-in' or kind == 'insert' and 'travel' in spec:
            radius -= spec.get('travel', min(d * 0.35, 0.16 * times[-1])) * ease(u)
            if radius < 0.45 * scale:
                raise ValueError('Push-in would cross the subject')
        if kind in ('pov', 'over-shoulder'):
            origin = spec['from']
            head = head_at(paths[origin][i], actors[origin]['scale'])
            axis = unit(focus - head)
            if kind == 'pov':
                eye = head + axis * 0.095
            else:
                side = unit(np.cross(UP, axis)) * spec.get('shoulder', 1.0)
                eye = head - 0.66 * axis + 0.46 * side + UP * 0.092
        else:
            eye = focus + forward * radius + UP * spec.get('rise', rise * scale)
        if place == 'village':
            # House facades are at z=-5.19 and +8.64, with fences and trees
            # in front. Reject rather than warp an orbit beyond the clear lane.
            if eye[2] < -3.11 or eye[2] > 6.21:
                raise ValueError('Lens leaves the clear village lane. Reduce distance or offset.')
        if place == 'home' and abs(eye[0]) > 5.27:
            raise ValueError('Camera enters the side wall of the home')
        if place == 'home' and min(eye[2], focus[2]) < wall + 0.21:
            if kind == 'orbit':
                raise ValueError('Orbit intersects the home wall. Reduce distance or move the target.')
            eye[2] = max(eye[2], wall + 0.23)
        if place == 'van':
            driver = next(a for a in actors.values() if any(k['do'] == 'drive' for k in a['actions']))
            base = V(driver['pos'])
            matrix = yaw_matrix(driver.get('yaw', 0))
            local = matrix.T @ (eye - base) / driver['scale']
            # Keep the lens in the clear space above the console or directly
            # beyond the open windscreen, away from roof, pillars and seats.
            local = np.clip(local, [-0.342, 1.28, 0.49], [1.22, 1.91, 1.87])
            eye = base + driver['scale'] * (matrix @ local)
        if eye[1] < 0.15:
            eye[1] = 0.15
        frames.append((eye, focus))
    # Dampen gait bounce without delaying a moving subject at a cut.
    raw = V(frames)
    width = max(1, round(0.13 * (len(times) - 1) / times[-1]))
    keys = []
    for i, t in enumerate(times):
        eye, focus = raw[max(0, i - width) : i + width + 1].mean(axis=0)
        axis = unit(focus - eye)
        if np.linalg.norm(np.cross(axis, UP)) < 1e-4:
            raise ValueError('Degenerate lens direction')
        side = unit(np.cross(axis, UP))
        vertical = unit(np.cross(side, axis))
        if kind != 'insert':
            for name in members:
                body = actors[name]['scale']
                rel = head_at(paths[name][i], body) - eye
                aperture = (rel @ axis) * tan(radians(fov / 2))
                if (
                    abs(rel @ side) + 0.205 * body > aperture * aspect
                    or abs(rel @ vertical) + 0.221 * body > aperture
                ):
                    warn(f'{name} face near or beyond frame at {t:.2f}s')
        # Closed van bounding volume. Avoid silently looking through sheet metal.
        for name, obj in objects.items():
            if obj['kind'] != 'van':
                continue
            centre = props[name][0][i]
            axes = yaw_matrix(obj.get('yaw', 0))
            # The optical centre may legitimately point into the bodywork.
            # Check the lens and the sightlines to the framed faces.
            aim_points = (
                [eye]
                if kind == 'insert'
                else [head_at(paths[n][i], actors[n]['scale']) for n in members]
            )
            for point in aim_points:
                samples = (np.linspace(eye, point, 33) - centre) @ axes
                if np.any(
                    (abs(samples[:, 0]) < 0.96)
                    & (samples[:, 1] < 2.06)
                    & (abs(samples[:, 2]) < obj.get('depth', 3.9) / 2)
                ):
                    raise ValueError(f'Camera or sightline hits {name} at {t:.2f}s')
        keys.append(
            dict(
                t=round(float(t), 7),
                pos=eye.round(6).tolist(),
                target=focus.round(6).tolist(),
                ease='linear',
            )
        )
    return dict(
        pos=keys[0]['pos'],
        target=keys[0]['target'],
        fov=fov,
        keys=keys,
        aperture=0.005 if kind in ('close-up', 'push-in', 'over-shoulder', 'insert') else 0.0,
    )
