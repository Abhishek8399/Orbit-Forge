package main

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

type Options struct {
	Width, Height, AA, Bounces, Workers int
	AO                                  bool
	Pass                                string
}

func (o Options) validate() error {
	switch o.Pass {
	case "", "beauty", "cutout", "mask", "depth", "normal":
	default:
		return fmt.Errorf("choose a pass from beauty, cutout, mask, depth or normal")
	}
	if o.Width < 1 || o.Height < 1 || o.Width > 32768 || o.Height > 32768 || int64(o.Width)*int64(o.Height) > 135000000 {
		return fmt.Errorf("choose dimensions from 1..32768, at most 135 megapixels")
	}
	if o.AA < 1 || o.AA > 16 || o.Bounces < 0 || o.Bounces > 8 || o.Workers < 0 || o.Workers > 1024 {
		return fmt.Errorf("use aa 1..16, bounces 0..8, workers 0..1024")
	}
	return nil
}

type lens struct {
	pos, forward, right, up V
	spread, focus, aperture float64
}

func (s *Studio) lens(t float64, o Options) (lens, error) {
	pos, target, fov := s.camera(t)
	forward := target.sub(pos).unit()
	if forward == (V{}) {
		return lens{}, fmt.Errorf("camera coincides with target at %.4gs", t)
	}
	right := forward.cross(up).unit()
	if right == (V{}) {
		right = V{1, 0, 0}
	}
	focus := s.Camera.Focus
	if focus == 0 {
		focus = target.sub(pos).length()
	}
	return lens{pos, forward, right, right.cross(forward), math.Tan(.5*fov*rad) * 2 / float64(o.Height), focus, s.Camera.Aperture}, nil
}
func (c lens) direction(x, y float64) V {
	return c.forward.add(c.right.mul(x * c.spread)).sub(c.up.mul(y * c.spread))
}
func (c lens) cast(x, y, u, v float64) ray {
	d := c.direction(x, y)
	if c.aperture == 0 {
		return shoot(c.pos, d.unit())
	}
	shift := c.right.mul(c.aperture * u).add(c.up.mul(c.aperture * v))
	return shoot(c.pos.add(shift), d.mul(c.focus).sub(shift).unit())
}
func hash(x uint32) uint32 {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return x
}
func unitHash(x uint32) float64 { return float64(hash(x)) / 4294967296.0 }
func (s *Studio) sky(d V, mirror bool) V {
	v := smooth((d.Y + .38) / .54)
	c := s.bottom.mix(s.top, v)
	if mirror {
		// Broad virtual studio strips give metal a readable curvature.
		panel := smooth((d.Y-.29)/.43) * (.35 + .65*math.Abs(d.X))
		edge := smooth((math.Abs(d.X)-.79)/.17) * smooth((d.Y+.35)/.38)
		return c.add(V{.82, .94, 1.1}.mul(panel + edge)).add(V{.18, .11, .08}.mul(sat(-d.Y)))
	}
	if s.Sky.Stars {
		// A continuous sky in world directions keeps the star field fixed as the lens moves.
		band := d.Y + .24 + .14*math.Sin(4*d.X+1.2)
		c = c.add(V{.023, .032, .089}.mul(math.Exp(-band * band * 85)))
		u, w := math.Atan2(d.X, d.Z)*63, d.Y*63
		i, j := math.Floor(u), math.Floor(w)
		h := hash(uint32(int(i))*98189 + uint32(int(j))*91591)
		if h%11 == 1 {
			x, y := u-i-.5, w-j-.5
			f := sat(1 - (x*x+y*y)/(.002+.016*unitHash(h+1)))
			ray := 0.
			if h%13 == 0 {
				ray = .74 * math.Exp(-1500*min(x*x, y*y)-18*(x*x+y*y))
			}
			c = c.add(V{1, .84, .57}.mul(ray + f*f*mix(.18, 2.5, unitHash(h+2))))
		}
	}
	return c
}

type pixel struct {
	color  V
	depth  float64
	normal V
}
type tracer struct {
	s     *Studio
	world *World
	lens  lens
	o     Options
}

var rimDir = V{.55, .58, -.75}.unit()
var fillDir = V{.81, .26, .5}.unit()

func (tr *tracer) light(r ray, bounces int, jitter V, primary bool) pixel {
	w, s := tr.world, tr.s
	h := w.trace(r, 1e12, false)
	if h.index < 0 {
		return pixel{color: s.sky(r.d, !primary)}
	}
	a := &w.items[h.index]
	m := a.mat
	n := h.normal
	pos := r.p.add(r.d.mul(h.distance))
	origin := pos.add(n.mul(.00012))
	view := r.d.mul(-1)
	incidence := sat(view.dot(n))
	diffuse := m.Base.mul(1 - .74*m.Metal)
	factor := .5 + .5*n.Y
	ambient := V{.19, .162, .16}.mix(V{.38, .45, .58}, factor)
	key := s.sun
	if s.soft > 0 && jitter != (V{}) {
		key = key.add(jitter.mul(s.soft)).unit()
	}
	ndl := max(0., n.dot(key))
	if ndl > 0 && w.trace(shoot(origin, key), 1e8, true).index >= 0 {
		ndl = 0
	}
	light := ambient.add(s.sunColor.mul(ndl))
	light = light.add(V{.34, .415, .55}.mul(sat(n.dot(fillDir))))
	light = light.add(V{.5, .77, 1.12}.mul(sat(n.dot(rimDir))))
	for _, lamp := range s.practicals {
		a, b := lamp.Pos, lamp.RGB
		d := V{a[0], a[1], a[2]}.sub(pos)
		r := lamp.Radius
		light = light.add(V{b[0], b[1], b[2]}.mul(sat(.23+.77*n.dot(d.unit())) / (1 + d.dot(d)/(r*r))))
	}
	c := diffuse.had(light)
	f0 := scalar(.043).mix(m.Base, m.Metal)
	fres := 1 - incidence
	fres = fres * fres * fres * fres * fres
	refl := f0.mix(one, fres*.84)
	// Normalized highlights from the key, a cool edge strip and warm fill.
	rr := m.Rough * m.Rough
	phong := func(l V, spread float64) float64 {
		half := view.add(l).unit()
		x := max(.0, n.dot(half))
		if x <= .05 {
			return 0
		}
		exponent := 2 / (rr*rr + spread)
		return math.Pow(x, exponent) * (1.6 + math.Sqrt(exponent)*.55)
	}
	gloss := V{.71, .88, 1.18}.mul(phong(rimDir, .029) * sat(n.dot(rimDir)))
	if ndl > 0 {
		gloss = gloss.add(s.sunColor.mul(phong(key, .013) * ndl))
	}
	gloss = gloss.add(V{.8, .92, 1.15}.mul(phong(fillDir, .11) * .37))
	c = c.add(gloss.had(refl))
	rd := r.d.add(n.mul(2 * incidence))
	sky := s.sky(rd, true)
	if bounces > 0 && m.Rough < .57 && (m.Metal > .15 || m.Rough <= .3) {
		bounce := tr.light(shoot(origin, rd), bounces-1, jitter, false)
		sky = sky.mix(bounce.color, sat(1-rr*3.8))
	}
	c = c.add(sky.had(refl).mul(1 - .74*m.Rough))
	c = c.add(m.Base.mul(m.Glow))
	if primary && s.Sky.Haze > 0 {
		c = c.mix(s.bottom, 1-math.Exp(-s.Sky.Haze*h.distance))
	}
	return pixel{c, h.distance, n}
}
func parallel(rows, workers int, work func(int)) {
	if workers == 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(rows, workers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				y := int(next.Add(1)) - 1
				if y >= rows {
					break
				}
				work(y)
			}
		}()
	}
	wg.Wait()
}

// Frame-buffer occlusion complements the exact ray-tested key shadow. Samples
// are reprojected into camera space so contact darkening follows model scale.
func (tr *tracer) occlusion(buf []pixel, x, y int) float64 {
	w, h := tr.o.Width, tr.o.Height
	a := buf[y*w+x]
	if a.depth <= 0 {
		return 1
	}
	l := tr.lens
	fx, fy := float64(x)+.5-float64(w)*.5, float64(y)+.5-float64(h)*.5
	center := l.direction(fx, fy).unit().mul(a.depth)
	sum := 0.
	radius := float64(h) * .048
	for i := 0; i < 16; i++ {
		t := (float64(i) + .5) / 16
		sn, cs := math.Sincos(float64(i) * 2.399963)
		dx, dy := int(math.Round(sn*(1+radius*t*t))), int(math.Round(cs*(1+radius*t*t)))
		xx, yy := x+dx, y+dy
		if xx < 0 || xx >= w || yy < 0 || yy >= h {
			continue
		}
		b := buf[yy*w+xx]
		if b.depth <= 0 {
			continue
		}
		d := l.direction(fx+float64(dx), fy+float64(dy)).unit().mul(b.depth).sub(center)
		distance := d.length()
		if distance < 1e-7 {
			continue
		}
		sum += sat(a.normal.dot(d)/distance-.07) * sat(1-distance/(a.depth*.065))
	}
	return max(.46, 1-sum*.145)
}
func encode(x float64) uint8 {
	// Gentle shoulder keeps diffuse whites bright without clipping the highlights.
	if x < 0 {
		x = 0
	}
	if x > .69 {
		x = .69 + .31*(1-1/(1+(x-.69)/.31))
	}
	return uint8(255*math.Pow(sat(x), 1/2.2) + .5)
}
func (s *Studio) render(t float64, o Options) (*image.RGBA, error) {
	aux := o.Pass == "mask" || o.Pass == "depth" || o.Pass == "normal"
	if aux {
		o.AO = false
	}
	if e := o.validate(); e != nil {
		return nil, e
	}
	camera, err := s.lens(t, o)
	if err != nil {
		return nil, err
	}
	tr := tracer{s, s.world(t), camera, o}
	w, h, aa := o.Width, o.Height, o.AA
	samples := aa * aa
	// A bounded set of subframe acceleration trees covers the exposure.
	// Reuse the spatial sample budget for motion and lens sampling.
	exposure := []tracer{tr}
	if samples > 1 && s.Camera.Shutter > 0 {
		slices := min(samples, 12)
		exposure = make([]tracer, slices)
		for i := range exposure {
			now := clamp(t+((float64(i)+.5)/float64(slices)-.5)*s.Camera.Shutter, 0, s.Seconds)
			lens, err := s.lens(now, o)
			if err != nil {
				return nil, err
			}
			exposure[i] = tracer{s, s.world(now), lens, o}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	var coverage []uint8
	if o.Pass == "cutout" {
		coverage = make([]uint8, w*h)
	}
	var buf []pixel
	if o.AO {
		buf = make([]pixel, w*h)
	}
	store := func(i int, c V) {
		j := i * 4
		if aux {
			out.Pix[j] = uint8(255*sat(c.X) + .5)
			out.Pix[j+1] = uint8(255*sat(c.Y) + .5)
			out.Pix[j+2] = uint8(255*sat(c.Z) + .5)
			out.Pix[j+3] = 255
			return
		}
		out.Pix[j] = encode(c.X)
		out.Pix[j+1] = encode(c.Y)
		out.Pix[j+2] = encode(c.Z)
		out.Pix[j+3] = 255
		if coverage != nil {
			alpha := int(coverage[i])
			for k := j; k < j+3; k++ {
				out.Pix[k] = byte((int(out.Pix[k])*alpha + 127) / 255)
			}
			out.Pix[j+3] = byte(alpha)
		}
	}
	parallel(h, o.Workers, func(y int) {
		for x := 0; x < w; x++ {
			var sum V
			var closest pixel
			covered := 0
			for j := 0; j < samples; j++ {
				u := (float64(j%aa) + .5) / float64(aa)
				v := (float64(j/aa) + .5) / float64(aa)
				ox, oy := float64(x)+u-float64(w)*.5, float64(y)+v-float64(h)*.5
				var apertureX, apertureY float64
				var jitter V
				if samples > 1 {
					a := uint32(y*w+x)*0x9e3779b1 + uint32(j)*0x51d7348d
					jitter = V{unitHash(a) - .5, unitHash(a+1) - .5, unitHash(a+2) - .5}.mul(2)
					if camera.aperture > 0 {
						sn, cs := math.Sincos(tau * unitHash(a+3))
						r := math.Sqrt((float64(j) + .5) / float64(samples))
						apertureX = sn * r
						apertureY = cs * r
					}
				}
				sample := &exposure[(j+int(hash(uint32(y*w+x))%uint32(len(exposure))))%len(exposure)]
				r := sample.lens.cast(ox, oy, apertureX, apertureY)
				if aux {
					hit := sample.world.trace(r, 1e12, false)
					if hit.index >= 0 {
						switch o.Pass {
						case "normal":
							sum = sum.add(hit.normal.add(one).mul(.5))
						case "depth":
							sum = sum.add(scalar(sample.lens.focus / (sample.lens.focus + hit.distance)))
						case "mask":
							sum = sum.add(one)
						}
					}
					continue
				}
				p := sample.light(r, o.Bounces, jitter, true)
				if coverage != nil && p.depth == 0 {
					continue
				}
				covered++
				sum = sum.add(p.color)
				if p.depth > 0 && (closest.depth == 0 || p.depth < closest.depth) {
					closest = p
				}
			}
			closest.color = sum.mul(1 / float64(samples))
			if coverage != nil {
				coverage[y*w+x] = uint8((255*covered + samples/2) / samples)
				closest.color = sum.mul(1 / float64(max(1, covered)))
			}
			if o.AO {
				buf[y*w+x] = closest
			} else {
				store(y*w+x, closest.color)
			}
		}
	})
	if o.AO {
		parallel(h, o.Workers, func(y int) {
			for x := 0; x < w; x++ {
				i := y*w + x
				store(i, buf[i].color.mul(tr.occlusion(buf, x, y)))
			}
		})
	}
	return out, nil
}
