// The acting vocabulary. A performance is a list of beats: [time, 'name', strength, [eyeX, eyeY], seconds]
// Brows move first, then lids and eyes, then mouth, then head and shoulders: overlapping action, never one frozen mask.
import { clamp, lerp, drift } from './engine.js';
const N = { lid: .84, brow: [0, 0, 0], side: 0, smile: 0, big: 1, squint: 0, anger: 0, pupil: 1, skew: 0, press: 0, open: 0, round: 0, wide: 0, teeth: 0, blush: 0, gaze: [0, 0], joy: 0, sweat: 0, nod: 0, tilt: 0, turn: 0, shrug: 0, lean: 0 };
export const LOOK = {
  neutral: {},
  cold: { lid: .50, brow: [.13, -.02, -.08], smile: -.30, press: .9, shrug: 1, nod: .06 },
  worried: { lid: .98, brow: [.27, .04, -.14], smile: -.58, tilt: .06, big: 1.07, press: .2 },
  plead: { lid: 1.06, brow: [.33, .09, -.12], big: 1.18, smile: -.30, tilt: .15, nod: -.05, lean: .03 },
  sad: { lid: .56, brow: [.30, .0, -.15], smile: -.70, nod: .14, press: .3 },
  curious: { lid: 1.08, brow: [.12, .24, .12], side: 1.25, big: 1.08, tilt: .16, smile: .12 },
  warm: { lid: .60, brow: [.13, .17, .05], smile: 1.0, squint: .7, joy: .40, blush: .7, wide: .3, tilt: .06 },
  laugh: { lid: .30, brow: [.20, .25, .10], smile: 1.25, open: .50, teeth: .8, wide: .6, squint: 1, joy: 1, blush: 1, nod: -.10 },
  shy: { lid: .55, brow: [.20, .06, -.06], smile: .55, gaze: [-.55, -.65], tilt: .13, blush: 1, nod: .13, shrug: .4 },
  refuse: { lid: .68, brow: [.22, -.03, -.11], smile: -.30, press: .7, tilt: -.07, lean: -.04, skew: -.6 },
  insist: { lid: 1.04, brow: [-.06, .25, .17], side: -1.2, smile: .34, nod: .06, big: 1.07 },
  scold: { lid: .84, brow: [-.25, .03, .16], smile: -.34, anger: .9, squint: .3, nod: .09, lean: .03 },
  proud: { lid: .50, brow: [.05, .22, .12], side: .5, smile: .88, nod: -.12, squint: .4, joy: .15 },
  surprise: { lid: 1.20, big: 1.24, brow: [.29, .34, .20], open: .66, round: .62, nod: -.09, lean: -.02 },
  think: { lid: .96, brow: [.0, .22, .07], side: 1.3, skew: 1.2, press: .6, gaze: [.65, .80], tilt: -.10, turn: .07 },
  suspicious: { lid: .42, squint: 1, brow: [-.23, .02, .14], side: 1.4, smile: -.45, tilt: .12, nod: .07, anger: .7, skew: .7 },
  realize: { lid: 1.13, big: 1.14, brow: [.15, .25, .12], open: .30, round: .45, nod: -.05 },
  shock: { lid: 1.24, big: 1.28, pupil: .50, brow: [.33, .37, .21], open: 1.1, round: .22, nod: -.12, shrug: .9, lean: -.07 },
  fear: { lid: 1.18, big: 1.25, pupil: .50, brow: [.36, .10, -.12], open: .30, wide: .9, teeth: .8, smile: -.80, sweat: .8, shrug: 1.5, lean: -.05 },
  angry: { lid: .74, brow: [-.30, -.04, .18], squint: .6, anger: 1.2, smile: -.75, press: .9, nod: .10 },
  caught: { lid: 1.12, big: 1.14, brow: [.26, .24, .04], open: .16, wide: .5, teeth: .5, smile: .05, gaze: [.85, .05], sweat: .7, shrug: 1 },
  guilty: { lid: .38, brow: [.31, .0, -.16], smile: -.62, gaze: [.25, -.85], nod: .20, shrug: .6, press: .3 },
  gulp: { lid: .62, brow: [.24, .06, -.08], smile: -.30, press: 1, nod: -.06, sweat: .5, shrug: .9 },
  fake: { lid: .80, brow: [.30, .12, -.08], smile: 1.05, skew: 1, wide: .8, teeth: 1, open: .18, joy: .2, sweat: .5, tilt: .08 },
  smell: { lid: .10, brow: [.16, .19, .05], smile: .75, nod: .16, joy: .7, blush: .6, lean: .04 },
  relief: { lid: .36, brow: [.22, .11, -.02], smile: .60, open: .16, round: .3, joy: .3, nod: .07, shrug: -.3 },
};
const back = x => { x = clamp(x); const c = .45, y = x - 1; return 1 + (c + 1) * y * y * y + c * y * y; };   // arrives, passes slightly, settles
const LAG = { brow: -.05, side: -.05, lid: 0, big: 0, gaze: -.07, squint: .02, pupil: .03, anger: 0, smile: .06, open: .05, round: .05, wide: .06, teeth: .06, press: .05, skew: .07, blush: .20, nod: .10, tilt: .12, turn: .08, shrug: .10, lean: .12 };
export function perform(t, beats, seed = 0) {
  const out = {}; for (const p in N) { const lag = LAG[p] ?? 0; let v = N[p];
    for (const [t0, name, k = 1, gz = null, dur = .46] of beats) { const x = (t - t0 - lag) / (p === 'gaze' ? Math.min(dur, .17) : p === 'blush' ? .8 : dur * (lag > .09 ? 1.5 : 1)); if (x <= 0) break;
      let g = LOOK[name][p] ?? N[p]; if (p === 'gaze' && gz) g = gz; else if (Array.isArray(g)) g = g.map((q, i) => N[p][i] + (q - N[p][i]) * k); else g = N[p] + (g - N[p]) * k;
      const e = p === 'gaze' || p === 'blush' ? clamp(x) * clamp(x) * (3 - 2 * clamp(x)) : back(x); v = Array.isArray(v) ? v.map((q, i) => lerp(q, g[i], e)) : lerp(v, g, e); }
    out[p] = v; }
  const d = (s, a) => drift(t * 1.4 + s, seed + s) * a;      // a held expression still breathes
  out.brow = [out.brow[0] + d(1, .003), out.brow[1] + d(2, .004), out.brow[2]]; out.lid += d(4, .010); out.smile += d(5, .015); return out;
}
/** every beat change that moves the eyes far gets a blink, as people do */
export const autoBlinks = (beats, extra = []) => { const b = [...extra]; let g = [0, 0], last = -9; for (const [t, n, , gz] of beats) { const q = gz ?? LOOK[n].gaze ?? [0, 0]; if (Math.hypot(q[0] - g[0], q[1] - g[1]) > .55 && t - last > .7 && !['shock', 'surprise', 'fear'].includes(n)) { b.push(t + .02); last = t; } g = q; } const wide = beats.filter(q => ['shock', 'surprise', 'fear', 'realize'].includes(q[1])).map(q => q[0]); return b.filter(x => !wide.some(w => x > w - .22 && x < w + .95)).sort((a, c) => a - c); };
