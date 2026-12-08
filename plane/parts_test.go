package plane_test

import (
	"math"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// quarters are an area's four parts, cut through its middle
func quarters(a geom.AABB) []geom.AABB {
	mid := geom.NewVec((a.TopLeft.X+a.BottomRight.X)/2, (a.TopLeft.Y+a.BottomRight.Y)/2)
	return []geom.AABB{
		geom.NewAABB(a.TopLeft, mid),
		geom.NewAABB(geom.NewVec(mid.X, a.TopLeft.Y), geom.NewVec(a.BottomRight.X, mid.Y)),
		geom.NewAABB(geom.NewVec(a.TopLeft.X, mid.Y), geom.NewVec(mid.X, a.BottomRight.Y)),
		geom.NewAABB(mid, a.BottomRight),
	}
}

func kept(points []plane.Point) map[geom.Vec]plane.Point {
	out := map[geom.Vec]plane.Point{}
	for _, pt := range points {
		out[pt.At] = pt
	}
	return out
}

func TestAReliefBuiltInPartsIsTheReliefBuiltWhole(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(-40, 24), geom.NewVec(472, 536))
	for name, points := range map[string]func(geom.AABB) []plane.Point{
		"the relief": func(a geom.AABB) []plane.Point {
			return plane.Relief(a, apart, 7, hills, rungs)
		},
		"its sparser rungs": func(a geom.AABB) []plane.Point {
			return plane.Coarse(a, apart, 7, hills, rungs, 3)
		},
		"a fill": func(a geom.AABB) []plane.Point {
			return plane.Fill(a, apart, 7, hills, ladder...)
		},
	} {
		whole := kept(points(over))
		parts := 0
		for _, q := range quarters(over) {
			for _, pt := range points(q) {
				parts++
				if w, ok := whole[pt.At]; !ok || w != pt {
					t.Fatalf("%s: the point at %v is %+v in a part, %+v in the whole (%v)", name,
						pt.At, pt, w, ok)
				}
			}
		}
		if parts != len(whole) || parts == 0 {
			t.Errorf("%s: %d points in the parts, %d in the whole", name, parts, len(whole))
		}
	}
}

func TestTheSparserRungsAreTheReliefsOwnPoints(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 512))
	whole := kept(plane.Relief(over, apart, 7, hills, rungs))
	coarse := plane.Coarse(over, apart, 7, hills, rungs, 3)
	if len(coarse) == 0 || len(coarse)*16 > len(whole) {
		t.Fatalf("%d of the relief's %d points are of its rungs from the third", len(coarse),
			len(whole))
	}
	last := 0
	for _, pt := range coarse {
		w, ok := whole[pt.At]
		if !ok || w.Height != pt.Height {
			t.Fatalf("the point at %v of the sparser rungs is not the relief's", pt.At)
		}
		if math.IsInf(float64(pt.Keep), 1) {
			last++
			if !math.IsInf(float64(w.Keep), 1) {
				t.Fatalf("the point at %v stands at any tolerance far off, not near", pt.At)
			}
		}
	}
	if last == 0 {
		t.Error("none of the sparser rungs' points stands at any tolerance")
	}
}

func TestTerrainLaidInPartsIsTheTerrainLaidWhole(t *testing.T) {
	path := roadPath()
	whole := ground(area, hills)
	layRoad(whole, path, hills)
	whole.Update(math.MaxInt)

	parts := plane.New(area, side, game)
	parts.Show(area, 0)
	qs := quarters(area)
	put := func(k int) {
		parts.Put(plane.TerrainPart(uint64(k)), plane.Relief(qs[k], apart, 7, hills, rungs)...)
	}
	// two parts before the road masks them, two after
	put(0)
	put(3)
	layRoad(parts, path, hills)
	put(1)
	put(2)
	parts.Update(math.MaxInt)
	sameGame(t, gameShapes(parts), gameShapes(whole), false)
	sameView(t, viewShapes(parts), viewShapes(whole))

	// a part taken away and laid again, under the mask as it was
	parts.Remove(plane.TerrainPart(1))
	parts.Update(math.MaxInt)
	if len(gameShapes(parts)) >= len(gameShapes(whole)) {
		t.Fatal("a part taken away left its cells")
	}
	put(1)
	parts.Update(math.MaxInt)
	sameGame(t, gameShapes(parts), gameShapes(whole), false)
	sameView(t, viewShapes(parts), viewShapes(whole))

	// the road gone, every part shows what it hid
	parts.Remove(1)
	parts.Update(math.MaxInt)
	bare := ground(area, hills)
	sameGame(t, gameShapes(parts), gameShapes(bare), false)
	sameView(t, viewShapes(parts), viewShapes(bare))
}

func TestWhatTwoMasksHideStaysHiddenAsOneGoes(t *testing.T) {
	path := roadPath()
	once := ground(area, hills)
	once.Mask(1, corridor(path, 3*lane+margin))
	once.Update(math.MaxInt)

	twice := ground(area, hills)
	twice.Mask(1, corridor(path, 3*lane+margin))
	twice.Mask(2, corridor(path[:len(path)/2], 5*lane+margin))
	twice.Update(math.MaxInt)
	if len(gameShapes(twice)) >= len(gameShapes(once)) {
		t.Fatal("the wider mask hid nothing more")
	}
	twice.Remove(2)
	twice.Update(math.MaxInt)
	sameGame(t, gameShapes(twice), gameShapes(once), false)
	sameView(t, viewShapes(twice), viewShapes(once))
}

func TestALineCutInTwoWithALeadIsTheLineWhole(t *testing.T) {
	// a straight road cut across at its middle, a lead either side of the cut
	const lead = 3.5
	var path []geom.Vec
	for x := float32(10); x <= 150; x += 2 {
		path = append(path, geom.NewVec(x, 50))
	}
	line := plane.Line{
		Spacing: far, Fine: lane, Within: within, Offsets: rows, Height: hills, Step: 1,
	}
	p := ground(area, hills)
	p.Mask(1, corridor(path, 3*lane+margin))
	mid := len(path) / 2
	line.Path, line.Tail = path[:mid+1], lead
	west := line.Points()
	line.Path, line.Tail, line.Head = path[mid:], 0, lead
	east := line.Points()
	p.Put(1, west...)
	p.Put(2, east...)
	p.Update(math.MaxInt)
	// the rows stand across the cut from each other: every cell's edge there lies on it
	cut := path[mid].X
	met := 0
	p.Walk(area, func(c plane.Cell) {
		if c.Step != 1 || c.At.X < cut-lead || c.At.X > cut+lead {
			return
		}
		for k, v := range c.Poly {
			w := c.Poly[(k+1)%len(c.Poly)]
			// between the rows alone: past the outer ones the terrain shapes the cells
			inner := func(u geom.Vec) bool { return math.Abs(float64(u.Y-50)) <= 3*lane }
			if c.Edged[k] && (c.Over[k].X-cut)*(c.At.X-cut) < 0 && inner(v) && inner(w) {
				met++
				if math.Abs(float64(v.X-cut)) > 2e-3 || math.Abs(float64(w.X-cut)) > 2e-3 {
					t.Fatalf("the edge from %v to %v across the cut at x %g is off it", v, w, cut)
				}
			}
		}
	})
	if met < len(rows) {
		t.Fatalf("%d edges lie across the cut, want one a row at least", met)
	}
}
