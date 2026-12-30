package main

import (
	"flag"
	"math"
	"path/filepath"
	"testing"
)

var seatFilm = flag.String("story-seat-film", "", "optional compiled birthday story with the thanks shot")

// Test the deformed trouser surface, not just the actor origin. The shins
// must clear the front of the wooden frame throughout the descent.
func TestStorySeatClearance(t *testing.T) {
	if *seatFilm == "" {
		t.Skip("use -story-seat-film with the compiled birthday story")
	}
	f, err := loadFilm(*seatFilm)
	required(t, err)
	set, ok := f.Sets["thanks"]
	if !ok {
		t.Fatal("missing thanks set")
	}
	var shot Shot
	for _, cut := range f.Shots {
		if cut.ID == "thanks" {
			shot = cut
		}
	}
	if len(shot.People) != 1 {
		t.Fatal("expected one actor")
	}
	actor := shot.People[0]
	actor.Shape = "person"
	s, err := compile(Scene{Seconds: shot.Seconds, FPS: f.FPS, Camera: shot.Camera, Sky: set.Sky,
		Materials: f.Materials, Objects: append(set.Objects, actor)}, filepath.Dir(*seatFilm))
	required(t, err)
	if len(s.skins) != 1 || len(s.skins[0].parts) < 5 {
		t.Fatal("expected dressed actor")
	}
	var seat Object
	for _, o := range set.Objects {
		if o.ID == "stool" {
			seat = o
		}
	}
	if len(seat.Children) < 2 || seat.Children[1].Scale == nil {
		t.Fatal("missing seat frame")
	}
	pan := seat.Children[1]
	rig := s.skins[0]
	worst, through, contact := 0., 0, math.Inf(1)
	for i := 0; i < int(shot.Seconds*float64(f.FPS)); i++ {
		now := float64(i) / float64(f.FPS)
		base := at(actor.Pos)
		base.S = *actor.Scale
		body, _, _ := track(actor.Keys, now, base, V{}, 0)
		chair, _, _ := track(seat.Keys, now, at(seat.Pos), V{}, 0)
		local := chair.matrix().inverse().compose(body.matrix())
		pants := rig.parts[3].pose(rig.palette(now), rig.expression(now), false)
		for _, v := range pants.Vert {
			d := local.point(v.P).sub(pan.Pos)
			if math.Abs(d.X) > pan.Scale.X*.5 || math.Abs(d.Z) > pan.Scale.Z*.5 {
				continue
			}
			gap := d.Y - pan.Scale.Y*.5
			worst = max(worst, -gap)
			if gap < -pan.Scale.Y {
				through++
			}
			if now >= 4 && math.Abs(d.Z) < .065 {
				contact = min(contact, gap)
			}
		}
	}
	t.Logf("seat centre gap %.2f mm, max cushion compression %.2f mm, vertices through frame %d", contact*1000, worst*1000, through)
	if through > 0 || worst > .022 || math.Abs(contact) > .012 {
		t.Error("unsupported pelvis or legs crossing seat")
	}
}
