"""Build Avir, an original Orbit Forge character. No downloaded geometry.
Run with Python 3.10+ and NumPy. Model dimensions below are centimeters.
"""
from collections import defaultdict
from pathlib import Path
import argparse
import json
import math
import struct

import numpy as np

PI = np.pi
sin, cos = np.sin, np.cos
V = np.array
shapes = ('aa', 'ee', 'ih', 'oh', 'oo', 'mbp', 'fv', 'tdn', 'sh', 'blink',
          'browsUp', 'browsDown', 'eyesWide', 'smile', 'frown', 'lookLeft', 'lookRight',
          'lookUp', 'lookDown', 'contract', 'worry', 'archLeft', 'sweat',
          'grin', 'gasp', 'fear', 'clench', 'shout', 'aside', 'whisper')


def unit(v):
    return v / np.maximum(1e-12, np.linalg.norm(v, axis=-1, keepdims=True))


def smooth(u):
    u = np.clip(u, 0., 1.)
    return u*u*(3-2*u)


def normals(v, tri):
    f = np.cross(v[tri[:, 1]]-v[tri[:, 0]], v[tri[:, 2]]-v[tri[:, 0]])
    return unit(np.stack([np.bincount(tri.ravel(), np.repeat(axis, 3), minlength=len(v))
                          for axis in f.T], axis=-1))


def orient(faces, points):
    # Propagate a common winding through the closed control cage.
    edges = defaultdict(list)
    adj = defaultdict(list)
    for i, f in enumerate(faces):
        for a, b in zip(f, f[1:]+f[:1]):
            edges[min(a,b), max(a,b)].append((i, a < b))
    for e, pair in edges.items():
        if len(pair) != 2:
            raise ValueError(('open or branched edge', e, pair))
        (a, x), (b, y) = pair
        adj[a].append((b, x == y))
        adj[b].append((a, x == y))
    q, flip = [0], {0:False}
    for i in q:
        for j, change in adj[i]:
            new = flip[i] ^ change
            if j not in flip:
                q.append(j)
                flip[j] = new
            assert flip[j] == new
    assert len(flip) == len(faces)
    faces = [f[::-1] if flip[i] else f for i,f in enumerate(faces)]
    volume = sum(np.dot(points[f[0]], np.cross(points[f[k]], points[f[k+1]]))
                 for f in faces for k in range(1,len(f)-1))
    return faces if volume > 0 else [f[::-1] for f in faces]


def subdivide(v, faces, tags):
    # Catmull-Clark with shared edge points, including thumb and finger webs.
    edges = {}
    edge_faces = []
    neighbors = [[] for _ in v]
    polygons = [[] for _ in v]
    fp = V([v[f].mean(axis=0) for f in faces])
    quads, groups = [], []
    for i, f in enumerate(faces):
        loop = []
        for a, b in zip(f, f[1:]+f[:1]):
            key = (min(a,b),max(a,b))
            if key not in edges:
                edges[key] = len(edge_faces)
                edge_faces.append([])
                neighbors[a].append(b)
                neighbors[b].append(a)
            j = edges[key]
            edge_faces[j].append(i)
            polygons[a].append(i)
            loop.append(len(v)+len(fp)+j)
        for k,a in enumerate(f):
            quads.append([a,loop[k],len(v)+i,loop[k-1]])
            groups.append(tags[i])
    vp = []
    for i, ns in enumerate(neighbors):
        n = len(ns)
        vp.append((fp[polygons[i]].mean(axis=0) + v[ns].mean(axis=0) + (n-2)*v[i])/n)
    ep = (v[V(list(edges))].sum(axis=1)+fp[V(edge_faces)].sum(axis=1))*.25
    return np.vstack((vp,fp,ep)), quads, groups


def body():
    points, faces, groups = [], [], []

    def point(*p):
        points.append(p)
        return len(points)-1

    def face(f, group):
        faces.append(f)
        groups.append(group)

    def bridge(a,b,group,skip=()):
        assert len(a)==len(b)
        for j in range(len(a)):
            if j in skip:
                continue
            k=(j+1)%len(a)
            face([a[j],a[k],b[k],b[j]],group)

    def ring(y,w,d,z=0,x=0,n=32,start=0):
        return [point(x+w*sin(a),y,z+d*cos(a)) for a in np.arange(n)*2*PI/n+start]

    # Hip, rib cage, shoulder girdle, neck and jaw share a single loft.
    rows = [(85,19,12),(91,19.2,12.6),(96,18,11.5),(106,18.9,11.9),
            (115,21,13),(120,22.8,13.6),(126,24.6,13.6),(131,25,12.5),
            (135,24,10.4),(137.5,19,9.2),(139,11,8.7),(140,9,8.3),
            (144,8.3,8,-.7),(148,8.4,8,-.4),(146,10.8,12.8,3.1),
            (146.4,12.1,15.8,3.5),(149,15.2,18,2.1),(153,17.9,19.6,1),
            (157,19.7,20.4,.5),(161,21,21.2,.1),(165,21.8,21.7,0),
            (169,22.1,21.8,0),(173,22.3,21.7,0),(177,22.2,21.8,0),
            (181,21.8,21.9,0),(185,21.3,21.5,-.5),(188,20.6,20.7,-1),
            (192,18.9,19,-1),(196,15.3,15.8,-1),(198.5,10.4,11,-1),
            (200,5,5,-1)]
    rings = [ring(*p) for p in rows]
    for i in range(1,len(rings)):
        openings = (*range(5,11),*range(21,27)) if 5<=i<=8 else ()
        bridge(rings[i-1],rings[i],'coat' if 3<=i<=11 else 'pants' if i<3 else 'skin',openings)
    face(rings[-1],'skin')
    crotch=[point(0,82-2*cos(a),-11*sin(a)) for a in np.linspace(-PI/2,PI/2,9)[1:-1]]
    for side in (1,-1):
        # Dividing the pelvis with a shared saddle leaves two leg loops.
        prev=[rings[0][(side*i)%32] for i in range(17)]+crotch[::-1]
        for y,x,w,d,z in [(79,10,9.5,11,0),(68,10.6,9.4,10.2,0),
                          (52,11.3,7.7,8,1),(45,11.4,7.4,7.8,1.5),
                          (37,11.8,7.6,8.2,0),(22,12,6.4,6.5,-1),
                          (12,12,5.3,5.2,-1),(10,12,5.6,6.5,-.2),
                          (7,12,6.3,12,4),(5,12,6.7,13.4,5),(1,12,6.8,13.5,5),
                          (.1,12,6.4,13,5)]:
            nxt=ring(y,w*side,d,z,x*side,24,-PI/6)
            bridge(prev,nxt,'pants' if y>=12 else 'shoe')
            prev=nxt
        face(prev,'shoe')

        def arm_loop(x,y,a,w,d):
            return [point(side*(x+sin(t)*sin(a)*w), y+sin(t)*cos(a)*w, d*cos(t))
                    for t in np.arange(20)*PI/10]

        def at(i,j):
            return rings[i][(side*j)%32]

        # Follow the shoulder cutout from its anterior midpoint.
        prev=([at(6,5),at(7,5)]+[at(8,j) for j in range(5,12)]+[at(i,11) for i in (7,6,5)]
              +[at(4,j) for j in range(11,4,-1)]+[at(5,5)])
        for x,y,angle,w,d in [(24,126,26,10,8),(27,124,50,9,8.4),(29,119,65,8,8),
                              (32,110,70,7.7,7),(35,101,71,6.3,6.3),
                              (36,96,76,6.8,6.4),(39,86,77,5.2,4.8),(40,82,79,4.8,4),
                              (40.4,80,81,4.4,3.5),(40.7,78,82,4.7,3)]:
            nxt=arm_loop(x,y,np.radians(angle),w,d)
            bridge(prev,nxt,'coat' if y>82 else 'cuff' if y>=80 else 'skin')
            prev=nxt
        hand=[prev]
        for x,y,w,d in [(41,76,5.5,2.95),(41.3,74,6.2,3),(41.5,72,6.35,2.7),
                        (41.7,70,6.4,2.3),(41.85,68.5,6.35,1.9)]:
            nxt=arm_loop(x,y,PI/2,w,d)
            bridge(hand[-1],nxt,'skin',range(13,17) if y>=72 else ())
            hand.append(nxt)
        # A thumb branches off the radial side of the palm.
        loop=([hand[0][i] for i in range(13,18)]+[hand[j][17] for j in (1,2)]
              +[hand[3][i] for i in range(17,12,-1)]+[hand[j][13] for j in (2,1)])
        digits=[(loop,35.8,75,-.62,9.8,1.75)]
        cuts=[15,18,20,22,25]
        webs=[None]+[point(side*(41.85+q),68.5,0) for q in (-3.25,0,3.25)]+[None]
        for k,(a,b) in enumerate(zip(cuts,cuts[1:])):
            loop=[hand[-1][i%20] for i in range(a,b+1)]
            if k<3:loop.append(webs[k+1])
            loop.extend(hand[-1][(10-i)%20] for i in range(b-int(k==3),a-1+int(k==0),-1))
            if k>0:loop.append(webs[k])
            digits.append((loop,[36.95,40.18,43.53,46.75][k],68.5,
                           [-.125,-.028,.08,.19][k],[9.3,10.3,9.4,7.5][k],[1.41,1.46,1.39,1.26][k]))
        for k,(prev,x,y,tilt,length,radius) in enumerate(digits):
            p=V([points[j] for j in prev])
            az=np.unwrap(np.arctan2(side*p[:,0]-x,p[:,2]))
            start=np.mean(az-np.arange(len(prev))*2*PI/len(prev))
            for t,rr in [(.17,1),(.46,.97),(.7,.89),(.84,.9),(.95,.75),(1,.34)]:
                z=(.25 if k else 2)*t-.8*t*t
                nxt=ring(y-t*length,side*rr*radius,radius*rr,z,
                         side*(x+tilt*length*t),len(prev),start)
                bridge(prev,nxt,'skin')
                prev=nxt
            face(prev,'skin')
    # Compact the unused vertices in the two arm openings before subdivision.
    used=np.unique(np.concatenate(faces))
    index=np.zeros(len(points),dtype=int)
    index[used]=np.arange(len(used))
    v=V(points)[used]
    faces=[index[f].tolist() for f in faces]
    faces=orient(faces,v)
    for _ in range(2):
        v,faces,groups=subdivide(v,faces,groups)
    quads=V(faces)
    tri=np.vstack((quads[:,[0,1,2]],quads[:,[0,2,3]]))
    tags=np.tile(groups,2)
    # A curved forehead, broad cheekbones and tapered bridge, sculpted into
    # the same continuous surface as the chin and neck.
    x,y,z=v.T
    def bump(cx,cy,wx,wy):
        return np.exp(-((np.abs(x)-cx)/wx)**2-((y-cy)/wy)**2)
    mask=smooth(z/9)*smooth((y-145)/4)
    z+=mask*(1.05*bump(12,165,5,4)-.7*bump(9,172,6,4)+.42*bump(9,178,7,3)
             +.48*bump(0,155,8,4)+2.5*bump(0,169,2.7,7.7)+4.15*bump(0,163.2,3.38,2.58)
             +1.48*bump(3,162.7,1.8,1.74)+.6*bump(0,149,5,3))
    return v,tri,tags


# Articulated rest pose. Coordinates are absolute here, local in glTF.
bones = []
def bone(name, parent, location):
    bones.append((name,parent,V(location,dtype=float)))


bone('hips',None,[0,88,0])
bone('spine','hips',[0,101,0])
bone('chest','spine',[0,119,0])
bone('neck','chest',[0,137,0])
bone('head','neck',[0,155,0])
for sign, suffix in ((1,'.L'),(-1,'.R')):
    bone('upperArm'+suffix,'chest',[sign*22,127,0])
    bone('forearm'+suffix,'upperArm'+suffix,[sign*35,101,0])
    bone('hand'+suffix,'forearm'+suffix,[sign*40,80,0])
    for digit,x in zip(('thumb','index','middle','ring','little'),(35.8,36.95,40.18,43.53,46.75)):
        bone(digit+suffix,'hand'+suffix,[sign*x,75 if digit=='thumb' else 68.5,0])
    bone('thigh'+suffix,'hips',[sign*10,83,0])
    bone('shin'+suffix,'thigh'+suffix,[sign*11.4,45,1.5])
    bone('foot'+suffix,'shin'+suffix,[sign*12,10,0])

joint_id={name:i for i,(name,_,_) in enumerate(bones)}


def skin(v,rig):
    j=np.zeros((len(v),4),dtype='u1')
    w=np.zeros((len(v),4),dtype='<f4')
    w[:,0]=1
    if rig!='body':
        j[:,0]=joint_id[rig]
        return j,w
    x,y,z=v.T
    j[:,0]=joint_id['hips']

    def blend(mask,a,b,amount):
        f=smooth(amount[mask])
        j[mask,0],j[mask,1]=joint_id[a],joint_id[b]
        w[mask,0],w[mask,1]=1-f,f

    blend(y>=92,'hips','spine',(y-92)/16)
    blend(y>=108,'spine','chest',(y-108)/15)
    blend(y>=133,'chest','neck',(y-133)/10)
    blend(y>=141,'neck','head',(y-141)/7 + np.maximum(z-5,0)*.033)
    for s,suf in ((1,'.L'),(-1,'.R')):
        a=x*s
        arm=(y<136)&(a>np.clip(26-(y-108)*.38,19,24))
        blend(arm,'chest','upperArm'+suf,(a-19)/9)
        blend(arm&(y<109),'upperArm'+suf,'forearm'+suf,(109-y)/16)
        blend(arm&(y<85),'forearm'+suf,'hand'+suf,(85-y)/10)
        for k,name in enumerate(('index','middle','ring','little')):
            # Match the fan of the spread digits even below the knuckles.
            ax=(a-41.85)/(1+.015*np.maximum(68.5-y,0))
            loc=(ax>=(-6.72,-3.30,0,3.3)[k])&(ax<(-3.30,0,3.3,9)[k])
            blend(arm&loc&(y<70),'hand'+suf,name+suf,(70-y)/3.5)
        blend(arm&(a<35.25)&(y<76),'hand'+suf,'thumb'+suf,(35.25-a)/2.4)
        leg=(a>=0)&(a<24)&(y<90)
        blend(leg,'hips','thigh'+suf,(90-y)/15)
        blend(leg&(y<55),'thigh'+suf,'shin'+suf,(55-y)/19)
        blend(leg&(y<18),'shin'+suf,'foot'+suf,(18-y)/11)
    j[w==0]=0
    return j,w


class Character:
    weights = staticmethod(skin)
    target_names = shapes
    eye_scale = 1.
    soft_toon = False

    def __init__(self):
        self.primitives=[]
        self.materials=[]
        self.accessors=[]
        self.views=[]
        self.raw=bytearray()
        self.zeros={}

    def buffer(self,a,kind,position=False):
        x=np.ascontiguousarray(a)
        code={'uint8':5121,'uint16':5123,'uint32':5125,'float32':5126}[str(x.dtype)]
        while len(self.raw)%4:
            self.raw.append(0)
        item=dict(bufferView=len(self.views),componentType=code,count=len(x),type=kind)
        if position:
            item.update(min=x.min(axis=0).tolist(),max=x.max(axis=0).tolist())
        self.views.append(dict(buffer=0,byteOffset=len(self.raw),byteLength=x.nbytes))
        self.raw.extend(x.tobytes())
        self.accessors.append(item)
        return len(self.accessors)-1

    def zero(self,count):
        if count not in self.zeros:
            self.zeros[count]=len(self.accessors)
            self.accessors.append(dict(componentType=5126,count=count,type='VEC3',min=[0]*3,max=[0]*3))
        return self.zeros[count]

    def part(self,name,color,v,f,rig='head',rough=.9,glow=0,poses=None,bind=None,shade=None):
        p=V(v,dtype=float)
        f=V(f,dtype=int)
        def surface(points):
            n=normals(points,f)
            return n if shade is None else shade(points,n)
        n=surface(p)
        if (np.linalg.norm(n,axis=1)<.9).any():
            raise ValueError('bad normals: '+name)
        joints,weights=self.weights(p if bind is None else bind,rig)
        attrs=dict(POSITION=self.buffer((p/100).astype('<f4'),'VEC3',True),
                   NORMAL=self.buffer(n.astype('<f4'),'VEC3'),JOINTS_0=self.buffer(joints,'VEC4'),
                   WEIGHTS_0=self.buffer(weights,'VEC4'))
        rgb=[(c/255)**2.2 for c in bytes.fromhex(color)]
        mat=dict(name=name,pbrMetallicRoughness=dict(baseColorFactor=rgb+[1],metallicFactor=0,roughnessFactor=rough))
        if glow:
            mat['emissiveFactor']=[min(1,c*glow) for c in rgb]
        if name in ('continuous skin','jawline'):
            drop=jaw_offset(p)
            poses={**(poses or {}), **{k:p+drop*(mouth_shapes[k][2]-.21)/3.43 for k in ('aa','ee','ih','oh','oo','tdn','sh','grin','gasp','fear','shout')}}
        targets=[]
        for key in self.target_names:
            dst=(poses or {}).get(key)
            if dst is None:
                targets.append(dict(POSITION=self.zero(len(p))))
            else:
                targets.append(dict(POSITION=self.buffer(((dst-p)/100).astype('<f4'),'VEC3',True),
                                    NORMAL=self.buffer((surface(dst)-n).astype('<f4'),'VEC3')))
        self.primitives.append(dict(attributes=attrs,indices=self.buffer(f.ravel().astype('<u4'),'SCALAR'),
                                    material=len(self.materials),targets=targets))
        self.materials.append(mat)

    def write(self,path):
        nodes=[]
        ibm=[]
        for name,parent,p in bones:
            local=p if parent is None else p-bones[joint_id[parent]][2]
            node=dict(name=name,translation=(local/100).tolist())
            children=[i for i,(_,par,_) in enumerate(bones) if name==par]
            if children:node['children']=children
            nodes.append(node)
            mat=np.eye(4)
            mat[:3,3]=-p/100
            ibm.append(mat.T.ravel())
        nodes.append(dict(name='Avir',mesh=0,skin=0))
        bind=self.buffer(V(ibm,dtype='<f4'),'MAT4')
        m=dict(name='Avir',primitives=self.primitives,weights=[0.]*len(self.target_names),extras=dict(targetNames=self.target_names))
        if self.soft_toon:
            m['extras']['orbitSoftToon']=True
        doc=dict(asset=dict(version='2.0',generator='Orbit Forge / studio/avir.py',copyright='Original character, CC0-1.0'),
                 meshes=[m],nodes=nodes,materials=self.materials,
                 skins=[dict(joints=list(range(len(bones))),inverseBindMatrices=bind,skeleton=0)],
                 scene=0,scenes=[dict(nodes=[0,len(bones)])],buffers=[dict(byteLength=len(self.raw))],
                 accessors=self.accessors,bufferViews=self.views)
        meta=json.dumps(doc,separators=(',',':'),allow_nan=False).encode()
        meta+=b' '*(-len(meta)%4)
        self.raw+=b'\0'*(-len(self.raw)%4)
        path.parent.mkdir(parents=True,exist_ok=True)
        with path.open('xb') as out:
            out.write(struct.pack('<5I',0x46546c67,2,28+len(meta)+len(self.raw),len(meta),0x4e4f534a))
            out.write(meta)
            out.write(struct.pack('<2I',len(self.raw),0x004e4942))
            out.write(self.raw)
        print(path,'bytes',path.stat().st_size,'joints',len(bones),'targets',len(self.target_names),'parts',len(self.primitives))


# Parametric patches have real depth. Evaluate the same topology at every
# expression so the target deltas remain in model space.
def grid(fn,cols=40,rows=10,reverse=False):
    u,t=np.meshgrid(np.linspace(0,1,cols+1),np.linspace(0,1,rows+1))
    v=np.stack(np.broadcast_arrays(*fn(u,t)),axis=-1).reshape(-1,3)
    a=np.arange(u.size).reshape(u.shape)[:-1,:-1].ravel()
    b,c,d=a+1,a+cols+1,a+cols+2
    f=np.concatenate((np.stack([a,b,d],1),np.stack([a,d,c],1)))
    return v,f[:,::-1] if reverse else f


def patch(model,name,color,fn,keys=(),cols=36,rows=8,reverse=False,**kw):
    src,f=grid(lambda u,v:fn(u,v,''),cols,rows,reverse)
    targets={k:grid(lambda u,v:fn(u,v,k),cols,rows)[0] for k in keys}
    model.part(name,color,src,f,poses=targets,**kw)


def oval(model,name,color,center,scale,roll=0,**kw):
    def shell(u,v,k):
        phi=(u-.5)*PI*2
        theta=(v-.5)*PI*.998
        x=scale[0]*cos(theta)*sin(phi)
        y=scale[1]*sin(theta)
        return center[0]+x*cos(roll)-y*sin(roll),center[1]+y*cos(roll)+x*sin(roll),center[2]+scale[2]*cos(theta)*cos(phi)
    patch(model,name,color,shell,cols=40,rows=24,**kw)


def sweep(model,name,color,points,rx,rz,**kw):
    # Rounded swept locks and fabric folds along a cubic Bezier arc.
    def lock(u,v,k):
        b=np.stack(((1-u)**3,3*u*(1-u)**2,3*u*u*(1-u),u**3),axis=-1)
        p=b@V(points)
        t=np.stack(((1-u)**2,2*u*(1-u),u*u),axis=-1)@np.diff(V(points),axis=0)
        side=unit(np.stack((-t[:,:,1],t[:,:,0],u*0),axis=-1))
        f=.025+sin(PI*u)**.58
        a=(v-.5)*PI*2
        q=p+side*(rx*f*sin(a))[:,:,None]
        q[:,:,2]+=rz*f*cos(a)
        return q[:,:,0],q[:,:,1],q[:,:,2]
    patch(model,name,color,lock,cols=36,rows=20,**kw)


def garment(model,v,tri,tags):
    # The skin remains a single manifold, even under the jacket and boots.
    n=normals(v,tri)
    for tag,color,offset in [('coat','16516b',.65),('cuff','c07832',.52),('pants','242b46',.53),('shoe','392536',.58)]:
        ids,ix=np.unique(tri[tags==tag].ravel(),return_inverse=True)
        model.part(tag,color,(v+n*offset)[ids],ix.reshape(-1,3),'body',bind=v[ids])

    def collar(u,t,key):
        a=(u-.5)*2*PI
        rr=1.75*sin(PI*t)
        return (17.9-6.6*t+rr)*sin(a),130.8+12.5*t-1.84*cos(a)-.86*sin(2*a), (15.5-5.3*t+rr)*cos(a)+.7
    patch(model,'high collar','993827',collar,cols=90,rows=16,rig='body')
    def inside(u,v,k):
        x,y,z=collar(u,1.,k)
        return x*(1-.56*v),y-v*3.9,z*(1-.61*v)
    patch(model,'collar lining','732631',inside,cols=90,rows=5,rig='body')
    def hem(u,v,k):
        x,y,z=collar(u,0,k)
        return x*(1-.42*v),y-v*.55,z*(1-.42*v)
    patch(model,'scarf hem','7d2924',hem,cols=90,rows=5,rig='body',reverse=True)
    for i,t0 in enumerate([.1,.65,.92]):
        patch(model,'woven piping','f5aa4b' if i==2 else 'bd4f2b',
              lambda u,t,k:(lambda x,y,z:(x*1.012,y,z*1.012))( *collar(u,t0+.046*t,k) ),
              cols=90,rows=3,rig='body')
    for y,z in [(127,14.1),(120,14.36),(112,13.3),(104,12.4)]:
        oval(model,'brass stud','e69941',[0,y,z],[.98,.98,.4],rig='chest',rough=.42)


def cheek_depth(v):
    # Sample the frontal surface by height on the subdivided face.
    front=v[(v[:,1]>149)&(v[:,1]<190)&(v[:,2]>0)]
    scan={}
    for x,y,z in front:
        scan.setdefault(round(y,4),[]).append((x,z))
    lines=[(y,sorted(p)) for y,p in sorted(scan.items()) if len(p)>32]
    xx=np.linspace(-20,20,801)
    zz=V([np.interp(xx,*V(p).T) for y,p in lines])
    yy=V([y for y,p in lines])

    def depth(x,y):
        a=np.clip(np.searchsorted(yy,y),1,len(yy)-1)
        b=np.clip((x+20)*20,0,len(xx)-1.001)
        i=b.astype(int)
        def row(j):
            return zz[j,i]+(zz[j,i+1]-zz[j,i])*(b-i)
        return row(a-1)+(row(a)-row(a-1))*np.clip((y-yy[a-1])/(yy[a]-yy[a-1]),0,1)
    return depth


SKIN='b16c47'


def eyes(model,depth):
    for s in [-1,1]:
        cx,cy,w=9.34,171.35,6.62
        scale=model.eye_scale

        def pos(q,h,d=0):
            x=s*(cx+scale*w*q)
            y=cy+h+.36*q if scale==1 else cy+scale*(h+.36*q)
            r=np.maximum(0,1-q*q-(h/7.55)**2)
            return x,y,depth(x,y)+.122+1.45*r+d

        def lid(q,top,key):
            arch=np.sqrt(1-q*q)
            line=-1.22*(1-q*q)
            if key=='blink':
                return line+(.055 if not top else -.055)*arch
            if top:return arch*((6.73 if key=='eyesWide' else 5.13)-.28*q)
            return -arch*(6.08 if key=='eyesWide' else 4.84)

        def corner(q):
            # Bring the two lid edges and liner down to the eyeball together.
            # At an oblique angle, a floating rim otherwise projects past it.
            return smooth((np.abs(q)-.88)/.115) if scale < 1 else 0.

        def eye(u,v,k):
            if scale < 1:
                q=sin((u-.5)*3.126)
                arch=np.sqrt(1-q*q)
                if k=='blink':
                    h=-1.22*(1-q*q)+.02*arch*(v-.5)
                else:
                    h=(1-v)*lid(q,False,k)+v*lid(q,True,k)
                # A small overlap under the lid prevents an exposed seam when
                # interpolating between squint, rest and widened eyes.
                return pos(q,h+.24*(v-.5)*arch,.16*corner(q))
            q=sin((u-.5)*3.122)
            h=np.sqrt(1-q*q)*(-6.13+v*(12.98-.28*q))
            return pos(q,h)
        eye_poses=['blink','eyesWide'] if scale < 1 else ()
        patch(model,'sclera','fff1d9',eye,eye_poses,cols=74 if scale<1 else 72,rows=38,reverse=s<0,rough=.89)
        # Irises stay round as the two shaped lid surfaces pass over them.
        for name,color,a,b,dx,dy,level in (
                ('limbal ring','301c27',3.47,3.65,0,0,.063),
                ('iris','693d2d',3.11,3.31,0,0,.106),
                ('iris honey','99512b',2.68,2.51,0,-.59,.149),
                ('pupil','160f20',2.4,2.59,0,.26,.193),
                ('catchlight','fff9ee',.94,.99,-1.26*s,1.79,.24)):
            def lens(u,v,k):
                angle=(u-.5)*3.13
                look={'lookLeft':-2.02,'lookRight':2.02}.get(k,0.)
                rise={'lookUp':1.67,'lookDown':-1.66}.get(k,0.)
                scale=.56 if k=='contract' else 1.
                q=((a*sin(angle)+dx)*scale-.48+s*look)/w
                h=.12+rise+(dy+b*cos(angle)*(v*2-1))*scale
                # Leave clearance for the chord traced between two gaze targets.
                clearance={'contract':.16,'lookLeft':.086,'lookRight':.086}.get(k,0.)
                return pos(q,h,level+.131+clearance)
            patch(model,name,color,lens,['lookLeft','lookRight','lookUp','lookDown','contract'],cols=40,rows=21,
                  reverse=s<0,rough=.96,glow=.84 if 'light' in name else .055)
        # Match the underlying cheek normals towards the outside of each lid.
        # The inner rim still follows the actual curvature of the moving lid.
        def soften_lid(p,n):
            x,y,_=p.T
            dx=depth(x-.38,y)-depth(x+.38,y)
            dy=depth(x,y-.38)-depth(x,y+.38)
            face=unit(np.stack((dx,dy,np.full_like(dx,.76)),axis=1))
            u,v=np.meshgrid(np.linspace(-1,1,75),np.linspace(0,1,21))
            f=smooth(np.maximum((v-.065)/.81,(np.abs(u)-.34)/.56)).reshape(-1,1)
            return unit(n*(1-f)+face*f)

        for top in (True,False):
            def eyelid(u,v,k):
                q=sin((u-.5)*3.126)
                h=lid(q,top,k)
                high=np.sqrt(1-q*q)*((7.29-.27*q) if top else -6.53)
                # Feather the lid into the face outside the cornea.
                yy=h+(high-h)*v
                x,level,front=pos(q,yy,(.684-.469*corner(q))*(1-v*v)+.09*sin(PI*v))
                edge=smooth((v-.7)/.3)
                xx=x+s*q*.7*edge
                level2=level+(.83 if top else -.8)*edge*np.sqrt(1-q*q)
                return xx,level2,front+edge*(depth(xx,level2)-depth(x,level)-.19)
            patch(model,'upper lid' if top else 'lower lid',SKIN,eyelid,['blink','eyesWide'],
                  cols=74,rows=20,reverse=(s<0)==top,shade=soften_lid)
            def rim(u,v,k):
                q=sin((u-.5)*(3.126 if scale<1 else 3.131))
                h=lid(q,top,k)
                wide=(.47+.36*u) if top else (.13+.19*u)
                if scale < 1:
                    # Stroke across the curvature at the canthus. A vertical
                    # strip alone becomes subpixel-wide near the tangent.
                    edge=corner(q)
                    across=.15*q*(v-.45)*edge/w if k!='blink' else 0.
                    return pos(q+(across if top else -across),h+wide*(v-.45)*(1-edge),
                               .79-.513*edge+.06*sin(PI*v))
                return pos(q,h+wide*(v-.45),.79+.06*sin(PI*v))
            patch(model,'lash' if top else 'lower rim','2a1620' if top else '7a3828',
                  rim,['blink','eyesWide'],cols=74 if scale<1 else 72,rows=4,reverse=s<0)
        def brow(u,v,k):
            x=s*(2.48+14.5*u)
            arch=1.52*sin(PI*u)
            width=(1.1+1.57*sin(PI*u)**.43)*(1.07-.44*u)
            y=179.13+arch+.65*u-.97*u**5+(v-.5)*width
            y+= {'browsUp':2.95-1.37*u,'browsDown':-3.7+4.8*u,
                 'worry':3.78-6.73*u-arch*.31,'archLeft':(3.17-1.44*u) if s>0 else -.74}.get(k,0.)
            return x,y,depth(x,y)+.36+.63*sin(PI*v)*sin(PI*u)**.22
        patch(model,'brow','281824',brow,['browsUp','browsDown','worry','archLeft'],cols=44,rows=9,reverse=s<0)

        # Retract the two teardrop-shaped accents under the temples at rest.
        def drop(u,v,k):
            a=(u-.5)*2*PI
            r=(.78 if s>0 else .64)*sin(PI*(.001+.998*v))**.58*(1.47-1.33*v)
            x=s*(17.27+.56*(1-v))+r*sin(a)
            y=(171.2 if s>0 else 166.2)+(v-.5)*3.57
            z=depth(x,y)+r*cos(a)+(.28 if k=='sweat' else -1.27)
            return x,y,z
        patch(model,'droplet','9bdbff',drop,['sweat'],cols=22,rows=18,glow=.58,rough=.3)
        def nostril(u,v,k):
            x=s*(1.05+2.92*u)
            y=161.31+.44*u+.37*sin(PI*u)+ .59*(v-.5)*(.015+sin(PI*u)**.61)
            return x,y,depth(x,y)+.17
        patch(model,'nostril','683225',nostril,cols=20,rows=4,reverse=s<0)
        oval(model,'ear',SKIN,[s*21.5,166.7,1.3],[4.31,6.67,3.7],-.26*s)
        oval(model,'concha','a64c35',[s*22.64,166.87,3.28],[2.66,4.73,1.81],-.27*s)
        oval(model,'ear fold','dd8754',[s*21.82,165.81,4.58],[1.52,2.67,.93],-.28*s)


# Named mouth targets: half-width, upper/lower opening, lip projection,
# visible upper teeth, tongue and corner lift.
mouth_shapes={
    '':(7.45,.16,.21,0,.001,.001,.34),
    'aa':(6.28,1.42,3.84,.06,.245,.32,.08),
    'ee':(7.99,.74,1.59,.02,.345,.19,-.07),
    'ih':(7.43,.85,1.92,.10,.37,.20,.27),
    'oh':(4.49,1.58,3.12,.43,.125,.22,0),
    'oo':(3.02,1.38,2.35,.85,.045,.075,.03),
    'mbp':(6.96,.055,.055,.36,.001,.001,.06),
    'fv':(6.21,.56,.72,.31,.72,.025,.11),
    'tdn':(7.12,.85,1.64,.145,.31,.52,.09),
    'sh':(5.61,.82,1.6,.52,.49,.065,.12),
    'smile':(8.66,.30,.38,0,.001,.001,2.3),
    'frown':(7.15,.16,.29,0,.001,.001,-1.86),
    'grin':(9.63,.98,3.14,0,.43,.27,2.47),
    'gasp':(4.25,2.86,3.81,.44,.001,.11,0),
    'fear':(5.88,2.93,4.85,.18,.09,.22,-.17),
    'clench':(7.82,1.01,1.72,0,.91,.001,-.5),
    'shout':(8.38,2.86,4.96,.16,.27,.34,.02),
    'aside':(6.67,.16,.21,.02,.001,.001,.12),
    'whisper':(2.94,1.01,1.94,.75,.045,.13,.03),
}


def mouth(model,depth,*,layered=False):
    for layer,color in [('inside','381324'),('teeth','fff2db'),('tongue','d35a60'),
                        ('upper lip','763525'),('lower lip','a64d37')]:
        def lips(u,v,k):
            w,above,below,reach,tooth,tongue,lift=mouth_shapes[k]
            q=sin((u-.5)*3.118)
            arch=np.sqrt(1-q*q)
            x=w*q
            line=155.7+lift*q*q+(1.37*q if k=='aside' else 0.)
            low=line-below*arch
            high=line+above*arch
            z=.38
            if layer=='inside':
                y=(1-v)*low+v*high
            elif layer=='teeth':
                y=high-(1-v)*(high-low)*tooth*(.02+.98*arch)
                # In close-ups the closed targets collapse to thin strips.
                # Keep them ahead of the cavity through *all* in-betweens.
                z=.515 if layered or tooth>.01 else .253
            elif layer=='tongue':
                y=low+v*(high-low)*tongue*(.03+.97*arch)
                z=.53 if layered or tongue>.01 else .26
            elif layer=='upper lip':
                y=high+v*(.58+.25*sin(2*PI*q)**2)*arch
                z=.56+.2*sin(PI*v)-.2*v
            else:
                y=low-(1-v)*.91*arch
                z=.56+.26*sin(PI*v)-.22*(1-v)
            return x,y,depth(x,y)+z+reach*arch
        patch(model,layer,color,lips,list(mouth_shapes)[1:],cols=50,rows=7)


def hair(model,depth):
    # Asymmetric side part, swept up off the brow. The back follows the skull.
    def cap(u,t,k):
        a=2*PI*(u-.5)
        base=1.74-.94*cos(a)+.13*sin(a)
        b=base*(1-t)+.004*t
        return 23.55*sin(b)*sin(a),175.4+27.2*cos(b),-1.12+23.87*sin(b)*cos(a)
    patch(model,'hair cap','201929',cap,cols=100,rows=46,rough=.81)
    for s in [-1,1]:
        sweep(model,'temple','211927',[[s*21.2,166,5],[s*20.55,174,9],
              [s*22,185,9.8],[s*15.6,190,12.6]],2.16,3.85)
    for i,(p,r,d,c) in enumerate([
        ([[-21,178,7],[-18,189,16],[-19,199,12],[1,197,8]],5.2,6.3,'251b29'),
        ([[-18,184,10],[-11,194.1,20],[8,188.6,22],[15,200,9]],5.68,6.0,'2c1c27'),
        ([[-18,184,10],[-12,199,18],[12,190,18],[10,205,6]],5.25,6.32,'2d202e'),
        ([[-14,195,8],[-4,202,12],[8,195,19],[11,204,5]],4.3,5.6,'302331'),
        ([[10,195,11],[16,194,15],[21,190,13],[21.1,178,6]],4.48,5.31,'241a29'),
        ([[11.8,195,9],[18,192,14],[22,187,9],[21,180,8]],3.33,4.26,'30212b'),
        ([[-20,181,8],[-17,188,15],[-12,189,20],[-4,188,18]],1.46,1.65,'261924'),
        ([[-14,188,16],[-7,192,24],[9,189,24],[12,198,16]],.36,.56,'49303a'),
        ([[-12,194,17],[-4,198,24],[7,193,23],[10,202,13]],.31,.43,'45303a'),
        ([[14,194,15],[19,191,19],[21,184,14],[21.8,183,10]],.28,.43,'513039')
    ]):
        sweep(model,'sweep '+str(i),c,p,r,d,rough=.8)



def beard(model,v):
    # Follow the actual jaw cross sections, so the side view wraps behind
    # the chin and terminates at the ear instead of hovering in front.
    levels=[]
    for y in sorted(set(v[(v[:,1]>=146.25)&(v[:,1]<175),1].round(4))):
        row=v[v[:,1].round(4)==y]
        if len(row)!=128 or row[:,2].max()<16:
            continue
        x,_,z=row.T
        a=np.arctan2(x,z)
        ix=a.argsort()
        levels.append((y,np.interp(np.linspace(-1.7,1.7,301),a[ix],np.hypot(x,z)[ix])))
    yy=V([p for p,_ in levels])
    radii=V([r for _,r in levels])

    def jaw(u,t,key):
        a=(u-.5)*3.31
        side=np.abs(a)
        top=(149.6+1.17*np.exp(-(a/.21)**2)+9.9*smooth((side-.28)/.77)
             +10.15*smooth((side-.98)/.45)-10.7*smooth((side-1.46)/.21))
        y=146.25+(top-146.25)*t
        j=np.clip(np.searchsorted(yy,y),1,len(yy)-1)
        sector=(a+1.7)*300/3.4
        i=sector.astype(int)
        def r(j):
            return radii[j,i]+(radii[j,i+1]-radii[j,i])*(sector-i)
        rho=(r(j-1)+(r(j)-r(j-1))*(y-yy[j-1])/(yy[j]-yy[j-1]))
        rho+=.27+.44*sin(PI*t)+.36*np.exp(-(a/.45)**2)
        y-=.66*(1-t)**6
        return rho*sin(a),y,rho*cos(a)
    patch(model,'jawline','472732',jaw,cols=124,rows=36,rough=.98,rig='body')
    for s in (-1,1):
        sweep(model,'sideburn','2c1d26',[[s*19.95,159.6,7.55],[s*21.55,166,7],
              [s*22.3,172,7],[s*21.4,175,8.4]],1.08,1.98)


def jaw_offset(p):
    x,y,z=p.T
    strength=smooth((155.6-y)/6.2)*smooth((y-143)/3)*smooth((z+2)/13)
    return np.stack((x*0,-1.21*strength,-.26*strength),axis=1)

def build(path):
    model=Character()
    v,tri,tags=body()
    depth=cheek_depth(v)
    model.part('continuous skin',SKIN,v,tri,'body')
    garment(model,v,tri,tags)
    beard(model,v)
    eyes(model,depth)
    mouth(model,depth)
    hair(model,depth)
    model.write(path)


if __name__=='__main__':
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('destination',type=Path)
    build(parser.parse_args().destination)
