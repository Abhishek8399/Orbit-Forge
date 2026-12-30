package main

import (
	"encoding/json"
	"fmt"
	"math"
)

const rad = math.Pi / 180
const tau = 2 * math.Pi

type V struct{ X, Y, Z float64 }

var one = V{1, 1, 1}
var up = V{0, 1, 0}

func (v *V) UnmarshalJSON(b []byte) error {
	var f []*float64
	if err := json.Unmarshal(b, &f); err != nil || len(f) != 3 || f[0] == nil || f[1] == nil || f[2] == nil {
		return fmt.Errorf("expected three numeric components [x,y,z]")
	}
	*v = V{*f[0], *f[1], *f[2]}
	if v.peak() > 1e5 || v.low() < -1e5 {
		return fmt.Errorf("component outside +/-100000")
	}
	return nil
}
func (v V) arr() [3]float64 { return [3]float64{v.X, v.Y, v.Z} }
func (v V) add(w V) V       { return V{v.X + w.X, v.Y + w.Y, v.Z + w.Z} }
func (v V) sub(w V) V       { return V{v.X - w.X, v.Y - w.Y, v.Z - w.Z} }
func (v V) mul(f float64) V { return V{v.X * f, v.Y * f, v.Z * f} }
func (v V) had(w V) V       { return V{v.X * w.X, v.Y * w.Y, v.Z * w.Z} }
func (v V) dot(w V) float64 { return v.X*w.X + v.Y*w.Y + v.Z*w.Z }
func (v V) cross(w V) V     { return V{v.Y*w.Z - v.Z*w.Y, v.Z*w.X - v.X*w.Z, v.X*w.Y - v.Y*w.X} }
func (v V) length() float64 { return math.Sqrt(v.dot(v)) }
func (v V) unit() V {
	if n := v.length(); n > 1e-14 {
		return v.mul(1 / n)
	}
	return V{}
}
func (v V) at(i int) float64 {
	if i == 0 {
		return v.X
	}
	if i == 1 {
		return v.Y
	}
	return v.Z
}
func (v V) peak() float64           { return max(v.X, v.Y, v.Z) }
func (v V) low() float64            { return min(v.X, v.Y, v.Z) }
func (v V) mix(w V, f float64) V    { return v.add(w.sub(v).mul(f)) }
func clamp(x, a, b float64) float64 { return min(b, max(a, x)) }
func sat(x float64) float64         { return clamp(x, 0, 1) }
func smooth(x float64) float64      { x = sat(x); return x * x * (3 - 2*x) }
func mix(a, b, u float64) float64   { return a + (b-a)*u }
func scalar(x float64) V            { return V{x, x, x} }

// Rotation order is X, Y, Z in degrees. The same quaternion drives the camera,
// the object transforms and the glTF export.
type Q struct{ X, Y, Z, W float64 }

func euler(a V) Q {
	x, cx := math.Sincos(a.X * rad * .5)
	y, cy := math.Sincos(a.Y * rad * .5)
	z, cz := math.Sincos(a.Z * rad * .5)
	return Q{x*cy*cz - cx*y*z, cx*y*cz + x*cy*z, cx*cy*z - x*y*cz, cx*cy*cz + x*y*z}
}
func (q Q) rotate(v V) V {
	u := V{q.X, q.Y, q.Z}
	t := u.cross(v).mul(2)
	return v.add(t.mul(q.W)).add(u.cross(t))
}

type Pose struct{ P, R, S V }

func at(p V) Pose { return Pose{p, V{}, one} }

type Transform struct{ X, Y, Z, P V }

var identity = Transform{V{1, 0, 0}, up, V{0, 0, 1}, V{}}

func (p Pose) matrix() Transform {
	q := euler(p.R)
	return Transform{q.rotate(V{p.S.X, 0, 0}), q.rotate(V{0, p.S.Y, 0}), q.rotate(V{0, 0, p.S.Z}), p.P}
}
func (m Transform) dir(v V) V   { return m.X.mul(v.X).add(m.Y.mul(v.Y)).add(m.Z.mul(v.Z)) }
func (m Transform) point(v V) V { return m.dir(v).add(m.P) }
func (m Transform) compose(b Transform) Transform {
	return Transform{m.dir(b.X), m.dir(b.Y), m.dir(b.Z), m.point(b.P)}
}
func (m Transform) transpose(v V) V { return V{m.X.dot(v), m.Y.dot(v), m.Z.dot(v)} }
func (m Transform) inverse() Transform {
	x, y, z := m.Y.cross(m.Z), m.Z.cross(m.X), m.X.cross(m.Y)
	f := 1 / m.X.dot(x)
	inv := Transform{V{x.X, y.X, z.X}.mul(f), V{x.Y, y.Y, z.Y}.mul(f), V{x.Z, y.Z, z.Z}.mul(f), V{}}
	inv.P = inv.dir(m.P).mul(-1)
	return inv
}

type bounds struct{ lo, hi V }

func empty() bounds { return bounds{scalar(1e30), scalar(-1e30)} }
func (b *bounds) grow(p V) {
	b.lo = V{min(b.lo.X, p.X), min(b.lo.Y, p.Y), min(b.lo.Z, p.Z)}
	b.hi = V{max(b.hi.X, p.X), max(b.hi.Y, p.Y), max(b.hi.Z, p.Z)}
}
func (b bounds) transformed(m Transform) bounds {
	c := m.point(b.lo.add(b.hi).mul(.5))
	s := b.hi.sub(b.lo).mul(.5)
	abs := func(v V) V { return V{math.Abs(v.X), math.Abs(v.Y), math.Abs(v.Z)} }
	r := abs(m.X).mul(s.X).add(abs(m.Y).mul(s.Y)).add(abs(m.Z).mul(s.Z)).add(scalar(1e-7))
	return bounds{c.sub(r), c.add(r)}
}

type ray struct{ p, d, inv V }

func reciprocal(f float64) float64 {
	if math.Abs(f) < 1e-16 {
		return math.Copysign(1e16, f)
	}
	return 1 / f
}
func shoot(p, d V) ray { return ray{p, d, V{reciprocal(d.X), reciprocal(d.Y), reciprocal(d.Z)}} }
func (r ray) hits(b bounds, limit float64) bool {
	a := b.lo.sub(r.p).had(r.inv)
	z := b.hi.sub(r.p).had(r.inv)
	return max(0., min(a.X, z.X), min(a.Y, z.Y), min(a.Z, z.Z)) <= min(limit, max(a.X, z.X), max(a.Y, z.Y), max(a.Z, z.Z))
}
