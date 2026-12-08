package plane_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const (
	apart = 2.0
	side  = 10.0
	game  = 1.0
	lane  = 3.5
	// the game's rows: as far apart as this on a straight, their edges this near a bend's curve
	far    = 12.0
	within = 0.05
	// how far past the pavement's outer line the terrain's points give way: a place on that
	// line half a cell along from its points must still be nearer them than the terrain
	margin = 6.5
)

var (
	area   = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(160, 100))
	ladder = []float32{0, 0.5, 1, 2}
	rungs  = 6
	rows   = []float32{
		-3.5 * lane, -2.5 * lane, -1.5 * lane, -0.5 * lane,
		0.5 * lane, 1.5 * lane, 2.5 * lane, 3.5 * lane,
	}
)

func hills(at geom.Vec) float32 {
	x, y := float64(at.X), float64(at.Y)
	return float32(5*math.Sin(x/26)*math.Cos(y/31) + 2.5*math.Sin((x+y)/13))
}

// ground is a plane of hills shown at its finest everywhere
func ground(over geom.AABB, height func(geom.Vec) float32) *plane.Plane {
	p := plane.New(over, side, game)
	p.Show(over, 0)
	p.Put(plane.Terrain, plane.Relief(over, apart, 7, height, rungs)...)
	p.Update(math.MaxInt)
	return p
}

func roadPath() []geom.Vec {
	var path []geom.Vec
	for x := float32(10); x <= 70; x += 2 {
		path = append(path, geom.NewVec(x, 30))
	}
	for a := 0.0; a <= math.Pi/2; a += 0.02 {
		path = append(path, geom.NewVec(
			70+40*float32(math.Sin(a)), 70-40*float32(math.Cos(a))))
	}
	for y := float32(72); y <= 95; y += 2 {
		path = append(path, geom.NewVec(110, y))
	}
	return path
}

func corridor(path []geom.Vec, half float32) []geom.Vec {
	var left, right []geom.Vec
	for k := range path {
		a, b := path[max(k-1, 0)], path[min(k+1, len(path)-1)]
		tx, ty := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Hypot(tx, ty)
		nx, ny := float32(-ty/l), float32(tx/l)
		left = append(left, geom.NewVec(path[k].X+nx*half, path[k].Y+ny*half))
		right = append(right, geom.NewVec(path[k].X-nx*half, path[k].Y-ny*half))
	}
	slices.Reverse(right)
	return append(left, right...)
}

func layRoad(p *plane.Plane, path []geom.Vec, height func(geom.Vec) float32) {
	p.Mask(1, corridor(path, 3*lane+margin))
	p.Lay(1, plane.Line{
		Path: path, Spacing: far, Fine: lane, Within: within, Offsets: rows, Height: height,
		Step: 1,
	})
}

type shape struct {
	poly []geom.Vec
	id   uid.UID64
}

func gameShapes(p *plane.Plane) map[geom.Vec]shape {
	out := map[geom.Vec]shape{}
	p.Each(func(c uid.UID64) {
		poly, at, _ := p.Outline(c)
		out[at] = shape{slices.Clone(poly), c}
	})
	return out
}

type drawn struct {
	poly    []geom.Vec
	heights []float32
}

func viewShapes(p *plane.Plane) map[geom.Vec]drawn {
	out := map[geom.Vec]drawn{}
	p.Walk(area, func(c plane.Cell) {
		out[c.At] = drawn{slices.Clone(c.Poly), slices.Clone(c.Heights)}
	})
	return out
}

func sameGame(t *testing.T, got, want map[geom.Vec]shape, ids bool) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d cells of the game's, want %d", len(got), len(want))
	}
	for at, w := range want {
		g, ok := got[at]
		if !ok || !slices.Equal(g.poly, w.poly) {
			t.Fatalf("the game's cell at %v differs", at)
		}
		if ids && g.id != w.id {
			t.Fatalf("the game's cell at %v came back as another", at)
		}
	}
}

func sameView(t *testing.T, got, want map[geom.Vec]drawn) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d cells of the view's, want %d", len(got), len(want))
	}
	for at, w := range want {
		g, ok := got[at]
		// a corner's height is summed in the order its cells were cut in: the last bit of it
		// may differ between two histories until the sums are exact
		near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-5 }
		if !ok || !slices.Equal(g.poly, w.poly) || !slices.EqualFunc(g.heights, w.heights, near) {
			t.Fatalf("the view's cell at %v differs:\n%v\n%v\n%v\n%v", at, g.poly, w.poly,
				g.heights, w.heights)
		}
	}
}

func TestARoadRemovedLeavesBothDiagramsAsTheyWere(t *testing.T) {
	p := ground(area, hills)
	games, views := gameShapes(p), viewShapes(p)
	layRoad(p, roadPath(), hills)
	p.Update(math.MaxInt)
	p.Remove(1)
	p.Update(math.MaxInt)
	sameGame(t, gameShapes(p), games, true)
	sameView(t, viewShapes(p), views)
}

func TestALocalRebuildIsTheWholeOneBuiltAnew(t *testing.T) {
	p := ground(area, hills)
	p.Surface(area, nil)
	before := p.Cells()
	layRoad(p, roadPath(), hills)
	ch := p.Update(math.MaxInt)

	anew := plane.New(area, side, game)
	anew.Show(area, 0)
	anew.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, rungs)...)
	layRoad(anew, roadPath(), hills)
	anew.Update(math.MaxInt)
	sameGame(t, gameShapes(p), gameShapes(anew), false)
	sameView(t, viewShapes(p), viewShapes(anew))

	if ch.Rebuilt >= p.Cells() || ch.Drawn >= p.Drawn() {
		t.Fatalf("the road rebuilt %d of %d cells and drew %d of %d: nothing local about it",
			ch.Rebuilt, p.Cells(), ch.Drawn, p.Drawn())
	}
	t.Logf("the game's cells %d before, %d with the road (born %d, gone %d, reshaped %d, "+
		"rebuilt %d); the view's %d, drawn anew %d",
		before, p.Cells(), len(ch.Born), len(ch.Gone), len(ch.Reshaped), ch.Rebuilt,
		p.Drawn(), ch.Drawn)
}

func TestALinesEdgesLieOnItInBothDiagrams(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(80, 40))
	p := plane.New(over, side, game)
	p.Show(over, 0)
	var path []geom.Vec
	for x := float32(0); x <= 80; x += 2 {
		path = append(path, geom.NewVec(x, 20))
	}
	p.Lay(1, plane.Line{Path: path, Spacing: far, Fine: lane, Offsets: rows})
	p.Update(math.MaxInt)
	lines := []float32{
		20 - 3*lane, 20 - 2*lane, 20 - lane, 20, 20 + lane, 20 + 2*lane, 20 + 3*lane,
	}
	check := func(which string, poly []geom.Vec, at geom.Vec) int {
		on := 0
		for k := range poly {
			a, b := poly[k], poly[(k+1)%len(poly)]
			if a.Y != b.Y || a.Y == 0 || a.Y == 40 {
				continue
			}
			if !slices.Contains(lines, a.Y) {
				t.Fatalf("%s: an edge along the road at y=%v, off every line", which, a.Y)
			}
			on++
		}
		return on
	}
	inGame, inView := 0, 0
	p.Each(func(c uid.UID64) {
		poly, at, _ := p.Outline(c)
		inGame += check("the game's", poly, at)
	})
	p.Walk(over, func(c plane.Cell) { inView += check("the view's", c.Poly, c.At) })
	if inGame == 0 || inView <= inGame {
		t.Fatalf("%d edges on the lines in the game's, %d in the view's", inGame, inView)
	}
	t.Logf("cells along 80 m of road: %d of the game's, %d of the view's", p.Cells(), p.Drawn())
}

func TestCellsUnderFindsEveryCellOnce(t *testing.T) {
	p := ground(area, hills)
	layRoad(p, roadPath(), hills)
	p.Update(math.MaxInt)
	box := geom.NewAABB(geom.NewVec(41.3, 22.1), geom.NewVec(77.7, 48.4))
	got := map[uid.UID64]int{}
	p.CellsUnder(box, func(c uid.UID64) { got[c]++ })
	for c, n := range got {
		if n != 1 {
			t.Fatalf("cell %v reported %d times", c, n)
		}
	}
	p.Each(func(c uid.UID64) {
		_, at, _ := p.Outline(c)
		in := at.X > box.TopLeft.X && at.X < box.BottomRight.X &&
			at.Y > box.TopLeft.Y && at.Y < box.BottomRight.Y
		if in && got[c] == 0 {
			t.Fatalf("the cell at %v lies in the box and was not found", at)
		}
	})
	for x := box.TopLeft.X; x <= box.BottomRight.X; x += 1.3 {
		for y := box.TopLeft.Y; y <= box.BottomRight.Y; y += 1.3 {
			if c, _ := p.CellAt(geom.NewVec(x, y)); got[c] == 0 {
				t.Fatalf("the cell under %v,%v was not found", x, y)
			}
		}
	}
}

func TestAKerbStandsAsAStepBetweenTheLaneAndThePavement(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(60, 40))
	p := plane.New(over, side, game)
	p.Show(over, 0)
	var path []geom.Vec
	for x := float32(0); x <= 60; x += 2 {
		path = append(path, geom.NewVec(x, 20))
	}
	p.Lay(1, plane.Line{
		Path: path, Spacing: 3 * lane, Fine: lane, Step: 1,
		Offsets: []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane},
	})
	p.Lay(2, plane.Line{
		Path: path, Spacing: 3 * lane, Fine: lane, Lift: 0.15,
		Offsets: []float32{-2.5 * lane, 2.5 * lane, -3.5 * lane, 3.5 * lane},
	})
	p.Update(math.MaxInt)
	kerb := float32(20 + 2*lane)
	for x := float32(10); x < 50; x += 0.37 {
		low, _ := p.HeightAt(geom.NewVec(x, kerb-0.01))
		high, _ := p.HeightAt(geom.NewVec(x, kerb+0.01))
		if low != 0 || high != 0.15 {
			t.Fatalf("at x=%v the lane stands at %v and the pavement at %v", x, low, high)
		}
	}
}

// TestAKerbsCornerIsReadFromTheCellsMeetingAtIt lowers one pavement to its lane's height for a
// stretch, the other pavement across the lane left high: a corner of the kerb there stands
// at the lowered pavement's height, never at the pavement's farther along or across the lane.
func TestAKerbsCornerIsReadFromTheCellsMeetingAtIt(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(60, 40))
	p := plane.New(over, side, game)
	p.Show(over, 0)
	var path []geom.Vec
	for x := float32(0); x <= 60; x += 2 {
		path = append(path, geom.NewVec(x, 20))
	}
	p.Lay(1, plane.Line{
		Path: path, Spacing: 3 * lane, Fine: lane, Step: 1,
		Offsets: []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane},
	})
	lowered := func(at geom.Vec) float32 {
		if at.X > 24 && at.X < 36 {
			return -0.15
		}
		return 0
	}
	p.Lay(2, plane.Line{
		Path: path, Spacing: 3 * lane, Fine: lane, Lift: 0.15, Height: lowered,
		Offsets: []float32{2.5 * lane, 3.5 * lane},
	})
	p.Lay(3, plane.Line{
		Path: path, Spacing: 3 * lane, Fine: lane, Lift: 0.15,
		Offsets: []float32{-2.5 * lane, -3.5 * lane},
	})
	p.Update(math.MaxInt)
	kerb := float32(20 + 2*lane)
	for x := float32(28.1); x < 31.5; x += 0.37 {
		low, _ := p.HeightAt(geom.NewVec(x, kerb-0.01))
		high, _ := p.HeightAt(geom.NewVec(x, kerb+0.01))
		if low != 0 || math.Abs(float64(high)) > 1e-4 {
			t.Fatalf("at x=%v the lane stands at %v and the lowered pavement at %v", x, low, high)
		}
	}
}

func TestEveryCellIsInOneAreaOfASurface(t *testing.T) {
	p := ground(area, hills)
	layRoad(p, roadPath(), hills)
	p.Update(math.MaxInt)
	whole := p.Surface(area, nil).Triangles()
	parts := 0
	for x := float32(0); x < 160; x += 40 {
		for y := float32(0); y < 100; y += 50 {
			box := geom.NewAABB(geom.NewVec(x, y), geom.NewVec(x+40, y+50))
			parts += p.Surface(box, nil).Triangles()
		}
	}
	if whole == 0 || parts != whole {
		t.Fatalf("the areas hold %d triangles, the whole %d", parts, whole)
	}
}

func farthest(p *plane.Plane, over geom.AABB, height func(geom.Vec) float32) (float64, int) {
	m := p.Surface(over, nil)
	worst := 0.0
	for i := 0; i+2 < len(m.Positions); i += 3 {
		at := geom.NewVec(m.Positions[i], m.Positions[i+1])
		worst = math.Max(worst, math.Abs(float64(m.Positions[i+2]-height(at))))
	}
	return worst, m.Triangles()
}

func TestAFlatSlopeComesOutFlat(t *testing.T) {
	slope := func(at geom.Vec) float32 { return 0.2*at.X - 0.1*at.Y + 3 }
	p := ground(area, slope)
	inner := geom.NewAABB(geom.NewVec(20, 20), geom.NewVec(140, 80))
	if worst, _ := farthest(p, inner, slope); worst > 0.01 {
		t.Fatalf("a flat slope strays %.4f m", worst)
	}
}

func TestCoarserIsFewerTrianglesFartherFromTheHeights(t *testing.T) {
	p := ground(area, hills)
	inner := geom.NewAABB(geom.NewVec(30, 30), geom.NewVec(130, 70))
	last := math.MaxInt
	for _, tol := range ladder {
		p.Show(area, tol)
		p.Update(math.MaxInt)
		worst, n := farthest(p, inner, hills)
		t.Logf("tolerance %.1f m: %d triangles, farthest from the heights %.2f m", tol, n, worst)
		if n >= last {
			t.Fatalf("tolerance %.1f holds %d triangles, the finer one %d", tol, n, last)
		}
		if tol == 0 && worst > 0.2 {
			t.Fatalf("at its finest the surface strays %.3f m", worst)
		}
		last = n
	}
}

// bands shows the plane in three strips of falling detail
func bands(p *plane.Plane) {
	p.Show(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(50, 100)), 0)
	p.Show(geom.NewAABB(geom.NewVec(50, 0), geom.NewVec(100, 100)), 0.5)
	p.Show(geom.NewAABB(geom.NewVec(100, 0), geom.NewVec(160, 100)), 1)
}

func TestCellsOfDifferentDetailMeetWithoutACrack(t *testing.T) {
	p := plane.New(area, side, game)
	bands(p)
	p.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, rungs)...)
	p.Update(math.MaxInt)
	cells := viewShapes(p)
	near := func(a, b geom.Vec) bool {
		return math.Abs(float64(a.X-b.X)) < 0.003 && math.Abs(float64(a.Y-b.Y)) < 0.003
	}
	edges := 0
	p.Walk(area, func(c plane.Cell) {
		for k := range c.Poly {
			if !c.Edged[k] {
				continue
			}
			u, v := c.Poly[k], c.Poly[(k+1)%len(c.Poly)]
			hu, hv := c.Heights[k], c.Heights[(k+1)%len(c.Poly)]
			other, ok := cells[c.Over[k]]
			if !ok {
				t.Fatalf("the cell at %v borders a point at %v that is not drawn", c.At, c.Over[k])
			}
			met := false
			for m := range other.poly {
				a, b := other.poly[m], other.poly[(m+1)%len(other.poly)]
				if near(a, v) && near(b, u) {
					ha, hb := other.heights[m], other.heights[(m+1)%len(other.poly)]
					if math.Abs(float64(ha-hv)) > 0.002 || math.Abs(float64(hb-hu)) > 0.002 {
						t.Fatalf("a crack between %v and %v: %v,%v against %v,%v",
							c.At, c.Over[k], hu, hv, hb, ha)
					}
					met = true
				}
			}
			if !met {
				t.Fatalf("the edge %v–%v of the cell at %v is not its neighbour's", u, v, c.At)
			}
			edges++
		}
	})
	if edges == 0 {
		t.Fatal("no edge checked")
	}
	t.Logf("%d edges met their neighbours' across three strips of detail", edges)
}

func TestAnAreaShownAnewIsThePlaneBuiltSo(t *testing.T) {
	p := ground(area, hills)
	layRoad(p, roadPath(), hills)
	p.Update(math.MaxInt)
	p.Surface(area, nil)
	bands(p)
	ch := p.Update(math.MaxInt)
	if len(ch.Born)+len(ch.Gone)+len(ch.Reshaped) != 0 {
		t.Fatal("showing an area changed the game's cells")
	}

	anew := plane.New(area, side, game)
	bands(anew)
	anew.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, rungs)...)
	layRoad(anew, roadPath(), hills)
	anew.Update(math.MaxInt)
	sameView(t, viewShapes(p), viewShapes(anew))
}

// TestAChangeCostsItsStretchNotThePlane times a road laid and removed on a square kilometre
// shown at its finest: both diagrams, then the surface of the sectors the change reaches.
func TestAChangeCostsItsStretchNotThePlane(t *testing.T) {
	if testing.Short() {
		t.Skip("a square kilometre")
	}
	const sector = 50
	big := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(1000, 1000))
	start := time.Now()
	p := ground(big, hills)
	built := time.Since(start)
	start = time.Now()
	tris := p.Surface(big, nil).Triangles()
	t.Logf("1000×1000 m at its finest: %d cells of the game's, %d of the view's, in %v; "+
		"the whole surface (%d triangles) in %v", p.Cells(), p.Drawn(),
		built.Round(time.Millisecond), tris, time.Since(start).Round(time.Millisecond))

	for _, length := range []float32{30, 180} {
		var path []geom.Vec
		for x := float32(0); x <= length; x += 2 {
			path = append(path, geom.NewVec(500-length/2+x, 500))
		}
		lo := geom.NewVec(500-length/2-4*lane-side, 500-4*lane-side)
		hi := geom.NewVec(500+length/2+4*lane+side, 500+4*lane+side)
		surface := func() (n, sectors int) {
			for sx := float32(math.Floor(float64(lo.X/sector))) * sector; sx < hi.X; sx += sector {
				for sy := float32(math.Floor(float64(lo.Y/sector))) * sector; sy < hi.Y; sy += sector {
					box := geom.NewAABB(geom.NewVec(sx, sy), geom.NewVec(sx+sector, sy+sector))
					n += p.Surface(box, nil).Triangles()
					sectors++
				}
			}
			return n, sectors
		}
		const reps = 20
		var cellsTime, surfTime time.Duration
		var ch plane.Changes
		var tri, sectors int
		before := p.Cells()
		for range reps {
			for _, lay := range []bool{true, false} {
				start = time.Now()
				if lay {
					layRoad(p, path, hills)
				} else {
					p.Remove(1)
				}
				got := p.Update(math.MaxInt)
				cellsTime += time.Since(start)
				if lay {
					ch = got
				}
				start = time.Now()
				tri, sectors = surface()
				surfTime += time.Since(start)
			}
		}
		n := time.Duration(2 * reps)
		t.Logf("road %3.0f m: the game's cells born %d, gone %d (of %d); both diagrams %v "+
			"(%d + %d cells worked out), the surface of %d sectors %v (%d triangles), "+
			"together %v", length, len(ch.Born), len(ch.Gone), before,
			(cellsTime / n).Round(time.Microsecond), ch.Rebuilt, ch.Drawn, sectors,
			(surfTime / n).Round(time.Microsecond), tri,
			((cellsTime + surfTime) / n).Round(time.Microsecond))
	}
}

func TestOnABendTheGamesEdgesKeepNearTheCurve(t *testing.T) {
	for _, w := range []float32{0.02, 0.05, 0.10, 0} {
		p := plane.New(area, side, game)
		p.Lay(1, plane.Line{
			Path: roadPath(), Spacing: far, Fine: lane, Within: w, Reach: 3.5 * lane,
			Offsets: []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane},
		})
		p.Lay(2, plane.Line{
			Path: roadPath(), Spacing: far, Fine: lane, Within: w, Reach: 3.5 * lane,
			Offsets: []float32{-3.5 * lane, -2.5 * lane, 2.5 * lane, 3.5 * lane},
		})
		p.Update(math.MaxInt)
		worst, lanes := 0.0, 0
		p.Each(func(c uid.UID64) {
			poly, at, o := p.Outline(c)
			if o != 1 {
				return
			}
			lanes++
			// the bend turns round (70, 70) at 40 m; its ends, where it meets the straights, left out
			a := math.Atan2(float64(at.X-70), float64(70-at.Y))
			if a < 0.3 || a > math.Pi/2-0.3 {
				return
			}
			for _, v := range poly {
				r := math.Hypot(float64(v.X-70), float64(v.Y-70))
				off := math.Inf(1)
				for k := -2.0; k <= 2; k++ {
					off = math.Min(off, math.Abs(r-(40+k*lane)))
				}
				worst = math.Max(worst, off)
			}
		})
		t.Logf("within %.2f m: the lanes' edges stray %.3f m on the bend, %d cells of the "+
			"game's on the road", w, worst, p.Cells())
		if w > 0 && worst > float64(w)+0.01 {
			t.Fatalf("within %.2f m the lanes' edges stray %.3f m", w, worst)
		}
		_ = lanes
	}
}

func TestARoadsLinesAreWholeInTheGamesDiagram(t *testing.T) {
	p := ground(area, hills)
	var path []geom.Vec
	for x := float32(0); x <= 160; x += 2 {
		path = append(path, geom.NewVec(x, 50))
	}
	layRoad(p, path, hills)
	p.Update(math.MaxInt)
	// either side of every line, from the lanes' out to the pavement's outer one, lies the
	// row that belongs there, all along
	for k := -3; k <= 3; k++ {
		line := 50 + float32(k)*lane
		for x := float32(3); x < 157; x += 0.25 {
			for _, side := range []float32{-1, 1} {
				c, _ := p.CellAt(geom.NewVec(x, line+side*0.01))
				_, at, o := p.Outline(c)
				if want := line + side*lane/2; o != 1 || math.Abs(float64(at.Y-want)) > 0.001 {
					t.Fatalf("at x=%v the line y=%v has the cell of %v (origin %d) on its side %v",
						x, line, at, o, side)
				}
			}
		}
	}
}
