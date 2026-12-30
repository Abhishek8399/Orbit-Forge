package main

import "math"

func (s *Studio) cup(n *node) {
	s.part(n, "ceramic", "cylinder", "porcelain", V{0, .062, 0}, V{.105, .124, .105}, 0)
	s.part(n, "tea", "cylinder", "glass", V{0, .125, 0}, V{.09, .002, .09}, 0)
	s.part(n, "handle", "torus", "porcelain", V{-.053, .071, 0}, scalar(.073), .096).rot(V{90, 0, 0})
}

// One unit is one metre. All pieces have a ground pivot. A chair and sofa
// share the same seat datum as the leg solver.
func (s *Studio) setPiece(n *node, o Object) error {
	color := o.Mat
	if color == "" {
		color = map[string]string{"house": "#f3c880", "sofa": "#257576", "chair": "#98532f", "car": "coral", "tree": "#2f7060", "road": "#505160", "table": "#a35839", "lamp": "amber", "cup": "porcelain"}[o.Shape]
	}
	m, err := s.material(color)
	if err != nil {
		return err
	}
	paint := ":" + o.ID
	s.paints[paint] = m
	p := s.part
	box := func(name, c string, at, v V, b float64) *node { return p(n, name, "box", c, at, v, b) }
	for name, hex := range map[string]string{"oak": "#824830", "tile": "#b74731", "leaf": "#639851", "saffron": "#f6b23d", "pine": "#20463e", "stucco": "#ffe0a3", "pavement": "#928b87", "indigo": "#395778"} {
		if _, ok := s.paints[name]; !ok {
			s.paints[name], _ = (Finish{hex, .65, 0, 0}).material()
		}
	}
	switch o.Shape {
	case "cup":
		s.cup(n)
	case "chair", "sofa", "table":
		width, depth, top := .59, .56, seatTop
		if o.Shape == "table" {
			width, depth, top = 1.04, .61, .69
		}
		if o.Shape == "sofa" {
			width, depth = 1.69, .73
		}
		for _, x := range []float64{-1, 1} {
			for _, z := range []float64{-1, 1} {
				box("foot", "oak", V{x * (width*.5 - .07), (top - .08) / 2, z * (depth*.5 - .072)}, V{.074, top - .08, .074}, .12)
			}
		}
		if o.Shape == "table" {
			box("tabletop", paint, V{0, top - .05, 0}, V{width, .1, depth}, .07)
			return nil
		}
		if o.Shape == "sofa" {
			box("base", paint, V{0, .22, 0}, V{width, .238, depth}, .17)
			for _, x := range []float64{-1, 1} {
				box("armrest", paint, V{x * (width*.5 - .08), .415, 0}, V{.178, .53, depth}, .24)
			}
			box("backrest", paint, V{0, .635, -.293}, V{width, .715, .15}, .19).rot(V{-7, 0, 0})
			box("cushion", paint, V{0, seatTop - .081, .045}, V{width - .31, .162, depth - .135}, .15)
		} else {
			box("seat", paint, V{0, top - .054, 0}, V{width, .108, depth}, .09)
			box("back", paint, V{0, .697, -.257}, V{width, .615, .074}, .127).rot(V{-5, 0, 0})
		}
	case "house":
		box("slab", "pavement", V{0, .075, 0}, V{5.8, .15, 4.45}, .015)
		box("floor", "oak", V{0, .17, 0}, V{5.5, .04, 4.12}, 0)
		box("back", paint, V{0, 1.66, -2}, V{5.5, 3, .15}, 0)
		for _, side := range []float64{-1, 1} {
			box("side", paint, V{side * 2.68, 1.66, 0}, V{.14, 3, 4.1}, 0)
			box("front", paint, V{side * 1.625, 1.66, 2}, V{2.25, 3, .15}, 0)
			x := 1.6 * side
			box("sill", "porcelain", V{x, 1.06, 2.10}, V{1.49, .103, .28}, .03)
			box("window frame", "oak", V{x, 1.75, 2.087}, V{1.35, 1.35, .11}, .04)
			for _, i := range []float64{-1, 1} {
				for _, j := range []float64{-1, 1} {
					box("pane", "indigo", V{x + i*.301, 1.75 + j*.3, 2.151}, V{.54, .534, .03}, .03)
				}
			}
			// Roof slope rises 1.38 m over a 3.05 m run. The gable fills both ends.
			angle := math.Atan2(1.38, 3.05) / rad
			box("roof", "tile", V{side * 1.494, 3.84, 0}, V{3.44, .195, 4.91}, .025).rot(V{0, 0, -side * angle})
			for j := -8; j <= 8; j++ {
				box("tile seam", "oak", V{side * 1.494, 3.935, float64(j) * .302}, V{3.42, .046, .045}, .12).rot(V{0, 0, -side * angle})
			}
			for j := 0; j < 35; j++ {
				u := float64(j) / 35
				box("gable", paint, V{0, 3.15 + 1.25*u, side * 2}, V{5.5 * (1 - u), .044, .147}, 0)
			}
		}
		box("roof ridge", "oak", V{0, 4.57, 0}, V{.2, .195, 4.96}, .11)
		box("lintel", paint, V{0, 2.774, 2}, V{1, .78, .15}, 0)
		box("door", "oak", V{0, 1.282, 2}, V{.997, 2.2, .115}, .02)
		for j := 0; j < 3; j++ {
			box("panel", "tile", V{0, .59 + .65*float64(j), 2.061}, V{.685, .48, .041}, .075)
		}
		p(n, "knob", "sphere", "brass", V{.357, 1.2, 2.12}, scalar(.103), 0)
		box("step", "pavement", V{0, .068, 2.348}, V{1.58, .136, .55}, .06)
		box("chimney", "oak", V{1.58, 4, -1.34}, V{.51, 1.63, .52}, .04)
		box("cap", "tile", V{1.58, 4.837, -1.34}, V{.65, .16, .66}, .05)
	case "tree":
		p(n, "trunk", "cylinder", "oak", V{0, 1.15, 0}, V{.295, 2.3, .295}, 0)
		for i := 0; i < 7; i++ {
			u := float64(i) * 2.4
			p(n, "foliage", "sphere", []string{paint, "leaf", "pine"}[i%3], V{.53 * math.Cos(u), 2.02 + float64(i)*.175, .47 * math.Sin(u)}, V{1.39, 1.63, 1.442}, 0)
		}
	case "lamp":
		p(n, "stem", "cylinder", "brass", V{0, .724, 0}, V{.05, 1.448, .05}, 0)
		p(n, "foot", "cylinder", "graphite", V{0, .039, 0}, V{.39, .078, .39}, 0)
		p(n, "shade", "cone", paint, V{0, 1.604, 0}, V{.64, .5, .64}, 0)
		p(n, "bulb", "sphere", "lamp", V{0, 1.397, 0}, scalar(.209), 0)
	case "road":
		box("asphalt", paint, V{0, -.057, 0}, V{6.96, .114, 12}, 0)
		for i := -2; i <= 2; i++ {
			box("mark", "porcelain", V{0, .003, float64(i) * 2.4}, V{.097, .006, 1.34}, 0)
		}
		for _, x := range []float64{-1, 1} {
			box("stripe", "saffron", V{3.23 * x, .003, 0}, V{.114, .006, 12}, 0)
			box("sidewalk", "pavement", V{4.13 * x, .073, 0}, V{1.3, .146, 12}, 0)
		}
	case "car":
		box("body", paint, V{0, .616, 0}, V{1.784, .731, 3.96}, .188)
		box("cabin", "indigo", V{0, 1.062, -.184}, V{1.624, .849, 2.43}, .239)
		box("roof", paint, V{0, 1.457, -.184}, V{1.546, .129, 2.007}, .215)
		for _, side := range []float64{-1, 1} {
			box("pillar", paint, V{.81 * side, 1.16, -.178}, V{.065, .61, .078}, .08)
			box("mirror", paint, V{side * .959, 1.049, .712}, V{.231, .123, .179}, .256)
			box("headlamp", "lamp", V{.538 * side, .712, 1.96}, V{.463, .206, .083}, .184)
			box("tail light", "coral", V{.541 * side, .728, -1.964}, V{.469, .237, .08}, .121)
			for _, z := range []float64{-1.267, 1.267} {
				wheel := n.child("axle", V{side * .89, .337, z}).anim(func(t float64, p Pose) Pose {
					pose, _, _ := track(o.Keys, t, at(o.Pos), V{}, 0)
					p.R.X = pose.P.sub(o.Pos).dot(euler(o.Rot).rotate(V{0, 0, 1})) / .337 / rad
					return p
				})
				p(wheel, "tire", "cylinder", "rubber", V{}, V{.674, .207, .674}, 0).rot(V{0, 0, 90})
				p(wheel, "hub", "cylinder", "steel", V{side * .103, 0, 0}, V{.412, .023, .412}, 0).rot(V{0, 0, 90})
				for j := 0; j < 3; j++ {
					p(wheel, "spoke", "box", "graphite", V{side * .118, 0, 0}, V{.021, .36, .046}, .09).rot(V{float64(j) * 60, 0, 0})
				}
			}
		}
		box("grille", "rubber", V{0, .538, 1.981}, V{.721, .18, .045}, .125)
	}
	return nil
}
