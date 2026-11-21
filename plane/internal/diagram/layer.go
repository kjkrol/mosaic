// Package diagram is one diagram of a plane: sites in buckets, their cells cut out and kept,
// worked out anew where a site came or went, the corners' heights kept beside them.
package diagram

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/uid"
)

// Origin is what a site belongs to.
type Origin uint64

// Terrain is the origin a mask hides the sites of.
const Terrain Origin = 0

type Square [2]int32

type Site struct {
	At     geom.Vec
	Height float32
	Keep   float32
	Step   uint32
	Origin Origin
	ID     uid.UID64
	Live   bool
	Masks  int32
	sq     Square
}

type Shape struct {
	Poly []geom.Vec
	Over []int64 // the point across each edge, from poly[k] to the next; below zero none
	Near []uint32
	// every point across an edge is of the cell's own step: the cell among its step's points
	// alone is this one
	Plain bool
	OK    bool
}

// kept is a corner's height and how far from the corner the points it was read from may lie.
type kept struct {
	height float32
	read   float32
}

type cornerKey struct {
	at   geom.Vec
	step uint32
}

type cand struct {
	i  uint32
	d2 float64
}

type vec struct{ x, y float64 }

const (
	beyond = -1 // an edge of the box a cut looked within: the cell may reach farther
	ended  = -2 // an edge of the plane's own side
)

// Layer is one diagram: points in buckets, their cells kept and worked out anew where a point
// came or went, the corners' heights kept beside them.
type Layer struct {
	Side    float32
	edge    geom.AABB
	pool    uid.UID64Pool
	Sites   []Site
	Shapes  []Shape
	Buckets map[Square][]uint32
	Dirty   map[uint32]bool
	origins map[Origin][]uint32
	masked  map[Origin][]uint32
	Born    []uid.UID64
	Gone    []uid.UID64
	fresh   map[uint32]bool
	corners map[Square]map[cornerKey]kept
	stale   []geom.AABB
	moved   []geom.Vec
	read    float32 // the farthest any kept corner reads points from
	Count   int
	came    []uint32
	late    map[uint32]bool // cells an update ran out of budget for
	Redrawn []geom.AABB     // where cells or corners' heights changed since last asked

	// cut's working memory: what it returns holds until the next cut
	cands        []cand
	va, vb       []vec
	ta, tb       []int64
	mine, pa, pb []vec
	met          []int64
}

func NewLayer(edge geom.AABB, side float32) *Layer {
	l := &Layer{
		Side:    side,
		edge:    edge,
		Buckets: map[Square][]uint32{},
		Dirty:   map[uint32]bool{},
		origins: map[Origin][]uint32{},
		masked:  map[Origin][]uint32{},
		fresh:   map[uint32]bool{},
		late:    map[uint32]bool{},
		corners: map[Square]map[cornerKey]kept{},
	}
	l.pool.Init(1024, 1024)
	return l
}

func snap(v float32) float32 { return float32(math.Round(float64(v)*1000) / 1000) }

func (l *Layer) SquareOf(at geom.Vec) Square {
	return Square{
		int32(math.Floor(float64(at.X / l.Side))),
		int32(math.Floor(float64(at.Y / l.Side))),
	}
}

func (l *Layer) Visible(i uint32) bool { return l.Sites[i].Live && l.Sites[i].Masks == 0 }

// around marks the cells a point at i changes by coming or going: its neighbours', and no
// other, however far apart the points lie
func (l *Layer) around(i uint32) {
	c := l.Sites[i]
	_, tags := l.cutWide(float64(c.At.X), float64(c.At.Y), int64(i), nil)
	for _, j := range tags {
		if j >= 0 {
			l.Dirty[uint32(j)] = true
		}
	}
}

func (l *Layer) show(i uint32) {
	pt := &l.Sites[i]
	l.Buckets[pt.sq] = append(l.Buckets[pt.sq], i)
	// its neighbours are found as the update begins, among every point that came with it
	l.came = append(l.came, i)
	l.moved = append(l.moved, pt.At)
	l.Dirty[i] = true
	l.Born = append(l.Born, pt.ID)
	l.fresh[i] = true
	l.Count++
}

func (l *Layer) hide(i uint32) {
	pt := &l.Sites[i]
	// the cells a point changes by going are its neighbours' in the diagram as it stood when
	// last worked out whole, whatever else has gone since
	if kept := &l.Shapes[i]; kept.OK && !l.late[i] {
		for _, j := range kept.Near {
			l.Dirty[j] = true
		}
	} else {
		l.around(i)
	}
	b := l.Buckets[pt.sq]
	if k := slices.Index(b, i); k >= 0 {
		b[k] = b[len(b)-1]
		l.Buckets[pt.sq] = b[:len(b)-1]
	}
	l.Gone = append(l.Gone, pt.ID)
	l.moved = append(l.moved, pt.At)
	l.stain(l.Shapes[i].Poly)
	l.Shapes[i] = Shape{}
	delete(l.fresh, i)
	delete(l.Dirty, i)
	l.Count--
}

func (l *Layer) Put(o Origin, at geom.Vec, height, keep float32, step uint32) uid.UID64 {
	id := l.pool.Next()
	i := id.Index()
	for uint32(len(l.Sites)) <= i {
		l.Sites = append(l.Sites, Site{})
		l.Shapes = append(l.Shapes, Shape{})
	}
	at = geom.NewVec(snap(at.X), snap(at.Y))
	l.Sites[i] = Site{
		At:     at,
		Height: height,
		Keep:   keep,
		Step:   step,
		Origin: o,
		ID:     id,
		Live:   true,
		sq:     l.SquareOf(at),
	}
	l.origins[o] = append(l.origins[o], i)
	l.show(i)
	return id
}

// Drop takes one point away for good.
func (l *Layer) Drop(id uid.UID64) {
	i := id.Index()
	if l.Visible(i) {
		l.hide(i)
	}
	l.Sites[i].Live = false
	l.pool.Release(id)
}

func (l *Layer) Remove(o Origin) {
	for _, i := range l.origins[o] {
		if l.Sites[i].Live {
			l.Drop(l.Sites[i].ID)
		}
	}
	delete(l.origins, o)
	l.unmask(o)
}

func (l *Layer) Mask(o Origin, outline []geom.Vec) {
	lo, hi := Bounds(outline)
	a, b := l.SquareOf(lo), l.SquareOf(hi)
	var hit []uint32
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, i := range l.Buckets[Square{sx, sy}] {
				if l.Sites[i].Origin == Terrain && Inside(outline, l.Sites[i].At) {
					hit = append(hit, i)
				}
			}
		}
	}
	for _, i := range hit {
		l.Sites[i].Masks++
		l.hide(i)
	}
	l.masked[o] = append(l.masked[o], hit...)
}

func (l *Layer) unmask(o Origin) {
	for _, i := range l.masked[o] {
		l.Sites[i].Masks--
		if l.Visible(i) {
			l.show(i)
		}
	}
	delete(l.masked, o)
}

// stain marks the corners a changed cell's shape may have given another height: a corner
// reads the cells that reach it and no other
func (l *Layer) stain(poly []geom.Vec) {
	if len(poly) == 0 {
		return
	}
	lo, hi := Bounds(poly)
	grow := geom.NewVec((hi.X-lo.X)/2+1, (hi.Y-lo.Y)/2+1)
	l.stale = append(l.stale, geom.NewAABB(lo.Sub(grow), hi.Add(grow)))
}

func (l *Layer) forget() {
	l.Redrawn = append(l.Redrawn, l.stale...)
	for _, box := range l.stale {
		a, b := l.SquareOf(box.TopLeft), l.SquareOf(box.BottomRight)
		for sx := a[0]; sx <= b[0]; sx++ {
			for sy := a[1]; sy <= b[1]; sy++ {
				kept := l.corners[Square{sx, sy}]
				for k := range kept {
					if k.at.X >= box.TopLeft.X && k.at.X <= box.BottomRight.X &&
						k.at.Y >= box.TopLeft.Y && k.at.Y <= box.BottomRight.Y {
						delete(kept, k)
					}
				}
			}
		}
	}
	l.stale = l.stale[:0]
	// and the corners that read a point which came or went, each as far as it reads: taken
	// bucket by bucket of the points, by the box they fill there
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
		l.Redrawn = append(l.Redrawn, geom.NewAABB(box.TopLeft.Sub(grow), box.BottomRight.Add(grow)))
		a, b := l.SquareOf(box.TopLeft.Sub(grow)), l.SquareOf(box.BottomRight.Add(grow))
		for sx := a[0]; sx <= b[0]; sx++ {
			for sy := a[1]; sy <= b[1]; sy++ {
				held := l.corners[Square{sx, sy}]
				for k, v := range held {
					if k.at.X >= box.TopLeft.X-v.read && k.at.X <= box.BottomRight.X+v.read &&
						k.at.Y >= box.TopLeft.Y-v.read && k.at.Y <= box.BottomRight.Y+v.read {
						delete(held, k)
					}
				}
			}
		}
	}
	l.moved = l.moved[:0]
}

// Update works out up to budget of the cells waiting; it reports the cells reshaped among
// those that were there before and how many it worked out.
func (l *Layer) Update(budget int) (reshaped []uid.UID64, rebuilt int) {
	for _, i := range l.came {
		if l.Visible(i) {
			l.around(i)
		}
	}
	l.came = l.came[:0]
	waiting := make([]uint32, 0, len(l.Dirty))
	for i := range l.Dirty {
		waiting = append(waiting, i)
	}
	slices.Sort(waiting)
	for _, i := range waiting {
		if rebuilt >= budget {
			l.late[i] = true
			continue
		}
		delete(l.Dirty, i)
		delete(l.late, i)
		if !l.Visible(i) {
			continue
		}
		old := l.Shapes[i]
		l.Shapes[i] = l.shape(i)
		rebuilt++
		if !slices.Equal(old.Poly, l.Shapes[i].Poly) {
			l.stain(old.Poly)
			l.stain(l.Shapes[i].Poly)
			if !l.fresh[i] {
				reshaped = append(reshaped, l.Sites[i].ID)
			}
		}
		delete(l.fresh, i)
	}
	l.forget()
	return reshaped, rebuilt
}

// cutWide is the cell a point at (cx, cy) has among the points pick takes, but for self: its
// corners round (cx, cy) and what lies across each edge. It looks ring by ring of buckets
// until the cell closes: however far apart the points lie, the cell is the true one.
func (l *Layer) cutWide(cx, cy float64, self int64, pick func(*Site) bool) ([]vec, []int64) {
	for rings := int32(1); ; rings *= 2 {
		verts, tags := l.cutWithin(cx, cy, self, pick, rings)
		far := 0.0
		for _, v := range verts {
			far = math.Max(far, math.Hypot(v.x, v.y))
		}
		if rings >= 64 ||
			!slices.Contains(tags, beyond) && 2*far <= float64(rings)*float64(l.Side) {
			return verts, tags
		}
	}
}

func (l *Layer) cutWithin(
	cx, cy float64, self int64, pick func(*Site) bool, rings int32,
) ([]vec, []int64) {
	sq := l.SquareOf(geom.NewVec(float32(cx), float32(cy)))
	cands := l.cands[:0]
	for dx := -rings; dx <= rings; dx++ {
		for dy := -rings; dy <= rings; dy++ {
			for _, j := range l.Buckets[Square{sq[0] + dx, sq[1] + dy}] {
				if int64(j) == self || pick != nil && !pick(&l.Sites[j]) {
					continue
				}
				ex, ey := float64(l.Sites[j].At.X)-cx, float64(l.Sites[j].At.Y)-cy
				cands = append(cands, cand{j, ex*ex + ey*ey})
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
	l.cands = cands
	h := float64(l.Side) * float64(rings)
	box := [4]float64{-h, -h, h, h}
	side := [4]int64{beyond, beyond, beyond, beyond} // of y0, x1, y1, x0
	ends := [4]float64{
		float64(l.edge.TopLeft.Y) - cy,
		float64(l.edge.BottomRight.X) - cx,
		float64(l.edge.BottomRight.Y) - cy,
		float64(l.edge.TopLeft.X) - cx,
	}
	if ends[3] >= box[0] {
		box[0], side[3] = ends[3], ended
	}
	if ends[0] >= box[1] {
		box[1], side[0] = ends[0], ended
	}
	if ends[1] <= box[2] {
		box[2], side[1] = ends[1], ended
	}
	if ends[2] <= box[3] {
		box[3], side[2] = ends[2], ended
	}
	verts := append(l.va[:0],
		vec{box[0], box[1]}, vec{box[2], box[1]}, vec{box[2], box[3]}, vec{box[0], box[3]})
	tags := append(l.ta[:0], side[0], side[1], side[2], side[3])
	nv, nt := l.vb[:0], l.tb[:0]
	for _, cd := range cands {
		far := 0.0
		for _, v := range verts {
			far = math.Max(far, v.x*v.x+v.y*v.y)
		}
		if cd.d2 > 4*far {
			break
		}
		q := l.Sites[cd.i]
		nx, ny := float64(q.At.X)-cx, float64(q.At.Y)-cy
		half := cd.d2 / 2
		nv, nt = nv[:0], nt[:0]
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
		verts, nv = nv, verts
		tags, nt = nt, tags
	}
	l.va, l.vb, l.ta, l.tb = verts, nv, tags, nt
	return verts, tags
}

func (l *Layer) shape(i uint32) Shape {
	c := l.Sites[i]
	cx, cy := float64(c.At.X), float64(c.At.Y)
	verts, tags := l.cutWide(cx, cy, int64(i), nil)
	var out Shape
	out.OK, out.Plain = true, true
	const tiny = 1e-3
	for k := range verts {
		a, b := verts[k], verts[(k+1)%len(verts)]
		if math.Hypot(b.x-a.x, b.y-a.y) < tiny {
			continue
		}
		out.Poly = append(out.Poly, geom.NewVec(snap(float32(cx+a.x)), snap(float32(cy+a.y))))
		out.Over = append(out.Over, tags[k])
		if tags[k] < 0 {
			continue
		}
		if l.Sites[tags[k]].Step != c.Step {
			out.Plain = false
		}
		if !slices.Contains(out.Near, uint32(tags[k])) {
			out.Near = append(out.Near, uint32(tags[k]))
		}
	}
	// the polygon begins at its least corner, however the cut came by it
	first := 0
	for k, v := range out.Poly {
		if f := out.Poly[first]; v.X < f.X || v.X == f.X && v.Y < f.Y {
			first = k
		}
	}
	out.Poly = append(out.Poly[first:], out.Poly[:first]...)
	out.Over = append(out.Over[first:], out.Over[:first]...)
	return out
}

func (l *Layer) CellAt(at geom.Vec) (uint32, bool) {
	sq := l.SquareOf(at)
	for rings := int32(1); rings <= 64; rings *= 2 {
		best, found := uint32(0), false
		bd := math.Inf(1)
		for dx := -rings; dx <= rings; dx++ {
			for dy := -rings; dy <= rings; dy++ {
				for _, j := range l.Buckets[Square{sq[0] + dx, sq[1] + dy}] {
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

// Each calls fn for the cells whose points lie in an area.
func (l *Layer) Each(area geom.AABB, fn func(i uint32)) {
	a, b := l.SquareOf(area.TopLeft), l.SquareOf(area.BottomRight)
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, i := range l.Buckets[Square{sx, sy}] {
				at := l.Sites[i].At
				if at.X >= area.TopLeft.X && at.X < area.BottomRight.X &&
					at.Y >= area.TopLeft.Y && at.Y < area.BottomRight.Y {
					fn(i)
				}
			}
		}
	}
}

func Bounds(poly []geom.Vec) (lo, hi geom.Vec) {
	lo, hi = poly[0], poly[0]
	for _, v := range poly {
		lo = geom.NewVec(min(lo.X, v.X), min(lo.Y, v.Y))
		hi = geom.NewVec(max(hi.X, v.X), max(hi.Y, v.Y))
	}
	return lo, hi
}

func Inside(poly []geom.Vec, at geom.Vec) bool {
	in := false
	for k := range poly {
		a, b := poly[k], poly[(k+1)%len(poly)]
		if (a.Y > at.Y) != (b.Y > at.Y) &&
			at.X < a.X+(at.Y-a.Y)/(b.Y-a.Y)*(b.X-a.X) {
			in = !in
		}
	}
	return in
}

// a convex polygon against a box: apart if a side of either separates them
func Touches(poly []geom.Vec, box geom.AABB) bool {
	if len(poly) < 3 {
		return false
	}
	lo, hi := Bounds(poly)
	if hi.X < box.TopLeft.X || lo.X > box.BottomRight.X ||
		hi.Y < box.TopLeft.Y || lo.Y > box.BottomRight.Y {
		return false
	}
	corners := [4]geom.Vec{
		box.TopLeft,
		geom.NewVec(box.BottomRight.X, box.TopLeft.Y),
		box.BottomRight,
		geom.NewVec(box.TopLeft.X, box.BottomRight.Y),
	}
	for k := range poly {
		a, b := poly[k], poly[(k+1)%len(poly)]
		nx, ny := b.Y-a.Y, a.X-b.X // outward for a counter-clockwise polygon
		out := true
		for _, c := range corners {
			if (c.X-a.X)*nx+(c.Y-a.Y)*ny <= 0 {
				out = false
				break
			}
		}
		if out {
			return false
		}
	}
	return true
}
