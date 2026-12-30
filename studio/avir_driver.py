"""Tailored Avir for the driving close-up. All dimensions here are in cm."""
import numpy as np

import avir as a
from avir import V, PI, sin, cos, smooth, unit, patch, oval, sweep


def shape(points, both=False, relax=0):
    """Reshape the same manifold and its fitted layers. Keep the original weights."""
    p = points.copy()
    x, y, z = points.T
    ax = np.abs(x)
    head = smooth((y-141)/7)
    jaw = np.exp(-((y-153)/8)**2)
    p[:, 0] *= 1-head*(.132+.043*jaw)
    p[:, 1] -= .096*(y-146)*head
    p[:, 2] *= 1-.113*head
    # Narrow the neck just above the collar and pick up the jaw's underside.
    neck = np.exp(-((y-143.4)/3.83)**2)*smooth((14-ax)/4)
    p[:, 0] *= 1-.076*neck
    p[:, 2] *= 1-.047*neck
    # Deltoids taper into the upper arms; bring in the waist between ribs and hips.
    torso = smooth((y-83)/15)*smooth((141-y)/6)*smooth((31-ax)/9)
    waist = np.exp(-((y-102)/11)**2)*torso
    shoulder = np.exp(-((ax-23)/8)**2-((y-128)/7.3)**2)
    p[:, 0] *= 1-.095*waist+.044*shoulder
    p[:, 1] += 1.45*shoulder
    p[:, 2] *= 1-.058*waist+.20*shoulder
    # Patella and hollow at the back of the knee. Reinforce the outer calf.
    knee = np.exp(-((y-45)/4.9)**2)*smooth((26-ax)/3)
    p[:, 2] += knee*(.81+1.12*smooth(z/5))
    p[:, 0] += np.sign(x)*(ax-11.4)*(.09*np.exp(-((y-34)/6)**2)-.116*knee)*(ax<22)
    # Palm lies in local XY. Sweep the cross sections around a flexion arc,
    # preserving finger thickness. The two hands have different resting grips.
    hand = smooth((ax-24)/4)*smooth((82-y)/4)
    thumb = smooth((36.05-.46*np.clip(72-y, 0, 9)-ax)/1.37)*hand
    d = np.maximum(0, 68.7-y)
    finger = hand*(1-thumb)
    gripping = (x>0) | both
    curl = np.where(gripping, .2755+.0004*(ax-42)+.019*smooth((ax-44)/2), .099+.004*(ax-42))
    if relax:
        # Keep thumb and heel of palm seated. The last two fingers stand off
        # further until the driver closes them during the intake of breath.
        opening = (relax*x>0)*smooth(d/3.)
        curl -= opening*(.032+.107*smooth((ax-38)/9))
        p[:, 0] += np.sign(x)*(ax-41.85)*.14*opening*finger*smooth(d/7)
    angle = d*curl
    p[:, 1] += finger*(d-sin(angle)/curl-z*sin(angle))
    p[:, 2] += finger*((cos(angle)-1)/curl+z*(cos(angle)-1))
    p[:, 0] -= np.sign(x)*(ax-41.85)*hand*(.18+.015*d)*(1-thumb)
    length = np.maximum(0, 75-y)
    p[:, 0] += np.sign(x)*thumb*(.41+.39*length)
    # Rotate the thickness of the thumb along with its centreline. Simply
    # shearing its Z coordinate flattens the distal pad when viewed from above.
    t = length/9.8
    roll = np.where(gripping, 1.08, .45)*smooth(length/3.3)
    dz = z-(2*t-.8*t*t)
    p[:, 1] += thumb*(np.where(gripping,.625,.25)*length-sin(roll)*dz)
    p[:, 2] += thumb*((cos(roll)-1)*dz-np.where(gripping,1.,.48)*length)
    return p


class Driver(a.Character):
    soft_toon = True
    eye_scale = .90

    def __init__(self, both=False):
        super().__init__()
        self.both = both
        if both:
            self.target_names = a.shapes + ('relaxLeft', 'relaxRight')

    @staticmethod
    def weights(v, rig):
        joints, weights = a.skin(v, rig)
        if rig == 'body':
            x, y, _ = v.T
            # Blend smoothly across the armhole as the humerus swings forwards.
            # A hard ownership boundary here pulls the lining through the sleeve.
            for s, side in ((1, '.L'), (-1, '.R')):
                mask = (s*x>17.5)&(y>=109)&(y<137)
                f = smooth((s*x[mask]-17.5)/11)*smooth((137-y[mask])/5)
                joints[mask, 0] = a.joint_id['chest']
                joints[mask, 1] = a.joint_id['upperArm'+side]
                weights[mask, 0], weights[mask, 1] = 1-f, f
        return joints, weights

    def part(self, name, color, v, f, rig='head', rough=1, glow=0, poses=None,
             bind=None, shade=None):
        color = {'continuous skin': 'b47d65', 'ear': 'ad7058', 'upper lid': 'b47d65',
                 'lower lid': 'b47d65', 'sclera': 'ffefdf', 'brow': '32222b',
                 'upper lip': '7b3630', 'lower lip': 'ae5540'}.get(name, color)
        if name == 'jawline':
            self.stubble(v)
            return
        if name == 'sideburn':
            return
        v = V(v, dtype=float)
        if poses:
            poses = {key: shape(pts) for key, pts in poses.items()}
        if name in ('ear', 'ear fold', 'concha'):
            v[:, 0] *= .973
            v[:, 1] = 166.7+.91*(v[:, 1]-166.7)
        if shade is not None:
            # Lid feathering samples the unscaled face grid. Transform its normals
            # with the inverse transpose of the new head proportions.
            unscaled = shade
            scale = V([.868,.904,.887])
            def fit(points, n):
                original = (points-V([0,146,0]))/scale+V([0,146,0])
                return unit(unscaled(original, unit(n*scale))/scale)
            shade=fit
        posed = shape(v, self.both)
        if name == 'continuous skin':
            # Ease the web where the thumb pivots out of the original palm.
            # Keep the distal pad, webbing between other fingers and rig fixed.
            x, y, _ = v.T
            influence = smooth((38-np.abs(x))/2)*smooth((np.abs(x)-30)/2)
            influence *= smooth((y-69)/2)*smooth((78-y)/2)
            src, dst = f.ravel(), np.roll(f, 1, axis=1).ravel()
            keep = influence[src]>0
            src, dst = src[keep], dst[keep]
            ids, ix, degree = np.unique(src, return_inverse=True, return_counts=True)
            for _ in range(5):
                mean = np.stack([np.bincount(ix, axis) for axis in posed[dst].T],1)/degree[:,None]
                posed[ids] += .59*influence[ids,None]*(mean-posed[ids])
            if self.both:
                # Preserve the softened thumb web across both additive targets.
                poses = {}
                for sign, key in [(1,'relaxLeft'), (-1,'relaxRight')]:
                    dst = shape(v, True, sign)
                    delta = dst-shape(v, True)
                    poses[key] = posed+delta
        super().part(name, color, posed, f, rig, 1., glow, poses,
                     bind=v if bind is None else bind, shade=shade)

    def stubble(self, points):
        # The same jaw sections as the underlying head. Tuck the edge into the
        # cheek, then grade the last millimetres from beard into skin. Share
        # normals on adjacent strips so that the fade has no specular seams.
        rows = points.reshape(37, 125, 3).copy()
        t = np.linspace(0, 1, 37)[:, None]
        ang = np.linspace(-1.655, 1.655, 125)[None, :]
        inset = .33*np.exp(-(ang/.45)**2)+.38*sin(PI*t)+.117
        for i in (0, 2):
            rows[:, :, i] -= inset*(sin(ang) if i == 0 else cos(ang))
        rows[:, :, 1] += .53*(1-t)**6
        rows = shape(rows.reshape(-1, 3)).reshape(rows.shape)
        anchors = [0, 15, 21, 25, 28, 30, 31, 32, 33, 34, 35, 36]
        colors = ['38232a','40272b','492c2c','52302d','60362f','6c3e33',
                  '7a4738','89503c','965a41','a36445','af6b49']
        for start, end, rgb in zip(anchors, anchors[1:], colors):
            section = rows[start:end+1].reshape(-1, 3)
            indices = np.arange(len(section)).reshape(-1, 125)[:-1, :-1].ravel()
            tris = np.vstack([np.stack([indices, indices+1, indices+126], 1),
                              np.stack([indices, indices+126, indices+125], 1)])
            super().part('jawline', rgb, section, tris, 'body', 1.)


def tailoring(m, v, faces, tags):
    normals = a.normals(v, faces)
    x, y, z = v.T
    ax = np.abs(x)
    arm = smooth((ax-22)/6)
    near = smooth((14+z)/16)
    # Directional tension folds at the elbow/armpit, drape above the waistband.
    fold = np.zeros_like(x)
    for at, slope, strength, spread in [(88, .32, .7, 1.2), (91,-.23,.59,1.1),
                                       (98,.38,.85,1.6), (103,-.25,.96,1.25),
                                       (106,-.29,.72,.93), (116,.38,.64,1.35),
                                       (121,.47,.45,1.15)]:
        dist = y-at-slope*z-.19*(ax-35)
        fold += arm*strength*np.exp(-(dist/spread)**2)
    for at, slope, strength in [(98,.24,1.1), (104,-.2,.81), (110,-.47,.87), (120,.35,.69)]:
        dist = y-at-slope*(ax-8)
        fold += (1-arm)*near*strength*np.exp(-(dist/1.22)**2)*smooth(ax/10)
    # Use a single offset field across every shared garment edge. Adjacent
    # materials must have identical positions and weights even after flexion.
    offset = (.58+.06*smooth((y-13)/7)+.30*smooth((y-77)/9)
              +.65*np.exp(-((y-50-.35*z)/1.23)**2)+fold)
    dressed = v+normals*offset[:,None]
    for tag, color in [('coat','21696b'), ('cuff','143941'),
                       ('pants','293749'), ('shoe','322532')]:
        ids, ix = np.unique(faces[tags==tag].ravel(), return_inverse=True)
        m.part(tag, color, dressed[ids], ix.reshape(-1, 3), 'body', bind=v[ids])
    # Curved creases around the turned forearm. Their elliptical cross sections
    # tuck back into the cloth near either end, away from the lit ridge.
    for sign in (-1,1):
        for y0, slope, radius, begin, extent in [
                (96., -3.25, 7.84, .22, 1.88),
                (99.2, 1.89, 7.56, .19, 1.33), (108.2, -3.36, 8.83, 1.02, 1.72),
                (115.8, 4.35, 9.22, .24, 1.26)]:
            def ridge(u,t,k):
                theta = begin+extent*u
                arc = .017+sin(PI*u)**.72
                h = y0+slope*(u-.5)*2+.62*sin(PI*u)+arc*(t-.5)*1.94
                d = radius-.86+arc*(1.12+.29*sin(PI*t))
                cx = np.interp(h,[82,86,96,101,110,119,126],[40,39,36,35,32,29,24])
                return sign*(cx+d*sin(theta)), h, d*.93*cos(theta)
            patch(m, 'sleeve pleat', '226b6e', ridge, cols=26, rows=6, reverse=sign<0, rig='body')
            patch(m, 'crease', '1a5e60', lambda u,t,k:ridge(u,-.17+t*.23,k),
                  cols=26, rows=3, reverse=sign<0,rig='body')
    # Fitted neckband, contrasting undershirt, placket and open rolled points.
    def band(u, t, k):
        az=(u-.5)*2*PI
        # Fold the collar back into the neck instead of ending on an open edge.
        radius = 12.45-2.52*t+.53*sin(PI*t)
        height = 133.9+7.55*t-(5.3-2.15*t)*cos(az)
        return radius*sin(az),height,(radius+.67)*cos(az)+.43
    def facing(u, t, k):
        x,y,z = band(u,1.,k)
        return x*(1-.38*t), y-.96*t-.82*t*t, (z-.43)*(1-.38*t)+.43
    patch(m, 'neck band', '1b5058', band, cols=80, rows=12, rig='body')
    patch(m, 'collar return', '12313e', facing, cols=80, rows=7, rig='body')
    def insert(u, t, k):
        return (u-.5)*14.2*(.1+.9*t), 119+18.36*t-1.73*cos(PI*(u-.5)), 15.64-2.67*t**2-.52*(2*u-1)**2*t
    patch(m, 'brick undershirt', '844037', insert, rig='body')
    def binding(u,t,k):
        x,y,z=insert(u,.959+.041*t,k)
        return x,y,z+.085
    patch(m, 'neck binding', '672e32', binding, cols=44, rows=3, rig='body')
    for s in (-1, 1):
        def lapel(u, t, k):
            # The inner and outer edges meet in a folded point at the chest.
            xx = 5.9+2.45*t+u*(9.7-5.4*t)-3.81*t*t
            yy = 121.8+17.1*t+u*(11.6-8.9*t)+1.7*sin(PI*t)
            zz = 16.66-6.08*t*t-.23*u*xx+1.15*sin(PI*u)+1.25*sin(PI*t)
            return s*xx, yy, zz
        patch(m, 'folded collar', '448f84', lapel, reverse=s<0, rig='body')
        def edge(u,t,k):
            x,y,z = lapel(.028+.018*u, t, k)
            return x, y, z+.046
        patch(m, 'collar stitch', '94ab89', edge, reverse=s<0, rows=22, cols=2, rig='body')
        # A separate turned-back leaf gives a real thickness to the open collar.
        def turn(u,t,k):
            x,y,z = lapel(u,t,k)
            return x+s*.22, y-.47, z-.38
        patch(m,'collar facing','0f4149',turn,reverse=s<0,rig='body')
        for i in range(2):
            def cuff(u, t, k):
                angle=(u-.5)*PI*2
                r=5.94+.15*sin(PI*t)+.23*i
                yc=80.31+4.36*t if i==0 else 83.82+.25*t
                cx=40-.217*(yc-80)
                return s*(cx+r*sin(angle)), yc+.2*r*sin(angle), (.87*r+i*.08)*cos(angle)
            patch(m, 'turned cuff' if i==0 else 'cuff seam', '113c49' if i==0 else '95b2a0',
                  cuff, cols=44, rows=6, reverse=s<0, rig='body')
        # Tailored shoulder topstitch and gathering at the armpit.
        for j, (y0, z0, w) in enumerate([(122, 13.6, .40), (117, 13.9, .3), (110, 12.9, .29)]):
            sweep(m, 'fold shadow', '174d55', [[s*7, y0-2, z0-.65],[s*13, y0, z0-.33],
                  [s*18, y0+(2 if j!=1 else -2), z0-2.4],[s*21, y0+4, z0-7]], w,.26,rig='body')
    def placket(u,t,k):
        return 2.85*(u-.5), 96.4+25*t, 12.45+2.26*t+.26*sin(PI*u)
    patch(m, 'button placket', '174953', placket, cols=10, rows=20, rig='body')
    for y0 in [116,107.5,99]:
        oval(m, 'antique brass button', 'b88a55', [0,y0,13.27+(y0-96)*.092],
             [.67,.66,.28], rig='body')


def hair(m):
    # A continuous hairline under the locks, from the brow to the nape. The
    # root layer is sampled against the same skull cross sections as Avir.
    def roots(u, t, k):
        az = (u-.5)*PI*2
        b = np.abs(az)
        edge = (186.3+1.24*sin(az*5+.3)+.41*sin(az*14)
                -3.7*smooth((b-.39)/.44)-12.8*smooth((b-.78)/.42)
                -5*smooth((b-1.02)/.4)-9.3*smooth((b-1.43)/.67))
        y = edge+(201.65-edge)*sin(t*PI*.4998)
        a1 = az+.46*t+.05*sin(az*2)*t
        r = np.interp(y, [148,154,160,165,170,175,180,185,188,192,196,199,201,201.7],
                      [16,19.6,21.8,22.64,23.17,23.36,23.18,22.71,22.06,20.83,18.33,14.7,8.4,.09])
        r *= 1-.99*smooth((t-.93)/.07)
        r += (.23*sin(az*15+2*t)+.17*sin(az*23-1.8*t))*sin(PI*t)**.65
        return r*sin(a1), y, r*cos(a1)-.79*smooth((y-167)/22)
    patch(m, 'root layer', '201922', roots, cols=168, rows=52)
    # Continue the flow behind both ears. A few overlapping, unequal ridges
    # soften the hard cut between the crown and the back of the head.
    for side in (-1,1):
        for i in range(11):
            def occipital(u,v,k):
                az=side*(1.37+.167*i+.29*u+.18*sin(3*u))
                t=.037+.84*u
                width=(.006+.15*sin(PI*u)**.57)
                angle=az+side*width*(v-.5)*2
                x,y,z=roots(.5+angle/(2*PI),t,k)
                relief=.04+(1.22+.39*cos(3*i))*sin(PI*u)**.7*sin(PI*v)**.6
                return x+sin(angle)*relief, y+.53*relief*t, z+cos(angle)*relief
            patch(m, 'nape lock', ('2c1f27','291d25','35212a')[i%3],
                  occipital, cols=31, rows=10, reverse=side>0)
    # Each tapered ridge follows a cubic centreline. The local frame changes
    # with the skull, so a lock continues from the hairline around the temple.
    def lock(path, width, height, tint, stripe=True):
        def ridge(u, v, k):
            p = np.stack(((1-u)**3,3*u*(1-u)**2,3*u*u*(1-u),u**3),axis=-1)@V(path)
            tangent = unit(np.stack(((1-u)**2,2*u*(1-u),u*u),axis=-1)@np.diff(V(path),axis=0))
            side = unit(np.cross(tangent, p-V([0.,174.,-1.])))
            out = unit(np.cross(side, tangent))
            phi = (v-.5)*2*PI
            taper = .012+sin(PI*u)**.67*(1.16-.27*u)
            crest = 1+.081*sin(phi*5+u*1.6)+.033*cos(phi*9)
            q = (p+side*(width*taper*sin(phi))[:, :, None]
                 +out*(height*taper*cos(phi)*crest)[:, :, None])
            return q[:, :, 0], q[:, :, 1], q[:, :, 2]
        patch(m, 'swept lock', tint, ridge, cols=34, rows=32)
        if stripe:
            def strand(u, v, k):
                t = .13+.74*u
                w = .5+.031*sin(3*t)+.047+.014*(v-.5)*(.04+sin(PI*u)**.58)
                x, y, z = ridge(t, w, k)
                return 1.003*x, 174+(y-174)*1.003, 1.003*z
            patch(m, 'hair fibre', '73504a', strand, cols=32, rows=3)
    for i, (path, w, h) in enumerate([
        ([[-19,178,11],[-19,190,18],[-6,186.5,25],[10,195,15]],3.3,2.7),
        ([[-18,181,12],[-11,194,21],[1,186,26],[13,197,13]],4,3.4),
        ([[-15,184,15],[-4,193,26],[8,188,23],[15,200,6]],3.77,3.75),
        ([[-20,181,11],[-17,197,16],[3,190,26],[13,203,5]],4.3,3.85),
        ([[-19,185,10],[-13,203,10],[10,193,24],[9,205,-1]],4.12,4.45),
        ([[-17,187,11],[-10,205,13],[8,201,13],[11,202,-6]],4.18,3.82),
        ([[-22,176,6],[-23,199,6],[-7,201,13],[3,202,0]],3.93,3.77),
        ([[-19,182,9],[-16,198,5],[-4,207,-2],[7,201,-10]],4.0,3.5),
        ([[8,192,17],[14,197,15],[21,189,13],[21,175,7]],3.09,3.75),
        ([[10,197,11],[15,198,13],[22,188,11],[22.2,176,3]],3.84,3.53),
        ([[8,198,9],[18,199,6],[22.7,186,8],[22,180,-5]],3.9,3.12),
        ([[11,197,6],[20,196,2],[24,184,3],[22,174,-8]],3.16,2.54),
        ([[9,191,18],[17,191,15],[19,185,15],[20.9,175,8.3]],2.35,2.46),
        ([[10,193.3,16],[15,189,16],[17,184,15],[19.2,180,11.1]],1.69,1.86),
        ([[-13,189,16],[-6,191,22],[-5,186,23],[2,185,21.4]],1.45,1.36),
        ([[-16,187,15],[-13,190,19],[-12,187,20],[-11,183,18.9]],1.10,1.01)
    ]):
        lock(path, w, h, ('432b30','30212b','4f3334','30202b')[i%4])
    for s in (-1,1):
        for i in range(6):
            q = i*2.45
            lock([[s*16.8,187+.61*i,12-q],[s*23.9,181+.5*i,11-q],
                  [s*22.2,176-.3*i,9-q],[s*(21.1-.076*i),162+2*i,6.4-q]],
                 2.15, 1.8-.09*i, ('291c25','322128','231a22')[i%3], i<3)
        lock([[s*20,180,9],[s*22.1,176,9],[s*21.3,168,8.4],[s*19.53,161.4,7.38]],
             1.49, 1.14, '382329', False)


def whiskers(m, depth):
    for s in (-1,1):
        def moustache(u, t, k):
            x=s*(.17+7.79*u)
            arch=sin(PI*u)**.57
            y=159.13-2.75*u**1.83+(t-.5)*(.07+arch*2.19)
            return x,y,depth(x,y)+.19+.34*arch*sin(PI*t)
        patch(m, 'upper lip stubble', '663d32', moustache, cols=36, rows=9, reverse=s<0)
        for i in range(4):
            def stroke(u, t, k):
                x=s*(.62+i*.62+(5.27-.38*i)*u)
                y=159.49+.073*i-1.81*u**1.77+.079*(t-.5)
                return x,y,depth(x,y)+.61
            patch(m,'fine whisker','48272a',stroke,cols=22,rows=2,reverse=s<0)


def build(path, *, both=False):
    model = Driver(both)
    v, faces, tags = a.body()
    depth = a.cheek_depth(v)
    # Ease the hidden upper sleeve lining inwards, leaving the neck/cuffs intact.
    lining = smooth((v[:,1]-88)/11)*smooth((139-v[:,1])/4)
    body = v-a.normals(v, faces)*(.9*lining)[:,None]
    model.part('continuous skin', a.SKIN, body, faces, 'body', bind=v)
    tailoring(model, v, faces, tags)
    a.beard(model, v)
    a.eyes(model, depth)
    a.mouth(model, depth, layered=True)
    whiskers(model, depth)
    hair(model)
    model.write(path)
