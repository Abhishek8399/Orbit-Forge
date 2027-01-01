import { THREE, V, toon, canvasTex, wash, rng, lerp } from './engine.js';
export const S = new THREE.Scene(), PI = Math.PI;
export const mesh = (g, m, x = 0, y = 0, z = 0, sh = true, par = S) => { const o = new THREE.Mesh(g, m); o.position.set(x, y, z); o.castShadow = sh; o.receiveShadow = true; par.add(o); return o; };
export const box = (w, h, d, m, x, y, z, par) => mesh(new THREE.BoxGeometry(w, h, d), m, x, y, z, true, par), cyl = (a, b, h, m, x, y, z, n = 24, par) => mesh(new THREE.CylinderGeometry(a, b, h, n), m, x, y, z, true, par);
export const wood = (base, seed) => toon('#fff', { map: canvasTex(512, 512, (x, w, h) => { wash(x, w, h, base, seed, .06, 40); const r = rng(seed + 1); x.strokeStyle = '#1b0b06'; for (let i = 0; i < 40; i++) { x.globalAlpha = .08 + r() * .2; x.lineWidth = .8 + r() * 2.4; const a = r() * w; x.beginPath(); x.moveTo(a, 0); x.bezierCurveTo(a + r() * 18 - 9, h * .3, a + r() * 18 - 9, h * .6, a, h); x.stroke(); } x.globalAlpha = 1; }) });
export const W1 = wood('#8a4b28', 3), W2 = wood('#5a3020', 5), W3 = wood('#a5602f', 8), brass = toon('#d8a63c'), steel = toon('#aeb8c2'), dark = toon('#231613');
