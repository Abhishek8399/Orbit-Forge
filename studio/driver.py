"""Build a matched pair of native Orbit Forge scenes for one driving close-up.

Run from the repo root with a NEW output folder. The source GLB is never edited.
"""
from pathlib import Path
import argparse
import json
import shutil

import numpy as np

from avir import PI, V, sin, cos, unit
import avir_driver


def rx(angle):
    a = np.radians(angle)
    return V([[1.,0,0], [0,cos(a),-sin(a)], [0,sin(a),cos(a)]])


def xyz(r):
    return np.degrees([np.arctan2(r[2,1], r[2,2]), np.arcsin(np.clip(-r[2,0],-1,1)),
                       np.arctan2(r[1,0], r[0,0])]).round(6).tolist()


def align(src, dst):
    a, b = unit(V(src)), unit(V(dst))
    x, y, z = np.cross(a, b)
    k = V([[0,-z,y], [z,0,-x], [-y,x,0]])
    return np.identity(3)+k+k@k/(1+a@b)


# World coordinates in metres. Steering column points towards the driver's chest.
HUB = V([0.,1.046,.553])
RADIUS = .209
TILT = 18
WHEEL = rx(TILT)


def rim(angle):
    return HUB+RADIUS*WHEEL@V([sin(angle),cos(angle),0])


def solve_arm(sign, shoulder, wrist, pole, palm, chest):
    """Return local upper arm, forearm and hand rotations for a world-space grip."""
    upper, lower = V([sign*.13,-.26,0]), V([sign*.05,-.21,0])
    distance = np.linalg.norm(wrist-shoulder)
    if not abs(np.linalg.norm(upper)-np.linalg.norm(lower)) < distance < np.linalg.norm(upper)+np.linalg.norm(lower):
        raise ValueError(f'Wrist {sign:+d} is outside arm reach ({distance:.4f} m)')
    axis = unit(wrist-shoulder)
    run = (upper@upper-lower@lower+distance**2)/(2*distance)
    elbow = shoulder+run*axis+np.sqrt(upper@upper-run**2)*unit(pole-axis*(pole@axis))
    ua = align(upper, elbow-shoulder)
    fa = align(lower, wrist-elbow)
    return xyz(chest.T@ua), xyz(ua.T@fa), xyz(fa.T@palm)


def performance():
    lean, shoulder_lean = 16, 22
    joints = dict(spine=[lean,0,0], chest=[shoulder_lean-lean,0,0],
                  neck=[-8,0,0], head=[-8,10,-4])
    for sign, side in ((1,'.L'), (-1,'.R')):
        joints['thigh'+side] = [-81,sign*5,0]
        joints['shin'+side] = [71,0,0]
        joints['foot'+side] = [8,0,0]
        shoulder = (V([0,1.01,0])+rx(lean)@V([0,.18,0])
                    +rx(shoulder_lean)@V([sign*.22,.08,0]))
        if sign>0:
            angle = np.radians(26)
            tangent = WHEEL@V([cos(angle),-sin(angle),0])
            radial = unit(rim(angle)-HUB)
            forward = np.cross(tangent, radial)
            wrist = rim(angle)-.0185*tangent+.0397*radial-.111*forward
            palm = np.column_stack([tangent,-forward,radial])
            pole = V([.74,-1,.1])
        else:
            wrist = V([-.199,.958,.191])
            across = unit(V([.72,-.21,1.]))
            tangent = unit(np.cross(V([0,1.,0]),across))
            palm = np.column_stack([tangent,-across,np.cross(tangent,-across)])
            pole = V([-.81,-.36,-.8])
        for name, rotation in zip(('upperArm','forearm','hand'),
                                  solve_arm(sign, shoulder, wrist, pole, palm, rx(shoulder_lean))):
            joints[name+side] = rotation
    expression = dict(worry=.51, archLeft=.32, browsDown=.21, lookLeft=.24,
                      lookUp=.03, blink=.162, frown=.41, whisper=.38)
    return dict(id='avir', shape='glb',
                joints={name:[dict(t=0,rot=r)] for name,r in joints.items()},
                morphs={name:[dict(t=0,value=v)] for name,v in expression.items()})


class Set:
    def __init__(self):
        self.objects = []
        self.materials = {}

    def material(self, name, rgb, glow=0., rough=.97, metal=0.):
        self.materials[name] = dict(color='#'+rgb, rough=rough, glow=glow, metal=metal)

    def add(self, shape, mat, pos, size, rot=(0,0,0), bevel=0., label=None):
        obj = dict(shape=shape, mat=mat, pos=pos, scale=size)
        if any(rot):
            obj['rot'] = rot
        if bevel:
            obj['bevel'] = bevel
        if label:
            obj['id'] = label
        self.objects.append(obj)

    def box(self, mat, pos, size, rot=(0,0,0), bevel=.12, label=None):
        self.add('box', mat, pos, size, rot, bevel, label)

    def line(self, mat, path, radius, label=None):
        self.objects.append(dict(shape='tube', mat=mat, path=path, radius=radius))
        if label:
            self.objects[-1]['id'] = label


def cockpit(s, *, steering=None, hub=HUB, belt=None):
    for key, color in dict(shell='101528', leather='263347', insert='192137',
                            seam='50657b', roof='202135', window='182038',
                            rubber='0c1220', band='412c31', belt='263247',
                            wheel='201c26', rim='342328', trim='40546a',
                            enamel='112137', buckle='5d7380', weave='27364c').items():
        s.material(key, color)
    s.material('copper','b06b47',.04,.62,.19)
    s.material('pinstripe','465471',.03)
    s.material('ivory','79ddd7',1.28)
    s.material('indicator','ff7745',1.45)
    s.material('dashline','427fa4',.36)
    # The footwell and pedal height are tied to the seated shoe soles.
    s.box('rubber',[.448,.305,.023],[1.95,.056,1.732],bevel=.03,label='footwell')
    # Upholstery. Stitching sits on the bolsters, with space behind a forward lean.
    for x in (0,.91):
        s.box('insert',[x,.612,.045],[.578,.182,.449],bevel=.29,label='seat-pan' if not x else None)
        s.box('leather',[x,1.105,-.198],[.562,.88,.19],[-10,0,0],.28)
        s.box('insert',[x,1.124,-.111],[.414,.786,.063],[-10,0,0],.27)
        for side in (-1,1):
            q = x+side*.235
            s.box('leather',[q,1.108,-.104],[.115,.788,.195],[-10,0,side*3.2],.35)
            s.line('seam',[[q+.017*side,.784,.048],[q,.925,.028],[q-.005*side,1.3,-.036],
                           [q-.023*side,1.456,-.069]],.0032)
            s.add('cylinder','trim',[x+side*.105,1.545,-.27],[.027,.22,.027])
        # Piping rests on the exposed face of the headrest.
        s.box('leather',[x,1.696,-.282],[.406,.32,.195],[-9,0,0],.33)
        s.box('insert',[x,1.698,-.214],[.354,.263,.079],[-9,0,0],.3)
        s.line('seam',[[x-.156,1.602,-.147],[x-.154,1.76,-.169],[x-.13,1.803,-.183],
                       [x+.13,1.803,-.183],[x+.154,1.76,-.169],[x+.156,1.602,-.147]],.003)
    s.box('leather',[.45,1.04,-1.01],[1.775,.778,.26],[-11,0,0],.19)
    for x in (-.035,.455,.958):
        s.box('insert',[x,1.462,-1.09],[.358,.239,.184],[-10,0,0],.32)
    # Front and rear window openings, pillars, recessed trim and door furniture.
    s.box('roof',[.449,2.116,-.31],[2.06,.135,2.53],bevel=.19)
    s.box('rubber',[.447,2.04,-1.293],[1.99,.098,.13])
    for side in (-1,1):
        x=.45+side*.953
        s.box('shell',[x,.864,-.057],[.143,.697,2.61],bevel=.085)
        s.box('rubber',[x-side*.035,1.221,-.08],[.102,.059,2.42],bevel=.27)
        s.box('trim',[x-side*.088,1.2,-.08],[.011,.026,2.42])
        s.box('leather',[x-side*.052,1.09,.19],[.091,.141,.73],bevel=.24)
        s.box('copper',[x-side*.107,1.108,.38],[.016,.021,.24])
        for z, width, tilt in ((-.992,.317,-24),(-.32,.145,5),(.993,.145,-34)):
            s.box('window',[x,1.62,z],[.145,1.075,width],[tilt,0,0],.12)
            s.box('rubber',[x-side*.006,1.62,z-width/2],[.159,1.079,.032],[tilt,0,0],.18)
        s.box('roof',[x,2.031,-.13],[.208,.135,2.4])
        s.line('trim',[[x-side*.088,1.21,-.307],[x-side*.094,1.963,-.228],
                       [x-side*.094,1.987,.603],[x-side*.084,1.943,.729],
                       [x-side*.088,1.222,1.202]],.011)
    # Belt drapes from the outboard pillar, over the far shoulder and forward
    # of the shirt to the inboard buckle. Weave follows the curved webbing.
    s.box('buckle',[-.444,1.486,-.255],[.047,.105,.039],bevel=.2)
    s.box('rubber',[.239,.833,.06],[.061,.114,.058],[0,0,-23],.22)
    s.box('copper',[.224,.877,.077],[.046,.022,.048],[0,0,-23],.12)
    belt_start = len(s.objects)
    for i in range(12):
        shift=(i-5.5)*.0041
        web=[[-.425,1.48,-.245],[-.241,1.398,.027],[-.192,1.37,.16],
             [-.165,1.323,.239],[-.138,1.292,.276],[-.093,1.244,.281],
             [-.057,1.207,.257],[.029,1.132,.205],[.131,1.006,.13],
             [.214,.9,.09],[.232,.87,.072]]
        s.line('pinstripe' if i in (0,11) else 'shell',
               [[x+shift,y+.75*shift,z+.21*shift] for x,y,z in web],.00325)
    if belt:
        waist = V([0.,1.01,0.])
        webbing = s.objects[belt_start:]
        s.objects[belt_start:] = [dict(id='shoulder-belt',shape='group',pos=waist,keys=belt,
                                     children=[dict(shape='group',pos=-waist,children=webbing)])]
    # Column, contoured wheel rim, central pad and forked spokes.
    s.add('cylinder','shell',hub+WHEEL@V([0,0,.149]),[.127,.307,.127],[90+TILT,0,0])
    wheel_start = len(s.objects)
    s.line('wheel',[rim(t) for t in np.linspace(0,2*PI,121)],.019,'wheel-rim')
    wraps = [(-1.54,-1.12),(1.12,1.54),(2.28,3.92)] if steering else [(-1.27,-.27),(.82,1.31),(2.28,3.92)]
    for start, end in wraps:
        s.line('rim',[rim(t) for t in np.linspace(start,end,32)],.0199)
    for t in (-1.44,1.44,PI):
        s.line('insert',[HUB, rim(t)],.026)
        s.line('trim',[HUB-WHEEL[:,2]*.027, rim(t)*.93+HUB*.07-WHEEL[:,2]*.017],.008)
    s.box('rim', HUB-WHEEL[:,2]*.013,[.206,.134,.081],[TILT,0,0],.33)
    s.box('wheel', HUB-WHEEL[:,2]*.033,[.181,.109,.067],[TILT,0,0],.29)
    s.box('copper', HUB-WHEEL[:,2]*.069,[.042,.009,.004],[TILT,0,0],.28)
    if steering:
        # Conjugate the changing steering angle by the column tilt. Camera and
        # hands use this same world-space axis, independent of mesh topology.
        s.line('copper',[rim(t) for t in np.linspace(-.055,.055,11)],.0206)
        wheel = dict(shape='group',rot=[-TILT,0,0],pos=-WHEEL.T@HUB,
                     children=s.objects[wheel_start:])
        pivot = dict(id='steering',shape='group',keys=steering,children=[wheel])
        s.objects[wheel_start:] = [dict(id='column',shape='group',pos=hub,
                                        rot=[TILT,0,0],children=[pivot])]
    s.box('shell',[.444,.889,.866],[1.96,.409,.396],[5,0,0],.18)
    s.box('insert',[.44,1.036,.873],[1.918,.133,.316],[8,0,0],.24)
    for i in range(10):
        s.box('rubber',[.49+i*.017,1.1,.866],[.009,.016,.092],bevel=.175)
    s.line('dashline',[[-.43,1.06,.668],[.247,1.065,.652],[.474,1.046,.626],
                       [1.326,1.049,.677]],.004)
    for x in (-.112,.112):
        s.add('cylinder','trim',[x,1.029,.649],[.181,.058,.181],[104,0,0])
        s.add('cylinder','enamel',[x,1.039,.624],[.164,.044,.164],[104,0,0])
        def dial(t, r):
            return V([x,1.05,.599])+rx(14)@V([r*sin(t),r*cos(t),0])
        for i,t in enumerate(np.linspace(-2.24,2.24,25)):
            s.line('ivory' if i<20 else 'indicator',[dial(t,.058 if i%3==0 else .063),dial(t,.071)],.0017)
        s.line('indicator',[dial(0,0),dial(.54 if x>0 else -.78,.059)],.0028)


def street(s, *, road_keys=None, vehicle_keys=None):
    # Everything seen through the glass occupies the same space as the car.
    # Receding kerbs, buildings, headlamps and their pools on the road.
    for key, color in dict(road='142443', verge='152442', concrete='384974',
                           dash='637e9e', pole='354675', night='0b1732',
                           tower='1a3661', block='142747', far='264774',
                           spruce='0d2339', trunk='101832', taxi='235277',
                           glass='0b162c', grille='202f4c', steel='57749a').items():
        s.material(key,color)
    for key, color, glow in [('warm','ffb966',1.8),('ice','97cbff',1.63),('tail','ff453b',2.1),
                             ('light','fff0c9',3.8),('reflex','5488ae',.28),('amber','ed904f',.64),
                             ('office','67a4ce',.45),('honey','c78751',.62)]:
        s.material(key,color,glow)
    curb_start = len(s.objects)
    s.box('road',[0,-.098,-10],[60,.17,96],bevel=0)
    for x in (-5.6,-1.82,1.95,5.7):
        for z in np.arange(-40,12,4.5):
            s.box('dash',[x,0,z],[.095,.015,2.31],bevel=0)
    for side in (-1,1):
        x=side*6.23
        s.box('concrete',[x,.16,-12],[.32,.32,60],bevel=0)
        for h in (.51,.68):
            s.box('pole',[x,h,-12],[.096,.098,58],bevel=0)
        for z in np.arange(-34,9,2.35):
            s.box('steel',[x,.497,z],[.084,.475,.073],bevel=0)
            s.box('amber',[x-side*.062,.695,z],[.048,.05,.123],bevel=0)
        for i,z in enumerate(range(-37,10,7)):
            s.line('pole',[[x,.16,z],[x,3.32,z],[x-.16*side,3.73,z],
                           [x-.39*side,3.89,z],[x-1.37*side,3.98,z]],.055)
            s.box('warm',[x-1.4*side,3.92,z],[.62,.095,.25],bevel=.16)
            s.box('honey',[x-.22*side,.031,z],[.24,.01,1.32],bevel=0)
    rng=np.random.default_rng(782)
    for i in range(38):
        x,z=rng.uniform(-35,-13),rng.uniform(-43,10)
        if i>24:
            x,z=rng.uniform(-19,14),rng.uniform(-43,-23)
        w,d=rng.uniform(2,5,2)
        h=rng.uniform(3.2,13.)
        s.box(('block','tower','far')[i%3],[x,h*.5,z],[w,h,d],bevel=0)
        for j in range(16):
            side = j%2
            y=rng.integers(1,int(h/.85))*.85
            q=rng.integers(-2,3)*.34
            s.box(('office','honey','ice','office')[rng.integers(0,4)],
                  [x+(w/2+.01 if side else q),y,z+(q if side else d/2+.01)],
                  [.02 if side else .22,.218,.234 if side else .02],bevel=0)
    # Near shop lights and distant apartment windows seen at different depths.
    for i in range(16):
        z=-22+1.67*i
        x=-10.23-.32*cos(i)
        height=2.62+.55*sin(i*3.2)
        s.box('block',[x,height*.5,z],[1.7,height,1.58],bevel=0)
        s.box(('honey','office','amber','office')[i%4],[x+.865,height-.21,z],
              [.044,.114,.68+.41*sin(i)],bevel=0)
        for q in (-.33,.33):
            s.box(('warm','ice','amber')[i%3],[x+.89,1.31,z+q],[.031,.143,.157])
    for x,z in [(-5.71,-1.65),(-5.71,-6.35),(-5.71,-11.15),(-5.71,-16.15),
                (-2.65,-8.35),(-2.65,-15.75),(2.63,-9.18)]:
        s.line('pole',[[x,.025,z],[x,2.38,z],[x+.062,2.527,z],[x+.313,2.63,z]],.026)
        s.add('sphere','warm',[x+.336,2.61,z],[.19,.115,.158])
        s.add('sphere','honey',[x+.336,2.54,z],[.23,.048,.19])
    for i in range(8):
        z=-35+i*5.06
        x=-rng.uniform(9.29,11.5)
        s.box('trunk',[x,1,z],[.19,2.04,.18],bevel=0)
        for j in range(3):
            s.add('sphere','spruce',[x+.46*(j-1),2.38+.58*(j==1)+.45*sin(i),z+.3*j],
                  [1.56,1.64+.37*cos(j),1.32])
    if road_keys:
        curb = s.objects[curb_start:]
        s.objects[curb_start:] = [dict(id='roadside',shape='group',keys=road_keys,children=curb)]
    for index, (x,z) in enumerate([(-3.695,-4.23),(.36,-8.18),(-3.59,-19.81),(3.35,-16.2)]):
        start = len(s.objects)
        s.box('taxi',[x,.655,z],[1.81,.688,3.98],bevel=.27)
        s.box('glass',[x,1.171,z-.24],[1.65,.74,2.39],bevel=.31)
        s.box('steel',[x,1.018,z+1.435],[1.653,.035,1.01],[5,0,0],.15)
        s.box('taxi',[x,1.532,z-.245],[1.42,.097,1.91],bevel=.39)
        s.box('grille',[x,.622,z+1.963],[1.48,.314,.112])
        for q in range(3):
            s.box('steel',[x,.591+q*.061,z+2.023],[.805,.015,.024])
        for side in (-1,1):
            p=x+side*.641
            s.box('steel',[p,.82,z+1.975],[.41,.151,.134],bevel=.32)
            s.add('sphere','light',[p,.838,z+2.047],[.166,.129,.062])
            s.add('sphere','warm',[p+side*.147,.834,z+2.049],[.07,.102,.042])
            s.box('ice',[p,.759,z+2.036],[.365,.018,.029])
            for j in range(7):
                s.box('reflex' if j else 'ice',[p,.012,z+2.31+j*.378],
                      [.314-.021*j,.007,.304-.027*j],bevel=0)
        if vehicle_keys:
            s.objects[start:] = [dict(id=f'traffic-{index}',shape='group',keys=vehicle_keys[index],
                                       children=s.objects[start:])]


def scene(model, width=1280):
    s=Set()
    cockpit(s)
    street(s)
    # Warm instrument bounce, cool window light and the passing headlamp pair.
    lamps=[dict(pos=[.062,1.06,.604], color='#ffa865', radius=.43, power=1.71),
           dict(pos=[-.88,1.31,.88], color='#ffdfb4', radius=.97, power=1.69),
           dict(pos=[-3.054,.838,-2.183], color='#90bdff', radius=2.05, power=2.19)]
    return dict(width=width,height=width*9//16,seconds=1,detail=36,
                camera=dict(pos=[1.253,1.647,1.56],target=[-.081,1.501,.224],fov=33.85,
                            focus=1.643,aperture=.011),
                sky=dict(top='#030719',bottom='#233d68',haze=.014,practicals=lamps,
                         key=dict(dir=[-.91,.30,1.],color='#ffdcab',power=1.13)),
                materials=s.materials,objects=[dict(performance(),file=model)]+s.objects)


def save(path, data):
    def convert(item):
        if isinstance(item,np.ndarray):
            return item.round(7).tolist()
        if isinstance(item,np.generic):
            return item.item()
        raise TypeError(type(item))
    with path.open('x',encoding='utf-8') as f:
        json.dump(data,f,default=convert,separators=(',',':'),allow_nan=False)
    print(path,len(data['objects']),'objects',data['width'],'x',data['height'])


def paired(folder):
    folder.mkdir(parents=True,exist_ok=False)
    shutil.copyfile(Path(__file__).resolve().parents[1]/'films'/'avir.glb',folder/'avir.glb')
    avir_driver.build(folder/'avir-driver.glb')
    data=scene('avir.glb',1920)
    save(folder/'before.json',data)
    data['objects'][0]['file']='avir-driver.glb'
    save(folder/'after.json',data)


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('destination',type=Path)
    paired(parser.parse_args().destination)
