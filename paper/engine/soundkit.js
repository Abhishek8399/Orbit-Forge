// Sound desk in plain code: noises, tones, filters, room echo, ducking and final loudness. No other program needed.
export const R = 48000;
export const rnd = seed => { let a = seed >>> 0; return () => { a = a + 0x6D2B79F5 | 0; let t = Math.imul(a ^ a >>> 15, 1 | a); t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t; return ((t ^ t >>> 14) >>> 0) / 4294967296; }; };
export const make = (d, f) => { const n = Math.floor(d * R), o = new Float32Array(n); for (let i = 0; i < n; i++) o[i] = f(i / R, i); return o; };
export const peak = x => { let m = 1e-9; for (const v of x) { const a = Math.abs(v); if (a > m) m = a; } return m; };
export const norm = x => { const p = peak(x); return x.map(v => v / p); };
export const interp = (t, X, Y) => { if (t <= X[0]) return Y[0]; for (let i = 1; i < X.length; i++) if (t <= X[i]) return Y[i - 1] + (Y[i] - Y[i - 1]) * (t - X[i - 1]) / (X[i] - X[i - 1]); return Y.at(-1); };
function biquad(x, b0, b1, b2, a1, a2) { const o = new Float32Array(x.length); let x1 = 0, x2 = 0, y1 = 0, y2 = 0; for (let i = 0; i < x.length; i++) { const v = x[i], y = b0 * v + b1 * x1 + b2 * x2 - a1 * y1 - a2 * y2; x2 = x1; x1 = v; y2 = y1; y1 = y; o[i] = y; } return o; }
const rbj = f => { const w = 2 * Math.PI * Math.min(f, R * .49) / R; return [Math.cos(w), Math.sin(w) / Math.SQRT2]; };
export const lp = (x, f) => { const [c, a] = rbj(f), n = 1 + a; return biquad(x, (1 - c) / 2 / n, (1 - c) / n, (1 - c) / 2 / n, -2 * c / n, (1 - a) / n); };
export const hp = (x, f) => { const [c, a] = rbj(f), n = 1 + a; return biquad(x, (1 + c) / 2 / n, -(1 + c) / n, (1 + c) / 2 / n, -2 * c / n, (1 - a) / n); };
export const bp = (x, lo, hi) => lp(hp(x, lo), hi);
export const saw = (p, w = 1) => { const u = p / (2 * Math.PI) % 1; return w >= 1 ? 2 * u - 1 : u < w ? 2 * u / w - 1 : 1 - 2 * (u - w) / (1 - w); };
export const sq = (p, w = .5) => p / (2 * Math.PI) % 1 < w ? 1 : -1;
/** sweep: number, list of values over the sound, or function of time. Returns a running phase reader */
export const phase = f => { let ph = 0; return t => { ph += 2 * Math.PI * f(t) / R; return ph; }; };
export class Desk {
  constructor(dur, seed = 5) { this.D = dur; this.N = Math.floor(dur * R); this.q = rnd(seed); this.fx = this.bus(); this.vo = this.bus(); this.mu = this.bus(); }
  bus() { return [new Float32Array(this.N), new Float32Array(this.N)]; }
  g() { return Math.sqrt(-2 * Math.log(1 - this.q())) * Math.cos(2 * Math.PI * this.q()); }
  uni(a, b) { return a + (b - a) * this.q(); }
  white(d) { return make(d, () => this.g()); }
  add(x, t, k = 1, pan = 0, b = this.fx) { let i = Math.trunc(t * R), s = 0; if (i < 0) { s = -i; i = 0; } const l = k * Math.sqrt(.5 * (1 - pan)) * 1.41, r = k * Math.sqrt(.5 * (1 + pan)) * 1.41, n = Math.min(x.length - s, this.N - i); for (let j = 0; j < n; j++) { b[0][i + j] += x[s + j] * l; b[1][i + j] += x[s + j] * r; } }
  noise(d, lo, hi, dec, att = .002) { const x = bp(this.white(d), lo, hi), a = Math.max(2, Math.floor(att * R)); for (let i = 0; i < x.length; i++) x[i] *= Math.exp(-i / R / dec) * Math.min(1, i / (a - 1)); return norm(x); }
  tone(f, d, dec) { const F = typeof f === 'number' ? () => f : t => interp(t, f.map((_, i) => d * i / (f.length - 1)), f), p = phase(F); return make(d, t => Math.sin(p(t)) * Math.exp(-t / dec)); }
  // instruments
  pluck(f, t, k, pan = 0, d = .35) { this.add(make(d * 3, x => { let y = 0; for (let h = 1; h < 7; h++) y += Math.sin(2 * Math.PI * f * h * x) * Math.exp(-x * (5 + 3 * h) / d / 2.2) / h ** 1.15; return y * Math.min(1, x / .002); }), t, k, pan, this.mu); }
  tuba(f, t, d, k) { this.add(make(d, x => { let y = 0; for (let h = 1; h < 5; h++) y += Math.sin(2 * Math.PI * f * h * x) / h ** 1.5; return y * Math.min(1, x / .015) * Math.exp(-x / (d * .5)) * Math.min(1, (d - x) / .03); }), t, k, 0, this.mu); }
  drum(t, kind, k) { const m = this.mu; if (kind === 'd') this.add(this.tone([150, 78], .28, .07), t, k, -.1, m); else if (kind === 'n') { this.add(this.tone(390, .12, .028), t, k * .5, .15, m); this.add(this.noise(.05, 1500, 6000, .008), t, k * .25, .15, m); } else this.add(this.noise(.05, 2500, 8000, .012), t, k * .22, .25, m); }
  harmonium(fs, a, b, k) { const d = b - a; if (d <= 0) return; const x = bp(make(d, t => fs.reduce((y, f, i) => y + saw(2 * Math.PI * f * t + i, .5) + .5 * saw(2 * Math.PI * f * 2.003 * t, .5), 0)), 200, 2600); for (let i = 0; i < x.length; i++) { const t = i / R; x[i] *= Math.min(1, t / .05) * Math.min(1, (d - t) / .08) * (1 + .12 * Math.sin(2 * Math.PI * 5.5 * t)); } this.add(norm(x), a, k, .1, this.mu); }
  room(b = this.vo, taps = [[38, .10], [61, .075], [97, .055], [143, .035], [210, .02]], tail = .0035) { for (const c of b) { const dry = c.slice(); for (const [ms, a] of taps) { const d = Math.floor(ms * R / 1000); for (let i = d; i < c.length; i++) c[i] += dry[i - d] * a; } // diffuse tail: four short feedback delays
      const sum = new Float32Array(c.length); for (const ms of [29.7, 37.1, 41.1, 43.7]) { const d = Math.floor(ms * R / 1000), y = new Float32Array(c.length), fb = Math.exp(-ms / 1000 / .11); for (let i = d; i < c.length; i++) { y[i] = dry[i - d] + fb * y[i - d]; sum[i] += y[i]; } } const k = tail * 12; for (let i = 0; i < c.length; i++) c[i] += sum[i] * k; } }
  /** puts the three buses together: music and noises step back while somebody speaks */
  master({ vo = 1, fx = .95, mu = .80, lufs = -13.5, duck = .55 } = {}) {
    const N = this.N, e = new Float32Array(N), n = Math.floor(.12 * R); let s = 0; const [vl, vr] = this.vo; for (let i = 0; i < N; i++) { s += vl[i] ** 2 + vr[i] ** 2; if (i >= n) s -= vl[i - n] ** 2 + vr[i - n] ** 2; e[i] = 1 - duck * Math.min(1, Math.sqrt(Math.max(0, s) / n) / .06); }
    const a = 1 - Math.exp(-2 * Math.PI * 3 / R); let y = e[0]; for (let i = 0; i < N; i++) e[i] = y += (e[i] - y) * a; y = e[N - 1]; for (let i = N - 1; i >= 0; i--) e[i] = y += (e[i] - y) * a;
    const o = this.bus(); for (let c = 0; c < 2; c++) for (let i = 0; i < N; i++) { const t = i / R, f = Math.min(1, t / .15, (this.D - t) / .5); o[c][i] = (this.vo[c][i] * vo + this.fx[c][i] * fx * (.75 + .25 * e[i]) + this.mu[c][i] * mu * e[i]) * Math.max(0, f); }
    // what a listener gets: how far the voice stands above everything else, and how alive the quiet moments are
    { const H = R / 10 | 0, V = [], B = [], Q = []; for (let i = 0; i + H < N; i += H) { let v = 0, f = 0, m = 0; for (let j = i; j < i + H; j += 2) { v += (this.vo[0][j] * vo) ** 2; f += (this.fx[0][j] * fx * (.75 + .25 * e[j])) ** 2; m += (this.mu[0][j] * mu * e[j]) ** 2; } const k = 2 / H; if (v * k > 4e-4) { V.push(v * k); B.push((f + m) * k); } else Q.push((f + m) * k); } const db = a => a.length ? +(10 * Math.log10(a.reduce((x, y) => x + y, 0) / a.length + 1e-9)).toFixed(1) : null; globalThis.MIXED = { voice: db(V), underVoice: db(B), voiceAbove: +((db(V) ?? 0) - (db(B) ?? 0)).toFixed(1), quietMoments: db(Q), deadSeconds: +(Q.filter(q => q < 1e-7).length / 10).toFixed(1) }; }
    return loud(o, lufs); }
}
/** integrated loudness (ITU BS.1770), then gain and a look-ahead limiter at -1.2 dB */
export function lufs(ch) { const K = ch.map(x => biquad(biquad(x, 1.53512485958697, -2.69169618940638, 1.19839281085285, -1.69065929318241, .73248077421585), 1, -2, 1, -1.99004745483398, .99007225036621)), B = [], h = R / 10; for (let i = 0; i + 4 * h <= ch[0].length; i += h) { let s = 0; for (const x of K) for (let j = i; j < i + 4 * h; j++) s += x[j] ** 2; B.push(s / (4 * h)); } const L = m => -.691 + 10 * Math.log10(m + 1e-12), mean = a => a.reduce((x, y) => x + y, 0) / Math.max(1, a.length), g = B.filter(b => L(b) > -70), th = L(mean(g)) - 10; return L(mean(g.filter(b => L(b) > th))); }
export function loud(ch, target) { for (let pass = 0; pass < 2; pass++) { const k = 10 ** ((target - lufs(ch)) / 20), N = ch[0].length, W = 240, top = 10 ** (-1.2 / 20), g = new Float32Array(N + W).fill(1); for (let i = 0; i < N; i++) { const m = Math.max(Math.abs(ch[0][i]), Math.abs(ch[1][i])) * k; g[i] = m > top ? top / m : 1; } // earliest future minimum, then smooth recovery
    for (let i = N - 1; i >= 0; i--) g[i] = Math.min(g[i], g[i + 1] + 1 / W); let y = 1; for (let i = 0; i < N; i++) { y = g[i] < y ? g[i] : y + (g[i] - y) * .0004; for (const c of ch) c[i] = Math.max(-top, Math.min(top, c[i] * k * y)); } } return ch; }
export function wav(ch) { const n = ch[0].length, b = new ArrayBuffer(44 + n * 4), v = new DataView(b), s = (o, t) => [...t].forEach((c, i) => v.setUint8(o + i, c.charCodeAt(0))); s(0, 'RIFF'); v.setUint32(4, 36 + n * 4, true); s(8, 'WAVEfmt '); v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 2, true); v.setUint32(24, R, true); v.setUint32(28, R * 4, true); v.setUint16(32, 4, true); v.setUint16(34, 16, true); s(36, 'data'); v.setUint32(40, n * 4, true); const o = new Int16Array(b, 44); for (let i = 0; i < n; i++) { o[i * 2] = ch[0][i] * 32767; o[i * 2 + 1] = ch[1][i] * 32767; } return b; }
export const voice = async url => { const r = await fetch(url); if (!r.ok) throw new Error('missing voice ' + url); const a = await new OfflineAudioContext(1, R, R).decodeAudioData(await r.arrayBuffer()); return a.getChannelData(0).slice(); };
