package main

import (
	"fmt"
	"math"
)

// These prefabs are ordinary scene graph nodes. Exporting one preserves the
// individual pivots, down to the finger joints, instead of baking flat frames.
func (s *Studio) part(parent *node, id, shape, paint string, pos, scale V, extra float64) *node {
	o := Object{Shape: shape}
	if shape == "box" {
		o.Bevel = extra
	}
	if shape == "torus" {
		o.Radius = extra
	}
	mesh, err := s.geometry(o)
	if err != nil {
		panic(err)
	}
	n := parent.child(id, pos).size(scale)
	n.mesh = mesh
	n.mat = s.paints[paint]
	return n
}
func (s *Studio) stage(n *node) {
	p := s.part
	p(n, "foundation", "cylinder", "graphite", V{0, -.28, 0}, V{4.72, .29, 4.72}, 0)
	p(n, "trim", "cylinder", "brass", V{0, -.14, 0}, V{4.57, .075, 4.57}, 0)
	p(n, "deck", "cylinder", "slate", V{0, -.061, 0}, V{4.48, .122, 4.48}, 0)
	p(n, "runway", "torus", "aqua", V{0, .003, 0}, scalar(4.08), .0022)
	p(n, "latitude", "torus", "brass", V{0, .002, 0}, scalar(3.6), .0017)
	for i := 0; i < 48; i++ {
		a := float64(i) * tau / 48
		length := .07
		mat := "steel"
		if i%4 == 0 {
			length = .14
			mat = "lamp"
		}
		p(n, "index", "box", mat, V{1.92 * math.Sin(a), .005, 1.92 * math.Cos(a)}, V{.016, .01, length}, 0).rot(V{0, a / rad, 0})
	}
}
func (s *Studio) planet(n *node) {
	p := s.part
	p(n, "world", "sphere", "teal", V{}, one, 0)
	belt := n.child("axial tilt", V{}).rot(V{12, -6, -21})
	for i, r := range []float64{1.21, 1.31, 1.44, 1.51} {
		paint := "brass"
		if i == 1 {
			paint = "lamp"
		}
		p(belt, "ice ring", "torus", paint, V{}, V{r, .58, r}, []float64{.015, .027, .014, .006}[i])
	}
	hub := belt.child("satellite orbit", V{}).spin(V{0, 60, 0})
	p(hub, "moon", "sphere", "porcelain", V{.93, 0, 0}, scalar(.13), 0)
	p(belt, "equator", "torus", "aqua", V{0, .05, 0}, scalar(.995), .007)
	for _, y := range []float64{-.245, -.211, .31} {
		r := math.Sqrt(1 - 4*y*y)
		p(belt, "latitude", "torus", "brass", V{0, y, 0}, scalar(r), .005)
	}
}

type acting struct {
	lift, tilt, yaw, nod, lean, sway, arm, bend, wrist, other, stride, knee float64
	eye, brow, mouth, open                                                  float64
}

func motion(action, face string, t float64) acting {
	f := t * tau
	a := acting{tilt: 3 * math.Sin(f*.39), yaw: 5 * math.Sin(f*.31), nod: 2 * math.Sin(f*.59), arm: 13, bend: 9, other: 13, eye: 1, mouth: 1, open: 1}
	switch action {
	case "wave":
		a.arm = 101 + 4*math.Sin(f*.83)
		a.bend = 57 + 23*math.Sin(f*1.63)
		a.wrist = 16 * math.Sin(f*1.63+.4)
		a.tilt = -7 + 2*math.Sin(f*.7)
		a.yaw = 8
	case "point":
		a.arm = 86
		a.bend = 8
		a.yaw = 28
		a.tilt = -6
		a.other = 21
	case "dance":
		a.arm = 82 + 55*math.Sin(f)
		a.other = 82 - 55*math.Sin(f)
		a.bend = 32
		a.sway = .1 * math.Sin(f)
		a.lean = 8 * math.Sin(f)
		a.tilt = 10 * math.Cos(f)
		a.lift = .055 * math.Abs(math.Cos(f))
	case "walk":
		a.stride = 30 * math.Sin(f)
		a.knee = 27 * math.Cos(f)
		a.lift = .05 * math.Abs(math.Sin(f))
		a.yaw = 3 * math.Sin(f)
		a.lean = 3 * math.Sin(f)
	case "nod":
		a.nod = 14*math.Sin(f*1.22) + 6
		a.yaw = 0
	case "jump":
		u := math.Mod(t, 1.5)
		q := sat((u - .24) / .84)
		a.lift = 2.48*q*(1-q) - .09*math.Sin(math.Pi*sat(u/.24)) - .06*math.Sin(math.Pi*sat((u-1.08)/.27))
		a.arm = 15 + 125*math.Sin(math.Pi*q)
		a.other = a.arm
		a.tilt = 7 * math.Sin(f)
	}
	switch face {
	case "sleepy":
		a.eye = .14
		a.mouth = 0
		a.nod += 12
	case "surprised":
		a.eye = 1.26
		a.open = 3
		a.mouth = 0
		a.brow = .06
	case "sad":
		a.eye = .74
		a.mouth = -1
		a.brow = -.08
		a.nod += 6
	case "focused":
		a.eye = .6
		a.mouth = 0
		a.brow = .09
	case "talk":
		a.open = 1.4 + 1.1*math.Sin(f*4.2)
		a.mouth = .32
	}
	return a
}
func (a acting) lerp(b acting, u float64) acting {
	return acting{mix(a.lift, b.lift, u), mix(a.tilt, b.tilt, u), mix(a.yaw, b.yaw, u), mix(a.nod, b.nod, u), mix(a.lean, b.lean, u), mix(a.sway, b.sway, u), mix(a.arm, b.arm, u), mix(a.bend, b.bend, u), mix(a.wrist, b.wrist, u), mix(a.other, b.other, u), mix(a.stride, b.stride, u), mix(a.knee, b.knee, u), mix(a.eye, b.eye, u), mix(a.brow, b.brow, u), mix(a.mouth, b.mouth, u), mix(a.open, b.open, u)}
}
func validAct(c Cue) error {
	switch c.Action {
	case "", "idle", "wave", "point", "dance", "walk", "nod", "jump":
	default:
		return fmt.Errorf("unknown action %q", c.Action)
	}
	switch c.Face {
	case "", "happy", "surprised", "sleepy", "sad", "focused", "talk":
	default:
		return fmt.Errorf("unknown face %q", c.Face)
	}
	return nil
}
func (s *Studio) robot(n *node, o Object) error {
	if err := validAct(Cue{0, o.Action, o.Face}); err != nil {
		return err
	}
	for i, c := range o.Cues {
		if c.T < 0 || i > 0 && c.T <= o.Cues[i-1].T {
			return fmt.Errorf("acting cue times must increase")
		}
		if err := validAct(c); err != nil {
			return err
		}
	}
	act := func(t float64) acting {
		a, f := o.Action, o.Face
		v := motion(a, f, t)
		for _, c := range o.Cues {
			if c.T > t {
				break
			}
			if c.Action != "" {
				a = c.Action
			}
			if c.Face != "" {
				f = c.Face
			}
			v = v.lerp(motion(a, f, t), smooth((t-c.T)/.24))
		}
		v.eye *= 1 - .91*math.Exp(-math.Pow((math.Mod(t+.82, 3.12)-2.5)/.057, 2))
		return v
	}
	paint := o.Mat
	if paint == "" {
		paint = "amber"
	}
	if _, ok := s.paints[paint]; !ok {
		return fmt.Errorf("robot coat must be a named material")
	}
	p := s.part
	root := n.child("balance", V{}).anim(func(t float64, q Pose) Pose { a := act(t); q.P.Y = a.lift; q.P.X = a.sway; return q })
	for _, side := range []float64{-1, 1} {
		sign := side
		hip := root.child("hip", V{sign * .268, .77, 0}).anim(func(t float64, q Pose) Pose {
			a := act(t)
			q.R.X = sign * a.stride
			return q
		})
		p(hip, "hip bearing", "sphere", "rubber", V{}, scalar(.275), 0)
		p(hip, "upper leg", "cylinder", "steel", V{0, -.134, 0}, V{.23, .25, .23}, 0)
		knee := hip.child("knee", V{0, -.253, 0}).anim(func(t float64, q Pose) Pose {
			a := act(t)
			q.R.X = max(0., sign*a.knee)
			return q
		})
		p(knee, "kneecap", "sphere", "graphite", V{}, scalar(.265), 0)
		p(knee, "shin", "cylinder", "porcelain", V{0, -.11, 0}, V{.31, .212, .31}, 0)
		boot := knee.child("ankle", V{0, -.277, 0}).anim(func(t float64, q Pose) Pose { a := act(t); q.R.X = -sign*a.stride - max(0., sign*a.knee); return q })
		p(boot, "sole", "box", "rubber", V{0, -.177, .07}, V{.47, .11, .66}, .24)
		p(boot, "toe", "box", paint, V{0, -.051, .069}, V{.46, .245, .64}, .34)
		p(boot, "bumper", "box", "porcelain", V{0, -.093, .335}, V{.386, .12, .137}, .29)
		p(boot, "ankle pin", "cylinder", "brass", V{sign * .23, -.031, .025}, V{.1, .024, .1}, 0).rot(V{0, 0, 90})
	}
	body := root.child("chassis", V{0, 1.145, 0}).anim(func(t float64, q Pose) Pose { a := act(t); q.R.Z = a.lean; q.P.Y += .013 * math.Sin(3*t); return q })
	p(body, "coat", "box", paint, V{}, V{1.035, .84, .763}, .295)
	p(body, "breastplate", "box", "porcelain", V{0, -.012, .319}, V{.877, .654, .219}, .31)
	p(body, "reactor rim", "cylinder", "graphite", V{0, .023, .446}, V{.39, .062, .39}, 0).rot(V{90, 0, 0})
	p(body, "reactor", "cylinder", "teal", V{0, .023, .483}, V{.303, .027, .303}, 0).rot(V{90, 0, 0})
	p(body, "halo", "torus", "aqua", V{0, .023, .504}, scalar(.236), .063).rot(V{90, 0, 0})
	p(body, "core", "sphere", "lamp", V{0, .023, .503}, V{.10, .10, .033}, 0)
	for i := -1; i <= 1; i++ {
		p(body, "vent", "box", "graphite", V{float64(i) * .096, -.223, .429}, V{.062, .024, .015}, .24)
	}
	p(body, "neck", "cylinder", "graphite", V{0, .461, 0}, V{.48, .23, .48}, 0)
	p(body, "neck trim", "cylinder", "brass", V{0, .456, 0}, V{.495, .052, .495}, 0)
	for _, side := range []float64{-1, 1} {
		sign := side
		shoulder := body.child("shoulder", V{sign * .552, .202, 0}).anim(func(t float64, q Pose) Pose {
			a := act(t)
			q.R.Z = sign * a.other
			if sign > 0 {
				q.R.Z = a.arm
			}
			q.R.X = -sign * a.stride * .83
			return q
		})
		p(shoulder, "shoulder ball", "sphere", "graphite", V{}, scalar(.286), 0)
		p(shoulder, "sleeve", "cylinder", "porcelain", V{0, -.21, 0}, V{.24, .266, .24}, 0)
		p(shoulder, "sleeve edge", "cylinder", paint, V{0, -.28, 0}, V{.252, .061, .252}, 0)
		elbow := shoulder.child("elbow", V{0, -.413, 0}).anim(func(t float64, q Pose) Pose {
			q.R.X = -12
			if sign > 0 {
				q.R.Z = act(t).bend
			} else {
				q.R.Z = -8
			}
			return q
		})
		p(elbow, "hinge", "sphere", "rubber", V{}, scalar(.236), 0)
		p(elbow, "pin", "cylinder", "brass", V{0, 0, .103}, V{.11, .05, .11}, 0).rot(V{90, 0, 0})
		p(elbow, "arm guard", "box", paint, V{0, -.25, 0}, V{.267, .317, .272}, .31)
		p(elbow, "cuff", "cylinder", "graphite", V{0, -.416, 0}, V{.218, .096, .218}, 0)
		hand := elbow.child("wrist", V{0, -.482, 0}).anim(func(t float64, q Pose) Pose {
			if sign > 0 {
				q.R.Z = act(t).wrist
			}
			return q
		})
		p(hand, "palm", "box", "porcelain", V{0, -.079, 0}, V{.26, .21, .151}, .35)
		for i := -1; i <= 1; i++ {
			f := float64(i)
			p(hand, "finger", "box", "porcelain", V{f * .095, -.225, 0}, V{.076, .155 - .023*math.Abs(f), .092}, .37).rot(V{0, 0, 9 * f})
		}
		p(hand, "thumb", "box", "porcelain", V{-sign * .142, -.095, .026}, V{.093, .16, .093}, .38).rot(V{9, 0, -sign * 40})
	}
	head := body.child("head pivot", V{0, 1.104, 0}).anim(func(t float64, q Pose) Pose {
		a := act(t)
		q.R = V{a.nod, a.yaw, a.tilt}
		return q
	})
	p(head, "helmet", "box", paint, V{}, V{1.707, 1.203, 1.161}, .355)
	p(head, "gasket", "box", "porcelain", V{0, -.023, .401}, V{1.551, 1.065, .455}, .36)
	p(head, "visor", "box", "glass", V{0, -.023, .466}, V{1.46, .982, .423}, .365)
	for _, side := range []float64{-1, 1} {
		sign := side
		ear := head.child("receiver", V{sign * .854, -.04, 0}).rot(V{0, 0, sign * -90})
		p(ear, "receiver base", "cylinder", "graphite", V{}, V{.57, .18, .57}, 0)
		p(ear, "ear pad", "cylinder", "porcelain", V{0, .096, 0}, V{.484, .13, .484}, 0)
		p(ear, "dial", "cylinder", paint, V{0, .169, 0}, V{.325, .05, .325}, 0)
		p(ear, "radio", "torus", "lamp", V{0, .199, 0}, scalar(.193), .064)
		eye := p(head, "eye", "box", "aqua", V{sign * .286, .065, .683}, V{.116, .241, .036}, .44)
		eye.anim(func(t float64, q Pose) Pose { a := act(t); q.S.Y *= a.eye; q.R.Z = sign * a.brow * 170; return q })
		for j := 0; j < 3; j++ {
			p(head, "cheek", "box", paint, V{sign * (.332 + .043*float64(j)), -.112, .674}, V{.022, .055, .016}, .28).rot(V{0, 0, -12})
		}
	}
	for i := -6; i <= 6; i++ {
		x := float64(i) / 6
		mouth := p(head, "smile", "sphere", "aqua", V{x * .129, -.171, .685}, V{.04, .041, .024}, 0)
		mouth.anim(func(t float64, q Pose) Pose {
			a := act(t)
			q.P.Y += a.mouth * .07 * x * x
			q.S.Y *= a.open
			q.P.X *= 1 - .77*sat((a.open-1)*.5)
			return q
		})
	}
	aerial := head.child("aerial", V{-.453, .528, -.079}).rot(V{0, 0, 14})
	p(aerial, "socket", "cylinder", "graphite", V{0, .063, 0}, V{.203, .115, .203}, 0)
	p(aerial, "mast", "cylinder", "brass", V{0, .204, 0}, V{.048, .25, .048}, 0)
	p(aerial, "beacon", "sphere", "lamp", V{0, .351, 0}, scalar(.158), 0)
	return nil
}
