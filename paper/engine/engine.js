// Paper-toon renderer: cel light + real shadows + ink lines + paper, runs on the viewer's GPU.
import * as THREE from 'three';
import { Muxer, StreamTarget } from 'mp4-muxer';
export { THREE };
export const V = (x = 0, y = 0, z = 0) => new THREE.Vector3(x, y, z);

// ---------- math ----------
export const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x));
export const lerp = (a, b, t) => a + (b - a) * t;
export const smooth = x => { x = clamp(x); return x * x * (3 - 2 * x); };
export const seg = (t, a, b) => smooth((t - a) / (b - a));
/** keyframes [[time, value|array, ease?]] ; ease 'o' = quick start and soft landing */
export function keys(t, k) {
  if (t <= k[0][0]) return k[0][1];
  for (let i = 0; i < k.length - 1; i++) {
    const [a, x] = k[i], [b, y, e] = k[i + 1];
    if (t <= b) {
      let u = (t - a) / (b - a); u = e === 'o' ? 1 - Math.pow(1 - u, 3) : smooth(u);
      return Array.isArray(x) ? x.map((p, j) => lerp(p, y[j], u)) : lerp(x, y, u);
    }
  }
  return k[k.length - 1][1];
}
export function rng(s) { return () => ((s = Math.imul(s ^ s >>> 15, 2246822519) + 0x9e3779b9 | 0) >>> 0) / 4294967296; }
// smooth repeatable drift, so held poses stay alive
export const drift = (t, s) => (Math.sin(t * 1.13 + s * 7.1) + Math.sin(t * .71 + s * 3.3) + .5 * Math.sin(t * 2.3 + s * 5.7)) / 2.5;

// ---------- materials ----------
const ramp = (() => {
  const n = 256, d = new Uint8Array(n * 4), st = (x, a, b) => smooth((x - a) / (b - a));
  for (let i = 0; i < n; i++) { const x = i / (n - 1), v = .84 * st(x, .50, .585) + .16 * st(x, .80, .90); d.set([v * 255, v * 255, v * 255, 255], i * 4); }
  const t = new THREE.DataTexture(d, n, 1); t.minFilter = t.magFilter = THREE.LinearFilter; t.needsUpdate = true; return t;
})();
export function toon(color, { map = null, glow = 0, side = THREE.FrontSide, eyes = false, skin = false } = {}) {
  const m = new THREE.MeshToonMaterial({ color, map, gradientMap: ramp, side });
  if (glow) { m.emissive = new THREE.Color(color); m.emissiveIntensity = glow; }
  if (skin && !eyes) m.onBeforeCompile = s => { s.fragmentShader = s.fragmentShader.replace('#include <opaque_fragment>', 'outgoingLight = max(outgoingLight, diffuseColor.rgb*vec3(.27,.185,.215));\n#include <opaque_fragment>'); };
  if (eyes) m.onBeforeCompile = s => {   // keep eye whites readable in the dark
    s.fragmentShader = s.fragmentShader.replace('#include <opaque_fragment>',
      `float ew = smoothstep(.62,.85,min(diffuseColor.r,min(diffuseColor.g,diffuseColor.b)));
       outgoingLight = max(outgoingLight, diffuseColor.rgb*vec3(.27,.185,.215)); // shaded skin stays skin, never a black beard
       outgoingLight = mix(outgoingLight, max(outgoingLight, diffuseColor.rgb*.98), ew); outgoingLight = mix(outgoingLight, min(dot(outgoingLight, vec3(.3,.59,.11)), 1.25)*vec3(1.0,.985,.95), ew*.72);   // whites stay white under a warm lamp
       #include <opaque_fragment>`);
  };
  return m;
}
export const flat = (color, k = 1) => new THREE.MeshBasicMaterial({ color: new THREE.Color(color).multiplyScalar(k) });
export function canvasTex(w, h, draw, repeat) {
  const c = document.createElement('canvas'); c.width = w; c.height = h; const x = c.getContext('2d'); draw(x, w, h);
  const t = new THREE.CanvasTexture(c); t.colorSpace = THREE.SRGBColorSpace; t.anisotropy = 4;
  if (repeat) { t.wrapS = t.wrapT = THREE.RepeatWrapping; t.repeat.set(...repeat); }
  t.ctx = x; return t;
}
/** gouache wash: soft blotches and dry strokes over a base colour */
export function wash(x, w, h, base, seed = 1, amt = .07, strokes = 60) {
  const r = rng(seed); x.fillStyle = base; x.fillRect(0, 0, w, h); x.filter = `blur(${Math.max(2, w * .012)}px)`; // stains are soft, never leaf shapes
  for (let i = 0; i < strokes; i++) {
    x.globalAlpha = amt * .38 * (.4 + r() * .6); x.fillStyle = r() < .5 ? '#000' : '#fff3d8';
    const px = r() * w, py = r() * h, a = w * (.04 + r() * .16), b = h * (.01 + r() * .05);
    x.beginPath(); x.ellipse(px, py, a, b, (r() - .5) * .7, 0, 7); x.fill();
  }
  x.globalAlpha = 1; x.filter = 'none';
}

// ---------- dynamic swept tubes (joints can never open) ----------
export function catmull(p, n) {
  const o = [], P = [p[0].clone().multiplyScalar(2).sub(p[1]), ...p, p[p.length - 1].clone().multiplyScalar(2).sub(p[p.length - 2])];
  for (let i = 1; i < P.length - 2; i++) for (let j = 0; j < n; j++) {
    const t = j / n, a = P[i - 1], b = P[i], c = P[i + 1], d = P[i + 2], q = V();
    for (const k of ['x', 'y', 'z']) q[k] = .5 * (2 * b[k] + (c[k] - a[k]) * t + (2 * a[k] - 5 * b[k] + 4 * c[k] - d[k]) * t * t + (3 * b[k] - a[k] - 3 * c[k] + d[k]) * t * t * t);
    o.push(q);
  }
  o.push(p[p.length - 1].clone()); return o;
}
/** leaves and grass: painted softly, without an ink line round every blade */
export const softly = g => { const n = g.attributes.position.count, a = new Float32Array(n * 4); for (let i = 0; i < n; i++) a.set([9e3, 9e3, 0, 2], i * 4); g.setAttribute('anc', new THREE.BufferAttribute(a, 4)); return g; };
export class Tube {
  constructor(parent, mat, { sub = 5, ns = 14, cap = true, sq = 1 } = {}) { Object.assign(this, { mat, sub, ns, cap, sq }); this.mesh = null; this.parent = parent; }
  set(pts, radii, side = V(1, 0, 0), fold = null) { // fold = [depth, count, phase]: pleats that grow toward the end
    const { sub, ns } = this, P = catmull(pts, sub), rr = radii.map(r => Array.isArray(r) ? r : [r, r]), rings = [];
    let s = side.clone();
    P.forEach((p, i) => {
      const t = P[Math.min(i + 1, P.length - 1)].clone().sub(P[Math.max(i - 1, 0)]).normalize();
      s = s.clone().addScaledVector(t, -s.dot(t)); if (s.lengthSq() < 1e-8) s = V(t.y, t.z, t.x); s.normalize();
      const f = i / sub, k = Math.min(Math.floor(f), rr.length - 2), u = smooth(f - k) * .35 + (f - k) * .65;
      const a = lerp(rr[k][0], rr[k + 1][0], u), b = lerp(rr[k][1], rr[k + 1][1], u);
      rings.push({ p, t, s, o: s.clone().cross(t).normalize(), a, b, n: 0 });
    });
    if (this.cap) {
      const capR = (r, sg) => [75, 45, 20].map(g => { const c = Math.cos(g * Math.PI / 180), q = Math.sin(g * Math.PI / 180); return { ...r, p: r.p.clone().addScaledVector(r.t, sg * q * Math.min(r.a, r.b) * .8), a: r.a * c, b: r.b * c, n: sg * q }; });
      rings.unshift(...capR(rings[0], -1)); rings.push(...capR(rings[rings.length - 1], 1).reverse());
    }
    const nr = rings.length, nv = nr * (ns + 1);
    if (!this.mesh) {
      const g = new THREE.BufferGeometry(), uv = new Float32Array(nv * 2), ix = [];
      g.setAttribute('position', new THREE.BufferAttribute(new Float32Array(nv * 3), 3)); g.setAttribute('normal', new THREE.BufferAttribute(new Float32Array(nv * 3), 3));
      for (let i = 0; i < nr; i++) for (let k = 0; k <= ns; k++) { uv[(i * (ns + 1) + k) * 2] = k / ns; uv[(i * (ns + 1) + k) * 2 + 1] = i / (nr - 1); }
      for (let i = 0; i < nr - 1; i++) for (let k = 0; k < ns; k++) { const a = i * (ns + 1) + k, b = a + ns + 1; ix.push(a, b, a + 1, a + 1, b, b + 1); }
      if (this.cap) for (let k = 1; k < ns - 1; k++) { ix.push(0, k, k + 1); const q = (nr - 1) * (ns + 1); ix.push(q, q + k + 1, q + k); }
      g.setAttribute('uv', new THREE.BufferAttribute(uv, 2)); g.setIndex(ix);
      let len = 0; for (let i = 1; i < P.length; i++) len += P[i].distanceTo(P[i - 1]); const wd = Math.max(...rr.map(r => (r[0] + r[1]))) * 3.14, an = new Float32Array(nv * 4), sd = (Tube.n = (Tube.n || 0) + 1) * .37; for (let i = 0; i < nv; i++) an.set([uv[i * 2] * wd + sd, uv[i * 2 + 1] * len + sd * 1.7, 0, 2], i * 4); g.setAttribute('anc', new THREE.BufferAttribute(an, 4));
      this.mesh = new THREE.Mesh(g, this.mat); this.mesh.frustumCulled = false; this.mesh.castShadow = this.mesh.receiveShadow = true; this.parent.add(this.mesh);
    }
    const pa = this.mesh.geometry.attributes.position, na = this.mesh.geometry.attributes.normal, A = pa.array, N = na.array; let j = 0;
    const nR = rings.length - 1; let ri = -1;
    for (const r0 of rings) { ri++; for (let k = 0; k <= ns; k++) {
      const h = k / ns * Math.PI * 2; let r = r0, c = Math.cos(h), q = Math.sin(h), tw = 0; if (this.sq !== 1) { c = Math.sign(c) * Math.pow(Math.abs(c), this.sq); q = Math.sign(q) * Math.pow(Math.abs(q), this.sq); }
      if (fold) { const am = fold[0] * Math.pow(ri / nR, 1.3), ph = fold[1] * h + fold[2], m = 1 + am * Math.cos(ph); tw = am * fold[1] * Math.sin(ph); r = { p: r0.p, s: r0.s, o: r0.o, t: r0.t, n: r0.n, a: r0.a * m, b: r0.b * m }; }
      A[j] = r.p.x + r.s.x * c * r.a + r.o.x * q * r.b; A[j + 1] = r.p.y + r.s.y * c * r.a + r.o.y * q * r.b; A[j + 2] = r.p.z + r.s.z * c * r.a + r.o.z * q * r.b;
      const ca = (c - q * tw) / Math.max(r.a, 1e-4), qb = (q + c * tw) / Math.max(r.b, 1e-4), l = Math.hypot(ca, qb) || 1, w = Math.sqrt(1 - r.n * r.n) / l;
      N[j] = (r.s.x * ca + r.o.x * qb) * w + r.t.x * r.n; N[j + 1] = (r.s.y * ca + r.o.y * qb) * w + r.t.y * r.n; N[j + 2] = (r.s.z * ca + r.o.z * qb) * w + r.t.z * r.n; j += 3;
    } }
    pa.needsUpdate = na.needsUpdate = true; return this;
  }
}
/** soft light beam: fades at its edges so it never draws a line across a face */
export const beamMat = (color, k) => new THREE.ShaderMaterial({ transparent: true, depthWrite: false, blending: THREE.AdditiveBlending, side: THREE.DoubleSide, uniforms: { c: { value: new THREE.Color(color) }, k: { value: k } }, vertexShader: 'varying vec3 n,v; varying vec2 u; void main(){ u=uv; vec4 p=modelViewMatrix*vec4(position,1.); v=normalize(-p.xyz); n=normalize(normalMatrix*normal); gl_Position=projectionMatrix*p; }', fragmentShader: 'uniform vec3 c; uniform float k; varying vec3 n,v; varying vec2 u; void main(){ float e=pow(max(abs(dot(normalize(n+1e-5),normalize(v))),.001),2.6); gl_FragColor=vec4(c*k*e*pow(max(u.y,.001),1.7),1.); }' });
/** two-bone solver: returns [joint, end] and never over-stretches */
export function ik(a, target, l1, l2, pole) {
  const d = target.clone().sub(a), D = clamp(d.length(), Math.abs(l1 - l2) + 1e-3, l1 + l2 - 1e-3), n = d.normalize();
  const x = (l1 * l1 - l2 * l2 + D * D) / (2 * D), h = Math.sqrt(Math.max(l1 * l1 - x * x, 0)), p = pole.clone().addScaledVector(n, -pole.dot(n)).normalize();
  return [a.clone().addScaledVector(n, x).addScaledVector(p, h), a.clone().addScaledVector(n, D)];
}

// ---------- renderer ----------
const FS = `varying vec2 vUv; void main(){ vUv=uv; gl_Position=vec4(position.xy,0.,1.); }`;
export class Studio {
  constructor({ w = 1920, h = 1080, fps = 30, canvas, look = {} }) {
    Object.assign(this, { w, h, fps }); const W = w, H = h, big = w * h > (globalThis.BIG ?? 2.5e6);
    // above full HD the picture is drawn as four overlapping pieces and joined, so a laptop's graphics chip only ever holds one full HD piece
    if (big) { const m = Math.round(h * .045); this.tile = { m, a: w / 2, b: h / 2 }; this.out = canvas; canvas.width = w; canvas.height = h; this.ink = canvas.getContext('2d', { alpha: false }); canvas = document.createElement('canvas'); w = w / 2 + 2 * m; h = h / 2 + 2 * m; } this.rw = w; this.rh = h; this.K = Math.min(W, H) / 1080;
    const r = this.r = new THREE.WebGLRenderer({ canvas, antialias: false, powerPreference: 'high-performance', preserveDrawingBuffer: true });
    r.setPixelRatio(1); r.setSize(w, h, false); r.shadowMap.enabled = true; r.shadowMap.type = THREE.PCFShadowMap; r.outputColorSpace = THREE.LinearSRGBColorSpace;
    this.scene = new THREE.Scene(); this.cam = new THREE.PerspectiveCamera(35, W / H, .08, 40); this.cam.layers.enable(1);
    this.rtC = new THREE.WebGLRenderTarget(w, h, { samples: look.samples ?? 4, type: THREE.HalfFloatType });
    // full precision: strokes are placed by surface position, and half precision puts them on a visible grid
    this.rtN = new THREE.WebGLRenderTarget(w, h, { type: THREE.FloatType, minFilter: THREE.NearestFilter, magFilter: THREE.NearestFilter });
    this.rtN.depthTexture = new THREE.DepthTexture(w, h, THREE.UnsignedIntType);
    this.rtF = new THREE.WebGLRenderTarget(w, h, { type: THREE.UnsignedByteType });
    this.rtA = new THREE.WebGLRenderTarget(w >> 2, h >> 2, { type: THREE.HalfFloatType }); this.rtB = this.rtA.clone();
    this.nm = new THREE.ShaderMaterial({ side: THREE.FrontSide, vertexShader: `attribute vec4 anc; varying vec3 vn, wn, wp; varying vec3 an; void main(){ vec4 w=modelMatrix*vec4(position,1.); wp=w.xyz; wn=mat3(modelMatrix)*normal; vn=normalMatrix*normal; an=vec3(anc.xy, anc.w); gl_Position=projectionMatrix*viewMatrix*w; }`,
      fragmentShader: `varying vec3 vn, wn, wp; varying vec3 an; void main(){ vec3 n=normalize(vn); if(!gl_FrontFacing) n=-n; vec3 a=abs(wn); vec2 u = an.z>1.5 ? an.xy : (a.y>a.x&&a.y>a.z ? wp.xz : (a.x>a.z ? wp.zy : wp.xy)); gl_FragColor=vec4(n.xy, u); }` });
    const quad = new THREE.Mesh(new THREE.PlaneGeometry(2, 2)); quad.frustumCulled = false; this.quad = quad; this.qs = new THREE.Scene(); this.qs.add(quad); this.qc = new THREE.Camera();
    this.blur = new THREE.ShaderMaterial({ uniforms: { t: { value: null }, d: { value: new THREE.Vector2() }, k: { value: 0 } }, vertexShader: FS, depthTest: false, fragmentShader:
      `uniform sampler2D t; uniform vec2 d; uniform float k; varying vec2 vUv; void main(){ vec3 s=vec3(0.); float w=0.; for(int i=-5;i<=5;i++){ float g=exp(-float(i*i)/12.); vec3 c=texture2D(t,vUv+d*float(i)).rgb; if(k>0.) c=max(c-k,0.); s+=min(c,vec3(3.))*g; w+=g;} gl_FragColor=vec4(s/w,1.); }` });
    this.rtD = new THREE.WebGLRenderTarget(w >> 1, h >> 1, { type: THREE.HalfFloatType }); this.rtE = this.rtD.clone(); this.focus = 3; this.aperture = 0;
    this.dof = new THREE.ShaderMaterial({ uniforms: { t: { value: null }, z: { value: null }, d: { value: new THREE.Vector2() }, f: { value: 3 }, ap: { value: 0 }, nf: { value: new THREE.Vector2(.08, 40) } }, vertexShader: FS, depthTest: false, fragmentShader:
      `uniform sampler2D t,z; uniform vec2 d,nf; uniform float f,ap; varying vec2 vUv; float D(vec2 u){ float q=texture2D(z,u).x*2.-1.; return 2.*nf.x*nf.y/(nf.y+nf.x-q*(nf.y-nf.x)); }
       float C(float x){ return clamp(abs(x-f)-.32,0.,3.)/x*ap; } void main(){ float d0=D(vUv), c0=C(d0); vec3 s=texture2D(t,vUv).rgb; float w=1.; for(int i=-6;i<=6;i++){ if(i==0) continue; vec2 u=vUv+d*float(i)*c0; float di=D(u), k=(di<d0-.25? C(di)/max(c0,.001):1.); k=clamp(k,0.,1.)*exp(-float(i*i)/22.); s+=texture2D(t,u).rgb*k; w+=k; } gl_FragColor=vec4(s/w,1.); }` });
    // sub overlay
    this.capC = document.createElement('canvas'); this.capC.width = H > W ? 1080 : 1920; this.capC.height = H > W ? 1920 : 1080; this.capT = new THREE.CanvasTexture(this.capC); this.capT.colorSpace = THREE.NoColorSpace; this.capKey = '';
    const paper = (() => { const n = 512, d = new Uint8Array(n * n * 4), q = rng(9), f = new Float32Array(n * n); for (let i = 0; i < n * n; i++) f[i] = q();
      for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) { const g = (a, b) => f[((y + b + n) % n) * n + (x + a + n) % n]; const v = .45 * f[y * n + x] + .3 * (g(1, 0) + g(0, 1)) / 2 + .25 * (g(2, 1) + g(-1, 2) + g(3, 0)) / 3; const k = (y * n + x) * 4; d[k] = d[k + 1] = d[k + 2] = v * 255; d[k + 3] = 255; }
      const t = new THREE.DataTexture(d, n, n); t.wrapS = t.wrapT = THREE.RepeatWrapping; t.minFilter = THREE.LinearMipmapLinearFilter; t.magFilter = THREE.LinearFilter; t.generateMipmaps = true; t.anisotropy = 8; t.needsUpdate = true; return t; })();
    // a sheet of real brush strokes: long, dry, overlapping
    const strokes = (() => { const n = 1024, c = document.createElement('canvas'); c.width = c.height = n; const x = c.getContext('2d'), q = rng(31); x.fillStyle = '#808080'; x.fillRect(0, 0, n, n); x.lineCap = 'butt';
      for (let i = 0; i < 1500; i++) { const a = -.45 + (q() - .5) * .9, l = 60 + q() * 190, w = 8 + q() * 30, px = q() * n, py = q() * n, g = Math.floor(70 + q() * 116); for (const ox of [-n, 0, n]) for (const oy of [-n, 0, n]) { if (px + ox < -260 || px + ox > n + 260 || py + oy < -260 || py + oy > n + 260) continue; x.save(); x.translate(px + ox, py + oy); x.rotate(a); x.globalAlpha = .16; x.fillStyle = `rgb(${g},${g},${g})`; for (let b = 0; b < 5; b++) x.fillRect(b * 3, -w / 2 + b * w / 5, l - b * 7, w / 5 - 1); x.restore(); } }
      const t = new THREE.CanvasTexture(c); t.wrapS = t.wrapT = THREE.RepeatWrapping; t.colorSpace = THREE.NoColorSpace; return t; })();
    this.post = new THREE.ShaderMaterial({ vertexShader: FS, depthTest: false, uniforms: {
      c: { value: this.rtC.texture }, n: { value: this.rtN.texture }, z: { value: this.rtN.depthTexture }, b: { value: this.rtB.texture }, bl: { value: this.rtE.texture }, f: { value: 3 }, ap: { value: 0 }, cap: { value: this.capT }, paper: { value: paper }, brush: { value: strokes },
      px: { value: new THREE.Vector2(1 / w, 1 / h) }, nf: { value: new THREE.Vector2(.08, 40) }, lw: { value: (look.line ?? 2.3) * H / 1080 }, S: { value: H / 1080 }, full: { value: new THREE.Vector2(W, H) }, piece: { value: new THREE.Vector4(0, 0, 1, 1) }, grain: { value: look.grain ?? .05 }, bloom: { value: look.bloom ?? 0 }, expo: { value: look.exposure ?? 1 }, paint: { value: look.paint ?? 1 }, sketch: { value: look.sketch ?? 1 }, boil: { value: new THREE.Vector2() },
      haze: { value: new THREE.Color(look.haze ?? '#16233f') }, hz: { value: look.hazeAmount ?? .0 }, pxw: { value: .0007 }, hat: { value: look.hatch ?? 0 }, clean: { value: look.clean ?? 1 }, back: { value: look.back ?? 1 }, vig: { value: look.vignette ?? .62 }, con: { value: look.contrast ?? .5 }, sat: { value: look.saturation ?? 1.06 }, deep: { value: look.deep ?? 0 }, shade: { value: new THREE.Color(look.shade ?? '#1b1a38').convertLinearToSRGB() }, fade: { value: 1 }, flash: { value: 0 } }, fragmentShader: `
      uniform sampler2D c,n,z,b,cap,paper,bl,brush; uniform vec2 px,nf,boil; uniform float lw,grain,bloom,expo,hz,fade,flash,f,ap,S,paint,sketch; uniform vec3 haze; uniform float pxw,hat,clean,back,vig,con,sat,deep; uniform vec3 shade; uniform vec2 full; uniform vec4 piece; varying vec2 vUv;
      float D(vec2 u){ float d=texture2D(z,u).x*2.-1.; return 2.*nf.x*nf.y/(nf.y+nf.x-d*(nf.y-nf.x)); }
      vec3 N(vec2 u){ vec2 q=texture2D(n,u).xy; return vec3(q,sqrt(max(0.,1.-dot(q,q)))); }
      float edge(vec2 u, vec2 e, float d0){ float dg=0.,ng=0.; vec2 o[4]; o[0]=vec2(1.,0.); o[1]=vec2(0.,1.); o[2]=vec2(.7,.7); o[3]=vec2(-.7,.7);
        for(int i=0;i<4;i++){ float a=D(u+o[i]*e), q=D(u-o[i]*e); dg=max(dg,abs(a+q-2.*d0)/d0); ng=max(ng,1.-dot(N(u+o[i]*e),N(u-o[i]*e))); }
        return max(smoothstep(.010,.026,dg), smoothstep(.42,.80,ng)); }
      // one family of pencil strokes, drawn on the surface itself; f = strokes per metre
      float strokes(vec2 p, float an, float f){ vec2 q=vec2(cos(an)*p.x+sin(an)*p.y,-sin(an)*p.x+cos(an)*p.y)*f; float wob=(texture2D(paper,q*.00011+.13).r-.5)*3.2+(texture2D(paper,q*.0007+.4).r-.5)*.35; float X=q.x+wob, row=floor(X), r=fract(sin(row*12.9898+an*7.)*43758.5453), l=abs(fract(X)-.5)*2., len=texture2D(paper,vec2(r+row*.137,q.y*.00016+r)).r, prs=texture2D(paper,vec2(r*3.1,q.y*.0011)).r; return smoothstep(.62-.20*r,.18,l)*smoothstep(.37,.47,len)*(.55+.75*prs); }
      float hatch(vec2 p, float an, float f0){ float lv=log2(f0), a=floor(lv), k=smoothstep(.25,.75,lv-a); return mix(strokes(p,an,exp2(a)),strokes(p,an,exp2(a+1.)),k); }
      vec3 soft(vec3 x){ return x/(1.+max(x-.8,0.)*.55); }
      void main(){
        vec2 gv=piece.xy+vUv*piece.zw, pg=gv*full/S, pu=pg/512.;
        // everything hand-made is glued to the surface it is drawn on, so nothing swims when the camera or a person moves
        vec2 A=texture2D(n,vUv).ba; float d0=D(vUv), far=smoothstep(30.,7.,d0), near=clamp(2.3/d0,mix(.62,.54,deep),mix(1.25,1.12,deep));
        float press=.72+.60*smoothstep(.30,.70,texture2D(paper,A*.055+.31).r);                                           // thick and thin, like a pen
        float leaf=0.; { vec2 le=px*lw*1.2; leaf=max(max(step(5e3,texture2D(n,vUv).b),step(5e3,texture2D(n,vUv+vec2(le.x,0.)).b)),max(step(5e3,texture2D(n,vUv-vec2(le.x,0.)).b),max(step(5e3,texture2D(n,vUv+vec2(0.,le.y)).b),step(5e3,texture2D(n,vUv-vec2(0.,le.y)).b)))); }
        press=mix(press,.97+.10*(texture2D(paper,A*.04+.31).r-.5),clean); float ink=edge(vUv, px*lw*press*near, d0)*.96*far*(1.-.86*leaf);
        float gr=texture2D(paper,pg/310.).r;
        // paint: laid on by hand, slightly off the line
        float br=texture2D(brush,A*.62).r-.5, br2=texture2D(brush,vec2(A.y,-A.x)*.31+.37).r-.5; if(d0>30.){br=0.;br2=0.;}
        vec2 pu2=vUv;
        vec3 col=texture2D(c,pu2).rgb*expo + texture2D(b,vUv).rgb*bloom;
        col=mix(col,haze,hz*smoothstep(3.,14.,d0)); col*=1.+flash; col=soft(col);
        float L=dot(col,vec3(.3,.59,.11)); col=mix(vec3(L),col,1.04); col+=vec3(.004,.002,.012)*(1.-smoothstep(0.,.25,L));
        col=pow(max(col,0.),vec3(1./2.2)); L=dot(col,vec3(.3,.59,.11));
        col*=1.+(br*.34+br2*.20)*paint*mix(1.15,.55,L);                                                                   // visible strokes
        col=mix(col,col*vec3(1.05,1.0,.93),clamp(br*2.,-1.,1.)*.5*paint);
        if(clean>0.){ // film grade: what is behind the people steps back, shade goes to deep blue, light stays warm
          float dd=smoothstep(f+.7,f+6.5,d0)*back, G=dot(col,vec3(.3,.59,.11)); col=mix(col,mix(vec3(G),col,.70)*vec3(.74,.78,.90),dd*.62);
          G=dot(col,vec3(.3,.59,.11)); col=mix(vec3(G),col,sat); vec3 k=clamp(col,0.,1.); col=mix(col,k*k*(3.-2.*k),con); col=mix(col*vec3(.90,.95,1.14)+vec3(.004,.008,.026),col*vec3(1.035,1.0,.955),smoothstep(.10,.62,G)); if(deep>0.){ float H=dot(col,vec3(.3,.59,.11)); col*=1.-deep*.10*dd; col=mix(col,pow(max(col,0.),vec3(.80))*vec3(.98,1.02,1.10),deep*.55*smoothstep(f+1.2,f+7.,d0)); H=dot(col,vec3(.3,.59,.11)); float low=1.-smoothstep(.06,.34,H); col=mix(col,shade*(.55+H*3.1),low*deep*.42); } }                                                 // warm and cool pigment
        if(hat>0.){ float T=dot(col,vec3(.3,.59,.11)), vis=1.-smoothstep(26.,33.,d0), f0=1./(7.*max(d0,.25)*pxw); vec2 P=A;
          float h1=hatch(P,.72,f0), h2=hatch(P+3.7,-.62,f0), h3=hatch(P+9.1,1.35,f0*1.15);
          float m1=smoothstep(.72,.42,T)*h1, m2=smoothstep(.46,.26,T)*h2, m3=smoothstep(.28,.12,T)*h3, dk=min(1.,max(m1*.80,max(m2*.85,m3*.80)))*vis;
          vec3 pen=col*vec3(.50,.44,.52)+vec3(.012,.006,.020); col=mix(col,pen,dk*hat);
          float lt=hatch(P+5.3,.80,f0*.8)*smoothstep(.34,.72,T)*vis; col=mix(col,col*.90+vec3(.135,.125,.095),lt*.60*hat);                 // bare paper between the coloured pencil strokes
          float tooth=texture2D(paper,pg/205.).r-.5; col*=1.+tooth*.30*hat*(1.15-.6*T); float G=dot(col,vec3(.3,.59,.11)); col=mix(vec3(G)*vec3(1.03,1.,.95),col,1.-.10*hat);
          vec2 e1=px*lw*near*1.15, o2=px*S*vec2(2.6,-2.1)*near; float second=edge(vUv+o2,e1*.62,D(vUv+o2))*far*smoothstep(.40,.60,texture2D(paper,A*.11+.6).r); ink=max(ink*(.80+.35*texture2D(paper,A*.9).r),second*.50*hat); }
        col=mix(col, mix(vec3(.085,.050,.060),vec3(.030,.022,.045),clean)+col*mix(.08,.03,deep), ink);
        float g2=texture2D(paper,pu*.23+.17).r-.5; col*=1.+((gr-.5)*1.1+g2*.8)*grain*(1.2-.5*L); col+=vec3(.014,.011,.006)*gr*(1.-clean);
        vec2 q=gv-.5; col*=1.-dot(q,q)*mix(.42,vig,clean); col*=fade;
        vec4 s=texture2D(cap,gv); col=mix(col,s.rgb/max(s.a,.001),s.a);
        gl_FragColor=vec4(clamp(col,0.,1.),1.);
      }` });
    this.fxaa = new THREE.ShaderMaterial({ vertexShader: FS, depthTest: false, uniforms: { t: { value: this.rtF.texture }, px: { value: new THREE.Vector2(1 / w, 1 / h) } }, fragmentShader: `
      uniform sampler2D t; uniform vec2 px; varying vec2 vUv; float l(vec3 c){return dot(c,vec3(.3,.59,.11));}
      void main(){ vec3 m=texture2D(t,vUv).rgb,a=texture2D(t,vUv+vec2(-1.,-1.)*px).rgb,b=texture2D(t,vUv+vec2(1.,-1.)*px).rgb,c=texture2D(t,vUv+vec2(-1.,1.)*px).rgb,d=texture2D(t,vUv+px).rgb;
      float M=l(m),A=l(a),B=l(b),C=l(c),E=l(d),lo=min(M,min(min(A,B),min(C,E))),hi=max(M,max(max(A,B),max(C,E)));
      vec2 r=vec2(-((A+B)-(C+E)),((A+C)-(B+E))); float q=1./(min(abs(r.x),abs(r.y))+max((A+B+C+E)*.03,.008)); r=clamp(r*q,-6.,6.)*px;
      vec3 x=.5*(texture2D(t,vUv+r*(-1./6.)).rgb+texture2D(t,vUv+r*(1./6.)).rgb), y=x*.5+.25*(texture2D(t,vUv-r*.5).rgb+texture2D(t,vUv+r*.5).rgb); float Y=l(y);
      gl_FragColor=vec4((Y<lo||Y>hi)?x:y,1.); }` });
  }
  fit(pos, pts, { fill = [.86, .80], maxFov = 60, minFov = 14, shiftY = 0 } = {}) { // aim + lens that keep every listed point inside the frame
    const tgt = V(); pts.forEach(p => tgt.addScaledVector(p, 1 / pts.length)); const q = new THREE.Matrix4(), up = V(0, 1, 0); let hx, hy;
    for (let k = 0; k < 8; k++) {
      q.lookAt(pos, tgt, up); const X = V().setFromMatrixColumn(q, 0), Y = V().setFromMatrixColumn(q, 1), Z = V().setFromMatrixColumn(q, 2); let a = 9, b = -9, c = 9, d = -9;
      for (const p of pts) { const v = p.clone().sub(pos), z = -v.dot(Z), x = v.dot(X) / z, y = v.dot(Y) / z; a = Math.min(a, x); b = Math.max(b, x); c = Math.min(c, y); d = Math.max(d, y); }
      hx = (b - a) / 2; hy = (d - c) / 2; const D = tgt.distanceTo(pos); tgt.addScaledVector(X, (a + b) / 2 * D).addScaledVector(Y, ((c + d) / 2 - shiftY * hy) * D);
    }
    const half = Math.max(hy / fill[1], hx / fill[0] * this.h / this.w); return { pos, tgt, fov: clamp(2 * Math.atan(half) * 180 / Math.PI, minFov, maxFov) };
  }
  caption(name, color, words, cur) {
    const key = name ? name + words.join() + cur : ''; if (key === this.capKey) return; this.capKey = key;
    const x = this.capC.getContext('2d'); const TW = this.capC.width, TH = this.capC.height, tall = TH > TW; x.clearRect(0, 0, TW, TH);
    if (name) {
      x.font = (tall ? '800 74px' : '800 50px') + ' Mukta, "Nirmala UI", sans-serif'; x.lineJoin = 'round'; x.textBaseline = 'alphabetic';
      const parts = [...(name === ' ' ? [] : [[name + ':', color]]), ...words.map((w, i) => [w, i === cur ? '#ffd23f' : '#fffaf0'])], sp = 15, lines = [[]]; let W = 0;
      for (const p of parts) { const w = x.measureText(p[0]).width; if (W + w > (tall ? 900 : 1360)) { lines.push([]); W = 0; } lines[lines.length - 1].push([...p, w]); W += w + sp; }
      lines.forEach((ln, i) => { const tw = ln.reduce((s, p) => s + p[2] + sp, -sp); let X = (TW - tw) / 2; const Y = (tall ? 1480 : 1000) - (lines.length - 1 - i) * (tall ? 96 : 66);
        for (const [w, c, pw] of ln) { x.lineWidth = tall ? 18 : 12; x.strokeStyle = 'rgba(18,10,16,.95)'; x.strokeText(w, X, Y); x.fillStyle = c; x.fillText(w, X, Y); X += pw + sp; } });
    }
    this.capT.needsUpdate = true;
  }
  draw() {
    const q = this.tile; if (!q) return this.piece(true); const { cam, r, w, h, rw, rh } = this, u = this.post.uniforms.piece.value, src = r.domElement;
    for (let j = 0; j < 2; j++) for (let i = 0; i < 2; i++) { const x = i * q.a - q.m, y = j * q.b - q.m; cam.setViewOffset(w, h, x, y, rw, rh); u.set(x / w, 1 - (y + rh) / h, rw / w, rh / h); this.piece(i + j === 0); this.ink.drawImage(src, q.m, q.m, q.a, q.b, i * q.a, j * q.b, q.a, q.b); }
    cam.clearViewOffset();
  }
  piece(first) {
    const { r, scene, cam, quad } = this; cam.updateMatrixWorld();
    r.shadowMap.autoUpdate = first; r.setRenderTarget(this.rtC); r.render(scene, cam);
    r.shadowMap.autoUpdate = false; cam.layers.disable(1); const bg = scene.background; scene.background = null; scene.overrideMaterial = this.nm; r.setRenderTarget(this.rtN); r.setClearColor(0x000000, 0); r.render(scene, cam); scene.overrideMaterial = null; scene.background = bg; cam.layers.enable(1);
    const pass = (m, t) => { quad.material = m; r.setRenderTarget(t); r.render(this.qs, this.qc); }, b = this.blur.uniforms;
    b.t.value = this.rtC.texture; b.k.value = 1.0; b.d.value.set(4.4 * this.K / this.rw, 0); pass(this.blur, this.rtA);
    b.t.value = this.rtA.texture; b.k.value = 0; b.d.value.set(0, 8 * this.K / this.rh); pass(this.blur, this.rtB);
    b.t.value = this.rtB.texture; b.d.value.set(16 * this.K / this.rw, 0); pass(this.blur, this.rtA); b.t.value = this.rtA.texture; b.d.value.set(0, 16 * this.K / this.rh); pass(this.blur, this.rtB);
    const P = this.post.uniforms; P.f.value = this.focus; P.ap.value = this.aperture; P.pxw.value = 2 * Math.tan(this.cam.fov * Math.PI / 360) / 1080;
    if (this.aperture > 0) { const u = this.dof.uniforms; u.z.value = this.rtN.depthTexture; u.f.value = this.focus; u.ap.value = this.aperture; u.t.value = this.rtC.texture; u.d.value.set(3.4 * this.K / this.rw, 0); pass(this.dof, this.rtD); u.t.value = this.rtD.texture; u.d.value.set(0, 3.4 * this.K / this.rh); pass(this.dof, this.rtE); }
    pass(this.post, this.rtF); pass(this.fxaa, null);
  }
}

// ---------- export to MP4 with the GPU's own encoder ----------
/** Long films: finished pieces go into Blobs (Chrome keeps those on disk), so memory stays flat. Sound is written alongside the picture. */
/** Makes the MP4 in ten second pieces. `store` keeps every finished piece on the disk, so after a power cut the work goes on from the last one. */
export async function exportMP4(st, frame, dur, audio, onProgress = () => {}, bitrate = 9e6, from = 0, store = null) {
  const { w, h, fps } = st, n = Math.round(dur * fps), SIZE = fps * 10, N = Math.ceil(n / SIZE), t0 = performance.now(), hop = () => new Promise(r => { const c = new MessageChannel(); c.port1.onmessage = r; c.port2.postMessage(0); });
  let cfg = null; for (const hw of ['prefer-hardware', 'no-preference']) for (const codec of ['avc1.640033', 'avc1.64002a', 'avc1.4d002a', 'avc1.42002a']) { const q = { codec, width: w, height: h, bitrate, framerate: fps, hardwareAcceleration: hw }; if (!cfg && (await VideoEncoder.isConfigSupported(q)).supported) cfg = q; }
  if (!cfg) throw new Error('this browser cannot make H.264 video');
  // a piece = 8 bytes of head length, a JSON head, then the encoded pictures one after another
  const pack = P => { const head = new TextEncoder().encode(JSON.stringify({ n: P.list.length, bytes: P.list.reduce((a, c) => a + c.data.length, 0), desc: [...P.desc], meta: P.meta, c: P.list.map(c => [c.type === 'key' ? 1 : 0, c.ts, c.du, c.data.length]) })), L = new Uint8Array(8); new DataView(L.buffer).setUint32(0, 0x50415045); new DataView(L.buffer).setUint32(4, head.length); return new Blob([L, head, ...P.list.map(c => c.data)]); };
  const unpack = (B, want) => { try { const v = new DataView(B); if (v.getUint32(0) !== 0x50415045) return null; const k = v.getUint32(4), h0 = JSON.parse(new TextDecoder().decode(new Uint8Array(B, 8, k))); if (h0.n !== want || B.byteLength !== 8 + k + h0.bytes) return null; let p = 8 + k; return { desc: new Uint8Array(h0.desc), meta: h0.meta, list: h0.c.map(([y, ts, du, m]) => { const data = new Uint8Array(B, p, m); p += m; return { type: y ? 'key' : 'delta', ts, du, data }; }) }; } catch { return null; } };
  const P = [], len = k => Math.min(SIZE, n - k * SIZE); let saved = 0; if (store) for (let k = 0; k < N; k++) { const B = await store.get(k); P[k] = B && unpack(B, len(k)); if (P[k] && P[0] && String(P[k].desc) !== String(P[0].desc)) P[k] = null; if (P[k]) saved += len(k); }
  let did = 0; for (let k = 0; k < N; k++) { if (P[k]) continue; const Q = { list: [], desc: new Uint8Array(0), meta: null }; let err = null; const ve = new VideoEncoder({ output: (c, m) => { if (m?.decoderConfig?.description && !Q.desc.length) { const d = m.decoderConfig.description; Q.desc = new Uint8Array(d.buffer ? d.buffer.slice(d.byteOffset, d.byteOffset + d.byteLength) : d.slice(0)); const { codec, codedWidth, codedHeight, colorSpace } = m.decoderConfig; Q.meta = { codec, codedWidth, codedHeight, colorSpace: colorSpace?.toJSON?.() ?? colorSpace }; } const data = new Uint8Array(c.byteLength); c.copyTo(data); Q.list.push({ type: c.type, ts: c.timestamp, du: c.duration ?? Math.round(1e6 / fps), data }); }, error: e => err = e }); ve.configure(cfg);
    for (let j = 0; j < len(k); j++) { const i = k * SIZE + j; frame(from + i / fps); const f = new VideoFrame(st.out ?? st.r.domElement, { timestamp: Math.round(i * 1e6 / fps), duration: Math.round(1e6 / fps) }); ve.encode(f, { keyFrame: j % 60 === 0 }); f.close(); while (ve.encodeQueueSize > 4) await new Promise(r => ve.addEventListener('dequeue', r, { once: true })); if (err) throw err; if (++did % 5 === 0) { onProgress(saved + did, n, (performance.now() - t0) / 1000 * (saved + did) / did, cfg); await hop(); } }
    await ve.flush(); ve.close(); if (err) throw err; if (Q.list.length !== len(k)) throw new Error('a piece of the video is missing pictures'); if (P.some(x => x && String(x.desc) !== String(Q.desc))) throw new Error('the saved pieces do not match this browser'); P[k] = Q; if (store) await store.put(k, pack(Q)); }
  // join the pieces and lay the sound under them
  const parts = [], patch = []; let size = 0, buf = [], bl = 0, err = null; const flush = () => { if (bl) { parts.push(new Blob(buf)); buf = []; bl = 0; } };
  const target = new StreamTarget({ onData: (d, pos) => { if (pos < size) { const m = Math.min(d.length, size - pos); patch.push([pos, d.slice(0, m)]); if (m === d.length) return; d = d.slice(m); pos = size; } if (pos !== size) throw new Error('gap in file at ' + pos); buf.push(d.slice()); bl += d.length; size += d.length; if (bl > 16e6) flush(); } });
  let ac = null; if (audio?.byteLength) { const c = new OfflineAudioContext(2, 48000, 48000); ac = await c.decodeAudioData(audio.slice(0)); }
  const AC = { codec: 'mp4a.40.2', numberOfChannels: 2, sampleRate: 48000, bitrate: 192000 }; if (ac && !(await AudioEncoder.isConfigSupported(AC)).supported) AC.codec = 'opus';
  const mux = new Muxer({ target, fastStart: false, video: { codec: 'avc', width: w, height: h, frameRate: fps }, ...(ac ? { audio: { codec: AC.codec === 'opus' ? 'opus' : 'aac', numberOfChannels: 2, sampleRate: 48000 } } : {}) });
  const A0 = Math.round(from * 48000), M = ac ? Math.min(ac.length - A0, Math.round(dur * 48000)) : 0; let ae = null, an = 0; if (ac) { ae = new AudioEncoder({ output: (c, m) => mux.addAudioChunk(c, m), error: e => err = e }); ae.configure(AC); }
  const sound = async to => { if (!ac) return; const L = ac.getChannelData(0), R = ac.getChannelData(Math.min(1, ac.numberOfChannels - 1)); while (an < M && an < to * 48000) { const m = Math.min(4800, M - an), d = new Float32Array(m * 2); d.set(L.subarray(A0 + an, A0 + an + m), 0); d.set(R.subarray(A0 + an, A0 + an + m), m); const a = new AudioData({ format: 'f32-planar', sampleRate: 48000, numberOfFrames: m, numberOfChannels: 2, timestamp: Math.round(an / 48000 * 1e6), data: d }); ae.encode(a); a.close(); an += m; if (ae.encodeQueueSize > 20) await new Promise(r => ae.addEventListener('dequeue', r, { once: true })); } };
  for (let k = 0; k < N; k++) { const q = P[k]; for (let j = 0; j < q.list.length; j++) { const c = q.list[j]; if (j % 30 === 0) await sound((k * SIZE + j) / fps + 1.2); mux.addVideoChunkRaw(c.data, c.type, c.ts, c.du, j ? undefined : { decoderConfig: { ...P[0].meta, description: P[0].desc } }); } }
  if (ac) { await sound(1e9); await ae.flush(); } if (err) throw err; mux.finalize(); flush(); onProgress(n, n, (performance.now() - t0) / 1000, cfg);
  let file = new Blob(parts); for (const [p, d] of patch) file = new Blob([file.slice(0, p), d, file.slice(p + d.length)]); return new Blob([file], { type: 'video/mp4' });
}

/** Joins finished scenes into one film without drawing or squeezing anything again. list = [{ pieces: [buffer], sound: buffer }] given by get(i) */
export async function joinMP4(count, get, { w = 1920, h = 1080, fps = 30 } = {}, say = () => {}) {
  const parts = [], patch = []; let size = 0, buf = [], bl = 0, err = null, mux = null, desc = null, F0 = 0, an = 0; const flush = () => { if (bl) { parts.push(new Blob(buf)); buf = []; bl = 0; } };
  const target = new StreamTarget({ onData: (d, pos) => { if (pos < size) { const m = Math.min(d.length, size - pos); patch.push([pos, d.slice(0, m)]); if (m === d.length) return; d = d.slice(m); pos = size; } if (pos !== size) throw new Error('gap in file at ' + pos); buf.push(d.slice()); bl += d.length; size += d.length; if (bl > 16e6) flush(); } });
  mux = new Muxer({ target, fastStart: false, video: { codec: 'avc', width: w, height: h, frameRate: fps }, audio: { codec: 'aac', numberOfChannels: 2, sampleRate: 48000 } }); const ae = new AudioEncoder({ output: (c, m) => mux.addAudioChunk(c, m), error: e => err = e }); ae.configure({ codec: 'mp4a.40.2', numberOfChannels: 2, sampleRate: 48000, bitrate: 192000 });
  for (let i = 0; i < count; i++) { const q = await get(i), P = q.pieces.map(B => { const v = new DataView(B); if (v.getUint32(0) !== 0x50415045) throw new Error('a saved piece of scene ' + (i + 1) + ' is damaged'); const k = v.getUint32(4), H = JSON.parse(new TextDecoder().decode(new Uint8Array(B, 8, k))); let p = 8 + k; return { H, list: H.c.map(([y, , , m]) => { const data = new Uint8Array(B, p, m); p += m; return [y ? 'key' : 'delta', data]; }) }; });
    for (const x of P) { desc ??= String(x.H.desc); if (String(x.H.desc) !== desc) throw new Error('scene ' + (i + 1) + ' was made with different settings'); } const L = P.flatMap(x => x.list), c = new OfflineAudioContext(2, 48000, 48000), a = await c.decodeAudioData(q.sound), A = [a.getChannelData(0), a.getChannelData(Math.min(1, a.numberOfChannels - 1))], end = Math.round((F0 + L.length) / fps * 48000), A0 = an;
    for (let f = 0; f < L.length; f++) { if (f % 30 === 0) while (an < end && an < (F0 + f) / fps * 48000 + 57600) { const m = Math.min(4800, end - an), d = new Float32Array(m * 2), o = an - A0; for (const k of [0, 1]) { const s = A[k].subarray(o, o + m); d.set(s, k * m); } const x = new AudioData({ format: 'f32-planar', sampleRate: 48000, numberOfFrames: m, numberOfChannels: 2, timestamp: Math.round(an / 48000 * 1e6), data: d }); ae.encode(x); x.close(); an += m; if (ae.encodeQueueSize > 20) await new Promise(r => ae.addEventListener('dequeue', r, { once: true })); } if (err) throw err; const n = F0 + f; mux.addVideoChunkRaw(L[f][1], L[f][0], Math.round(n * 1e6 / fps), Math.round(1e6 / fps), n ? undefined : { decoderConfig: { ...P[0].H.meta, description: new Uint8Array(P[0].H.desc) } }); }
    F0 += L.length; say((i + 1) / (count + 1), `Joining scene ${i + 1} of ${count}`); await new Promise(r => setTimeout(r)); }
  await ae.flush(); if (err) throw err; mux.finalize(); flush(); let file = new Blob(parts); for (const [p, d] of patch) file = new Blob([file.slice(0, p), d, file.slice(p + d.length)]); file = new Blob([file], { type: 'video/mp4' });
  // play-check: open the new file and take pictures from it
  const v = document.createElement('video'), u = URL.createObjectURL(file); v.muted = true; v.src = u; await new Promise((ok, no) => { v.onloadeddata = ok; v.onerror = () => no(new Error('the joined video does not open')); }); const C = new OffscreenCanvas(1600, 900), X = C.getContext('2d'); for (let i = 0; i < 25; i++) { v.currentTime = (i + .5) * v.duration / 25; await new Promise(r => { v.onseeked = r; }); X.drawImage(v, i % 5 * 320, Math.floor(i / 5) * 180, 320, 180); } const info = { seconds: v.duration, width: v.videoWidth, height: v.videoHeight, pictures: F0 }; URL.revokeObjectURL(u); return [file, info, await C.convertToBlob({ type: 'image/jpeg', quality: .85 })]; }
