package plane

import (
	"math"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

func TestPointsTakenAwayLeaveTheirPlacesToTheNext(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(128, 128))
	flat := func(geom.Vec) float32 { return 0 }
	p := New(over, 10, 1)
	p.Show(over, 0)
	points := Relief(over, 2, 7, flat, 4)
	p.Put(TerrainPart(1), points...)
	p.Update(math.MaxInt)
	held, drawn := len(p.recs), p.Drawn()
	for range 5 {
		p.Remove(TerrainPart(1))
		p.Update(math.MaxInt)
		if p.Drawn() != 0 || p.Cells() != 0 || len(p.store) != 0 {
			t.Fatalf("a part taken away left %d cells drawn, %d of the game's, %d squares",
				p.Drawn(), p.Cells(), len(p.store))
		}
		p.Put(TerrainPart(1), points...)
		p.Update(math.MaxInt)
	}
	if len(p.recs) != held || p.Drawn() != drawn {
		t.Errorf("%d points held and %d cells drawn after laying the part six times, "+
			"want %d and %d", len(p.recs), p.Drawn(), held, drawn)
	}
}

// TestAPlaneOfFewSquaresShowsAnAreaAsOneOfMany shows a road's kerbs anew over an area on a
// plane holding fewer squares than the area spans, its own walked, and on one holding more, the
// area's walked: the points come into the view in the same order, the steps' faces the same.
func TestAPlaneOfFewSquaresShowsAnAreaAsOneOfMany(t *testing.T) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(1600, 1600))
	shown := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(480, 480))
	road := geom.NewAABB(geom.NewVec(40, 175), geom.NewVec(440, 225))
	flat := func(geom.Vec) float32 { return 0 }
	var path, left, right []geom.Vec
	for x := float32(40); x <= 440; x += 2 {
		y := 200 + 8*float32(math.Sin(float64(x)/40))
		path = append(path, geom.NewVec(x, y))
		left = append(left, geom.NewVec(x, y-16))
		right = append(right, geom.NewVec(x, y+16))
	}
	slices.Reverse(right)
	laid := func(filled bool) *Plane {
		p := New(over, 10, 1)
		p.Put(TerrainPart(1), Relief(geom.NewAABB(geom.NewVec(0, 120), geom.NewVec(480, 280)),
			2, 7, flat, 4)...)
		p.Mask(1, append(left, right...))
		p.Lay(1, Line{
			Path: path, Spacing: 12, Fine: 3.5, Step: 1,
			Offsets: []float32{-5.25, -1.75, 1.75, 5.25},
		})
		p.Lay(1, Line{
			Path: path, Spacing: 12, Fine: 3.5, Lift: 0.15,
			Offsets: []float32{-8.75, 8.75, -12.25, 12.25},
		})
		if filled {
			far := geom.NewAABB(geom.NewVec(0, 800), geom.NewVec(1600, 1600))
			p.Put(TerrainPart(2), Relief(far, 2, 7, flat, 4)...)
		}
		a, b := p.squareOf(shown.TopLeft), p.squareOf(shown.BottomRight)
		if spans := int(b[0]-a[0]+1) * int(b[1]-a[1]+1); filled != (spans <= len(p.store)) {
			t.Fatalf("the area spans %d squares, the plane holds %d", spans, len(p.store))
		}
		p.Show(shown, 0)
		p.Update(math.MaxInt)
		return p
	}
	want := laid(true).Surface(road, nil)
	for range 3 {
		got := laid(false).Surface(road, nil)
		if !slices.Equal(got.Positions, want.Positions) || !slices.Equal(got.Tags, want.Tags) {
			t.Fatalf("the road's ground shown over few squares is %d triangles otherwise than "+
				"over many", differing(got.Positions, want.Positions))
		}
	}
}

func differing(a, b []float32) int {
	n := 0
	for t := range min(len(a), len(b)) / 9 {
		if !slices.Equal(a[9*t:9*t+9], b[9*t:9*t+9]) {
			n++
		}
	}
	return n + (max(len(a), len(b))-min(len(a), len(b)))/9
}
