package main

import (
	"fmt"
	"math"
	"path/filepath"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const hub = plane.Origin(4)

func off(from, d geom.Vec, forth, aside float32) geom.Vec {
	return geom.NewVec(from.X+d.X*forth-d.Y*aside, from.Y+d.Y*forth+d.X*aside)
}

// meet lays roads meeting at the plane's middle, leaving it the ways the degrees say
func meet(p *plane.Plane, degs []float64, within, lead float32, verges int) {
	const (
		radius = 8
		reach  = 45
	)
	centre := geom.NewVec(80, 50)
	arms := make([]plane.Arm, len(degs))
	for k, deg := range degs {
		a := deg * math.Pi / 180
		arms[k] = plane.Arm{
			Away: geom.NewVec(float32(math.Cos(a)), float32(math.Sin(a))),
			Half: 2 * lane,
		}
	}
	m := plane.Meet(centre, arms, radius, lead)
	line := plane.Line{
		Spacing: 12, Fine: lane, Within: within, Smooth: 0.05, Height: grade, Tail: lead,
	}
	for k, arm := range arms {
		var pth []geom.Vec
		for s := float32(reach); s > m.Ends[k]; s -= 2 {
			pth = append(pth, off(centre, arm.Away, s, 0))
		}
		pth = append(pth, off(centre, arm.Away, m.Ends[k], 0))
		p.Mask(road, corridor(pth, 3*lane+6.5))
		l := line
		l.Path, l.Reach = pth, 4.5*lane
		l.Offsets, l.Step = []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane}, 1
		p.Lay(road, l)
		l.Step, l.Lift = 0, 0.15
		l.Offsets = []float32{-2.5 * lane, 2.5 * lane}
		p.Lay(walk, l)
		l.Offsets, l.Drawn = []float32{-3.5 * lane, 3.5 * lane}, verges == vergeDrawn
		p.Lay(verge, l)
		if verges == vergeClosed {
			l.Offsets, l.Lift, l.Height = []float32{-4.5 * lane, 4.5 * lane}, 0, hills
			p.Lay(bank, l)
		}
		for _, aside := range []float32{-0.5 * lane, 0.5 * lane} {
			at := off(centre, arm.Away, m.Ends[k]-lead/2, aside)
			p.Put(hub, plane.Point{
				At: at, Height: grade(at), Keep: float32(math.Inf(1)), Step: 1,
			})
		}
	}
	for k, pth := range m.Corners {
		p.Mask(hub, m.Block(k, 2*lane+6.5))
		l := line
		l.Path, l.Head, l.Reach = pth, lead, 1.5*lane
		l.Offsets, l.Step = []float32{0.5 * lane}, 1
		p.Lay(hub, l)
		l.Step, l.Lift = 0, 0.15
		l.Offsets = []float32{-0.5 * lane}
		p.Lay(walk, l)
		l.Offsets, l.Drawn = []float32{-1.5 * lane}, verges == vergeDrawn
		p.Lay(verge, l)
	}
	outline := m.Outline()
	lo, hi := outline[0], outline[0]
	for _, v := range outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	fill := plane.Fill(geom.NewAABB(lo, hi), 2.5, 11, grade, 0, game)
	for k := range fill {
		fill[k].Step = 1
	}
	p.Put(hub, p.Inside(outline, fill, game)...)
}

func junctions(out string) {
	close := geom.NewAABB(geom.NewVec(45, 22), geom.NewVec(115, 78))
	for _, j := range []struct {
		name   string
		degs   []float64
		within float32
		lead   float32
	}{
		{"7-crossing", []float64{0, 90, 180, 270}, 0.5, 3.5},
		{"8-skew", []float64{0, 60, 180, 240}, 0.5, 3.5},
		{"9-side-road", []float64{0, 180, 270}, 0.5, 3.5},
		{"10-crossing-fine", []float64{0, 90, 180, 270}, 0.05, 1.4},
	} {
		p := plane.New(area, side, game)
		p.Show(area, 0)
		p.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, 6)...)
		p.Update(math.MaxInt)
		before := p.Cells()
		t := time.Now()
		meet(p, j.degs, j.within, j.lead, vergeKept)
		ch := p.Update(math.MaxInt)
		fmt.Printf("%s (the game's kerbs within %.2f m): %v; the game's cells %d → %d, worked out %d of "+
			"the game's and %d of the view's\n", j.name, j.within,
			time.Since(t).Round(time.Microsecond), before, p.Cells(), ch.Rebuilt, ch.Drawn)
		drawGame(p, filepath.Join(out, j.name+"-game.svg"), close, 16)
		drawView(p, filepath.Join(out, j.name+"-view.svg"), close, 16)
		oblique(p.Surface(area, paint), filepath.Join(out, j.name+"-surface.svg"))
	}
}

// verges draws a road and a crossing with the ground beside the pavement laid each way
func verges(out string) {
	close := geom.NewAABB(geom.NewVec(45, 22), geom.NewVec(115, 78))
	for _, v := range []struct {
		name string
		how  int
	}{
		{"a-verge-kept", vergeKept}, {"b-verge-drawn", vergeDrawn},
		{"c-verge-closed", vergeClosed}, {"d-verge-as-ground", vergeKept},
	} {
		for _, crossing := range []bool{false, true} {
			p := plane.New(area, side, game)
			p.Show(area, 0)
			p.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, 6)...)
			p.Update(math.MaxInt)
			before, name, view := p.Cells(), v.name+"-road", area
			if crossing {
				meet(p, []float64{0, 90, 180, 270}, 0.5, 3.5, v.how)
				name, view = v.name+"-crossing", close
			} else {
				lay(p, v.how)
			}
			p.Update(math.MaxInt)
			count := map[plane.Origin]int{}
			p.Each(func(c uid.UID64) {
				_, _, o := p.Outline(c)
				count[o]++
			})
			fmt.Printf("%s: the game's cells %d → %d; lanes %d, pavement %d, verge %d, bank %d, "+
				"meeting %d, terrain %d\n", name, before, p.Cells(), count[road], count[walk],
				count[verge], count[bank], count[hub], count[plane.Terrain])
			scale := 8.0
			if crossing {
				scale = 16
			}
			vergeIsGround = v.name == "d-verge-as-ground"
			drawGame(p, filepath.Join(out, name+"-game.svg"), view, scale)
			vergeIsGround = false
			drawView(p, filepath.Join(out, name+"-view.svg"), view, scale)
		}
	}
}
