package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Finish struct {
	Color              string
	Rough, Metal, Glow float64
}
type Material struct {
	Base               V
	Rough, Metal, Glow float64
}

var palette = map[string]Finish{
	"amber": {"#ff8824", .29, .18, 0}, "coral": {"#f34a42", .34, .08, 0},
	"porcelain": {"#fff4db", .30, .12, 0}, "graphite": {"#23344a", .42, .52, 0},
	"rubber": {"#172333", .65, .04, 0}, "glass": {"#081b2b", .2, .38, 0},
	"brass": {"#ecaa54", .23, .78, 0}, "steel": {"#92aabb", .24, .8, 0},
	"aqua": {"#47fafa", .24, .1, 1.3}, "lamp": {"#ffd185", .24, .1, 1.8},
	"teal": {"#128a9e", .32, .24, 0}, "slate": {"#1a344e", .46, .28, 0},
	"ink": {"#101e35", .58, .18, 0}, "snow": {"#fafaff", .36, .03, 0},
}

func linear(s string) (V, error) {
	if len(s) != 7 || s[0] != '#' {
		return V{}, fmt.Errorf("expected #RRGGBB, received %q", s)
	}
	hex, e := strconv.ParseUint(s[1:], 16, 24)
	if e != nil {
		return V{}, e
	}
	f := func(x uint64) float64 { return math.Pow(float64(x&255)/255, 2.2) }
	return V{f(hex >> 16), f(hex >> 8), f(hex)}, nil
}
func (f Finish) material() (Material, error) {
	c, err := linear(f.Color)
	if err != nil {
		return Material{}, err
	}
	if f.Metal < 0 || f.Metal > 1 || f.Rough < 0 || f.Rough > 1 || f.Glow < 0 || f.Glow > 100 {
		return Material{}, fmt.Errorf("rough and metal need 0..1, glow 0..100")
	}
	return Material{c, max(f.Rough, .04), f.Metal, f.Glow}, nil
}

type Key struct {
	T                       float64
	Pos, Rot, Scale, Target *V
	Fov                     float64
	Ease                    string
}
type Cue struct {
	T            float64
	Action, Face string
}
type Array struct {
	Count      int
	Turn, Step V
}
type Object struct {
	ID, Shape, Mat, File, Action, Face string
	Pos, Rot, Spin                     V
	Scale                              *V
	Keys                               []Key
	Cues                               []Cue
	Radius, Bevel                      float64
	Path                               []V
	Profile                            profile
	Array                              *Array
	Children                           []Object
	Joints                             map[string][]Key
	Morphs                             map[string][]MorphKey `json:",omitempty"`
	Visemes                            []VisemeKey           `json:",omitempty"`
	Attach                             string
	Person                             *Actor
	Seat, Hold                         string
	Travel, Until                      float64
	Look                               *V
	speech                             []take
}
type Camera struct {
	Pos, Target              *V
	Fov                      float64
	Keys                     []Key
	Aperture, Focus, Shutter float64
	Orbit                    V
}
type Light struct {
	Dir         V
	Color       string
	Power, Soft float64
}

// Practical is a soft local source, such as a dashboard, with a half-power radius.
type Practical struct {
	Pos           *V
	Color         string
	Power, Radius float64
}
type bounceLight struct {
	Pos, RGB [3]float64
	Radius   float64
}
type Env struct {
	Practicals  []Practical `json:",omitempty"`
	Top, Bottom string
	Stars       bool
	Haze        float64
	Key         *Light
}
type Scene struct {
	Width, Height, FPS, Detail int
	Seconds                    float64
	Camera                     Camera
	Sky                        Env
	Materials                  map[string]Finish
	Objects                    []Object
}
type node struct {
	name     string
	softToon bool
	mesh     *Mesh
	mat      Material
	pose     Pose
	move     func(float64, Pose) Pose
	kids     []*node
}

func (n *node) sample(t float64) Pose {
	if n.move != nil {
		return n.move(t, n.pose)
	}
	return n.pose
}
func (n *node) child(name string, p V) *node {
	c := &node{name: name, pose: at(p)}
	n.kids = append(n.kids, c)
	return c
}
func (n *node) rot(a V) *node                         { n.pose.R = a; return n }
func (n *node) size(v V) *node                        { n.pose.S = v; return n }
func (n *node) anim(f func(float64, Pose) Pose) *node { n.move = f; return n }
func (n *node) spin(v V) *node {
	return n.anim(func(t float64, p Pose) Pose { p.R = p.R.add(v.mul(t)); return p })
}

type Studio struct {
	Scene
	root                       *node
	skins                      []*skinRig
	imports                    []skinReport
	dir                        string
	library                    map[string]*Mesh
	paints                     map[string]Material
	top, bottom, sun, sunColor V
	soft                       float64
	practicals                 []bounceLight
	names                      map[string]bool
	count                      int
}

func (s *Studio) world(t float64) *World {
	w := &World{}
	posed := s.deformed(t, true)
	var boxes []bounds
	var visit func(*node, Transform)
	visit = func(n *node, parent Transform) {
		x := parent.compose(n.sample(t).matrix())
		if n.mesh != nil {
			m := n.mesh
			if current := posed[m]; current != nil {
				m = current
			}
			b := m.Box.transformed(x)
			w.items = append(w.items, Instance{m, x.inverse(), n.mat, b})
			boxes = append(boxes, b)
		}
		for _, c := range n.kids {
			visit(c, x)
		}
	}
	visit(s.root, identity)
	w.tree = accelerate(boxes, 2)
	return w
}
func validKeys(keys []Key, camera bool) error {
	for i, k := range keys {
		if k.T < 0 || i > 0 && k.T <= keys[i-1].T {
			return fmt.Errorf("key times must be nonnegative and strictly increasing")
		}
		if k.Scale != nil && k.Scale.low() < .0001 {
			return fmt.Errorf("scale must be positive")
		}
		if camera && (k.Rot != nil || k.Scale != nil) || !camera && (k.Target != nil || k.Fov != 0) {
			return fmt.Errorf("invalid channels for this track")
		}
		if k.Fov != 0 && (k.Fov < 1 || k.Fov > 160) {
			return fmt.Errorf("fov must be 1..160")
		}
		switch k.Ease {
		case "", "smooth", "linear", "cut":
		default:
			return fmt.Errorf("unknown easing %q", k.Ease)
		}
	}
	return nil
}

// Missing channels carry the last key forward. The arriving key controls easing.
func track(keys []Key, t float64, p Pose, target V, fov float64) (Pose, V, float64) {
	last := 0.
	for _, k := range keys {
		u := 1.
		if t < k.T {
			u = sat((t - last) / (k.T - last))
			switch k.Ease {
			case "cut":
				u = 0
			case "linear":
			default:
				u = smooth(u)
			}
		}
		if k.Pos != nil {
			p.P = p.P.mix(*k.Pos, u)
		}
		if k.Rot != nil {
			p.R = p.R.mix(*k.Rot, u)
		}
		if k.Scale != nil {
			p.S = p.S.mix(*k.Scale, u)
		}
		if k.Target != nil {
			target = target.mix(*k.Target, u)
		}
		if k.Fov != 0 {
			fov = mix(fov, k.Fov, u)
		}
		if t < k.T {
			break
		}
		last = k.T
	}
	return p, target, fov
}
func (s *Studio) camera(t float64) (V, V, float64) {
	c := s.Camera
	p, target, f := track(c.Keys, t, at(*c.Pos), *c.Target, c.Fov)
	if c.Orbit != (V{}) {
		p.P = target.add(euler(c.Orbit.mul(t)).rotate(p.P.sub(target)))
	}
	return p.P, target, f
}
func (s *Studio) material(name string) (Material, error) {
	if name == "" {
		name = "porcelain"
	}
	if m, ok := s.paints[name]; ok {
		return m, nil
	}
	if strings.HasPrefix(name, "#") {
		return (Finish{name, .45, 0, 0}).material()
	}
	return Material{}, fmt.Errorf("unknown material %q", name)
}
func (s *Studio) geometry(o Object) (*Mesh, error) {
	n := s.Detail
	key := fmt.Sprintf("%s:%g:%g:%s", o.Shape, o.Radius, o.Bevel, o.File)
	cache := o.Shape != "tube" && o.Shape != "lathe"
	if cache && s.library[key] != nil {
		return s.library[key], nil
	}
	if o.Bevel < 0 || o.Bevel >= .5 || o.Radius < 0 {
		return nil, fmt.Errorf("bevel needs [0,.5), radius must be nonnegative")
	}
	var m *Mesh
	switch o.Shape {
	case "sphere":
		m = ball(n)
	case "box":
		m = block(o.Bevel)
	case "cylinder":
		m = lathe(profile{{0, -.5}, {.47, -.5}, {.5, -.46}, {.5, .46}, {.47, .5}, {0, .5}}, n)
	case "cone":
		m = lathe(profile{{0, -.5}, {.5, -.5}, {0, .5}}, n)
	case "torus":
		r := o.Radius
		if r == 0 {
			r = .055
		}
		m = ring(r, n)
	case "lathe":
		if len(o.Profile) < 2 || len(o.Profile) > 4096 {
			return nil, fmt.Errorf("lathe needs 2..4096 [radius,y] points")
		}
		for _, p := range o.Profile {
			if p[0] < 0 || p[0] > 100000 || math.Abs(p[1]) > 100000 {
				return nil, fmt.Errorf("invalid radial profile")
			}
		}
		m = lathe(o.Profile, n)
	case "tube":
		if len(o.Path) < 2 || len(o.Path) > 10000 || o.Radius <= 0 {
			return nil, fmt.Errorf("tube needs 2..10000 path points and a positive radius")
		}
		for i := range o.Path {
			if o.Path[min(len(o.Path)-1, i+1)].sub(o.Path[max(0, i-1)]).length() < 1e-8 {
				return nil, fmt.Errorf("tube path reverses or repeats at %d", i)
			}
		}
		m = tube(o.Path, o.Radius, max(12, n/3))
	case "obj":
		var err error
		m, err = loadOBJ(s.dir, o.File)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown shape %q", o.Shape)
	}
	if len(m.Faces) == 0 {
		return nil, fmt.Errorf("empty geometry")
	}
	m.finish()
	if cache {
		s.library[key] = m
	}
	return m, nil
}
func (s *Studio) build(parent *node, o Object, depth int) error {
	s.count++
	if depth > 32 || s.count > 10000 {
		return fmt.Errorf("scene is too deeply nested or exceeds 10000 input nodes")
	}
	if o.Array != nil {
		group := *o.Array
		if group.Count < 1 || group.Count > 2048 {
			return fmt.Errorf("array count must be 1..2048")
		}
		anchor := parent.child(o.ID+" array", V{})
		o.Array = nil
		// Build one immutable subtree. Pivots share its meshes and timing.
		start := s.count
		prototype := &node{}
		if err := s.build(prototype, o, depth+1); err != nil {
			return err
		}
		s.count += (s.count - start) * (group.Count - 1)
		if s.count > 10000 {
			return fmt.Errorf("expanded array exceeds 10000 input nodes")
		}
		for i := 0; i < group.Count; i++ {
			k := float64(i)
			pivot := anchor.child(fmt.Sprintf("copy %d", i), group.Step.mul(k)).rot(group.Turn.mul(k))
			pivot.kids = prototype.kids
		}
		return nil
	}
	if o.ID == "" {
		o.ID = fmt.Sprintf("%s-%d", o.Shape, s.count)
	}
	if s.names[o.ID] {
		return fmt.Errorf("duplicate object id %q", o.ID)
	}
	s.names[o.ID] = true
	n := parent.child(o.ID, o.Pos).rot(o.Rot)
	if o.Scale != nil {
		if o.Scale.low() < .0001 {
			return fmt.Errorf("%s needs positive scale", o.ID)
		}
		n.size(*o.Scale)
	}
	if err := validKeys(o.Keys, false); err != nil {
		return fmt.Errorf("%s: %w", o.ID, err)
	}
	if len(o.Keys) > 0 || o.Spin != (V{}) {
		n.anim(func(t float64, p Pose) Pose {
			q, _, _ := track(o.Keys, t, p, V{}, 0)
			q.R = q.R.add(o.Spin.mul(t))
			return q
		})
	}
	if o.Shape != "person" && (o.Person != nil || o.Seat != "" || o.Hold != "" || o.Travel != 0 || o.Until != 0 || o.Look != nil) {
		return fmt.Errorf("%s: person attributes require a person", o.ID)
	}
	if o.Shape != "robot" && o.Shape != "person" && (o.Action != "" || o.Face != "" || len(o.Cues) > 0) {
		return fmt.Errorf("%s: acting cues require a robot", o.ID)
	}
	skinned := o.Shape == "glb" || o.Shape == "person" && o.File != ""
	if !skinned && (len(o.Morphs) > 0 || len(o.Visemes) > 0) {
		return fmt.Errorf("%s: face tracks require a skinned character file", o.ID)
	}
	var err error
	switch o.Shape {
	case "group":
	case "person", "glb":
		if skinned {
			err = s.character(n, o)
		} else {
			err = s.human(n, o)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", o.ID, err)
		}
	case "house", "sofa", "chair", "road", "car", "tree", "cup", "table", "lamp":
		if err = s.setPiece(n, o); err != nil {
			return fmt.Errorf("%s: %w", o.ID, err)
		}
	case "robot":
		if err = s.robot(n, o); err != nil {
			return fmt.Errorf("%s: %w", o.ID, err)
		}
	case "stage":
		s.stage(n)
	case "planet":
		s.planet(n)
	default:
		n.mat, err = s.material(o.Mat)
		if err != nil {
			return fmt.Errorf("%s: %w", o.ID, err)
		}
		n.mesh, err = s.geometry(o)
		if err != nil {
			return fmt.Errorf("%s: %w", o.ID, err)
		}
	}
	if depth == 0 && o.Attach != "" {
		return fmt.Errorf("%s: attachments need a parent", o.ID)
	}
	if !skinned && len(o.Joints) > 0 {
		for name, keys := range o.Joints {
			joint, err := uniqueNode(n, name)
			if err != nil {
				return fmt.Errorf("%s: %w", o.ID, err)
			}
			if len(keys) == 0 || len(keys) > 20000 || keys[len(keys)-1].T > s.Seconds {
				return fmt.Errorf("%s: invalid joint track length or time", name)
			}
			if err = validKeys(keys, false); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			base := joint.move
			joint.anim(func(t float64, p Pose) Pose {
				if base != nil {
					p = base(t, p)
				}
				delta, _, _ := track(keys, t, at(V{}), V{}, 0)
				p.P = p.P.add(delta.P)
				p.R = p.R.add(delta.R)
				p.S = p.S.had(delta.S)
				return p
			})
		}
	}
	for _, kid := range o.Children {
		mount := n
		if kid.Attach != "" {
			mount, err = uniqueNode(n, kid.Attach)
			if err != nil {
				return fmt.Errorf("mount %s: %w", kid.ID, err)
			}
		}
		if e := s.build(mount, kid, depth+1); e != nil {
			return e
		}
	}
	return nil
}

// Resolve a single named pivot, refusing ambiguity instead of picking a limb at random.
func uniqueNode(root *node, name string) (*node, error) {
	var found *node
	var walk func(*node) error
	walk = func(n *node) error {
		for _, child := range n.kids {
			if child.name == name {
				if found != nil {
					return fmt.Errorf("ambiguous pivot %q", name)
				}
				found = child
			}
			if e := walk(child); e != nil {
				return e
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, fmt.Errorf("unknown pivot %q", name)
	}
	return found, nil
}

func readScene(path string) (*Studio, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) > 16<<20 {
		return nil, fmt.Errorf("scene exceeds 16 MiB")
	}
	var spec Scene
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return nil, fmt.Errorf("scene JSON: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("extra data after scene")
	}
	return compile(spec, filepath.Dir(path))
}
func compile(spec Scene, dir string) (*Studio, error) {
	s := &Studio{Scene: spec, dir: dir, library: map[string]*Mesh{}, paints: map[string]Material{}, names: map[string]bool{}, root: &node{name: "Orbit Forge", pose: at(V{})}}
	if s.Width == 0 {
		s.Width = 960
	}
	if s.Height == 0 {
		s.Height = 540
	}
	if s.FPS == 0 {
		s.FPS = 24
	}
	if s.Seconds == 0 {
		s.Seconds = 4
	}
	if s.Detail == 0 {
		s.Detail = 48
	}
	if s.Detail < 12 || s.Detail > 256 || s.FPS < 1 || s.FPS > 240 || s.Seconds <= 0 || s.Seconds > 86400 {
		return nil, fmt.Errorf("use detail 12..256, fps 1..240 and duration up to 24 hours")
	}
	if len(s.Objects) == 0 {
		return nil, fmt.Errorf("add at least one object")
	}
	if s.Camera.Pos == nil {
		s.Camera.Pos = &V{2, 2.1, 7.4}
	}
	if s.Camera.Target == nil {
		s.Camera.Target = &V{0, 1.35, 0}
	}
	if s.Camera.Fov == 0 {
		s.Camera.Fov = 31
	}
	if s.Camera.Fov < 1 || s.Camera.Fov > 160 || s.Camera.Aperture < 0 || s.Camera.Focus < 0 || s.Camera.Shutter < 0 || s.Camera.Shutter > 1 {
		return nil, fmt.Errorf("invalid lens parameters")
	}
	if err := validKeys(s.Camera.Keys, true); err != nil {
		return nil, err
	}
	if s.Sky.Top == "" {
		s.Sky.Top = "#071427"
	}
	if s.Sky.Bottom == "" {
		s.Sky.Bottom = "#287088"
	}
	var err error
	s.top, err = linear(s.Sky.Top)
	if err != nil {
		return nil, err
	}
	s.bottom, err = linear(s.Sky.Bottom)
	if err != nil {
		return nil, err
	}
	light := s.Sky.Key
	if light == nil {
		light = &Light{V{-3, 5, 4}, "#ffe7c9", 1.4, .07}
	}
	if light.Dir.length() < 1e-8 || light.Power < 0 || light.Soft < 0 || s.Sky.Haze < 0 {
		return nil, fmt.Errorf("invalid light direction, power, softness or haze")
	}
	if light.Color == "" {
		light.Color = "#ffffff"
	}
	s.sunColor, err = linear(light.Color)
	if err != nil {
		return nil, err
	}
	s.sunColor = s.sunColor.mul(light.Power)
	s.sun = light.Dir.unit()
	s.soft = light.Soft
	if len(s.Sky.Practicals) > 4 {
		return nil, fmt.Errorf("sky supports up to four practical lights")
	}
	for i, p := range s.Sky.Practicals {
		rgb, err := linear(p.Color)
		if err != nil || p.Pos == nil || p.Radius < .001 || p.Radius > 10000 || p.Power <= 0 || p.Power > 100 {
			return nil, fmt.Errorf("sky practical %d needs a position, RGB color, radius .001..10000 and power in (0,100]", i)
		}
		s.practicals = append(s.practicals, bounceLight{p.Pos.arr(), rgb.mul(p.Power).arr(), p.Radius})
	}
	for k, v := range palette {
		s.paints[k], _ = v.material()
	}
	for k, v := range s.Materials {
		m, err := v.material()
		if err != nil {
			return nil, fmt.Errorf("material %s: %w", k, err)
		}
		s.paints[k] = m
	}
	if err := bindSeats(s); err != nil {
		return nil, err
	}
	for _, o := range s.Objects {
		if err := s.build(s.root, o, 0); err != nil {
			return nil, err
		}
	}
	if len(s.world(0).items) == 0 {
		return nil, fmt.Errorf("scene contains no renderable geometry")
	}
	for _, k := range append([]Key{{}}, s.Camera.Keys...) {
		a, b, _ := s.camera(k.T)
		if a == b {
			return nil, fmt.Errorf("camera coincides with target at %.4gs", k.T)
		}
	}
	return s, nil
}
