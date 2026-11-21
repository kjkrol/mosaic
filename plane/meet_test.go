package plane_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const (
	lanes  plane.Origin = 1
	walk   plane.Origin = 2
	verge  plane.Origin = 3
	hub    plane.Origin = 4
	radius              = 8.0
	// how long a road's last stretch is, and the kerb's first past its end
	lead = 3.5
	// how far the game's kerb may stray from a corner's arc, a few cells taking it in
	loose = 0.5
	reach = 45.0
)

var (
	centre    = geom.NewVec(80, 50)
	junctions = map[string][]float64{
		"crossing":      {0, 90, 180, 270},
		"skew crossing": {0, 60, 180, 240},
		"side road":     {0, 180, 270},
		"fork":          {90, 210, 330},
	}
)

func way(deg float64) geom.Vec {
	a := deg * math.Pi / 180
	return geom.NewVec(float32(math.Cos(a)), float32(math.Sin(a)))
}

func off(from, d geom.Vec, forth, aside float32) geom.Vec {
	return geom.NewVec(from.X+d.X*forth-d.Y*aside, from.Y+d.Y*forth+d.X*aside)
}

// layJunction lays roads of four lanes, a pavement and a verge meeting at the centre: each
// arm to its end, the kerbs round the corners, the ground between them
func layJunction(
	p *plane.Plane, degs []float64, tolerance, smooth float32, height func(geom.Vec) float32,
) plane.Meeting {
	arms := make([]plane.Arm, len(degs))
	for k, deg := range degs {
		arms[k] = plane.Arm{Away: way(deg), Half: 2 * lane}
	}
	m := plane.Meet(centre, arms, radius, lead)
	line := plane.Line{
		Spacing: far, Fine: lane, Within: tolerance, Smooth: smooth, Height: height, Tail: lead,
	}
	for k, arm := range arms {
		var path []geom.Vec
		for s := float32(reach); s > m.Ends[k]; s -= 2 {
			path = append(path, off(centre, arm.Away, s, 0))
		}
		path = append(path, off(centre, arm.Away, m.Ends[k], 0))
		p.Mask(lanes, corridor(path, 3*lane+margin))
		l := line
		l.Path, l.Reach = path, 3.5*lane
		l.Offsets, l.Step = []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane}, 1
		p.Lay(lanes, l)
		l.Step, l.Lift = 0, 0.15
		l.Offsets = []float32{-2.5 * lane, 2.5 * lane}
		p.Lay(walk, l)
		l.Offsets = []float32{-3.5 * lane, 3.5 * lane}
		p.Lay(verge, l)
		// across its end from the lanes that run beside no kerb
		for _, aside := range []float32{-0.5 * lane, 0.5 * lane} {
			at := off(centre, arm.Away, m.Ends[k]-lead/2, aside)
			pt := plane.Point{At: at, Keep: float32(math.Inf(1)), Step: 1}
			if height != nil {
				pt.Height = height(at)
			}
			p.Put(hub, pt)
		}
	}
	for k, path := range m.Corners {
		p.Mask(hub, m.Block(k, 2*lane+margin))
		l := line
		l.Path, l.Head, l.Reach = path, lead, 1.5*lane
		l.Offsets, l.Step = []float32{0.5 * lane}, 1
		p.Lay(hub, l)
		l.Step, l.Lift = 0, 0.15
		l.Offsets = []float32{-0.5 * lane}
		p.Lay(walk, l)
		l.Offsets = []float32{-1.5 * lane}
		p.Lay(verge, l)
	}
	outline := m.Outline()
	lo, hi := outline[0], outline[0]
	for _, v := range outline {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	fill := plane.Fill(geom.NewAABB(lo, hi), 2.5, 11, height, 0, game)
	for k := range fill {
		fill[k].Step = 1
	}
	p.Put(hub, p.Inside(outline, fill, game)...)
	return m
}

// walked calls fn every quarter of a metre along a path, short of its ends, with the way
// to its left there
func walked(path []geom.Vec, fn func(at, left geom.Vec)) {
	var total float64
	for k := 1; k < len(path); k++ {
		total += math.Hypot(float64(path[k].X-path[k-1].X), float64(path[k].Y-path[k-1].Y))
	}
	next, done := 0.25, 0.0
	for k := 1; k < len(path); k++ {
		a, b := path[k-1], path[k]
		l := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
		if l == 0 {
			continue
		}
		d := geom.NewVec((b.X-a.X)/float32(l), (b.Y-a.Y)/float32(l))
		for ; next <= done+l && next < total-0.2; next += 0.25 {
			fn(off(a, d, float32(next-done), 0), geom.NewVec(-d.Y, d.X))
		}
		done += l
	}
}

func originAt(p *plane.Plane, at geom.Vec) (plane.Origin, geom.Vec) {
	c, _ := p.CellAt(at)
	_, pt, o := p.Outline(c)
	return o, pt
}

func checkJunction(t *testing.T, p *plane.Plane, m plane.Meeting, degs []float64, tol float32) {
	t.Helper()
	// the kerb and the pavement's outer line, all the way round every corner
	for k, path := range m.Corners {
		walked(path, func(at, left geom.Vec) {
			for _, probe := range []struct {
				aside float32
				want  plane.Origin
			}{{tol, hub}, {-tol, walk}, {-lane + tol, walk}, {-lane - tol, verge}} {
				q := off(at, left, 0, 0)
				q = geom.NewVec(q.X+left.X*probe.aside, q.Y+left.Y*probe.aside)
				if o, pt := originAt(p, q); o != probe.want {
					t.Fatalf("corner %d at %v, %v m off the kerb: the cell of %v, origin %d, want %d",
						k, at, probe.aside, pt, o, probe.want)
				}
			}
		})
	}
	for k, deg := range degs {
		d := way(deg)
		end := m.Ends[k]
		// the line a road ends at: its lanes one side, the meeting's ground the other
		for aside := -2*lane + 0.1; aside < 2*lane; aside += 0.25 {
			if o, pt := originAt(p, off(centre, d, end+0.01, float32(aside))); o != lanes {
				t.Fatalf("arm %d: before its end at %v the cell of %v, origin %d", k, aside, pt, o)
			}
			if o, pt := originAt(p, off(centre, d, end-0.01, float32(aside))); o != hub {
				t.Fatalf("arm %d: past its end at %v the cell of %v, origin %d", k, aside, pt, o)
			}
		}
		// its lines whole up to that end
		for j := -3; j <= 3; j++ {
			for s := end + 0.05; s < reach-13; s += 0.25 {
				for _, side := range []float32{-1, 1} {
					row := float32(j)*lane + side*lane/2
					want := verge
					switch a := math.Abs(float64(row)); {
					case a < 2*lane:
						want = lanes
					case a < 3*lane:
						want = walk
					}
					o, pt := originAt(p, off(centre, d, s, float32(j)*lane+side*0.01))
					got := (pt.X-centre.X)*-d.Y + (pt.Y-centre.Y)*d.X
					if o != want || math.Abs(float64(got-row)) > 0.003 {
						t.Fatalf("arm %d, %v m out: by the line %d the cell of %v, origin %d",
							k, s, j, pt, o)
					}
				}
			}
		}
	}
}

func TestRoadsMeetWithEveryLineWhole(t *testing.T) {
	for name, degs := range junctions {
		t.Run(name, func(t *testing.T) {
			p := ground(area, hills)
			games, views := gameShapes(p), viewShapes(p)
			before := p.Cells()
			m := layJunction(p, degs, loose, within, hills)
			p.Update(math.MaxInt)
			checkJunction(t, p, m, degs, loose+0.01)
			count := map[plane.Origin]int{}
			p.Each(func(c uid.UID64) {
				_, _, o := p.Outline(c)
				count[o]++
			})
			t.Logf("the game's cells %d → %d: lanes %d, pavement %d, verge %d, the meeting's %d; "+
				"the view's %d", before, p.Cells(), count[lanes], count[walk], count[verge],
				count[hub], p.Drawn())
			for _, o := range []plane.Origin{lanes, walk, verge, hub} {
				p.Remove(o)
			}
			p.Update(math.MaxInt)
			sameGame(t, gameShapes(p), games, true)
			sameView(t, viewShapes(p), views)
		})
	}
}

func TestAKerbGoesRoundACornerAsAStep(t *testing.T) {
	p := plane.New(area, side, game)
	p.Show(area, 0)
	m := layJunction(p, junctions["skew crossing"], loose, within, nil)
	p.Update(math.MaxInt)
	for _, path := range m.Corners {
		walked(path, func(at, left geom.Vec) {
			const aside = within + 0.01
			low, _ := p.HeightAt(geom.NewVec(at.X+left.X*aside, at.Y+left.Y*aside))
			high, _ := p.HeightAt(geom.NewVec(at.X-left.X*aside, at.Y-left.Y*aside))
			if low != 0 || high != 0.15 {
				t.Fatalf("at %v the road stands at %v and the pavement at %v", at, low, high)
			}
		})
	}
}
