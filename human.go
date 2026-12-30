package main

import (
	"fmt"
	"math"
)

const seatTop = .45
const hipRadius = .12
const ankleHeight = .09
const legLength = .435

// A named, level, full-size seat defines its own contact frame. Restrict
// unsupported transforms explicitly rather than silently sliding through it.
func bindSeats(s *Studio) error {
	seats := make(map[string]Object)
	occupied := map[string]bool{}
	for _, o := range s.Objects {
		if (o.Shape == "chair" || o.Shape == "sofa") && o.ID != "" {
			seats[o.ID] = o
		}
	}
	s.Objects = append([]Object(nil), s.Objects...)
	for i := range s.Objects {
		o := &s.Objects[i]
		if o.Seat == "" {
			continue
		}
		seat, ok := seats[o.Seat]
		if !ok {
			return fmt.Errorf("%s: missing top-level chair or sofa %q", o.ID, o.Seat)
		}
		if occupied[o.Seat] {
			return fmt.Errorf("%s: seat %q is occupied", o.ID, o.Seat)
		}
		occupied[o.Seat] = true
		if seat.Scale != nil || seat.Array != nil || seat.Rot.X != 0 || seat.Rot.Z != 0 || len(seat.Keys) > 0 || seat.Spin != (V{}) || o.Scale != nil || o.Array != nil || len(o.Keys) > 0 || o.Travel != 0 || o.Spin != (V{}) {
			return fmt.Errorf("%s: seat contact requires level, static, unscaled seat and person", o.ID)
		}
		o.Pos = seat.Pos
		o.Rot = seat.Rot
		if o.Action == "" {
			o.Action = "sit"
		}
	}
	return nil
}

// Two equal-length leg segments. Keep the ankle fixed and pick the forward
// knee solution. A reach violation is caught in preflight, never by scaling a bone.
func knee(hip, ankle V) (V, bool) {
	d := ankle.sub(hip)
	length := d.length()
	if length < 1e-8 || length > 2*legLength+1e-7 {
		return V{}, false
	}
	offset := math.Sqrt(max(0, legLength*legLength-.25*length*length))
	return hip.mix(ankle, .5).add(V{0, d.Z, -d.Y}.unit().mul(offset)), true
}

type movement struct{ sit, run, wave, nod, point, jump, smile, brow, tilt, eyes float64 }

func gesture(action, face string) movement {
	var p movement
	switch action {
	case "sit":
		p.sit = 1
	case "run":
		p.run = 1
	case "wave":
		p.wave = 1
	case "point":
		p.point = 1
	case "nod":
		p.nod = 1
	case "jump":
		p.jump = 1
	}
	switch face {
	case "happy", "excited", "warm":
		p.smile = 1
		p.brow = .3
	case "sad", "afraid":
		p.smile = -1
		p.tilt = -1
		p.brow = .45
	case "angry", "focused":
		p.tilt = 1
		p.brow = -.5
	case "surprised", "curious":
		p.brow = 1
		p.eyes = 1
	}
	return p
}
func (p movement) blend(q movement, u float64) movement {
	return movement{mix(p.sit, q.sit, u), mix(p.run, q.run, u), mix(p.wave, q.wave, u), mix(p.nod, q.nod, u), mix(p.point, q.point, u), mix(p.jump, q.jump, u), mix(p.smile, q.smile, u), mix(p.brow, q.brow, u), mix(p.tilt, q.tilt, u), mix(p.eyes, q.eyes, u)}
}
func performance(o Object, t float64) movement {
	action, face := o.Action, o.Face
	p := gesture(action, face)
	seated := action == "sit"
	for _, c := range o.Cues {
		if t < c.T {
			break
		}
		if c.Action != "" {
			action = c.Action
			if action == "sit" || action == "stand" {
				seated = action == "sit"
			}
		}
		if c.Face != "" {
			face = c.Face
		}
		q := gesture(action, face)
		if seated {
			q.sit = 1
		}
		blend := .28
		if p.sit != q.sit {
			blend = .82
		}
		p = p.blend(q, smooth((t-c.T)/blend))
	}
	return p
}

type stance struct {
	pelvis, left, right V
	swing               float64
}

func bodyAt(o Object, t float64) stance {
	a := performance(o, t)
	z, bob, swing := 0., 0., 0.
	foot := func(side float64) V { return V{side * .109, ankleHeight, 0} }
	l, r := foot(-1), foot(1)
	if o.Travel > 0 {
		u := sat(t / o.Until)
		steps := math.Ceil(o.Travel / .31)
		stride := o.Travel / steps
		// Finish on a separate gathering step. A planted ankle stays in
		// place while the trailing foot closes the remaining distance.
		phase := u * (steps + 1)
		z = stride * clamp(phase-.5, 0, steps)
		swing = math.Sin(math.Pi * phase)
		bob = (.016 + .035*a.run) * swing * swing
		advance := func(side float64) *V {
			if side < 0 {
				return &l
			}
			return &r
		}
		for _, side := range []float64{-1, 1} {
			f := advance(side)
			offset := (side + 1) * .5
			k := 2*math.Floor((phase-offset)/2) + offset
			if k < 0 {
				k = -1
			}
			// A short double-support interval prevents both ankle targets
			// moving across a sampled weight transfer.
			u := sat((phase - k - .09) / .82)
			f.Z = stride * mix(max(0, k-1), min(steps, k+1), smooth(u))
			f.Y += (.095 + .105*a.run) * math.Pow(math.Sin(u*math.Pi), 2)
		}
	}
	if o.Seat != "" {
		z = .41 * (1 - a.sit)
		l.Z = .41
		r.Z = .41
	}
	jump := .19 * a.jump * math.Pow(max(0, math.Sin(4*t)), 2)
	l.Y += jump
	r.Y += jump
	pelvis := V{0, mix(.888+bob, seatTop+hipRadius, a.sit) + jump, z}
	return stance{pelvis, l, r, swing}
}
func validHuman(o Object, seconds float64) error {
	if o.Seat != "" && o.Action != "sit" && o.Action != "idle" && o.Action != "stand" {
		return fmt.Errorf("begin seat interaction standing or seated")
	}
	if o.Travel < 0 || o.Until < 0 || o.Until > seconds || o.Travel > 0 && (o.Until == 0 || o.Until*5 < o.Travel || o.Action != "walk" && o.Action != "run" || len(o.Keys) > 0 || o.Spin != (V{})) {
		return fmt.Errorf("travel requires walk/run, positive until within shot, speed <=5 m/s and no root track")
	}
	if o.Hold != "" && o.Hold != "cup" {
		return fmt.Errorf("unsupported held prop %q", o.Hold)
	}
	prev := -1.
	for _, c := range append([]Cue{{0, o.Action, o.Face}}, o.Cues...) {
		if c.T <= prev || c.T > seconds {
			return fmt.Errorf("cue times must increase within shot")
		}
		prev = c.T
		switch c.Action {
		case "", "idle", "wave", "nod", "point", "stand":
		case "run", "walk", "jump":
			if o.Seat != "" {
				return fmt.Errorf("leave seat before locomotion")
			}
		case "sit":
			if o.Seat == "" {
				return fmt.Errorf("sit needs a named seat")
			}
		default:
			return fmt.Errorf("unknown action %q", c.Action)
		}
		switch c.Face {
		case "", "happy", "warm", "excited", "sad", "afraid", "angry", "focused", "surprised", "curious", "neutral":
		default:
			return fmt.Errorf("unknown expression %q", c.Face)
		}
	}
	// Sample both feet at 120 Hz throughout the movement.
	for i := 0; i <= int(math.Ceil(o.Until*120)); i++ {
		b := bodyAt(o, float64(i)/120)
		for _, foot := range []V{b.left, b.right} {
			if _, ok := knee(b.pelvis.add(V{foot.X, 0, 0}), foot); !ok {
				return fmt.Errorf("leg target out of reach at %.3fs", float64(i)/120)
			}
		}
	}
	return nil
}
func (s *Studio) human(n *node, o Object) error {
	if e := validHuman(o, s.Seconds); e != nil {
		return e
	}
	var a Actor
	if o.Person != nil {
		a = *o.Person
	}
	if a.Style != "" && a.Style != "bun" && a.Style != "crop" && a.Style != "bob" && a.Style != "bald" && a.Style != "curls" {
		return fmt.Errorf("hair style must be crop, bob, curls, bald or bun")
	}
	if a.HeadScale == 0 {
		a.HeadScale = 1
	}
	if a.Build == 0 {
		a.Build = 1
	}
	if a.HeadScale < .65 || a.HeadScale > 1.45 || a.Build < .65 || a.Build > 1.5 {
		return fmt.Errorf("headScale and build outside supported proportions")
	}
	if a.Eyes == "" {
		a.Eyes = "#59331f"
	}
	if a.Shoes == "" {
		a.Shoes = "#213652"
	}
	colors := []string{a.Skin, a.Hair, a.Shirt, a.Trousers, "#291b30", "#f5b283", "#fff2cf", "#924636", "#e5af54", a.Eyes, a.Shoes, "#e38174"}
	fallback := []string{"#b96d45", "#2b2032", "#178b88", "#263957"}
	for i, v := range colors {
		if v == "" {
			v = fallback[i]
		}
		m, e := s.material(v)
		if e != nil {
			return e
		}
		s.paints[fmt.Sprintf(":%s:%d", o.ID, i)] = m
	}
	part := func(par *node, id, shape string, i int, offset, scale V) *node {
		return s.part(par, id, shape, fmt.Sprintf(":%s:%d", o.ID, i), offset, scale, 0)
	}
	ball := func(par *node, id string, i int, offset, scale V) *node {
		return part(par, id, "sphere", i, offset, scale)
	}
	hip := n.child("pelvis", V{}).anim(func(t float64, p Pose) Pose { p.P = bodyAt(o, t).pelvis; return p })
	ball(hip, "hips", 3, V{}, V{.392, 2 * hipRadius, .266})
	chest := hip.child("spine", V{}).anim(func(t float64, p Pose) Pose {
		a := performance(o, t)
		p.R.X = 3*a.sit + 7*a.run + 9*math.Sin(a.sit*math.Pi) + 1.2*math.Sin(2.45*t)
		p.R.Y = bodyAt(o, t).swing * 7
		p.R.Z = 1.4 * math.Sin(t*1.7)
		return p
	})
	ball(chest, "jacket", 2, V{0, .244, 0}, V{.437 * a.Build, .61, .298 * a.Build})
	ball(chest, "hem", 2, V{0, .095, 0}, V{.407 * a.Build, .25, .283 * a.Build})
	part(chest, "neck", "cylinder", 0, V{0, .545, 0}, V{.154, .235, .154})
	s.part(chest, "collar", "torus", "porcelain", V{0, .492, 0}, V{.209, .25, .209}, .07)
	for i := 0; i < 3; i++ {
		ball(chest, "button", 8, V{0, .37 - float64(i)*.089, .141 * a.Build}, scalar(.027))
	}
	head := chest.child("head", V{0, .7 + .15*(a.HeadScale-1), 0}).size(scalar(a.HeadScale)).anim(func(t float64, p Pose) Pose {
		a := performance(o, t)
		p.R = V{1.7*math.Sin(2.5*t) + a.nod*12*math.Sin(8*t) - a.smile*3, 5 * math.Sin(1.48*t), a.smile * 4}
		if o.Look != nil {
			d := euler(V{0, -o.Rot.Y, 0}).rotate(o.Look.sub(o.Pos)).sub(bodyAt(o, t).pelvis).sub(V{0, .7, 0})
			p.R.Y += clamp(math.Atan2(d.X, d.Z)/rad, -58, 58)
			p.R.X -= clamp(math.Atan2(d.Y, math.Hypot(d.X, d.Z))/rad, -35, 30)
		}
		return p
	})
	ball(head, "face", 0, V{}, V{.436, .493, .415})
	ball(head, "jaw", 0, V{0, -.082, .027}, V{.381, .312, .361})
	ball(head, "nose", 0, V{0, -.036, .205}, V{.065, .062, .064})
	if a.Style != "bald" {
		ball(head, "hair", 1, V{0, .096, -.052}, V{.461, .395, .442})
		for i := -2; i <= 2; i++ {
			x := float64(i)
			ball(head, "fringe", 1, V{x * .073, .177 - .018*math.Abs(x) + .012*x, .116 - .019*x*x}, V{.18, .14, .18}).rot(V{0, 0, 14*x - 20})
		}
		if a.Style == "curls" {
			for i := 0; i < 24; i++ {
				u := tau * float64(i) / 24
				ball(head, "curl", 1, V{.19 * math.Cos(u), .153 + .034*math.Cos(3*u), .156*math.Sin(u) - .025}, scalar(.104+.021*math.Sin(5*u)))
			}
		}
	}
	if a.Glasses {
		part(head, "bridge", "box", 4, V{0, .012, .228}, V{.052, .008, .01})
	}
	if a.Style == "bun" {
		ball(head, "bun", 1, V{0, .235, -.17}, scalar(.262))
		s.part(head, "hair tie", "torus", "brass", V{0, .188, -.134}, scalar(.22), .06)
	}
	if a.Style == "bob" {
		ball(head, "bob", 1, V{0, -.025, -.124}, V{.51, .572, .321})
	}
	for _, side := range []float64{-1, 1} {
		ball(head, "ear", 0, V{side * .208, -.025, 0}, V{.089, .119, .081})
		if a.Style == "bun" || a.Style == "bob" {
			ball(head, "earring", 8, V{side * .223, -.087, .013}, scalar(.044))
		}
		eye := head.child("eyelid", V{side * .089, .009, .187}).rot(V{0, side * 19, 0}).anim(func(t float64, p Pose) Pose {
			blink := math.Abs(math.Mod(t+1.43, 3.43) - 1.715)
			p.S.Y = (.07 + .93*smooth(blink/.09)) * (1 + .15*performance(o, t).eyes)
			return p
		})
		ball(eye, "sclera", 6, V{}, V{.099, .113, .047})
		ball(eye, "iris", 9, V{-side * .006, 0, .019}, V{.073, .09, .023})
		ball(eye, "pupil", 4, V{-side * .006, .001, .029}, V{.045, .059, .011})
		ball(eye, "glint", 6, V{.009, -.011, .035}, scalar(.006))
		if a.Glasses {
			s.part(head, "rim", "torus", "graphite", V{side * .089, .008, .208}, V{.158, .15, .151}, .026).rot(V{90, side * 15, 0})
		}
		ball(eye, "catchlight", 6, V{-.014, .019, .035}, scalar(.016))
		ball(head, "eyebrow", 1, V{side * .092, .089, .176}, V{.11, .021, .028}).anim(func(t float64, p Pose) Pose {
			a := performance(o, t)
			p.P.Y += .018 * a.brow
			p.R = V{0, side * 20, side * (a.tilt*23 - 5)}
			return p
		})
		ball(head, "cheek", 7, V{side * .14, -.063, .147}, V{.06, .018, .012}).rot(V{0, side * 38, 0})
	}
	mouth := head.child("mouth", V{0, -.106, .205})
	voice := func(t float64) float64 {
		v := 0.
		for _, line := range o.speech {
			v = max(v, line.mouth(t))
		}
		return v
	}
	ball(mouth, "teeth", 6, V{0, .001, .008}, V{.06, .005, .004}).anim(func(t float64, p Pose) Pose {
		v := voice(t)
		p.S.X = .001 + .056*v
		p.S.Y = .001 + .008*v
		p.P.Z = .005 + .005*v
		return p
	})
	ball(mouth, "lower lip", 11, V{0, -.009, .004}, V{.064, .011, .009}).anim(func(t float64, p Pose) Pose {
		p.P.Y -= .031 * voice(t)
		return p
	})
	ball(mouth, "lips", 4, V{}, V{.095, .014, .017}).anim(func(t float64, p Pose) Pose {
		v := voice(t)
		a := performance(o, t)
		p.S.Y += .038*v + .009*a.eyes
		p.S.X += .018*a.smile - .013*v + .011*v*math.Sin(t*18)
		p.P.Y -= v * .013
		return p
	})
	for _, side := range []float64{-1, 1} {
		ball(mouth, "corner", 4, V{side * .043, 0, -.004}, V{.035, .011, .013}).anim(func(t float64, p Pose) Pose {
			a := performance(o, t)
			p.P.Y += a.smile * .006
			p.R.Z = side * a.smile * 28
			return p
		})
		// The elbow, wrist and prop inherit every upstream rotation.
		suffix := ".L"
		if side > 0 {
			suffix = ".R"
		}
		arm := chest.child("shoulder"+suffix, V{side * .219 * a.Build, .422, 0}).anim(func(t float64, p Pose) Pose {
			a := performance(o, t)
			p.R = V{side*bodyAt(o, t).swing*30 - 8 - a.sit*16, 0, side * (9 - 18*a.sit)}
			if side > 0 {
				p.R.Z += a.wave * 94
				p.R.X -= a.point * 73
			}
			return p
		})
		ball(arm, "sleeve", 2, V{0, -.119, 0}, V{.157, .363, .165})
		elbow := arm.child("elbow"+suffix, V{0, -.259, 0}).anim(func(t float64, p Pose) Pose {
			a := performance(o, t)
			p.R.X = -13 - a.run*40 - a.sit*26
			if side > 0 {
				p.R.Z = a.wave * (67 + 19*math.Sin(10*t))
				p.R.X *= 1 - a.wave
			}
			if side < 0 && o.Hold != "" {
				p.R.X = -77 + 30*a.sit
			}
			return p
		})
		ball(elbow, "forearm", 0, V{0, -.115, 0}, V{.114, .312, .115})
		ball(elbow, "cuff", 2, V{0, -.025, 0}, V{.133, .165, .135})
		hand := elbow.child("wrist"+suffix, V{0, -.268, 0})
		ball(hand, "palm", 0, V{0, -.032, 0}, V{.113, .145, .086})
		for f := -1; f <= 2; f++ {
			digit := hand.child(fmt.Sprintf("finger%d%s", f+2, suffix), V{float64(f)*.022 - .011, -.06, .009})
			ball(digit, "finger", 0, V{0, -.024, 0}, V{.027, .077 - .006*math.Abs(float64(f)-.5), .037})
		}
		ball(hand, "thumb", 0, V{-side * .046, -.032, .028}, V{.041, .083, .046}).rot(V{0, 0, -side * 32})
		if side < 0 && o.Hold == "cup" {
			mug := hand.child("held cup", V{0, -.08, .072}).anim(func(t float64, p Pose) Pose { p.R.X = 98; return p })
			s.cup(mug)
		}
		joints := func(t float64) (V, V, V) {
			b := bodyAt(o, t)
			foot := b.left
			if side > 0 {
				foot = b.right
			}
			h := b.pelvis.add(V{side * .109, 0, 0})
			k, _ := knee(h, foot)
			return h, k, foot
		}
		for j := 0; j < 2; j++ {
			segment := n.child([]string{"thigh", "shin"}[j]+suffix, V{}).anim(func(t float64, p Pose) Pose {
				h, k, f := joints(t)
				from, to := h, k
				if j == 1 {
					from, to = k, f
				}
				p.P = from
				p.R.X = math.Atan2(from.Z-to.Z, from.Y-to.Y) / rad
				return p
			})
			ball(segment, "trouser", 3, V{0, -legLength / 2, 0}, V{.17 - .025*float64(j), legLength + .126, .179 - .03*float64(j)})
			if j == 1 {
				ball(segment, "knee", 3, V{}, scalar(.155))
			}
		}
		shoe := n.child("ankle"+suffix, V{}).anim(func(t float64, p Pose) Pose { _, _, p.P = joints(t); return p })
		ball(shoe, "shoe", 10, V{0, -.008, .044}, V{.178, .149, .308})
		s.part(shoe, "sole", "box", "porcelain", V{0, -.066, .047}, V{.174, .048, .298}, .25)
	}
	return nil
}
