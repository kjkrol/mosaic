package diagram

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

// the layouts the cuts are held to: points strewn evenly, rows mirrored across lines as a
// road's (many points as near as each other), clusters amid empty ground, which a cut looks far
// out through, and kerbs between the ground's points far apart
func layouts() map[string][]geom.Vec {
	rnd := rand.New(rand.NewPCG(7, 11))
	strewn := make([]geom.Vec, 0, 900)
	for range 900 {
		strewn = append(strewn, geom.NewVec(rnd.Float32()*300, rnd.Float32()*300))
	}
	var rows []geom.Vec
	for x := float32(5); x < 295; x += 1.5 {
		for _, y := range []float32{140, 141.25, 142.5, 144, 145.5, 146.75, 148} {
			rows = append(rows, geom.NewVec(x, y), geom.NewVec(x, 2*150-y))
		}
	}
	for x := float32(0); x <= 300; x += 20 {
		for y := float32(0); y <= 300; y += 20 {
			rows = append(rows, geom.NewVec(x, y))
		}
	}
	var clusters []geom.Vec
	for _, c := range []geom.Vec{geom.NewVec(30, 40), geom.NewVec(250, 220), geom.NewVec(150, 90)} {
		for range 150 {
			clusters = append(clusters, geom.NewVec(
				c.X+float32(rnd.NormFloat64()*4), c.Y+float32(rnd.NormFloat64()*4)))
		}
	}
	clusters = append(clusters, geom.NewVec(290, 10), geom.NewVec(10, 290))
	// ground far apart and rows close, one after the other: a cut after a wide one begins
	// wide
	var mixed []geom.Vec
	for k := range 36 {
		mixed = append(mixed, geom.NewVec(float32(k%6)*55+10, float32(k/6)*55+10))
		for x := range 12 {
			mixed = append(mixed, geom.NewVec(float32(k%6)*55+30+float32(x)*0.8,
				float32(k/6)*55+30+float32(x%3)*0.6))
		}
	}
	return map[string][]geom.Vec{"strewn": strewn, "rows": rows, "clusters": clusters,
		"mixed": mixed, "kerbs": kerbs()}
}

// kerbs are a road's rows mirrored across its kerbs, its pavements a step up, between the
// ground's points far apart: their corners stand where several points are as near
func kerbs() []geom.Vec {
	var out []geom.Vec
	for k := range 40 {
		out = append(out, geom.NewVec(float32(k%8)*37+4, float32(k/8)*61+7))
		x := float32(k)*7 + 3
		for _, y := range []float32{0.06, 0.75, 1.5, 2.25} {
			for _, kerb := range []float32{150, 157} {
				out = append(out, geom.NewVec(x, kerb-y), geom.NewVec(x, kerb+y))
			}
		}
	}
	return out
}

func layerOf(points []geom.Vec, steps bool) *Layer {
	l := NewLayer(geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(300, 300)), 10, nil)
	for k, at := range points {
		step := uint32(0)
		switch {
		case steps && (at.Y < 150 || at.Y > 157) && at.Y > 147 && at.Y < 160:
			step = 1
		case steps && k%5 == 0:
			step = 1
		}
		h := float32(math.Sin(float64(at.X)/17) * math.Cos(float64(at.Y)/23) * 8)
		l.Put(1, at, h, 0, step, 0)
	}
	return l
}

// sortedWithin is a cut the plain way: every candidate of the buckets sorted, each cutting the
// cell in turn as far as it can reach
func sortedWithin(
	l *Layer, cx, cy float64, self int64, pick func(*Site) bool, rings int32,
) ([]vec, []int64) {
	sq := l.SquareOf(geom.NewVec(float32(cx), float32(cy)))
	var cands []cand
	for x := sq[0] - rings; x <= sq[0]+rings; x++ {
		for y := sq[1] - rings; y <= sq[1]+rings; y++ {
			for _, j := range l.Bucket(Square{x, y}) {
				if int64(j) == self || pick != nil && !pick(&l.Sites[j]) {
					continue
				}
				ex, ey := float64(l.Sites[j].At.X)-cx, float64(l.Sites[j].At.Y)-cy
				cands = append(cands, cand{j, ex*ex + ey*ey, ex, ey})
			}
		}
	}
	slices.SortFunc(cands, func(a, b cand) int {
		switch {
		case a.d2 < b.d2:
			return -1
		case a.d2 > b.d2:
			return 1
		}
		return int(a.i) - int(b.i)
	})
	h := float64(l.Side) * float64(rings)
	box := [4]float64{-h, -h, h, h}
	edges := [4]int64{beyond, beyond, beyond, beyond}
	ends := [4]float64{
		float64(l.edge.TopLeft.Y) - cy,
		float64(l.edge.BottomRight.X) - cx,
		float64(l.edge.BottomRight.Y) - cy,
		float64(l.edge.TopLeft.X) - cx,
	}
	if ends[3] >= box[0] {
		box[0], edges[3] = ends[3], ended
	}
	if ends[0] >= box[1] {
		box[1], edges[0] = ends[0], ended
	}
	if ends[1] <= box[2] {
		box[2], edges[1] = ends[1], ended
	}
	if ends[2] <= box[3] {
		box[3], edges[2] = ends[2], ended
	}
	verts := []vec{{box[0], box[1]}, {box[2], box[1]}, {box[2], box[3]}, {box[0], box[3]}}
	tags := []int64{edges[0], edges[1], edges[2], edges[3]}
	for _, cd := range cands {
		far := 0.0
		for _, v := range verts {
			far = math.Max(far, v.x*v.x+v.y*v.y)
		}
		if cd.d2 > 4*far {
			break
		}
		nx, ny, half := cd.x, cd.y, cd.d2/2
		var nv []vec
		var nt []int64
		for k := range verts {
			a, b := verts[k], verts[(k+1)%len(verts)]
			da := a.x*nx + a.y*ny - half
			db := b.x*nx + b.y*ny - half
			if da <= 0 {
				nv, nt = append(nv, a), append(nt, tags[k])
			}
			if (da <= 0) != (db <= 0) {
				t := da / (da - db)
				x := vec{a.x + t*(b.x-a.x), a.y + t*(b.y-a.y)}
				if da <= 0 {
					nv, nt = append(nv, x), append(nt, int64(cd.i))
				} else {
					nv, nt = append(nv, x), append(nt, tags[k])
				}
			}
		}
		verts, tags = nv, nt
	}
	return verts, tags
}

func TestACellIsCutAsEveryCandidateSortedWouldCutIt(t *testing.T) {
	for name, points := range layouts() {
		l := layerOf(points, true)
		c := &cutter{l: l}
		odd := func(q *Site) bool { return q.Step == 1 }
		cuts := 0
		for i := range l.Sites {
			at := l.Sites[i].At
			for _, rings := range []int32{1, 2, 4} {
				for _, pick := range []func(*Site) bool{nil, odd} {
					got, gt := c.within(float64(at.X), float64(at.Y), int64(i), pick, rings)
					want, wt := sortedWithin(l, float64(at.X), float64(at.Y), int64(i), pick,
						rings)
					if !slices.Equal(got, want) || !slices.Equal(gt, wt) {
						t.Fatalf("%s: the cell of %v within %d rings is %v across %v, cut "+
							"sorted %v across %v", name, at, rings, got, gt, want, wt)
					}
					cuts++
				}
			}
		}
		// a corner of a cell is the place a cut is the hardest at: several points as near
		for i := range l.Sites[:200] {
			c.rings = 0
			shape, _ := l.shape(c, uint32(i))
			for _, u := range shape.Poly {
				got, gt := c.within(float64(u.X), float64(u.Y), -1, nil, 1)
				want, wt := sortedWithin(l, float64(u.X), float64(u.Y), -1, nil, 1)
				if !slices.Equal(got, want) || !slices.Equal(gt, wt) {
					t.Fatalf("%s: the cell of a corner at %v is %v, cut sorted %v", name, u,
						got, want)
				}
			}
		}
		if cuts == 0 {
			t.Fatalf("%s: nothing cut", name)
		}
	}
}

// firstAt is CellAt the plain way: every bucket round the place read in turn
func firstAt(l *Layer, at geom.Vec) (uint32, bool) {
	sq := l.SquareOf(at)
	for rings := int32(1); rings <= 64; rings *= 2 {
		best, found := uint32(0), false
		bd := math.Inf(1)
		for dx := -rings; dx <= rings; dx++ {
			for dy := -rings; dy <= rings; dy++ {
				for _, j := range l.Bucket(Square{sq[0] + dx, sq[1] + dy}) {
					ex, ey := float64(l.Sites[j].At.X-at.X), float64(l.Sites[j].At.Y-at.Y)
					if d := ex*ex + ey*ey; d < bd {
						best, bd, found = j, d, true
					}
				}
			}
		}
		if found && math.Sqrt(bd) <= float64(rings)*float64(l.Side) {
			return best, true
		}
	}
	return 0, false
}

func TestTheNearestSiteIsTheFirstTheBucketsReadInTurnFind(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 5))
	for name, points := range layouts() {
		l := layerOf(points, false)
		places := []geom.Vec{}
		for range 3000 {
			places = append(places, geom.NewVec(rnd.Float32()*300, rnd.Float32()*300))
		}
		// as near two sites as each other: amid a pair, on a bucket's edge
		for k := 0; k+1 < len(points); k += 7 {
			a, b := points[k], points[k+1]
			places = append(places, geom.NewVec((a.X+b.X)/2, (a.Y+b.Y)/2),
				geom.NewVec(float32(math.Round(float64(a.X)/10)*10), a.Y))
		}
		ties := 0
		for _, at := range places {
			got, gok := l.CellAt(at)
			want, wok := firstAt(l, at)
			if got != want || gok != wok {
				t.Fatalf("%s: the site nearest %v is %d, read in turn %d", name, at, got, want)
			}
			ex, ey := float64(l.Sites[want].At.X-at.X), float64(l.Sites[want].At.Y-at.Y)
			for j := range l.Sites {
				fx, fy := float64(l.Sites[j].At.X-at.X), float64(l.Sites[j].At.Y-at.Y)
				if uint32(j) != want && fx*fx+fy*fy == ex*ex+ey*ey {
					ties++
					break
				}
			}
		}
		if name == "rows" && ties == 0 {
			t.Errorf("%s: no place as near two sites as each other", name)
		}
	}
}

// worked is a layer with its cells worked out, the same each time it is made
func worked(points []geom.Vec, steps bool, budget int) *Layer {
	l := layerOf(points, steps)
	for len(l.Dirty) > 0 {
		l.Update(budget)
	}
	return l
}

func TestCellsCutAheadSideBySideAreThoseCutOneByOne(t *testing.T) {
	for name, points := range layouts() {
		ahead := worked(points, true, math.MaxInt)
		one := worked(points, true, aheadLeast-1)
		for i := range ahead.Shapes {
			a, b := ahead.Shapes[i], one.Shapes[i]
			if !slices.Equal(a.Poly, b.Poly) || !slices.Equal(a.Over, b.Over) ||
				!slices.Equal(a.Near, b.Near) || a.Plain != b.Plain {
				t.Fatalf("%s: the cell of %v is %v cut ahead, %v one by one", name,
					ahead.Sites[i].At, a.Poly, b.Poly)
			}
		}
		if ahead.cells.rings != one.cells.rings {
			t.Errorf("%s: the last cut looked through %d rings ahead, %d one by one", name,
				ahead.cells.rings, one.cells.rings)
		}
	}
}

func TestCornersWorkedOutSideBySideAreThoseWorkedOutOneByOne(t *testing.T) {
	for name, points := range layouts() {
		side := worked(points, true, math.MaxInt)
		one := worked(points, true, math.MaxInt)
		var asked []Corner
		for i := range side.Sites {
			for _, u := range side.Shapes[i].Poly {
				asked = append(asked, Corner{At: u, Own: uint32(i)})
			}
		}
		side.Heights(asked)
		for _, c := range asked {
			got, want := side.CornerHeight(c.At, c.Own), one.CornerHeight(c.At, c.Own)
			if math.Float32bits(got) != math.Float32bits(want) {
				t.Fatalf("%s: the corner at %v stands at %g worked out side by side, %g one "+
					"by one", name, c.At, got, want)
			}
		}
		if side.cells.rings != one.cells.rings || side.read != one.read {
			t.Errorf("%s: the cuts ended at %d rings reading %g side by side, %d reading %g "+
				"one by one", name, side.cells.rings, side.read, one.cells.rings, one.read)
		}
	}
}

// forgetEach is forget the plain way: each box going through the corners of every bucket it
// reaches
func forgetEach(l *Layer, corners map[Square]map[cornerKey]kept) {
	for _, box := range l.stale {
		a, b := l.SquareOf(box.TopLeft), l.SquareOf(box.BottomRight)
		for sx := a[0]; sx <= b[0]; sx++ {
			for sy := a[1]; sy <= b[1]; sy++ {
				held := corners[Square{sx, sy}]
				for k := range held {
					if k.at.X >= box.TopLeft.X && k.at.X <= box.BottomRight.X &&
						k.at.Y >= box.TopLeft.Y && k.at.Y <= box.BottomRight.Y {
						delete(held, k)
					}
				}
			}
		}
	}
	boxes := map[Square]geom.AABB{}
	for _, at := range l.moved {
		sq := l.SquareOf(at)
		if box, ok := boxes[sq]; ok {
			boxes[sq] = geom.NewAABB(
				geom.NewVec(min(box.TopLeft.X, at.X), min(box.TopLeft.Y, at.Y)),
				geom.NewVec(max(box.BottomRight.X, at.X), max(box.BottomRight.Y, at.Y)))
		} else {
			boxes[sq] = geom.NewAABB(at, at)
		}
	}
	for _, box := range boxes {
		grow := geom.NewVec(l.read, l.read)
		a, b := l.SquareOf(box.TopLeft.Sub(grow)), l.SquareOf(box.BottomRight.Add(grow))
		for sx := a[0]; sx <= b[0]; sx++ {
			for sy := a[1]; sy <= b[1]; sy++ {
				held := corners[Square{sx, sy}]
				for k, v := range held {
					if k.at.X >= box.TopLeft.X-v.read && k.at.X <= box.BottomRight.X+v.read &&
						k.at.Y >= box.TopLeft.Y-v.read && k.at.Y <= box.BottomRight.Y+v.read {
						delete(held, k)
					}
				}
			}
		}
	}
}

func kepts(corners map[Square]map[cornerKey]kept) map[cornerKey]kept {
	all := map[cornerKey]kept{}
	for _, held := range corners {
		for k, v := range held {
			all[k] = v
		}
	}
	return all
}

func TestTheCornersLetGoAreThoseEachBoxReaches(t *testing.T) {
	rnd := rand.New(rand.NewPCG(13, 17))
	for name, points := range layouts() {
		for _, spread := range []bool{false, true} {
			l := worked(points, true, math.MaxInt)
			for i := range l.Sites {
				for _, u := range l.Shapes[i].Poly {
					l.CornerHeight(u, uint32(i))
				}
			}
			copied := map[Square]map[cornerKey]kept{}
			for sq, held := range l.corners {
				copied[sq] = map[cornerKey]kept{}
				for k, v := range held {
					copied[sq][k] = v
				}
			}
			before := len(kepts(copied))
			for range 40 {
				at := geom.NewVec(rnd.Float32()*300, rnd.Float32()*300)
				grow := geom.NewVec(rnd.Float32()*6, rnd.Float32()*6)
				l.stale = append(l.stale, geom.NewAABB(at.Sub(grow), at.Add(grow)))
			}
			for range 60 {
				l.moved = append(l.moved, geom.NewVec(120+rnd.Float32()*60, 80+rnd.Float32()*40))
			}
			forgetEach(l, copied)
			most := gridMost
			if spread {
				// the boxes a few buckets of the grid at a time, as for points spread wider
				// than a grid
				gridMost = 4
			}
			l.forget()
			gridMost = most
			got, want := kepts(l.corners), kepts(copied)
			if len(got) != len(want) || len(want) == before || len(want) == 0 {
				t.Fatalf("%s: %d of %d corners kept, the boxes one by one keep %d", name,
					len(got), before, len(want))
			}
			for k := range want {
				if _, ok := got[k]; !ok {
					t.Fatalf("%s: the corner at %v let go, the boxes one by one keep it", name,
						k.at)
				}
			}
		}
	}
}
