package plane_test

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const (
	ribbon plane.Origin = 6
	beside plane.Origin = 7
)

// layTwice lays a straight road in full for the fine tolerances and as a ribbon for the coarse
func layTwice(p *plane.Plane) {
	var path []geom.Vec
	for x := float32(0); x <= 160; x += 2 {
		path = append(path, geom.NewVec(x, 50))
	}
	p.Mask(lanes, corridor(path, 3*lane+margin))
	full := plane.Line{
		Path: path, Spacing: far, Fine: lane, Reach: 3.5 * lane, Height: hills,
		Keep: 1, Detail: 0.25,
	}
	full.Offsets, full.Step = []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane}, 1
	p.Lay(lanes, full)
	full.Step, full.Lift = 0, 0.15
	full.Offsets = []float32{-2.5 * lane, 2.5 * lane, -3.5 * lane, 3.5 * lane}
	p.Lay(walk, full)
	plain := plane.Line{Path: path, Spacing: 2 * far, Reach: 3 * lane, Height: hills, From: 1.5}
	plain.Offsets = []float32{-lane, lane}
	p.Lay(ribbon, plain)
	plain.Offsets = []float32{-3 * lane, 3 * lane}
	p.Lay(beside, plain)
}

func TestARoadShowsInFullNearAndAsARibbonFar(t *testing.T) {
	p := plane.New(area, side, game)
	fine := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(80, 100))
	coarse := geom.NewAABB(geom.NewVec(80, 0), geom.NewVec(160, 100))
	p.Show(fine, 0)
	p.Show(coarse, 4)
	p.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, rungs)...)
	layTwice(p)
	p.Update(math.MaxInt)

	type cellOf struct {
		drawn
		step uint32
	}
	cells := map[geom.Vec]cellOf{}
	full, plain := 0, 0
	p.Walk(area, func(c plane.Cell) {
		cells[c.At] = cellOf{drawn{slices.Clone(c.Poly), slices.Clone(c.Heights)}, c.Step}
		switch c.Origin {
		case lanes, walk:
			full++
			if c.At.X > 80 {
				t.Fatalf("a cell of the full road at %v, where the ground is shown coarsely", c.At)
			}
		case ribbon, beside:
			plain++
			if c.At.X < 80 {
				t.Fatalf("a cell of the ribbon at %v, where the ground is shown finely", c.At)
			}
		}
	})
	if full == 0 || plain == 0 || plain >= full {
		t.Fatalf("%d cells of the full road, %d of the ribbon", full, plain)
	}
	inGame := 0
	p.Each(func(c uid.UID64) {
		_, at, o := p.Outline(c)
		if o == ribbon || o == beside {
			t.Fatalf("the ribbon's cell at %v is the game's", at)
		}
		if o == lanes {
			inGame++
		}
	})
	if inGame == 0 {
		t.Fatal("the game holds no lane")
	}
	// no crack anywhere, the place the two meet among them, but down a kerb
	near := func(a, b geom.Vec) bool {
		return math.Abs(float64(a.X-b.X)) < 0.003 && math.Abs(float64(a.Y-b.Y)) < 0.003
	}
	p.Walk(area, func(c plane.Cell) {
		for k := range c.Poly {
			other, ok := cells[c.Over[k]]
			if !c.Edged[k] || !ok || other.step != c.Step {
				continue
			}
			u, v := c.Poly[k], c.Poly[(k+1)%len(c.Poly)]
			hu, hv := c.Heights[k], c.Heights[(k+1)%len(c.Poly)]
			met := false
			for m := range other.poly {
				a, b := other.poly[m], other.poly[(m+1)%len(other.poly)]
				if near(a, v) && near(b, u) {
					ha, hb := other.heights[m], other.heights[(m+1)%len(other.poly)]
					met = math.Abs(float64(ha-hv)) < 0.002 && math.Abs(float64(hb-hu)) < 0.002
				}
			}
			if !met {
				t.Fatalf("a crack by the cell at %v, across from %v", c.At, c.Over[k])
			}
		}
	})
	t.Logf("the view's cells of the road: %d in full over 80 m, %d as a ribbon over 80 m; "+
		"the game's lanes %d", full, plain, inGame)

	// shown finely after all: what changed lies in the boxes said to
	before := viewShapes(p)
	p.Show(coarse, 0)
	ch := p.Update(math.MaxInt)
	after := viewShapes(p)
	within := func(at geom.Vec) bool {
		for _, b := range ch.Redrawn {
			if at.X >= b.TopLeft.X && at.X <= b.BottomRight.X &&
				at.Y >= b.TopLeft.Y && at.Y <= b.BottomRight.Y {
				return true
			}
		}
		return false
	}
	changed := 0
	for at, a := range after {
		b, ok := before[at]
		if ok && slices.Equal(a.poly, b.poly) && slices.Equal(a.heights, b.heights) {
			continue
		}
		changed++
		if !within(at) {
			t.Fatalf("the cell at %v changed outside every box redrawn", at)
		}
	}
	for at := range before {
		if _, ok := after[at]; !ok && !within(at) {
			t.Fatalf("the cell at %v went outside every box redrawn", at)
		}
	}
	if changed == 0 {
		t.Fatal("nothing changed")
	}
}
