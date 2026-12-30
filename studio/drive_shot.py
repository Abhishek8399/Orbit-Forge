"""Author the single six-second Blind Bend take for the native film renderer."""
import argparse
import json
from pathlib import Path

import numpy as np

import avir_driver
from avir import V, unit
from driver import RADIUS, WHEEL, Set, cockpit, rx, solve_arm, street

FPS, SECONDS = 30, 6
HUB = V([0., 1.074, .545])
SPEECH = 1.83
LINE = 'अरे, वो सामने कौन है?'


def curve(t, keys):
    """Cubic ease between performance beats, sampled at the film frame times."""
    for (start,a),(end,b) in zip(keys,keys[1:]):
        if t <= end:
            u = max(0., (t-start)/(end-start))
            return a+(b-a)*u*u*(3-2*u)
    return keys[-1][1]


def rotation(pitch,yaw,roll):
    y,z = np.radians([yaw,roll])
    sy,sz = np.sin([y,z])
    cy,cz = np.cos([y,z])
    return V([[cz,-sz,0],[sz,cz,0],[0,0,1]])@V([[cy,0,sy],[0,1,0],[-sy,0,cy]])@rx(pitch)


def key(t, r, offset=None):
    data = dict(t=round(t,7),rot=V(r).round(6).tolist(),ease='linear')
    if offset is not None:
        data['pos'] = offset.round(7).tolist()
    return data


def acting():
    # The eyes catch movement first. The head and shoulder follow, then the
    # driver finds the road again. Grip closes before the fast backward jolt.
    steering, belt = [], []
    tracks = {}
    for frame in range(FPS*SECONDS+1):
        t = frame/FPS
        turn = curve(t,[(0,-5),(.26,-6),(1.17,17),(1.83,12),(2.57,5),(3.52,-8),
                        (4.11,-6),(4.45,11),(4.86,2),(5.32,5),(6,1)])
        glance = curve(t,[(0,0),(1.21,0),(1.79,1),(2.24,.90),(2.77,.63),(3.16,.30),(3.89,0)])
        twist = curve(t,[(0,0),(1.33,0),(1.95,1),(2.37,.94),(3.4,.28),(3.96,0)])
        fright = curve(t,[(0,0),(4.115,0),(4.42,1),(4.77,.69),(5.14,.77),(6,.52)])
        brace = curve(t,[(0,0),(3.87,0),(4.22,1),(4.6,.71),(5.28,.52),(6,.38)])
        nod = curve(t,[(0,0),(.65,1.2),(1.38,0),(1.94,-2.4),(2.21,1.8),(2.52,-.8),
                       (2.96,1.9),(3.24,.1),(3.52,-3.5),(3.88,-1.6),(4.22,1),
                       (4.47,-6.7),(4.78,2.1),(5.08,-1.8),(5.7,.62),(6,0)])
        breath = np.sin(2.48*t-.4)
        lean = 15.3+.82*breath+1.32*twist-10.9*fright
        chest = [6.4+.56*breath-2.94*fright, 5.7*twist, -.085*turn+2.8*fright]
        neck = [-7.38+.27*nod-1.61*fright, 9.2*glance, -.9*twist+1.1*fright]
        head = [-9.5+.73*nod+8.5*fright, 4.2+28.3*glance+4.8*fright,
                -2.7-3.35*glance+4.7*fright+1.3*breath]
        for name, r in [('spine',[lean,0.,0.]),('chest',chest),('neck',neck),('head',head)]:
            tracks.setdefault(name,[]).append(key(t,r))
        steering.append(key(t,[0,0,-turn]))
        belt.append(key(t,[lean-16+.54*(chest[0]-6),chest[1]*.74,chest[2]*.68]))
        torso = rx(lean)@rotation(*chest)
        chest_pos = V([0,1.01,0])+rx(lean)@V([0,.18,0])
        for sign,side in [(1,'.L'),(-1,'.R')]:
            lift = .0035*breath+.024*brace+.014*fright-.00036*sign*turn
            shrug = V([-sign*.008*brace,lift,.015*brace-.004*sign*twist])
            shoulder = chest_pos+torso@(V([.22*sign,.08,0])+shrug)
            angle = np.radians((41 if sign==1 else -45)+turn)
            tangent = WHEEL@V([np.cos(angle),-np.sin(angle),0])
            radial = WHEEL@V([np.sin(angle),np.cos(angle),0])
            forward = WHEEL[:,2]
            # In the palm's frame, the grip centre is 18.5 mm from the wrist
            # midline. The mirrored right hand has the opposite lateral offset.
            wrist = HUB+radial*(RADIUS+.0397)-sign*.0185*tangent-.111*forward
            palm = np.column_stack([tangent,-forward,radial])
            pole = V([sign*(.74+.28*brace),-1+.42*brace,.1])
            try:
                chain = solve_arm(sign,shoulder,wrist,pole,palm,torso)
            except ValueError as error:
                raise ValueError(f'Frame {frame}, arm {side}: {error}') from error
            for name, r in zip(('upperArm','forearm','hand'),chain):
                tracks.setdefault(name+side,[]).append(key(t,r,shrug if name=='upperArm' else None))
    for sign,side in [(1,'.L'),(-1,'.R')]:
        for name,r in [('thigh',[-81,sign*5,0]),('shin',[71,0,0]),('foot',[8,0,0])]:
            tracks[name+side] = [key(0,r)]
    # Prevent Euler discontinuities between adjacent samples around the wrist.
    for keys in tracks.values():
        angles = np.unwrap(V([k['rot'] for k in keys]), period=360, axis=0)
        for k,r in zip(keys,angles):
            k['rot'] = r.round(6).tolist()
    return tracks, steering, belt


def face():
    curves = {
        # Avir faces +Z. His anatomical left is +X, or screen right in this view.
        'lookRight':[(0,.06),(.72,.11),(1.05,.04),(1.18,.90),(1.55,.47),(1.92,.40),
                     (2.24,.12),(2.36,0),(3.32,.02),(3.95,.08),(4.14,.0),(5.31,.0),(5.53,.19),(5.77,.02)],
        'lookLeft':[(0,0),(2.21,0),(2.39,.67),(2.74,.39),(3.37,.17),(3.83,.04),
                    (4.02,.52),(4.25,.27),(4.56,.08),(5.16,.16),(5.41,0)],
        'lookUp':[(0,.04),(1.14,.01),(1.66,.21),(2.4,.06),(3.37,.13),(4.0,.02),(4.3,.27),(5.2,.04)],
        'blink':[(0,.15),(.78,.1),(.87,1),(.99,.12),(1.42,.06),(1.9,.1),(2.35,.07),
                 (2.44,1),(2.58,.03),(3.2,.09),(3.68,0),(5.16,0),(5.24,1),(5.35,0)],
        'archLeft':[(0,.13),(1.09,.1),(1.53,.53),(1.98,.32),(2.41,.08),(3.32,.38),(3.97,0)],
        'browsDown':[(0,.23),(.97,.12),(1.34,0),(2.56,.18),(3.55,0),(5.22,.06)],
        'browsUp':[(0,.02),(1.26,.04),(1.85,.27),(2.39,.11),(3.47,.33),(3.91,.14),
                   (4.19,.72),(4.54,.62),(5.13,.41),(6,.32)],
        'worry':[(0,.07),(1.52,.08),(2.14,.19),(2.72,.28),(3.73,.32),(4.16,.51),
                 (4.39,.72),(5.33,.48),(6,.56)],
        'eyesWide':[(0,0),(1.23,0),(1.77,.18),(2.25,0),(3.22,.08),(3.88,.19),
                    (4.17,1),(4.5,.9),(5.11,.65),(5.21,0),(5.3,0),(5.43,.62),(6,.44)],
        'contract':[(0,0),(3.91,0),(4.19,.9),(4.62,.82),(5.55,.55),(6,.61)],
        'frown':[(0,.11),(1.6,.14),(1.8,0),(3.98,0),(4.15,.09),(4.5,0),(5.57,.17),(6,.34)],
        'fear':[(0,0),(3.98,0),(4.19,.44),(4.43,.98),(4.61,.80),(4.99,.49),
                (5.21,.15),(5.49,.23),(6,.13)],
        'relaxLeft':[(0,.72),(.66,.45),(1.3,.29),(1.94,.46),(2.49,.78),(3.24,.66),
                     (3.83,1),(4.12,0),(5.4,0),(6,.12)],
        'relaxRight':[(0,.61),(.82,.41),(1.73,.53),(2.4,.59),(3.58,.89),(3.93,.68),(4.17,0),(5.4,0),(6,.05)]
    }
    return {name:[dict(t=t,value=v) for t,v in keys] for name,keys in curves.items()}


def speech():
    # Boundaries measured on the 48 kHz hm_omega take at the pace below.
    # are / pause / vo / saam-ne / kaun / hai. The native amplitude envelope
    # attenuates unvoiced segments, while the M closure stays explicit.
    phones = [(0,''),(.058,'aa'),(.155,'aa'),(.21,'tdn'),(.29,'ee'),(.448,'ee'),(.54,''),
              (.708,''),(.758,'fv'),(.84,'oh'),(.929,'oh'),(.99,'sh'),(1.065,'sh'),
              (1.138,'aa'),(1.214,'aa'),(1.254,'mbp'),(1.304,'mbp'),(1.345,'tdn'),
              (1.396,'ee'),(1.458,'ee'),(1.495,''),(1.566,'oh'),(1.692,'oh'),
              (1.74,'tdn'),(1.803,'ih'),(1.889,'ee'),(1.955,'ee'),(2.08,'')]
    return [dict(t=round(SPEECH+t,4),shape=shape) for t,shape in phones]


def film(model):
    joints, steering, belt = acting()
    actor = dict(id='avir',file=model,joints=joints,morphs=face(),visemes=speech())
    s = Set()
    cockpit(s,steering=steering,hub=HUB,belt=belt)
    def travel(values):
        return [dict(t=t,pos=[0,0,z],ease='linear') for t,z in values]
    # The car is the camera's reference frame. Kerbs move at road speed and
    # traffic has its own relative velocity, so the rear window has parallax.
    road = travel([(0,9.8),(4.35,-7.6),(4.82,-9.21),(5.51,-10.42),(6,-10.85)])
    cars = [travel(x) for x in [
        [(0,1.06),(2.75,-2.4),(4.03,-2.21),(5.33,1.8),(6,4.22)],
        [(0,-1.25),(4.32,-.14),(6,3.18)],[(0,-6),(6,9.82)],[(0,4.7),(6,-6.4)]]]
    street(s,road_keys=road,vehicle_keys=cars)
    sky = dict(top='#040a20',bottom='#243d66',haze=.013,
               key=dict(dir=[-.87,.31,1],color='#fff1e5',power=1.04),
               practicals=[dict(pos=[.061,1.087,.606],color='#ffbf8a',radius=.42,power=1.32),
                           dict(pos=[-.88,1.31,.88],color='#ffe5ca',radius=.97,power=1.49),
                           dict(pos=[-3.054,.838,-2.183],color='#86b9ff',radius=2.05,power=2.18)])
    camera = dict(pos=[1.295,1.60,1.78],target=[-.057,1.474,.23],fov=36,
                  focus=1.44,aperture=.0094,keys=[
                      dict(t=6,pos=[1.025,1.60,1.51],target=[-.043,1.495,.18],fov=36,ease='linear')])
    dialogue = dict(speaker='avir',at=SPEECH,text=LINE,emotion='afraid',pace=.91,mastering='clear')
    shot = dict(id='blind-bend',seconds=SECONDS,set='night-drive',camera=camera,people=[actor],
                dialogue=[dialogue],effects=[dict(kind='swoosh',at=.58,gain=.038,pan=-.41),
                                             dict(kind='seat',at=4.19,gain=.17),
                                             dict(kind='swoosh',at=4.47,gain=.081,pan=-.28)])
    return dict(version=2,title='Blind Bend',width=1920,height=1080,fps=FPS,detail=36,
                cast={'avir':dict(voice='hm_omega',language='hi')},materials=s.materials,
                sets={'night-drive':dict(sky=sky,objects=s.objects)},shots=[shot])


def write_film(folder):
    folder.mkdir(parents=True,exist_ok=False)
    model = folder/'avir-at-the-wheel.glb'
    script = film(model.name)
    avir_driver.build(model,both=True)
    def convert(x):
        if isinstance(x,np.ndarray):
            return x.round(7).tolist()
        if isinstance(x,np.generic):
            return x.item()
        raise TypeError(type(x))
    path = folder/'blind-bend.json'
    with path.open('x',encoding='utf-8') as out:
        json.dump(script,out,ensure_ascii=False,allow_nan=False,default=convert,separators=(',',':'))
    print(path, FPS*SECONDS, 'frames')


if __name__=='__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('destination',type=Path,help='new folder for the film and matched character')
    write_film(parser.parse_args().destination)
