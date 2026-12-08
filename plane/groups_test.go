package plane_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

// layLanes lays a road along a path a lane a row, each lane a group of its own: the k-th row
// of rows the group k+1, the row moved, where one is, 30 cm across the road
func layLanes(p *plane.Plane, path []geom.Vec, moved int) []uid.UID64 {
	p.Mask(lanes, corridor(path, 3*lane+margin))
	ids := make([]uid.UID64, len(rows))
	for k, row := range rows {
		if k == moved {
			row += 0.3
		}
		l := plane.Line{
			Path: path, Spacing: far, Fine: lane, Within: within, Reach: 3.5 * lane,
			Offsets: []float32{row}, Height: hills, Step: 1, Group: plane.Group(k + 1),
		}
		for _, id := range p.Lay(lanes, l) {
			if id != 0 {
				ids[k] = id
			}
		}
	}
	return ids
}

func straightRoad() []geom.Vec {
	var path []geom.Vec
	for x := float32(0); x <= 160; x += 2 {
		path = append(path, geom.NewVec(x, 50))
	}
	return path
}

// strip says how a lane between two rows next to it is not one cell with the outline of the
// strip between its lines from the plane's edge to its edge, its neighbours the lanes beside
func strip(p *plane.Plane, ids []uid.UID64, k int) error {
	lo, hi := 50+rows[k]-lane/2, 50+rows[k]+lane/2
	for x := float32(0.1); x < 160; x += 0.25 {
		for _, y := range []float32{lo + 0.01, 50 + rows[k], hi - 0.01} {
			if c, _ := p.CellAt(geom.NewVec(x, y)); c != ids[k] {
				return fmt.Errorf("lane %d: at %v,%v another cell", k, x, y)
			}
		}
	}
	rings := p.Rings(ids[k], nil)
	if len(rings) != 1 {
		return fmt.Errorf("lane %d: %d rings", k, len(rings))
	}
	want := []geom.Vec{
		geom.NewVec(0, lo), geom.NewVec(160, lo), geom.NewVec(160, hi), geom.NewVec(0, hi),
	}
	ring := rings[0]
	if len(ring) != len(want) {
		return fmt.Errorf("lane %d: an outline of %d corners: %v", k, len(ring), ring)
	}
	for n, v := range ring {
		if math.Abs(float64(v.X-want[n].X)) > 2e-3 || math.Abs(float64(v.Y-want[n].Y)) > 2e-3 {
			return fmt.Errorf("lane %d: the corner %v, want %v", k, v, want[n])
		}
	}
	got := p.Neighbours(ids[k], nil)
	slices.Sort(got)
	near := []uid.UID64{ids[k-1], ids[k+1]}
	slices.Sort(near)
	if !slices.Equal(got, near) {
		return fmt.Errorf("lane %d: the neighbours %v, want the lanes beside %v", k, got, near)
	}
	return nil
}

func TestAStripOfPointsAlongALineIsOneCellOfTheGame(t *testing.T) {
	p := ground(area, hills)
	before := p.Cells()
	ids := layLanes(p, straightRoad(), -1)
	ch := p.Update(math.MaxInt)
	for k := 1; k+1 < len(rows); k++ {
		if err := strip(p, ids, k); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	p.Each(func(c uid.UID64) {
		if _, _, o := p.Outline(c); o == lanes {
			count++
			if !slices.Contains(ids, c) {
				t.Fatalf("a cell of the road, %v, is no lane's", c)
			}
		}
	})
	if count != len(rows) {
		t.Fatalf("%d cells of the road, want a lane each, %d", count, len(rows))
	}
	for _, id := range ids {
		if n := slices.Index(ch.Born, id); n < 0 || slices.Index(ch.Born[n+1:], id) >= 0 {
			t.Fatalf("the lane %v is not born once", id)
		}
	}
	t.Logf("the game's cells %d before the road, %d with it; a lane of %d m is one",
		before, p.Cells(), 160)

	// a row moved across the road: its lane's edges are off the lines
	moved := ground(area, hills)
	ids = layLanes(moved, straightRoad(), 3)
	moved.Update(math.MaxInt)
	if err := strip(moved, ids, 3); err == nil {
		t.Fatal("the lanes moved off their lines still make strips between them")
	}
}

func TestTheGamesNeighboursAreOnceAndBothWays(t *testing.T) {
	p := ground(area, hills)
	layLanes(p, roadPath(), -1)
	p.Update(math.MaxInt)
	near := map[uid.UID64][]uid.UID64{}
	grouped := 0
	p.Each(func(c uid.UID64) {
		near[c] = p.Neighbours(c, nil)
		if _, _, o := p.Outline(c); o == lanes {
			grouped++
		}
	})
	for c, ns := range near {
		for n, x := range ns {
			if x == c || slices.Contains(ns[n+1:], x) {
				t.Fatalf("the cell %v has %v among its neighbours twice or as itself", c, x)
			}
			if !slices.Contains(near[x], c) {
				t.Fatalf("the cell %v neighbours %v, not the other way", c, x)
			}
		}
	}
	if grouped != len(rows) {
		t.Fatalf("%d lanes round the bend, want %d", grouped, len(rows))
	}
	box := geom.NewAABB(geom.NewVec(41.3, 22.1), geom.NewVec(77.7, 48.4))
	seen := map[uid.UID64]int{}
	p.CellsUnder(box, func(c uid.UID64) { seen[c]++ })
	for c, n := range seen {
		if n != 1 {
			t.Fatalf("the cell %v under the box reported %d times", c, n)
		}
	}
}

func TestACellLaidInPartsIsTheCellLaidWhole(t *testing.T) {
	path := straightRoad()
	whole := ground(area, hills)
	layLanes(whole, path, -1)
	whole.Update(math.MaxInt)

	// the same points, each lane's west half and east half put apart under two origins
	parts := ground(area, hills)
	parts.Mask(lanes, corridor(path, 3*lane+margin))
	halves := map[bool][][]plane.Point{}
	for k, row := range rows {
		l := plane.Line{
			Path: path, Spacing: far, Fine: lane, Within: within, Reach: 3.5 * lane,
			Offsets: []float32{row}, Height: hills, Step: 1, Group: plane.Group(k + 1),
		}
		var west, east []plane.Point
		for _, pt := range l.Points() {
			if pt.At.X < 80 {
				west = append(west, pt)
			} else {
				east = append(east, pt)
			}
		}
		halves[true] = append(halves[true], west)
		halves[false] = append(halves[false], east)
	}
	put := func(o plane.Origin, west bool) {
		for _, pts := range halves[west] {
			parts.Put(o, pts...)
		}
	}
	put(1, true)
	put(2, false)
	parts.Update(math.MaxInt)
	sameGame(t, gameShapes(parts), gameShapes(whole), false)
	near := func(p *plane.Plane) map[geom.Vec][]geom.Vec {
		out := map[geom.Vec][]geom.Vec{}
		p.Each(func(c uid.UID64) {
			_, at, _ := p.Outline(c)
			for _, n := range p.Neighbours(c, nil) {
				_, x, _ := p.Outline(n)
				out[at] = append(out[at], x)
			}
			slices.SortFunc(out[at], func(a, b geom.Vec) int {
				return int(math.Copysign(1, float64(a.X-b.X+1e-3*(a.Y-b.Y))))
			})
		})
		return out
	}
	wn, pn := near(whole), near(parts)
	for at, ns := range wn {
		if !slices.Equal(ns, pn[at]) {
			t.Fatalf("the cell at %v laid in parts neighbours %v, laid whole %v", at, pn[at], ns)
		}
	}
	first := make([]uid.UID64, len(rows))
	for k := range rows {
		first[k], _ = parts.CellAt(own(halves[true][k]))
	}

	// the east halves taken away: the same lanes, reshaped, short of the east
	parts.Remove(2)
	ch := parts.Update(math.MaxInt)
	for _, id := range first {
		if !slices.Contains(ch.Reshaped, id) || slices.Contains(ch.Gone, id) {
			t.Fatalf("the lane %v left with half of it is not reshaped", id)
		}
		poly, _, _ := parts.Outline(id)
		east := float32(0)
		for _, v := range poly {
			east = max(east, v.X)
		}
		if east > 120 {
			t.Fatalf("the lane %v left with half of it reaches %v", id, east)
		}
	}
	put(2, false)
	ch = parts.Update(math.MaxInt)
	sameGame(t, gameShapes(parts), gameShapes(whole), false)
	for k := range rows {
		at := own(halves[false][k])
		if c, _ := parts.CellAt(at); c != first[k] {
			t.Fatalf("the lane %d came back as another cell at %v", k, at)
		}
		if !slices.Contains(ch.Reshaped, first[k]) || slices.Contains(ch.Born, first[k]) {
			t.Fatalf("the lane %d made whole again is not reshaped", k)
		}
	}

	parts.Remove(1)
	parts.Remove(2)
	ch = parts.Update(math.MaxInt)
	for _, id := range first {
		if !slices.Contains(ch.Gone, id) {
			t.Fatalf("the lane %v is not gone with its points", id)
		}
		if poly, _, _ := parts.Outline(id); poly != nil {
			t.Fatalf("the lane %v gone still has an outline", id)
		}
	}
}

func TestTheTerrainsGroupsGiveWayUnderAMask(t *testing.T) {
	const square = 40
	grouped := func(over geom.AABB) []plane.Point {
		pts := plane.Relief(over, apart, 7, hills, rungs)
		for k := range pts {
			sx := int64(math.Floor(float64(pts[k].At.X / square)))
			sy := int64(math.Floor(float64(pts[k].At.Y / square)))
			pts[k].Group = plane.Group(1 + sx + 100*sy)
		}
		return pts
	}
	p := plane.New(area, side, game)
	p.Show(area, 0)
	qs := quarters(area)
	for k, q := range qs {
		p.Put(plane.TerrainPart(uint64(k)), grouped(q)...)
	}
	p.Update(math.MaxInt)
	// the squares a point of the game's stands in, of those a mask leaves
	squares := func(mask []geom.Vec) int {
		in := map[plane.Group]bool{}
		for _, q := range qs {
			for _, pt := range grouped(q) {
				if pt.Keep >= game && (mask == nil || !inside(mask, pt.At)) {
					in[pt.Group] = true
				}
			}
		}
		return len(in)
	}
	if p.Cells() != squares(nil) || p.Cells() < 10 {
		t.Fatalf("%d cells of the terrain laid in four parts, want its %d squares", p.Cells(),
			squares(nil))
	}
	shapes := gameShapes(p)

	mask := corridor(roadPath(), 3*lane+margin)
	p.Mask(lanes, mask)
	ch := p.Update(math.MaxInt)
	if len(ch.Gone) == 0 || len(ch.Reshaped) == 0 || len(ch.Born) != 0 {
		t.Fatalf("a mask over the squares: %d gone, %d reshaped, %d born", len(ch.Gone),
			len(ch.Reshaped), len(ch.Born))
	}
	if p.Cells() != squares(mask) {
		t.Fatalf("%d cells under the mask, want the %d squares a point of is left", p.Cells(),
			squares(mask))
	}
	p.Remove(lanes)
	ch = p.Update(math.MaxInt)
	if len(ch.Born) == 0 {
		t.Fatal("no square came back")
	}
	sameGame(t, gameShapes(p), shapes, true)
}

func TestAGroupInPiecesHasARingEachAndOneRoundAHole(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(100, 100))
	p := plane.New(over, side, game)
	keep := float32(math.Inf(1))
	for x := float32(5); x < 100; x += 10 {
		for y := float32(5); y < 100; y += 10 {
			pt := plane.Point{At: geom.NewVec(x, y), Keep: keep}
			// a square round a point of no group, and a corner apart
			switch {
			case x == 45 && y == 45:
			case x >= 35 && x <= 55 && y >= 35 && y <= 55, x >= 85 && y >= 85:
				pt.Group = 1
			}
			p.Put(1, pt)
		}
	}
	p.Update(math.MaxInt)
	group, _ := p.CellAt(geom.NewVec(40, 40))
	hole, _ := p.CellAt(geom.NewVec(45, 45))
	rings := p.Rings(group, nil)
	var areas []float64
	for _, r := range rings {
		var a float64
		for k, u := range r {
			v := r[(k+1)%len(r)]
			a += float64(u.X)*float64(v.Y) - float64(v.X)*float64(u.Y)
		}
		areas = append(areas, a/2)
	}
	slices.Sort(areas)
	if !slices.Equal(areas, []float64{-100, 400, 900}) {
		t.Fatalf("the rings' areas %v, want a hole of 100 m², pieces of 400 and 900", areas)
	}
	poly, _, _ := p.Outline(group)
	if len(poly) != 4 || poly[0] != geom.NewVec(30, 30) || poly[2] != geom.NewVec(60, 60) {
		t.Fatalf("the outline %v is not the larger piece's", poly)
	}
	got := p.Neighbours(hole, nil)
	if !slices.Equal(got, []uid.UID64{group}) {
		t.Fatalf("the point in the hole neighbours %v, want the group alone", got)
	}
	if p.Cells() != 100-12+1 {
		t.Fatalf("%d cells, want the group's twelve points as one", p.Cells())
	}
	drawn := 0
	p.Walk(over, func(c plane.Cell) {
		if c.Group == 1 {
			drawn++
		}
	})
	if drawn != 12 {
		t.Fatalf("%d cells of the view's tell the group, want its twelve points'", drawn)
	}
}

// own is where the first of the game's points stands
func own(pts []plane.Point) geom.Vec {
	for _, pt := range pts {
		if !pt.Drawn {
			return pt.At
		}
	}
	return geom.Vec{}
}

func inside(poly []geom.Vec, at geom.Vec) bool {
	in := false
	for k, a := range poly {
		b := poly[(k+1)%len(poly)]
		if (a.Y > at.Y) != (b.Y > at.Y) && at.X < a.X+(at.Y-a.Y)/(b.Y-a.Y)*(b.X-a.X) {
			in = !in
		}
	}
	return in
}
