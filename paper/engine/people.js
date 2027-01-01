// Character kit: one continuous body, sculpted head, painted acting face, jointed hands.
import { THREE, V, Tube, ik, toon, canvasTex, wash, clamp, lerp, smooth, rng } from './engine.js';
const TAU = Math.PI * 2, UP = V(0, 1, 0), g2 = (x, s) => Math.exp(-(x * x) / (s * s));
export const yawDir = y => V(Math.sin(y), 0, Math.cos(y));
export const yawLeft = y => V(Math.cos(y), 0, -Math.sin(y));

// ----- head surface: az = angle from nose (+ = character's left), el = elevation -----
const RX = .114, RY = .148, RZ = .122, AZ = 1.55, EL = 1.2, FW = 1024;
function headPt(az, el, c, jaw = 0, out = V(), sm = 0, pu = 0) {
  const ce = Math.cos(el), se = Math.sin(el), sx = Math.sin(az) * ce, cz = Math.cos(az) * ce, front = smooth((cz + .1) / .7), low = Math.max(0, -se);
  const taper = 1 - (c.taper ?? .26) * Math.pow(low, 1.7);
  let x = sx * RX * taper * (c.wide ?? 1), y = se * RY, z = cz * RZ * (cz < 0 ? 1.06 : 1) * (1 - .10 * Math.pow(low, 3));
  const cheek = g2(Math.abs(az) - .78, .42) * g2(el + .22, .34); x += Math.sign(az) * .006 * cheek * (c.cheek ?? 1); z += .004 * cheek;
  z -= .007 * g2(Math.abs(az) - .42, .30) * g2(el - .10, .22);                            // eye plane
  z += .005 * g2(el - .42, .16) * front;                                                  // brow
  z += .014 * g2(el + .98, .26) * front; z -= .006 * g2(el + .74, .10) * front; z += .004 * g2(el - .75, .35) * front; y -= .004 * g2(el + 1.05, .3) * front;          // chin
  const nz = c.nose ?? 1, t = clamp((.10 - el) / .36), prof = t > 0 && t <= 1 ? Math.pow(t, 1.25) : Math.max(0, 1 - (t - 1 + Math.max(0, -.26 - el) / .075));
  const bridge = el < .10 ? (el > -.26 ? prof : Math.max(0, 1 - (-.26 - el) / .07)) : 0;
  z += .031 * nz * bridge * g2(az, .070 + .055 * t);  z += .010 * nz * g2(Math.abs(az) - .125, .055) * g2(el + .235, .05);
  z += .0095 * front * g2(el - (c.mouthEl ?? -.525), .11) * g2(az, .30);                                   // lips mound
  if (jaw) { const w = smooth((-el - .42) / .28) * front; y -= .034 * jaw * w; z -= .006 * jaw * w; x *= 1 - .05 * jaw * w; }
  if (sm > 0) { const k = g2(Math.abs(az) - .60, .30) * g2(el + .26, .20) * front; z += .012 * sm * k; y += .008 * sm * k; x += Math.sign(az) * .007 * sm * k; }      // cheeks bunch up
  if (sm < 0) { const k = g2(Math.abs(az) - .42, .22) * g2(el + .62, .20) * front; y += .006 * sm * k; z -= .003 * sm * k; }
  if (pu) { const k = g2(az, .24) * g2(el - (c.mouthEl ?? -.525), .14) * front; z += .013 * pu * k; }                                                                    // lips push forward on उ and ओ
  return out.set(x, y, z);
}
class HeadMesh {
  constructor(parent, mat, c) {
    this.c = c; const nu = this.nu = 112, nv = this.nv = 72, n = (nu + 1) * (nv + 1), g = new THREE.BufferGeometry(), uv = new Float32Array(n * 2), ix = []; this.p = [];
    for (let j = 0; j <= nv; j++) for (let i = 0; i <= nu; i++) {
      const u = i / nu * 2 - 1, az = Math.sign(u) * Math.pow(Math.abs(u), 1.55) * Math.PI, el = (j / nv - .5) * Math.PI; this.p.push([az, el]);
      const k = j * (nu + 1) + i; uv[k * 2] = .5 + az / (2 * AZ); uv[k * 2 + 1] = .5 + el / (2 * EL);
      if (i < nu && j < nv) { const a = k, b = k + nu + 1; ix.push(a, a + 1, b, a + 1, b + 1, b); }
    }
    g.setAttribute('position', new THREE.BufferAttribute(new Float32Array(n * 3), 3)); { const an = new Float32Array(n * 4); this.p.forEach(([a, e], i) => an.set([a * .12, e * .15, 0, 2], i * 4)); g.setAttribute('anc', new THREE.BufferAttribute(an, 4)); } g.setAttribute('uv', new THREE.BufferAttribute(uv, 2)); g.setIndex(ix);
    this.m = new THREE.Mesh(g, mat); this.m.castShadow = this.m.receiveShadow = true; this.m.frustumCulled = false; parent.add(this.m); this.last = -99; this.set(0);
  }
  set(jaw, sm = 0, pu = 0) {
    const key = jaw * 7 + sm * 3.1 + pu * 1.7; if (Math.abs(key - this.last) < .004) return; this.last = key; const a = this.m.geometry.attributes.position, q = V();
    this.p.forEach(([az, el], i) => { headPt(az, el, this.c, jaw, q, sm, pu); a.setXYZ(i, q.x, q.y, q.z); }); a.needsUpdate = true; this.m.geometry.computeVertexNormals();
    const N = this.m.geometry.attributes.normal, s = this.nu + 1;                          // close the seam at the back
    for (let j = 0; j <= this.nv; j++) { const l = j * s, r = l + this.nu, x = N.getX(l) + N.getX(r), y = N.getY(l) + N.getY(r), z = N.getZ(l) + N.getZ(r), d = Math.hypot(x, y, z) || 1; N.setXYZ(l, x / d, y / d, z / d); N.setXYZ(r, x / d, y / d, z / d); }
  }
}
function hairCap(parent, mat, c) {
  const nu = 112, nv = 72, P = [], uv = [], ix = [], q = V();
  for (let j = 0; j <= nv; j++) for (let i = 0; i <= nu; i++) {
    const az = (i / nu * 2 - 1) * Math.PI, el = (j / nv - .5) * Math.PI, m = c.hairMask(az, el), k = lerp(.955, 1 + c.hairPuff * (.75 + .25 * Math.max(0, Math.sin(el))), smooth(m)) + (m > 0 ? .006 * Math.sin(az * 23 + el * 6) * smooth(m * 2) : 0);
    headPt(az, el, { ...c, nose: 0 }, 0, q); P.push(q.x * k, q.y * k, q.z * k); uv.push(i / nu, j / nv); if (i < nu && j < nv) { const a = j * (nu + 1) + i, b = a + nu + 1; ix.push(a, a + 1, b, a + 1, b + 1, b); }
  }
  const g = new THREE.BufferGeometry(); g.setAttribute('position', new THREE.Float32BufferAttribute(P, 3)); g.setAttribute('uv', new THREE.Float32BufferAttribute(uv, 2)); g.setIndex(ix); g.computeVertexNormals(); { const an = []; for (let i = 0; i < uv.length; i += 2) an.push(uv[i] * .75, uv[i + 1] * .45, 0, 2); g.setAttribute('anc', new THREE.Float32BufferAttribute(an, 4)); }
  const m = new THREE.Mesh(g, mat); m.castShadow = m.receiveShadow = true; parent.add(m); return m;
}
const hairTex = (base, light, seed) => canvasTex(512, 256, (x, w, h) => { x.fillStyle = base; x.fillRect(0, 0, w, h); const r = rng(seed); x.strokeStyle = light; for (let i = 0; i < 150; i++) { x.globalAlpha = .12 + r() * .3; x.lineWidth = .6 + r() * 1.8; const a = r() * w; x.beginPath(); x.moveTo(a, h); x.bezierCurveTo(a + r() * 14 - 7, h * .7, a + r() * 26 - 13, h * .4, a + r() * 30 - 15, h * .05); x.stroke(); } x.globalAlpha = 1; });

// ----- painted face: everything the actor feels is drawn here, every frame -----
const X = az => FW / 2 + az * FW / (2 * AZ), Y = el => FW / 2 - el * FW / (2 * EL);
function paintFace(x, c, e) {
  const EX = c.ex ?? 1; if (EX !== 1) { const top = c.browTop ?? .15, m = b => b.map((v, i) => { v *= EX; const T = top - (i ? .045 : 0); return v > T * .6 ? T * .6 + T * .4 * Math.tanh((v - T * .6) / (T * .4)) : v; }); e = { ...e, browL: m(e.browL), browR: m(e.browR), smile: e.smile * (1 + (EX - 1) * .6) }; }
  x.globalAlpha = 1; x.fillStyle = c.skin; x.fillRect(0, 0, FW, FW); x.lineCap = x.lineJoin = 'round';
  const blob = (px, py, r, col, a) => { const g = x.createRadialGradient(px, py, 0, px, py, r); g.addColorStop(0, col); g.addColorStop(1, col + '00'); x.globalAlpha = a; x.fillStyle = g; x.fillRect(px - r, py - r, 2 * r, 2 * r); x.globalAlpha = 1; };
  for (const s of [-1, 1]) { blob(X(s * .72), Y(-.28), 95, c.blush, .30 + .25 * (e.blush ?? 0)); blob(X(s * .42), Y(.10), 118, c.shade, .34); }
  blob(X(0), Y(-.24), 62, c.blush, .35); blob(X(0), Y(-.78), 70, c.shade, .22);
  if (c.stubble) blob(X(0), Y(-.80), 210, '#6b6a72', .22);
  const crease = (pts, w, a) => { x.globalAlpha = a; x.strokeStyle = c.line; x.lineWidth = w; x.beginPath(); x.moveTo(X(pts[0][0]), Y(pts[0][1])); if (pts.length === 3) x.quadraticCurveTo(X(pts[1][0]), Y(pts[1][1]), X(pts[2][0]), Y(pts[2][1])); else x.lineTo(X(pts[1][0]), Y(pts[1][1])); x.stroke(); x.globalAlpha = 1; };
  const sm = e.smile, up = Math.max(0, (e.browL[0] + e.browR[0]) / 2), knit = Math.max(0, -(e.browL[0] + e.browR[0]) / 2);
  if (c.age) { crease([[-.34, .60 + up * .3], [0, .645 + up * .35], [.34, .60 + up * .3]], 3, .22 + up * 1.8); crease([[-.28, .71 + up * .3], [0, .75 + up * .3], [.28, .71 + up * .3]], 3, .16 + up * 1.5); for (const s of [-1, 1]) { crease([[s * .74, .10], [s * .84, .15], [s * .92, .16]], 2.5, .3 + .5 * Math.max(0, sm)); crease([[s * .74, .05], [s * .85, .03], [s * .92, 0]], 2.5, .3 + .5 * Math.max(0, sm)); } }
  if (knit > .02) for (const s of [-1, 1]) crease([[s * .055, .33], [s * .04, .40], [s * .06, .47]], 4, clamp(knit * 6, 0, .75));
  for (const s of [-1, 1]) crease([[s * .17, -.24], [s * (.30 + .05 * sm), -.33], [s * (.34 + .06 * Math.max(0, sm)), -.50]], c.age ? 4 : 3, c.age ? .42 + .4 * Math.max(0, sm) + .15 * e.open : (c.fem ? .02 : .08) + (c.fem ? .07 : .16) * Math.max(0, sm) + .06 * e.open);
  { const k = c.noseSide ?? 1; x.strokeStyle = c.line; x.globalAlpha = .92; x.lineWidth = 7; x.beginPath(); x.moveTo(X(.055 * k), Y(-.02)); x.quadraticCurveTo(X(.10 * k), Y(-.16), X(.135 * k), Y(-.235)); x.quadraticCurveTo(X(.10 * k), Y(-.315), X(-.03 * k), Y(-.290)); x.stroke(); x.globalAlpha = 1; }
  x.fillStyle = c.line; x.globalAlpha = 0; for (const s of [-1, 1]) { x.beginPath(); x.ellipse(X(s * .075), Y(-.275), 9, 5, s * .3, 0, TAU); x.fill(); } x.globalAlpha = 1;   // nostrils
  // eyes
  for (const s of [-1, 1]) {
    const px = X(s * .42), py = Y(.085), open = s > 0 ? e.lidL : e.lidR, big = e.big, w = (c.eyeW ?? 80) * big, h = (c.eyeH ?? 76) * big, tilt = (c.eyeTilt ?? 6) * s;
    const joy = clamp(e.joy ?? 0), uo = clamp(open, 0, 1.22), top = -h * (uo * .98 + joy * .26), bot = lerp(h * lerp(.10, .74, clamp(open * 1.1)) * (1 - .28 * e.squint), -h * .05 * (1 + uo), joy * .88), an = e.anger;
    const inX = px - s * w, outX = px + s * w, inY = py + 8, outY = py - Math.abs(tilt) + 4;
    const upper = () => { x.moveTo(inX, inY); x.bezierCurveTo(px - s * w * .72, py + top * 1.12 + an * 30 * uo, px + s * w * .55, py + top * 1.22 - an * 6, outX, outY); };
    { const cy = py - h * lerp(.62, 1.10, uo) - 12; x.fillStyle = c.lid ?? c.shade; x.globalAlpha = c.fem ? .62 : .40; x.beginPath(); upper(); x.bezierCurveTo(px + s * w * .62, cy, px - s * w * .55, cy - 4, inX, inY); x.fill(); x.globalAlpha = 1; }
    x.save(); x.beginPath(); upper(); x.bezierCurveTo(px + s * w * .62, py + bot * 1.18, px - s * w * .6, py + bot * 1.22, inX, inY); x.closePath();
    if (open > .05) {
      x.fillStyle = '#fbf5ea'; x.fill(); x.clip();
      const gx = px + e.gaze[0] * w * .56, gy = py - 2 - e.gaze[1] * h * .50, ir = (c.iris ?? 43) * Math.sqrt(big), g = x.createRadialGradient(gx, gy + ir * .35, 3, gx, gy, ir);
      g.addColorStop(0, c.eye[0]); g.addColorStop(.72, c.eye[1]); g.addColorStop(1, '#160a08'); x.fillStyle = g; x.beginPath(); x.arc(gx, gy, ir, 0, TAU); x.fill(); { const gl = x.createRadialGradient(gx, gy + ir * .62, 1, gx, gy + ir * .62, ir * .62); gl.addColorStop(0, c.glint ?? '#c98a4a'); gl.addColorStop(1, 'rgba(160,90,40,0)'); x.globalAlpha = .75; x.fillStyle = gl; x.beginPath(); x.arc(gx, gy, ir * .94, 0, TAU); x.fill(); x.globalAlpha = 1; }
      x.fillStyle = '#0a0506'; x.beginPath(); x.arc(gx, gy, ir * .50 * e.pupil, 0, TAU); x.fill();
      x.fillStyle = '#fffdf6'; x.beginPath(); x.ellipse(gx - ir * .34, gy - ir * .38, ir * .25, ir * .30, .4, 0, TAU); x.fill(); x.beginPath(); x.arc(gx + ir * .38, gy + ir * .36, ir * .12, 0, TAU); x.fill();
      const sh = x.createLinearGradient(0, py + top, 0, py + top + h * .75); sh.addColorStop(0, 'rgba(60,30,40,.22)'); sh.addColorStop(1, 'rgba(60,30,40,0)'); x.fillStyle = sh; x.fillRect(px - w * 1.2, py - h * 1.6, w * 2.4, h * 3);
    }
    x.restore();
    x.globalAlpha = .85; x.strokeStyle = c.lash; x.lineWidth = 4.5; x.beginPath(); x.moveTo(outX, outY); x.bezierCurveTo(px + s * w * .62, py + bot * 1.18, px - s * w * .6, py + bot * 1.22, inX, inY); if (open > .08) x.stroke(); x.globalAlpha = 1;
    x.strokeStyle = c.lash; x.lineWidth = (c.lashW ?? 11) + 2; x.beginPath(); upper(); x.stroke();
    if (c.fem) { x.lineWidth = 8; x.beginPath(); x.moveTo(outX, outY); x.quadraticCurveTo(outX + s * 14, outY - 6, outX + s * 24, outY - 20 - 8 * uo); x.stroke(); x.lineWidth = 5; x.beginPath(); x.moveTo(px + s * w * .72, py + top * .72); x.quadraticCurveTo(px + s * w * .86, py + top * .85, px + s * w * .98, py + top * .95 - 6); x.stroke(); }
    x.globalAlpha = .55; x.lineWidth = 3.5; x.strokeStyle = c.line; x.beginPath(); x.moveTo(px - s * w * .7, py + bot * .72); x.quadraticCurveTo(px, py + bot * 1.24, px + s * w * .8, py + bot * .55); x.stroke();
    x.globalAlpha = .5 * clamp(1.2 - uo * .5); x.lineWidth = 4; x.beginPath(); x.moveTo(px - s * w * .8, py - h * .55 * uo - 12); x.quadraticCurveTo(px, py - h * lerp(.35, 1.0, uo) - 24, px + s * w * .95, py - h * .4 * uo - 14); x.stroke();
    if (joy > .2) { x.globalAlpha = .55 * joy; x.lineWidth = 4; x.beginPath(); x.moveTo(px - s * w * .55, py + h * .40); x.quadraticCurveTo(px + s * w * .1, py + h * .16, px + s * w * .72, py + h * .36); x.stroke(); } if (c.age || (e.squint > .3 && joy < .5)) { x.globalAlpha = c.age ? .45 : .3 * e.squint; x.lineWidth = 4; x.beginPath(); x.moveTo(px - s * w * .6, py + h * .98); x.quadraticCurveTo(px + s * 6, py + h * 1.28, px + s * w * .75, py + h * .9); x.stroke(); } x.globalAlpha = 1;
    // brow: [inner, middle, outer] height
    const [bi, bm, bo] = s > 0 ? e.browL : e.browR, by = (c.browEl ?? .385) + .10 * (big - 1), P = [[.13, by + bi], [.33, by + .07 + lerp(bi, bm, .75)], [.56, by + .055 + bm * .6 + bo * .5], [.72, by - .03 + bo]], th = c.browW ?? 13;
    x.fillStyle = c.brow; x.globalAlpha = c.brow3d ? 0 : 1; x.beginPath(); const Q = P.map(p => [X(s * p[0]), Y(p[1])]); x.moveTo(Q[0][0], Q[0][1] + th); x.bezierCurveTo(Q[1][0], Q[1][1] + th * .7, Q[2][0], Q[2][1] + th * .5, Q[3][0], Q[3][1]); x.bezierCurveTo(Q[2][0], Q[2][1] - th * 1.05, Q[1][0], Q[1][1] - th * 1.25, Q[0][0] - s * 4, Q[0][1] - th * .7); x.closePath(); x.fill(); x.globalAlpha = 1; if (c.bushy) { x.globalAlpha = .55; x.strokeStyle = c.line; x.lineWidth = 3; x.stroke(); x.globalAlpha = 1; }
    if (c.bushy) { x.strokeStyle = c.brow; x.lineWidth = 4; for (let i = 0; i < 9; i++) { const u = i / 8, a = lerp(Q[0][0], Q[3][0], u), b = (1 - u) ** 3 * Q[0][1] + 3 * u * (1 - u) ** 2 * Q[1][1] + 3 * u * u * (1 - u) * Q[2][1] + u ** 3 * Q[3][1]; x.beginPath(); x.moveTo(a, b); x.lineTo(a + s * 11, b - 15 + u * 8); x.stroke(); } }
  }
  if (c.bindi) { x.fillStyle = '#b3122a'; x.beginPath(); x.arc(X(0), Y(.335), 13, 0, TAU); x.fill(); }
  // mouth
  const my = Y(c.mouthEl ?? -.525), W = (c.mouthW ?? 78) * lerp(1, 1.26, e.wide) * lerp(1, .46, clamp(e.round)) * (1 + .16 * Math.max(0, sm)) * (1 - .12 * (e.press ?? 0)), op = e.open, H = op * lerp(94, 84, e.round) * (1 + .30 * Math.max(0, op - .55)), cor = -sm * (c.ex ? 42 : 33), mx = X(0) + (e.skew ?? 0) * 14;
  const topY = my - H * .22 - e.round * 3, botY = my + H * .82 + e.round * 3, press = e.press ?? 0;
  if (sm > .5) for (const s of [-1, 1]) { const q = clamp((sm - .5) * 1.6), a = mx + s * W * 1.10; x.globalAlpha = .55 * q; x.strokeStyle = c.line; x.lineWidth = 4.5; x.beginPath(); x.moveTo(a - s * 2, my + cor - 15); x.quadraticCurveTo(a + s * 11, my + cor + 1, a - s * 1, my + cor + 15); x.stroke(); x.globalAlpha = 1; } else if (sm < -.45) for (const s of [-1, 1]) { const q = clamp((-sm - .45) * 1.8), a = mx + s * W * 1.06; x.globalAlpha = .45 * q; x.strokeStyle = c.line; x.lineWidth = 4; x.beginPath(); x.moveTo(a, my + cor - 4); x.quadraticCurveTo(a + s * 9, my + cor + 8, a + s * 7, my + cor + 22); x.stroke(); x.globalAlpha = 1; }
  const lipU = () => { x.moveTo(mx - W, my + cor); x.bezierCurveTo(mx - W * .55, topY - 9 + cor * .2, mx - W * .2, topY - 12, mx, topY - 5); x.bezierCurveTo(mx + W * .2, topY - 12, mx + W * .55, topY - 9 + cor * .2, mx + W, my + cor); };
  if (op > .04) {
    const path = () => { x.beginPath(); x.moveTo(mx - W * .93, my + cor); x.bezierCurveTo(mx - W * .5, topY + cor * .3, mx + W * .5, topY + cor * .3, mx + W * .93, my + cor); x.bezierCurveTo(mx + W * .6, botY + cor * .1, mx - W * .6, botY + cor * .1, mx - W * .93, my + cor); x.closePath(); };
    x.save(); path(); x.fillStyle = '#3a0b14'; x.fill(); x.clip();
    x.fillStyle = '#c4485a'; x.beginPath(); x.ellipse(mx, botY + 8 - H * .16 * (e.tongue ?? 0) * 3, W * .62, H * .42 + 4, 0, 0, TAU); x.fill();
    x.fillStyle = '#f4ecdd'; x.beginPath(); x.ellipse(mx, topY + cor * .3 - 6, W * .80, 13 + H * .20 * (1 - e.round), 0, 0, TAU); x.fill(); if (e.teeth) { x.beginPath(); x.ellipse(mx, botY + 8, W * .6, 10 + 14 * e.teeth, 0, 0, TAU); x.fill(); } x.restore();
    x.strokeStyle = c.line; x.lineWidth = 5; path(); x.stroke();
  } else { x.strokeStyle = c.line; x.lineWidth = 6.5; x.beginPath(); x.moveTo(mx - W * .97, my + cor); x.bezierCurveTo(mx - W * .4, my + 5 + sm * 9, mx + W * .4, my + 5 + sm * 9, mx + W * .97, my + cor); x.stroke(); }
  if (c.lip) { x.fillStyle = c.lip; x.globalAlpha = .82; const t = (1 - press * .6); x.beginPath(); lipU(); x.bezierCurveTo(mx + W * .5, topY + 3 + cor * .3, mx - W * .5, topY + 3 + cor * .3, mx - W, my + cor); x.fill();
    x.beginPath(); x.moveTo(mx - W * .9, my + cor + 2); x.bezierCurveTo(mx - W * .5, botY + 2, mx + W * .5, botY + 2, mx + W * .9, my + cor + 2); x.bezierCurveTo(mx + W * .5, botY + 24 * t, mx - W * .5, botY + 24 * t, mx - W * .9, my + cor + 2); x.fill(); x.globalAlpha = .35; x.fillStyle = '#ffd9cf'; x.beginPath(); x.ellipse(mx - W * .1, botY + 9 * t, W * .28, 3.5, 0, 0, TAU); x.fill(); x.globalAlpha = 1; }
  else crease([[-.15, -.655 - op * .09], [0, -.69 - op * .10], [.15, -.655 - op * .09]], 4, .4);
  c.extra?.(x, X, Y, e);
  if (e.tear) for (const s of [-1, 1]) { const px = X(s * .44), py = Y(.085) + (c.eyeH ?? 76) * .66; x.globalAlpha = .85 * clamp(e.tear); x.fillStyle = '#dff1ff'; x.beginPath(); x.ellipse(px, py - 4, (c.eyeW ?? 80) * .52, 9, 0, 0, TAU); x.fill(); const L = clamp(e.tear - .3) * 120; if (L > 2) { x.beginPath(); x.moveTo(px + s * 20 - 8, py); x.lineTo(px + s * 26 - 9, py + L); x.arc(px + s * 26, py + L, 9, Math.PI, 0, true); x.lineTo(px + s * 20 + 8, py); x.fill(); x.strokeStyle = '#6f9fc4'; x.lineWidth = 2.5; x.stroke(); } x.globalAlpha = 1; }
  if (e.sweat) { const px = X(.86), py = Y(.50 - .25 * e.sweat); x.globalAlpha = .9; x.fillStyle = '#d6efff'; x.strokeStyle = '#5d8fb5'; x.lineWidth = 3; x.beginPath(); x.moveTo(px, py - 34); x.quadraticCurveTo(px + 20, py, px, py + 10); x.quadraticCurveTo(px - 20, py, px, py - 34); x.fill(); x.stroke(); x.globalAlpha = 1; }
}
export const neutral = () => ({ open: 0, wide: 0, round: 0, smile: 0, lidL: .82, lidR: .82, big: 1, squint: 0, anger: 0, gaze: [0, 0], pupil: 1, browL: [0, 0, 0], browR: [0, 0, 0], skew: 0, teeth: 0, tongue: 0, press: 0, blush: 0, joy: 0, sweat: 0 });

// ----- the person -----
export class Person {
  constructor(scene, c) {
    this.c = c; const G = this.g = new THREE.Group(); scene.add(G); const skin = this.skin = toon(c.skin, { skin: true });
    const T = (m, o) => new Tube(G, m, o), cloth = c.topMat, sl = c.sleeveMat ?? cloth;
    this.torso = T(cloth, { sub: 6, ns: 28 }); this.skirt = T(c.skirtMat ?? cloth, { sub: 6, ns: 64, cap: false, sq: .74 }); this.skirt.mat.side = THREE.DoubleSide; this.neck = T(skin, { sub: 4, ns: 18 }); this.collar = T(c.collarMat, { sub: 3, ns: 22 });
    this.arm = [0, 1].map(() => T(sl, { sub: 7, ns: 16 })); this.fore = [0, 1].map(() => T(skin, { sub: 5, ns: 14 })); this.cuff = [0, 1].map(() => T(c.cuffMat, { sub: 2, ns: 16 }));
    this.leg = [0, 1].map(() => T(c.legMat, { sub: 7, ns: 16 })); this.foot = [0, 1].map(() => T(c.shoeMat, { sub: 5, ns: 14 }));
    this.palm = [0, 1].map(() => T(skin, { sub: 3, ns: 14 })); this.fing = [0, 1].map(() => [0, 1, 2, 3, 4].map(() => T(skin, { sub: 2, ns: 9 })));
    const H = this.head = new THREE.Group(); G.add(H);
    this.ft = canvasTex(FW, FW, () => {}); this.ft.generateMipmaps = false; this.ft.minFilter = THREE.LinearFilter; this.hm = new HeadMesh(H, toon('#ffffff', { map: this.ft, eyes: true }), c);
    const hm = this.hairMat = toon('#ffffff', { map: hairTex(c.hair, c.hairHi, 4) }); this.hair = hairCap(H, hm, c);
    const eg = new THREE.SphereGeometry(1, 18, 14); this.ears = [-1, 1].map(s => { const m = new THREE.Mesh(eg, skin); m.scale.set(.012, .030, .020); m.position.set(s * RX * .985 * (c.wide ?? 1), -.004, -.012); m.rotation.set(-.15, s * .35, s * -.12); m.castShadow = true; H.add(m); return m; });
    for (const s of [-1, 1]) { const i = new THREE.Mesh(eg, toon(c.shade)); i.scale.set(.006, .017, .010); i.position.set(s * (RX * .985 * (c.wide ?? 1) + .0085), .001, -.008); i.rotation.set(-.15, s * .35, s * -.12); H.add(i); }
    this.HT = (m, pts, r, side, o) => { const t = new Tube(H, m, { sub: 5, ns: 9, ...o }); t.set(pts, r, side); return t; };
    c.dress?.(this, H, G);
  }
  surf(az, el, lift = 0) { const a = headPt(az, el, this.c), n = headPt(az, el, { ...this.c, nose: 0 }).normalize(); return a.addScaledVector(n, lift); }
  set(p) {
    const c = this.c, w = c.build ?? 1, { hip, chest, neck, headPos, yaw, left, fwd, face } = p, up = p.up;
    this.p = p; this.head.position.copy(headPos); this.head.quaternion.copy(p.headQ); this.hm.set(face.open * .95, clamp(face.smile, -1, 1.2), face.round); if (!p.still || !this.done) { paintFace(this.ft.ctx, c, face); this.ft.needsUpdate = true; this.done = 1; }
    const at = (a, b, u, o = 0, f = 0) => a.clone().lerp(b, u).addScaledVector(left, o).addScaledVector(fwd, f);
    const shL = at(chest, neck, .52), waist = at(hip, chest, .46, 0, .004), belly = c.belly ?? 0;
    this.torso.set([at(hip, chest, c.vest ? -.04 : .02, 0, c.round ? .02 : 0), at(hip, chest, .14, 0, c.round ? belly * .42 : 0), waist.addScaledVector(fwd, belly * .5), chest, shL, at(chest, neck, .80), neck],
      [[(c.vest ? .150 : .130) * w, (c.vest ? .118 : .098) + belly * (c.round ? 0 : .4)], [(c.vest ? .146 : .128) * w, .100 + belly * (c.round ? .30 : .7)], [(c.waist ?? .118) * w, .092 + belly], [.146 * w, .104 + (c.bust ?? 0)], [.150 * w, .088], [.092 * w, .068], [.054, .052]], left);
    const nd = headPos.clone().sub(neck).normalize(), hu = V(0, 1, 0).applyQuaternion(p.headQ);
    this.neck.set([neck.clone().addScaledVector(nd, -.05), neck.clone().lerp(headPos, .4), headPos.clone().addScaledVector(hu, -.075).addScaledVector(V(0, 0, 1).applyQuaternion(p.headQ), -.018)], [.052 * (c.neckW ?? 1), .045 * (c.neckW ?? 1), .052 * (c.neckW ?? 1)], left);
    this.collar.set([neck.clone().addScaledVector(nd, -.028), neck.clone().addScaledVector(nd, .014)], [[.080, .076], [.058, .056]], left);
    const sk = c.skirt ?? .3, legAt = (i, f) => { const h = hip.clone().addScaledVector(left, (i ? 1 : -1) * .066 * w); return h.lerp(p.knee[i], f); }, ringAt = (f, rx, rz) => { const q0 = legAt(0, f), q1 = legAt(1, f), d = q1.clone().sub(q0), m = q0.clone().lerp(q1, .5), dx = Math.abs(d.dot(left)) / 2, dz = d.addScaledVector(left, -d.dot(left)).length() / 2, tr = (c.slim ?? .086) * w; return [m, [Math.max(rx * w, dx + tr + .012), Math.max(rz, (dz + tr) * 1.06)]]; };
    const R1 = ringAt(sk * .5, c.hipW2 ?? .160, .122), R2 = ringAt(sk, c.flare ?? .165, c.flareZ ?? .125), tz = .096 + belly, top = c.vest ? [[at(hip, chest, .20), [.104 * w, .076]], [at(hip, chest, .03), [.112 * w, .086]]] : [[at(hip, chest, .40), [(c.waist ?? .118) * w + .004, tz]], [at(hip, chest, .08), [(c.hipW ?? .146) * w, .112 + belly * .5]]];
    if (c.pants) { const q = (u, f = 0) => at(hip, chest, u, 0, f), dn = d => hip.clone().addScaledVector(up, -d); this.pelvis ??= new Tube(this.g, c.legMat, { sub: 6, ns: 34 }); this.belt ??= new Tube(this.g, c.beltMat, { sub: 3, ns: 34, cap: false }); this.belt.mat.side = THREE.DoubleSide;
      const seat = legAt(0, .12).lerp(legAt(1, .12), .5); this.pelvis.set([q(.215), q(.12), dn(.02), dn(.075).lerp(seat, .35), dn(.125).lerp(seat, .5)], [[.129 * w, .099], [.139 * w, .108], [.149 * w, .112], [.138 * w, .100], [.085 * w, .070]], left);
      this.belt.set([q(.170), q(.245)], [[.1405 * w, .1075], [.1335 * w, .1030]], left); if (!this.buckle) { this.buckle = new THREE.Mesh(new THREE.BoxGeometry(.040, .028, .007), toon('#e0b64a')); this.g.add(this.buckle); } this.buckle.position.copy(q(.208, .108)); this.buckle.quaternion.setFromRotationMatrix(new THREE.Matrix4().makeBasis(left, up, left.clone().cross(up))); }
    if (belly && c.round) { const back = [.128, .122, .124, .126]; top[0][1][1] = .174; top[1][1][1] = .181; [[top[0], 0], [top[1], 1]].forEach(([r, k]) => r[0].addScaledVector(fwd, r[1][1] - back[k])); R1[1][1] = Math.max(R1[1][1], .180); R2[1][1] = Math.max(R2[1][1], .172); R1[0].addScaledVector(fwd, R1[1][1] - back[2]); R2[0].addScaledVector(fwd, Math.max(0, R2[1][1] - back[3] - .004)); } if (!c.pants) this.skirt.set([top[0][0], top[1][0], R1[0], R2[0]], [top[0][1], top[1][1], R1[1], R2[1]], left, [c.fold ?? .05, c.folds ?? 9, (p.lag ? (p.lag.x + p.lag.z) * 6 : 0)]);
    [-1, 1].forEach((s, i) => {
      const sh = shL.clone().addScaledVector(left, s * .142 * w).addScaledVector(up, (p.shrug?.[i] ?? 0) * .03), pole = left.clone().multiplyScalar(s * (p.elbow?.[i] ?? .75)).addScaledVector(fwd, -.7).addScaledVector(UP, -.55);
      const [el, wr] = ik(sh, p.wrist[i], .262, .238, pole); p.wrist[i].copy(wr); p.el = p.el || []; p.el[i] = el; const k = c.sleeve ?? .6, end = el.clone().lerp(wr, k);
      this.arm[i].set([sh.clone().addScaledVector(left, -s * .05).addScaledVector(up, .006), sh, sh.clone().lerp(el, .5), el, end], c.bare ? [[.040, .046], [.047, .049], [.041 * c.bare, .042 * c.bare], [.034 * c.bare, .035 * c.bare], [.0305 * c.bare, .0305 * c.bare]] : [[.044, .050], [.052, .054], [.043, .044], [.038, .038], [.036, .036]], fwd); if (c.bare && this.cuff[i].mesh) this.cuff[i].mesh.visible = false;
      const fd = wr.clone().sub(el).normalize(); this.cuff[i].set([end.clone().addScaledVector(fd, -.018), end.clone().addScaledVector(fd, .008)], [.0385, .0385], fwd);
      this.fore[i].set([el.clone().lerp(wr, k - .2), end.clone().lerp(wr, .4), wr], c.bare ? [.031 * c.bare, .0285 * c.bare, .0215] : [.030, .0275, .0215], fwd);
      this.hand(i, s, wr, p.dir[i].clone().normalize(), p.palm[i], p.curl[i], p.spread?.[i] ?? .15);
      const hp = hip.clone().addScaledVector(left, s * .066 * w).addScaledVector(up, -.03), kn = p.knee[i], an = p.ankle[i], cl = V().crossVectors(p.toe[i], UP);
      this.leg[i].set([hp, hp.clone().lerp(kn, .5), kn, kn.clone().lerp(an, .5), an.clone().addScaledVector(UP, .012)], [[.072 * w, .070 * w], [.068 * w, .070 * w], [.051 * w, .054 * w], [.049 * w, .053 * w], [c.hemR ?? .041, (c.hemR ?? .041) * 1.05]], left);
      const f = p.toe[i], fa = p.footPitch?.[i] ?? 0, dn = V(0, -Math.cos(fa), 0).addScaledVector(f, -Math.sin(fa)), fo = f.clone().multiplyScalar(Math.cos(fa)).addScaledVector(UP, -Math.sin(fa)), P = (a, b) => an.clone().addScaledVector(fo, a).addScaledVector(dn, b);
      this.foot[i].set([P(-.045, .032), P(.02, .034), P(.09, .047), P(.145, .052)], [[.036, .034], [.042, .036], [.045, .024], [.030, .016]], cl);
    });
    c.wear?.(this, p);
  }
  hand(i, s, wr, d, palm, curl, spread) {
    const pn = palm.clone().addScaledVector(d, -palm.dot(d)).normalize(), th = V().crossVectors(d, pn).multiplyScalar(-s), z = this.c.hand ?? 1.08, C = Array.isArray(curl) ? curl : [curl, curl, curl, curl, curl], P = (a, b, k = 0) => wr.clone().addScaledVector(d, a * z).addScaledVector(th, b * z).addScaledVector(pn, k * z);
    this.palm[i].set([P(-.012, 0), P(.022, .001), P(.050, 0), P(.076, -.001)], [[.0215, .0185], [.031 * z, .0165], [.036 * z, .0150], [.033 * z, .0115]], th);
    [.062, .071, .066, .051].forEach((ln, f) => {
      const o = (1.5 - f) * .0172, a = C[f + 1], r = .0092 - (f === 3 ? .0012 : 0), dir = (k, sp) => d.clone().multiplyScalar(Math.cos(k)).addScaledVector(pn, Math.sin(k)).addScaledVector(th, sp * (1.5 - f)), b = P(.074 - (f === 3 ? .006 : 0) - (f === 0 ? .002 : 0), o);
      const p1 = b.clone().addScaledVector(dir(a * .75, spread * .5), ln * .45 * z), p2 = p1.clone().addScaledVector(dir(a * 1.7, spread * .3), ln * .32 * z), p3 = p2.clone().addScaledVector(dir(a * 2.35, 0), ln * .25 * z);
      this.fing[i][f + 1].set([b.clone().addScaledVector(d, -.014), b, p1, p2, p3], [r, r * z, r * .97 * z, r * .88 * z, r * .72 * z], th);
    });
    const tc = C[0], b = P(.020, .026, .004), t1 = d.clone().multiplyScalar(.62).addScaledVector(th, .78 - tc * .35).addScaledVector(pn, .18 + tc * .6).normalize(), t2 = d.clone().multiplyScalar(.86).addScaledVector(th, .34 - tc * .5).addScaledVector(pn, .15 + tc * .75).normalize(), m = b.clone().addScaledVector(t1, .036 * z);
    this.fing[i][0].set([P(.012, .012, .002), b, m, m.clone().addScaledVector(t2, .030 * z)], [.0135, .0128 * z, .0102 * z, .0076 * z], pn);
  }
}

// ----- planned footsteps: feet are nailed to the floor between steps -----
export class Walk {
  constructor(pts, t0, t1, { stride = .55, gap = .07, lift = .07, endYaw = null, startYaw = null, turn = null, steps = 0, first = 0, uf = null } = {}) { this.uf = uf;
    const P = []; for (let i = 0; i < pts.length - 1; i++) { const a = pts[Math.max(0, i - 1)], b = pts[i], c = pts[i + 1], d = pts[Math.min(pts.length - 1, i + 2)]; for (let j = 0; j < 16; j++) { const t = j / 16, f = k => .5 * (2 * b[k] + (c[k] - a[k]) * t + (2 * a[k] - 5 * b[k] + 4 * c[k] - d[k]) * t * t + (3 * b[k] - a[k] - 3 * c[k] + d[k]) * t * t * t); P.push(V(f(0), 0, f(1))); } } P.push(V(pts.at(-1)[0], 0, pts.at(-1)[1]));
    this.P = P; this.D = [0]; for (let i = 1; i < P.length; i++) this.D.push(this.D[i - 1] + P[i].distanceTo(P[i - 1])); this.len = this.D.at(-1); Object.assign(this, { t0, t1, gap, lift, endYaw, startYaw, turn });
    const n = this.n = steps || Math.max(1, Math.round(this.len / stride)); this.dt = (t1 - t0) / (n + 1); this.first = first; const half = this.len / n / 2 / this.len; const st = [this.spot(0, 0), this.spot(0, 1)]; this.start = [...st]; this.steps = [[], []];
    for (let k = 0; k <= n; k++) { const i = (k + first) % 2, a = t0 + k * this.dt + this.dt * .14, b = a + this.dt * .80, to = this.spot(k >= n - 1 ? 1 : Math.min(1, this.u(b) + half * .95), i); this.steps[i].push([a, b, st[i], to]); st[i] = to; }
    this.contacts = Array.from({ length: n + 1 }, (_, k) => t0 + k * this.dt + this.dt * .94);
  }
  at(u) { const s = clamp(u) * this.len; let i = 1; while (i < this.D.length - 1 && this.D[i] < s) i++; return this.P[i - 1].clone().lerp(this.P[i], clamp((s - this.D[i - 1]) / Math.max(1e-6, this.D[i] - this.D[i - 1]))); }
  yaw(u) { if (this.turn != null) return this.startYaw + this.turn * smooth(clamp(u)); if (!this.Y) { const N = 60, r = []; for (let i = 0; i <= N; i++) { const k = i / N, d = this.at(Math.min(1, k + .06)).sub(this.at(Math.max(0, k - .06))); let y = Math.atan2(d.x, d.z); if (i) y = r[i - 1] + ((y - r[i - 1] + Math.PI * 5) % TAU) - Math.PI; r.push(y); } // heading along the path without flips, corners rounded
      this.Y = r.map((_, i) => { let a = 0, w = 0; for (let j = -7; j <= 7; j++) { const g = Math.exp(-j * j / 18); a += r[Math.min(N, Math.max(0, i + j))] * g; w += g; } return a / w; }); const wr = a => ((a + Math.PI * 5) % TAU + TAU) % TAU - Math.PI; this.e1 = this.endYaw == null ? 0 : wr(this.endYaw - this.Y[N]); this.e0 = this.startYaw == null ? 0 : wr(this.startYaw - this.Y[0]); this.k0 = Math.min(.8, Math.max(.36, Math.abs(this.e0) * .28 / Math.max(.1, this.len))); this.k1 = Math.min(.8, Math.max(.36, Math.abs(this.e1) * .28 / Math.max(.1, this.len))); }
    const x = clamp(u) * 60, i = Math.min(59, Math.floor(x)); return lerp(this.Y[i], this.Y[i + 1], x - i) + this.e1 * smooth((u - 1 + this.k1) / this.k1) + this.e0 * (1 - smooth(u / this.k0)); }
  spot(u, i) { const y = this.yaw(u); return [this.at(u).addScaledVector(yawLeft(y), (i ? 1 : -1) * this.gap), y]; }
  u(t) { if (this.uf) return clamp(this.uf(t)); const x = clamp((t - this.t0) / (this.t1 - this.t0)); return .6 * x + .4 * smooth(x); }
  /** pitch > 0 = heel up, pivot on the ball; pitch < 0 = toe up, pivot on the heel */
  feet(t) { const D = this.dt; return [0, 1].map(i => { let [pos, yaw] = this.start[i], h = 0, pitch = 0, mv = 0; const S = this.steps[i]; for (let j = 0; j < S.length; j++) { const [a, b, p, q] = S[j], far = p[0].distanceTo(q[0]) > .16 ? 1 : p[0].distanceTo(q[0]) / .16;
    if (t < a) { pitch = Math.max(pitch, .56 * far * smooth((t - (a - D * .42)) / (D * .42))); break; }                       // heel peels off, toe stays planted
    if (t < b) { const x = (t - a) / (b - a), e = x * x * (3 - 2 * x) * .55 + x * .45, dy = ((q[1] - p[1] + Math.PI * 3) % TAU) - Math.PI; pos = p[0].clone().lerp(q[0], e); yaw = p[1] + dy * e; h = this.lift * far * Math.pow(Math.sin(Math.PI * x), 1.1); pitch = far * (x < .55 ? lerp(.56, -.04, smooth(x / .55)) : lerp(-.04, -.30, smooth((x - .55) / .45))); mv = 1; break; }
    pos = q[0]; yaw = q[1]; pitch = -.30 * far * (1 - smooth((t - b) / (D * .20))); }                                        // heel lands first, then the sole
    return { pos, yaw, h, pitch, mv }; }); }
}
export function footPose(F) { const c = Math.cos(F.pitch), s = Math.sin(F.pitch), px = F.pitch > 0 ? .100 : -.045, x = -px, y = .072; return { fwd: px + x * c + y * s, up: y * c - x * s + F.h }; }
/** mouth from aligned speech sounds; loudness opens the jaw */
export function speech(line, t) {
  if (line.track) { const u = (t - line.t0 + .035) * 100, n = line.track[0].length; if (u < 0 || u > n - 1) return null; const i = Math.floor(u), f = u - i, g = j => line.track[j][i] + ((line.track[j][i + 1] ?? 0) - line.track[j][i]) * f; let es = 0, ew = 0; for (let k = -12; k <= 12; k++) { const q = Math.exp(-k * k / 50); es += (line.env[i + k] ?? 0) * q; ew += q; } return { open: g(0), wide: g(1), round: g(2), teeth: g(3), press: g(4), tongue: g(5), env: es / ew * .8 }; }
  const x = t - line.t0; if (x < -.06 || x > line.dur + .08) return null; const e = line.env[clamp(Math.floor(x * 100), 0, line.env.length - 1)], sh = n => { n = n.replace(/[',%=~:]/g, ''); const c = n[0];
    if (n[0] === '_' || !n) return [0, 0, 0, 0, 0]; if ('pbm'.includes(c)) return [0, .1, 0, 0, 1]; if ('vfw'.includes(c)) return [.12, .25, .05, .6, .3]; if ('uUoO'.includes(c)) return [.42, 0, 1, 0, 0]; if ('aAV'.includes(c)) return [1, .3, 0, 0, 0]; if ('iI'.includes(c) || n === 'j') return [.30, 1, 0, .5, 0]; if ('eE'.includes(c)) return [.55, .8, 0, .2, 0]; if ('@;'.includes(c)) return [.45, .3, 0, 0, 0]; if ('sSzJc'.includes(c)) return [.16, .6, 0, 1, 0]; return [.24, .35, 0, .25, 0]; };
  const a = [0, 0, 0, 0, 0]; for (const [o, w] of [[-.045, .15], [-.015, .3], [.015, .3], [.045, .25]]) { let s = [0, 0, 0, 0, 0]; const q = x + o + .02; for (let i = 0; i < line.ph.length; i++) if (line.ph[i][0] <= q && (i === line.ph.length - 1 || line.ph[i + 1][0] > q)) { s = sh(line.ph[i][1]); } a.forEach((_, k) => a[k] += s[k] * w); }
  let lips = 0, tip = 0; for (let i = 0; i < line.ph.length; i++) { const n = line.ph[i][1].replace(/[',%=~:]/g, '')[0], s0 = line.ph[i][0], s1 = line.ph[i + 1]?.[0] ?? line.dur; // consonants that must be seen: lips really meet, tongue really lifts
    if ('pbm'.includes(n) && n) { const m = Math.max(s1, s0 + .065); lips = Math.max(lips, smooth((x + .055 - s0) / .045) * (1 - smooth((x - m + .02) / .05))); } if ('ltdnr'.includes(n) && n) tip = Math.max(tip, smooth((x + .04 - s0) / .04) * (1 - smooth((x - s1) / .05))); }
  let es = 0, ew = 0; for (let k = -12; k <= 12; k++) { const q = Math.exp(-k * k / 50); es += (line.env[Math.floor(x * 100) + k] ?? 0) * q; ew += q; } es /= ew; // body accents use smoothed loudness
  const g = clamp((e - .02) / .13); if (1) return { open: a[0] * (.62 + .55 * clamp(e * 1.2)) * g * (1 - lips), wide: a[1] * g, round: a[2] * g * (1 - lips * .5), teeth: a[3] * g * .8, press: Math.max(a[4] * .4, lips), tongue: tip * g, env: es }; return { open: a[0] * (.5 + .55 * clamp(e * 1.25)) * g, wide: a[1] * g, round: a[2] * g, teeth: a[3] * g * .8, press: a[4], env: e };
}
export function blink(t, times) { let b = 0; for (const x of times) { const d = t - x; if (d > -.07 && d < 0) b = Math.max(b, 1 + d / .07); else if (d >= 0 && d < .13) b = Math.max(b, 1 - d / .13); } return smooth(b); }

/** several walks one after another; behaves like a single Walk */
export class Path {
  constructor(list) { this.L = list; this.c = 0; this.contacts = list.flatMap(w => w.contacts); }
  k(t) { let i = 0; while (i < this.L.length - 1 && t > (this.L[i].t1 + this.L[i + 1].t0) / 2) i++; return i; }
  u(t) { this.c = this.k(t); return this.c * 2 + this.L[this.c].u(t); }
  at(x) { const i = Math.min(this.L.length - 1, Math.floor(x / 2)); return this.L[i].at(x - 2 * i); }
  yaw(x) { const i = Math.min(this.L.length - 1, Math.floor(x / 2)); return this.L[i].yaw(x - 2 * i); }
  feet(t) { return this.L[this.k(t)].feet(t); }
  get t0() { return this.L[this.c].t0; } get t1() { return this.L[this.c].t1; } get dt() { return this.L[this.c].dt; } get first() { return this.L[this.c].first; }
}
