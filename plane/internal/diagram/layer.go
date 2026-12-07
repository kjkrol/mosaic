// Package diagram is one diagram of a plane: sites in buckets, their cells cut out and kept,
// worked out anew where a site came or went, the corners' heights kept beside them.
package diagram

import (
	"cmp"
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
	Group  Group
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

// cand is a point a cell may be cut by: its index, its square distance and the way to it
type cand struct {
	i    uint32
	d2   float64
	x, y float64
}

type vec struct{ x, y float64 }

const (
	beyond = -1 // an edge of the box a cut looked within: the cell may reach farther
	ended  = -2 // an edge of the plane's own side
)

// Layer is one diagram: points in buckets, their cells kept and worked out anew where a point
// came or went, the corners' heights kept beside them.
type Layer struct {
	Side   float32
	edge   geom.AABB
	pool   uid.UID64Pool
	Sites  []Site
	Shapes []Shape
	// the sites by bucket, the buckets by block: a cut looking far finds a block's at once
	// and passes the empty blocks by
	blocks  map[Square]*block
	Dirty   map[uint32]bool
	origins map[Origin][]uint32
	masks   *Masks
	hidden  map[Square][]uint32
	Born    []uid.UID64
	Gone    []uid.UID64
	fresh   map[uint32]bool
	corners map[Square]map[cornerKey]kept
	stale   []geom.AABB
	moved   []geom.Vec
	read    float32 // the farthest any kept corner reads points from
	Count   int
	came    []uint32
	// the cells waiting in their order and how far an update came through them, and whether
	// one ran out of budget: a cell still waiting is then no longer as it was last worked out
	queue   []uint32
	next    int
	come    int
	behind  bool
	Redrawn []geom.AABB // where cells or corners' heights changed since last asked
	// Joins makes the sites of a group one cell: the game's diagram, not the view's
	Joins bool
	joins

	// how many times a site came or went
	changes uint64

	// the cuts of the sites' own cells one after another, and those side by side
	cells   cutter
	workers []*cutter
	asking  map[cornerKey]bool
	asked   []Corner
	worked  []kept
	needed  []int32
	again   []int32
	// the cells an update works out ahead of their turn, and how many of them it took
	picked []uint32
	cut    []ahead
	took   int
	// the buckets of kept corners the boxes of a change reach, and the boxes of the points
	// that came or went
	reaching map[Square][]int32
	reads    []geom.AABB
	near2    []geom.AABB
	grid     []int32
	places   []nearPlace
}

// cutter cuts a layer's cells with the working memory that takes: what a cut returns holds
// until its next cut
type cutter struct {
	l *Layer
	// how many rings of buckets the last cell cut looked through
	rings        int32
	near         []nearBucket
	cands        []cand
	va, vb       []vec
	ta, tb       []int64
	mine, pa, pb []vec
	met          []int64
	// what the cells cut ahead met across their edges, till the update takes them
	across []int64
	// the cells among one step's sites kept, as of how many times a site came or went
	ownSince uint64
	owns     map[ownKey][2]int
	ownVerts []vec
}

// NewLayer is a diagram within edge, its buckets side a side; masks, where given, hide the
// terrain's sites inside them.
func NewLayer(edge geom.AABB, side float32, masks *Masks) *Layer {
	l := &Layer{
		Side:    side,
		edge:    edge,
		blocks:  map[Square]*block{},
		Dirty:   map[uint32]bool{},
		origins: map[Origin][]uint32{},
		masks:   masks,
		hidden:  map[Square][]uint32{},
		fresh:   map[uint32]bool{},
		corners: map[Square]map[cornerKey]kept{},
	}
	l.pool.Init(1024, 1024)
	l.cells.l = l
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
	_, tags := l.cells.wide(float64(c.At.X), float64(c.At.Y), int64(i), nil)
	for _, j := range tags {
		if j >= 0 {
			l.Dirty[uint32(j)] = true
		}
	}
}

// blockSide is a block's side in buckets, a power of two
const blockSide = 8

// block is the buckets of a square of them, and how many sites they hold
type block struct {
	held    int
	buckets [blockSide * blockSide][]uint32
}

func blockOf(sq Square) Square { return Square{sq[0] >> 3, sq[1] >> 3} }

func within(sq Square) int { return int(sq[0]&(blockSide-1)) + blockSide*int(sq[1]&(blockSide-1)) }

// Bucket is the sites of a bucket.
func (l *Layer) Bucket(sq Square) []uint32 {
	if b := l.blocks[blockOf(sq)]; b != nil {
		return b.buckets[within(sq)]
	}
	return nil
}

func (l *Layer) show(i uint32) {
	pt := &l.Sites[i]
	blk := l.blocks[blockOf(pt.sq)]
	if blk == nil {
		blk = &block{}
		l.blocks[blockOf(pt.sq)] = blk
	}
	blk.buckets[within(pt.sq)] = append(blk.buckets[within(pt.sq)], i)
	blk.held++
	l.changes++
	// its neighbours are found as the update begins, among every point that came with it
	l.came = append(l.came, i)
	l.moved = append(l.moved, pt.At)
	l.Dirty[i] = true
	l.fresh[i] = true
	if l.grouped(i) {
		l.joinShown(i)
		return
	}
	l.Born = append(l.Born, pt.ID)
	l.Count++
}

func (l *Layer) hide(i uint32) {
	pt := &l.Sites[i]
	// the cells a point changes by going are its neighbours' in the diagram as it stood when
	// last worked out whole, whatever else has gone since
	if kept := &l.Shapes[i]; kept.OK && !(l.behind && l.Dirty[i]) {
		for _, j := range kept.Near {
			l.Dirty[j] = true
		}
	} else {
		l.around(i)
	}
	if blk := l.blocks[blockOf(pt.sq)]; blk != nil {
		b := blk.buckets[within(pt.sq)]
		if k := slices.Index(b, i); k >= 0 {
			b[k] = b[len(b)-1]
			blk.buckets[within(pt.sq)] = b[:len(b)-1]
			if blk.held--; blk.held == 0 {
				delete(l.blocks, blockOf(pt.sq))
			}
		}
	}
	l.changes++
	l.moved = append(l.moved, pt.At)
	l.stain(l.Shapes[i].Poly)
	l.Shapes[i] = Shape{}
	delete(l.fresh, i)
	delete(l.Dirty, i)
	if l.grouped(i) {
		l.joinHidden(i)
		return
	}
	l.Gone = append(l.Gone, pt.ID)
	l.Count--
}

func (l *Layer) Put(
	o Origin, at geom.Vec, height, keep float32, step uint32, group Group,
) uid.UID64 {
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
		Group:  group,
		ID:     id,
		Live:   true,
		sq:     l.SquareOf(at),
	}
	if l.grouped(i) {
		l.join(i)
	}
	// a diagram whose sites go one by one keeps no list of an origin's
	if l.masks != nil {
		l.origins[o] = append(l.origins[o], i)
	}
	if o.Ground() && l.masks != nil && l.masks.Covers(at) {
		l.Sites[i].Masks = 1
		l.hidden[l.Sites[i].sq] = append(l.hidden[l.Sites[i].sq], i)
		return id
	}
	l.show(i)
	return id
}

func (l *Layer) unhide(i uint32) {
	sq := l.Sites[i].sq
	b := l.hidden[sq]
	if k := slices.Index(b, i); k >= 0 {
		b[k] = b[len(b)-1]
		b = b[:len(b)-1]
	}
	if len(b) == 0 {
		delete(l.hidden, sq)
	} else {
		l.hidden[sq] = b
	}
}

// Drop takes one point away for good.
func (l *Layer) Drop(id uid.UID64) {
	i := id.Index()
	switch {
	case l.Visible(i):
		l.hide(i)
	case l.Sites[i].Live:
		l.unhide(i)
	}
	if l.grouped(i) {
		l.leave(i)
	}
	l.Sites[i].Live = false
	l.pool.Release(id)
}

func (l *Layer) Remove(o Origin) {
	for _, i := range l.origins[o] {
		if l.Sites[i].Live && l.Sites[i].Origin == o {
			l.Drop(l.Sites[i].ID)
		}
	}
	delete(l.origins, o)
}

// Mask hides the terrain's sites inside an outline its masks have.
func (l *Layer) Mask(outline []geom.Vec) {
	lo, hi := Bounds(outline)
	a, b := l.SquareOf(lo), l.SquareOf(hi)
	var hit []uint32
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, i := range l.Bucket(Square{sx, sy}) {
				if l.Sites[i].Origin.Ground() && Inside(outline, l.Sites[i].At) {
					hit = append(hit, i)
				}
			}
		}
	}
	for _, i := range hit {
		l.hide(i)
		l.Sites[i].Masks = 1
		l.hidden[l.Sites[i].sq] = append(l.hidden[l.Sites[i].sq], i)
	}
}

// Unmask shows the terrain's sites between lo and hi that no mask hides any more.
func (l *Layer) Unmask(lo, hi geom.Vec) {
	a, b := l.SquareOf(lo), l.SquareOf(hi)
	var free []uint32
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, i := range l.hidden[Square{sx, sy}] {
				if !l.masks.Covers(l.Sites[i].At) {
					free = append(free, i)
				}
			}
		}
	}
	for _, i := range free {
		l.unhide(i)
		l.Sites[i].Masks = 0
		l.show(i)
	}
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
	grow := geom.NewVec(l.read, l.read)
	for _, box := range boxes {
		l.Redrawn = append(l.Redrawn,
			geom.NewAABB(box.TopLeft.Sub(grow), box.BottomRight.Add(grow)))
	}
	if len(l.corners) > 0 {
		l.forgetStained()
		l.forgetMoved(boxes)
	}
	l.stale = l.stale[:0]
	l.moved = l.moved[:0]
}

// forgetStained lets go of the corners inside the boxes of the cells that changed: a bucket's
// corners are gone through once, whatever number of boxes reach it
func (l *Layer) forgetStained() {
	clear(l.reaching)
	for k, box := range l.stale {
		a, b := l.SquareOf(box.TopLeft), l.SquareOf(box.BottomRight)
		for sx := a[0]; sx <= b[0]; sx++ {
			for sy := a[1]; sy <= b[1]; sy++ {
				if sq := (Square{sx, sy}); len(l.corners[sq]) > 0 {
					if l.reaching == nil {
						l.reaching = map[Square][]int32{}
					}
					l.reaching[sq] = append(l.reaching[sq], int32(k))
				}
			}
		}
	}
	for sq, by := range l.reaching {
		held := l.corners[sq]
		for k := range held {
			for _, n := range by {
				box := l.stale[n]
				if k.at.X >= box.TopLeft.X && k.at.X <= box.BottomRight.X &&
					k.at.Y >= box.TopLeft.Y && k.at.Y <= box.BottomRight.Y {
					delete(held, k)
					break
				}
			}
		}
	}
}

// forgetMoved lets go of the corners that read a place in the boxes of the points that came
// or went, each as far as it reads: the boxes laid in a grid of their buckets, a bucket of
// corners reads those within its own corners' reach
func (l *Layer) forgetMoved(boxes map[Square]geom.AABB) {
	if len(boxes) == 0 {
		return
	}
	lo, hi := Square{math.MaxInt32, math.MaxInt32}, Square{math.MinInt32, math.MinInt32}
	for sq := range boxes {
		lo = Square{min(lo[0], sq[0]), min(lo[1], sq[1])}
		hi = Square{max(hi[0], sq[0]), max(hi[1], sq[1])}
	}
	w, h := int(hi[0]-lo[0])+1, int(hi[1]-lo[1])+1
	if w*h > gridMost {
		// boxes spread wider than a grid are taken a grid's square of them at a time
		side := max(1, int32(math.Sqrt(float64(gridMost))))
		parts := map[Square]map[Square]geom.AABB{}
		for sq, box := range boxes {
			k := Square{(sq[0] - lo[0]) / side, (sq[1] - lo[1]) / side}
			if parts[k] == nil {
				parts[k] = map[Square]geom.AABB{}
			}
			parts[k][sq] = box
		}
		for _, part := range parts {
			l.forgetMoved(part)
		}
		return
	}
	grid := slices.Grow(l.grid[:0], w*h)[:w*h]
	for k := range grid {
		grid[k] = -1
	}
	read := l.reads[:0]
	for sq, box := range boxes {
		grid[int(sq[1]-lo[1])*w+int(sq[0]-lo[0])] = int32(len(read))
		read = append(read, box)
	}
	l.grid, l.reads = grid, read
	side := float64(l.Side)
	// in buckets, how far any corner reads, a bucket more for where in its own each lies
	far := int32(math.Ceil(float64(l.read)/side)) + 2
	near := l.near2[:0]
	for sq, held := range l.corners {
		if len(held) == 0 || sq[0] < lo[0]-far || sq[0] > hi[0]+far || sq[1] < lo[1]-far ||
			sq[1] > hi[1]+far {
			continue
		}
		most := float32(0)
		for _, v := range held {
			most = max(most, v.read)
		}
		r := int32(math.Ceil(float64(most)/side)) + 2
		near = near[:0]
		for y := max(sq[1]-r, lo[1]); y <= min(sq[1]+r, hi[1]); y++ {
			for x := max(sq[0]-r, lo[0]); x <= min(sq[0]+r, hi[0]); x++ {
				if n := grid[int(y-lo[1])*w+int(x-lo[0])]; n >= 0 {
					near = append(near, read[n])
				}
			}
		}
		for k, v := range held {
			for _, box := range near {
				if k.at.X >= box.TopLeft.X-v.read && k.at.X <= box.BottomRight.X+v.read &&
					k.at.Y >= box.TopLeft.Y-v.read && k.at.Y <= box.BottomRight.Y+v.read {
					delete(held, k)
					break
				}
			}
		}
	}
	l.near2 = near
}

// gridMost is how many buckets the grid of the points that came or went spans at the most: past
// it the boxes are taken a square of the grid's at a time
var gridMost = 1 << 22

// line puts the cells waiting in the order they are worked out in: those of the points come
// first, whose cuts say which of the rest they changed
func (l *Layer) line() {
	l.queue, l.next = l.queue[:0], 0
	for i := range l.Dirty {
		l.queue = append(l.queue, i)
	}
	slices.SortFunc(l.queue, func(a, b uint32) int {
		if fa, fb := l.fresh[a], l.fresh[b]; fa != fb {
			if fa {
				return -1
			}
			return 1
		}
		return int(a) - int(b)
	})
	l.come = 0
	for l.come < len(l.queue) && l.fresh[l.queue[l.come]] {
		l.come++
	}
}

// Update works out up to budget of the cells waiting; it reports the cells reshaped among
// those that were there before and how many it worked out.
func (l *Layer) Update(budget int) (reshaped []uid.UID64, rebuilt int) {
	l.came = l.came[:0]
	reshaped = l.regrouped(reshaped)
	for rebuilt < budget && len(l.Dirty) > 0 {
		if l.next == len(l.queue) {
			l.line()
		}
		l.ahead(budget - rebuilt)
		for ; l.next < len(l.queue) && rebuilt < budget; l.next++ {
			// the points come stay so till all of them are cut: one cut later does not send
			// one cut before back to wait
			if l.next == l.come {
				for _, i := range l.queue[:l.come] {
					delete(l.fresh, i)
				}
			}
			i := l.queue[l.next]
			if !l.Dirty[i] {
				continue
			}
			delete(l.Dirty, i)
			if !l.Visible(i) {
				continue
			}
			old := l.Shapes[i]
			var across []int64
			if l.took < len(l.picked) && l.picked[l.took] == i {
				l.Shapes[i], across = l.cut[l.took].shape, l.cut[l.took].across
				l.took++
			} else {
				l.Shapes[i], across = l.shape(&l.cells, i)
			}
			rebuilt++
			// a point come is cut among every point that came with it, and its cut says
			// whose cells it changed
			if l.fresh[i] {
				for _, j := range across {
					if j >= 0 && !l.fresh[uint32(j)] {
						l.Dirty[uint32(j)] = true
					}
				}
			}
			if l.grouped(i) {
				l.unworked(i)
			}
			if !slices.Equal(old.Poly, l.Shapes[i].Poly) {
				l.stain(old.Poly)
				l.stain(l.Shapes[i].Poly)
				if !l.fresh[i] {
					reshaped = l.reshape(reshaped, i)
				}
			}
		}
		if l.next == len(l.queue) && l.next >= l.come {
			for _, i := range l.queue[:l.come] {
				delete(l.fresh, i)
			}
			l.come = 0
		}
	}
	l.behind = len(l.Dirty) > 0
	l.forget()
	l.settled()
	return reshaped, rebuilt
}

// wide is the cell a point at (cx, cy) has among the points pick takes, but for self: its
// corners round (cx, cy) and what lies across each edge. It looks ring by ring of buckets
// until the cell closes: however far apart the points lie, the cell is the true one.
func (c *cutter) wide(cx, cy float64, self int64, pick func(*Site) bool) ([]vec, []int64) {
	// from half as far as the last cell needed: where the points lie far apart the near
	// rings are empty, and looked through each time
	for rings := max(c.rings/2, 1); ; rings *= 2 {
		verts, tags := c.within(cx, cy, self, pick, rings)
		far := 0.0
		for _, v := range verts {
			far = math.Max(far, math.Hypot(v.x, v.y))
		}
		if rings >= 64 ||
			!slices.Contains(tags, beyond) && 2*far <= float64(rings)*float64(c.l.Side) {
			c.rings = rings
			return verts, tags
		}
	}
}

// within is the cell a point at (cx, cy) has among the points pick takes in the buckets as
// many rings round its own, but for self.
func (c *cutter) within(
	cx, cy float64, self int64, pick func(*Site) bool, rings int32,
) ([]vec, []int64) {
	l := c.l
	sq := l.SquareOf(geom.NewVec(float32(cx), float32(cy)))
	lo, hi := Square{sq[0] - rings, sq[1] - rings}, Square{sq[0] + rings, sq[1] + rings}
	// the buckets that hold sites, by how near they come: a site's bucket is told in float32,
	// so a bucket is taken a hair wider than its square
	side := float64(l.Side)
	slack := side / 1024
	bs := c.near[:0]
	from, to := blockOf(lo), blockOf(hi)
	for bx := from[0]; bx <= to[0]; bx++ {
		for by := from[1]; by <= to[1]; by++ {
			blk := l.blocks[Square{bx, by}]
			if blk == nil {
				continue
			}
			x0, x1 := max(bx*blockSide, lo[0]), min(bx*blockSide+blockSide-1, hi[0])
			y0, y1 := max(by*blockSide, lo[1]), min(by*blockSide+blockSide-1, hi[1])
			for x := x0; x <= x1; x++ {
				dx := max(float64(x)*side-slack-cx, cx-float64(x+1)*side-slack, 0)
				for y := y0; y <= y1; y++ {
					if b := blk.buckets[within(Square{x, y})]; len(b) > 0 {
						dy := max(float64(y)*side-slack-cy, cy-float64(y+1)*side-slack, 0)
						bs = append(bs, nearBucket{b, dx*dx + dy*dy})
					}
				}
			}
		}
	}
	if len(bs) > 32 {
		slices.SortFunc(bs, func(a, b nearBucket) int { return cmp.Compare(a.d2, b.d2) })
	}
	for k := 1; k < len(bs); k++ {
		for j := k; j > 0 && bs[j].d2 < bs[j-1].d2; j-- {
			bs[j], bs[j-1] = bs[j-1], bs[j]
		}
	}
	c.near = bs
	h := side * float64(rings)
	box := [4]float64{-h, -h, h, h}
	edges := [4]int64{beyond, beyond, beyond, beyond} // of y0, x1, y1, x0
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
	verts := append(c.va[:0],
		vec{box[0], box[1]}, vec{box[2], box[1]}, vec{box[2], box[3]}, vec{box[0], box[3]})
	tags := append(c.ta[:0], edges[0], edges[1], edges[2], edges[3])
	nv, nt := c.vb[:0], c.tb[:0]
	// the sites cut the cell nearest first, as far as it can reach, a bucket's taken once no
	// site of it nor of the buckets after it can come nearer than those waiting: a site past
	// the reach, or whose half-plane holds the cell whole by more than the rounding of its
	// corners can tell, never cuts it however it is cut after, and waits for nothing
	far := farthest(verts)
	waiting := c.cands[:0]
	first := 0
	for next := 0; ; next++ {
		bound := math.Inf(1)
		if next < len(bs) {
			bound = bs[next].d2
		}
		for first < len(waiting) {
			batch := waiting[first:]
			m := min(batched, len(batch))
			nearest(batch, m)
			k := 0
			for ; k < m && batch[k].d2 < bound; k++ {
				cd := batch[k]
				if cd.d2 > 4*far {
					c.cands, c.va, c.vb, c.ta, c.tb = waiting[:0], verts, nv, tags, nt
					return verts, tags
				}
				nx, ny, half := cd.x, cd.y, cd.d2/2
				if !cuts(verts, nx, ny, half) {
					continue
				}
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
				far = farthest(verts)
			}
			first += k
			if k < m {
				break
			}
			kept := first
			for _, cd := range waiting[first:] {
				if reaches(verts, far, cd.d2, cd.x, cd.y) {
					waiting[kept] = cd
					kept++
				}
			}
			waiting = waiting[:kept]
		}
		if next == len(bs) || bound > 4*far*(1+hair) {
			c.cands, c.va, c.vb, c.ta, c.tb = waiting[:0], verts, nv, tags, nt
			return verts, tags
		}
		for _, j := range bs[next].sites {
			if int64(j) == self || pick != nil && !pick(&l.Sites[j]) {
				continue
			}
			ex, ey := float64(l.Sites[j].At.X)-cx, float64(l.Sites[j].At.Y)-cy
			if d2 := ex*ex + ey*ey; reaches(verts, far, d2, ex, ey) {
				waiting = append(waiting, cand{j, d2, ex, ey})
			}
		}
	}
}

// nearBucket is a bucket's sites and the square of how near the bucket comes to a place
type nearBucket struct {
	sites []uint32
	d2    float64
}

// batched is how many of the nearest sites waiting a cell is cut by before the rest are sifted
const batched = 8

// farthest is the square of how far the farthest corner lies
func farthest(verts []vec) float64 {
	far := 0.0
	for _, v := range verts {
		far = math.Max(far, v.x*v.x+v.y*v.y)
	}
	return far
}

// hair is how much farther, as a share, a cell's corners may stand once they are cut again,
// by the rounding of their places alone
const hair = 1e-9

// reaches reports whether a point n away, d2 its square distance, may yet cut a cell whose
// farthest corner stands far away, squared: within its reach, its half-plane leaving a
// corner out or nearly
func reaches(verts []vec, far, d2, nx, ny float64) bool {
	if d2 > 4*far*(1+hair) {
		return false
	}
	half := d2 / 2
	within := hair * (half + math.Sqrt(d2*far))
	for _, a := range verts {
		if a.x*nx+a.y*ny-half > -within {
			return true
		}
	}
	return false
}

// cuts reports whether a corner lies past the half-plane of a point n away, half its square
// distance: as the clipping tells it
func cuts(verts []vec, nx, ny, half float64) bool {
	for _, a := range verts {
		if a.x*nx+a.y*ny-half > 0 {
			return true
		}
	}
	return false
}

// nearer orders the candidates by distance, then by index: the order a cell is cut in
func nearer(a, b cand) bool { return a.d2 < b.d2 || a.d2 == b.d2 && a.i < b.i }

// nearest puts the m nearest of the candidates first, nearest first: a heap of the m nearest
// met so far, its farthest on top, sorted at the end
func nearest(c []cand, m int) {
	h := c[:m]
	for k := m/2 - 1; k >= 0; k-- {
		farthestDown(h, k)
	}
	for j := m; j < len(c); j++ {
		if nearer(c[j], h[0]) {
			h[0], c[j] = c[j], h[0]
			farthestDown(h, 0)
		}
	}
	for n := m - 1; n > 0; n-- {
		h[0], h[n] = h[n], h[0]
		farthestDown(h[:n], 0)
	}
}

// farthestDown sifts the candidate at k down a heap whose farthest is on top
func farthestDown(h []cand, k int) {
	n := len(h)
	for {
		c := 2*k + 1
		if c >= n {
			return
		}
		if r := c + 1; r < n && nearer(h[c], h[r]) {
			c = r
		}
		if !nearer(h[k], h[c]) {
			return
		}
		h[k], h[c] = h[c], h[k]
		k = c
	}
}

// ahead works out side by side the cells the update cuts next in its queue, up to n of them,
// as one cut after another would: each from one ring of buckets first, and those the cuts
// before would have begun farther out cut again from there
func (l *Layer) ahead(n int) {
	picked := l.picked[:0]
	for k := l.next; k < len(l.queue) && len(picked) < n; k++ {
		if i := l.queue[k]; l.Dirty[i] && l.Visible(i) {
			picked = append(picked, i)
		}
	}
	l.took = 0
	if len(picked) < aheadLeast {
		l.picked = picked[:0]
		return
	}
	l.picked = picked
	cut := slices.Grow(l.cut[:0], len(picked))[:len(picked)]
	rings := slices.Grow(l.needed[:0], len(picked))[:len(picked)]
	l.cut, l.needed = cut, rings
	for _, c := range l.workers {
		c.across = c.across[:0]
	}
	shaped := func(c *cutter, k int) {
		shape, across := l.shape(c, picked[k])
		from := len(c.across)
		c.across = append(c.across, across...)
		cut[k] = ahead{shape, c.across[from:len(c.across):len(c.across)]}
	}
	l.side(len(picked), func(c *cutter, k int) {
		c.rings = 2
		shaped(c, k)
		rings[k] = c.rings
	})
	again := l.again[:0]
	last := l.cells.rings
	for k := range picked {
		if from := max(last/2, 1); from > rings[k] {
			again = append(again, int32(k))
			rings[k] = from
		}
		last = rings[k]
	}
	l.cells.rings, l.again = last, again
	l.side(len(again), func(c *cutter, n int) {
		k := int(again[n])
		c.rings = 2 * rings[k]
		shaped(c, k)
	})
}

// aheadLeast is how many cells an update cuts one by one rather than side by side
const aheadLeast = 128

// ahead is a cell worked out ahead of its turn: its shape and every point its cut met across
// an edge
type ahead struct {
	shape  Shape
	across []int64
}

// shape is a site's cell, and every point its cut met across an edge
func (l *Layer) shape(cut *cutter, i uint32) (Shape, []int64) {
	c := l.Sites[i]
	cx, cy := float64(c.At.X), float64(c.At.Y)
	verts, tags := cut.wide(cx, cy, int64(i), nil)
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
	return out, tags
}

// CellAt is the site nearest a place, the first of them as the buckets round it are read
// where several are as near; none past 64 rings of buckets.
func (l *Layer) CellAt(at geom.Vec) (uint32, bool) {
	sq := l.SquareOf(at)
	side := float64(l.Side)
	slack := side / 1024
	x, y := float64(at.X), float64(at.Y)
	for rings := int32(1); rings <= 64; rings *= 2 {
		// the buckets nearest first, those no nearer than the nearest site met passed by
		bs := l.places[:0]
		lo, hi := Square{sq[0] - rings, sq[1] - rings}, Square{sq[0] + rings, sq[1] + rings}
		from, to := blockOf(lo), blockOf(hi)
		for kx := from[0]; kx <= to[0]; kx++ {
			for ky := from[1]; ky <= to[1]; ky++ {
				blk := l.blocks[Square{kx, ky}]
				if blk == nil {
					continue
				}
				x0, x1 := max(kx*blockSide, lo[0]), min(kx*blockSide+blockSide-1, hi[0])
				y0, y1 := max(ky*blockSide, lo[1]), min(ky*blockSide+blockSide-1, hi[1])
				for bx := x0; bx <= x1; bx++ {
					ex := max(float64(bx)*side-slack-x, x-float64(bx+1)*side-slack, 0)
					for by := y0; by <= y1; by++ {
						if b := blk.buckets[within(Square{bx, by})]; len(b) > 0 {
							ey := max(float64(by)*side-slack-y, y-float64(by+1)*side-slack, 0)
							bs = append(bs, nearPlace{b, ex*ex + ey*ey, bx - sq[0], by - sq[1]})
						}
					}
				}
			}
		}
		if len(bs) > 32 {
			slices.SortFunc(bs, func(a, b nearPlace) int { return cmp.Compare(a.d2, b.d2) })
		}
		for k := 1; k < len(bs); k++ {
			for j := k; j > 0 && bs[j].d2 < bs[j-1].d2; j-- {
				bs[j], bs[j-1] = bs[j-1], bs[j]
			}
		}
		l.places = bs
		best, found := uint32(0), false
		bd := math.Inf(1)
		var first [3]int
		for _, b := range bs {
			if b.d2 > bd {
				break
			}
			for k, j := range b.sites {
				ex, ey := float64(l.Sites[j].At.X-at.X), float64(l.Sites[j].At.Y-at.Y)
				d := ex*ex + ey*ey
				order := [3]int{int(b.dx), int(b.dy), k}
				if d < bd || d == bd && less(order, first) {
					best, bd, found, first = j, d, true, order
				}
			}
		}
		if found && math.Sqrt(bd) <= float64(rings)*side {
			return best, true
		}
	}
	return 0, false
}

// nearPlace is a bucket round a place: its sites, the square of how near it comes and where
// it lies among the buckets read round the place's own
type nearPlace struct {
	sites  []uint32
	d2     float64
	dx, dy int32
}

func less(a, b [3]int) bool {
	return a[0] < b[0] || a[0] == b[0] && (a[1] < b[1] || a[1] == b[1] && a[2] < b[2])
}

// Each calls fn for the cells whose points lie in an area.
func (l *Layer) Each(area geom.AABB, fn func(i uint32)) {
	a, b := l.SquareOf(area.TopLeft), l.SquareOf(area.BottomRight)
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, i := range l.Bucket(Square{sx, sy}) {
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
