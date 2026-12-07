package diagram

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/kjkrol/aabbworld/geom"
)

// CornerHeight is the height of a cell's corner for the cells of one step, kept once worked
// out. Every such cell meeting at the corner gets the same height, and a cell of another step
// its own.
func (l *Layer) CornerHeight(corner geom.Vec, own uint32) float32 {
	key := cornerKey{corner, l.Sites[own].Step}
	sq := l.SquareOf(corner)
	if k, ok := l.corners[sq][key]; ok {
		return k.height
	}
	h, read := l.cells.sibson(corner, own)
	l.keep(key, sq, kept{h, read})
	return h
}

func (l *Layer) keep(key cornerKey, sq Square, k kept) {
	if l.corners[sq] == nil {
		l.corners[sq] = map[cornerKey]kept{}
	}
	l.corners[sq][key] = k
	l.read = max(l.read, k.read)
}

// Corner is a cell's corner whose height is asked for: its place and the cell's site.
type Corner struct {
	At  geom.Vec
	Own uint32
}

// Heights works out side by side the heights of the corners asked for that are not kept yet,
// each as CornerHeight would for the first cell asking for it, one after another.
func (l *Layer) Heights(asked []Corner) {
	if l.asking == nil {
		l.asking = map[cornerKey]bool{}
	}
	clear(l.asking)
	todo := l.asked[:0]
	for _, c := range asked {
		key := cornerKey{c.At, l.Sites[c.Own].Step}
		if _, ok := l.corners[l.SquareOf(c.At)][key]; ok || l.asking[key] {
			continue
		}
		l.asking[key] = true
		todo = append(todo, c)
	}
	l.asked = todo
	worked := slices.Grow(l.worked[:0], len(todo))[:len(todo)]
	rings := slices.Grow(l.needed[:0], len(todo))[:len(todo)]
	l.worked, l.needed = worked, rings
	// a corner's cut looks from half as far as the cut before it needed, as cells' cuts do:
	// each is cut from one ring first, side by side, and those the cuts before would have
	// begun farther out are cut again from there
	l.side(len(todo), func(c *cutter, k int) {
		c.rings = 2
		h, read := c.sibson(todo[k].At, todo[k].Own)
		worked[k], rings[k] = kept{h, read}, c.rings
	})
	again := l.again[:0]
	last := l.cells.rings
	for k := range todo {
		from := max(last/2, 1)
		if from > rings[k] {
			again = append(again, int32(k))
			rings[k] = from
		}
		last = rings[k]
	}
	l.cells.rings, l.again = last, again
	l.side(len(again), func(c *cutter, n int) {
		k := again[n]
		c.rings = 2 * rings[k]
		h, read := c.sibson(todo[k].At, todo[k].Own)
		worked[k] = kept{h, read}
	})
	for k, c := range todo {
		l.keep(cornerKey{c.At, l.Sites[c.Own].Step}, l.SquareOf(c.At), worked[k])
	}
}

// side calls work for each of n items, a share of them at a time on every processor, each
// with a cutter of its own: the items of a share lie near each other and read the same cells
func (l *Layer) side(n int, work func(c *cutter, k int)) {
	const share = 64
	workers := min(runtime.GOMAXPROCS(0), (n+share-1)/share)
	for len(l.workers) < workers {
		l.workers = append(l.workers, &cutter{l: l})
	}
	var next atomic.Int64
	var all sync.WaitGroup
	for _, c := range l.workers[:workers] {
		all.Go(func() {
			for {
				from := int(next.Add(share)) - share
				if from >= n {
					return
				}
				for k := from; k < min(from+share, n); k++ {
					work(c, k)
				}
			}
		})
	}
	all.Wait()
}

// sibson weighs the heights round a corner by natural neighbours: a point put at the corner
// would take a share of each neighbour's cell, and the shares weigh their heights. Beside a
// step only the neighbours of the corner's own step count, the cells meeting at it on its side.
func (c *cutter) sibson(corner geom.Vec, own uint32) (height, read float32) {
	l := c.l
	step := l.Sites[own].Step
	x, y := float64(corner.X), float64(corner.Y)
	cell, tags := c.wide(x, y, -1, nil)
	c.mine = append(c.mine[:0], cell...)
	c.met = c.met[:0]
	far := 0.0
	for _, v := range cell {
		far = math.Max(far, math.Hypot(v.x, v.y))
	}
	read = float32(2*far) + 1
	for _, j := range tags {
		if j >= 0 && !slices.Contains(c.met, j) {
			c.met = append(c.met, j)
		}
	}
	var sum, total float64
	for _, j := range c.met {
		q := &l.Sites[j]
		if q.Step != step {
			continue
		}
		part := append(c.pa[:0], c.mine...)
		next := c.pb[:0]
		clip := func(ax, ay, bx, by float64) {
			ex, ey := bx-ax, by-ay
			next = next[:0]
			for m := range part {
				u, v := part[m], part[(m+1)%len(part)]
				du := ex*(u.y-ay) - ey*(u.x-ax)
				dv := ex*(v.y-ay) - ey*(v.x-ax)
				if du >= 0 {
					next = append(next, u)
				}
				if (du >= 0) != (dv >= 0) {
					t := du / (du - dv)
					next = append(next, vec{u.x + t*(v.x-u.x), u.y + t*(v.y-u.y)})
				}
			}
			part, next = next, part
		}
		if kept := &l.Shapes[j]; kept.OK {
			for k := 0; k < len(kept.Poly) && len(part) >= 3; k++ {
				a, b := kept.Poly[k], kept.Poly[(k+1)%len(kept.Poly)]
				clip(float64(a.X)-x, float64(a.Y)-y, float64(b.X)-x, float64(b.Y)-y)
			}
		} else {
			// a cell not kept yet is cut among every point, as far out as the corner's own
			rings := max(1, int32(math.Ceil(2.5*far/float64(l.Side))))
			read = max(read, float32(rings+2)*l.Side)
			qx, qy := float64(q.At.X), float64(q.At.Y)
			theirs := c.ownCell(uint32(j), anyStep, rings, nil)
			for k := 0; k < len(theirs) && len(part) >= 3; k++ {
				a, b := theirs[k], theirs[(k+1)%len(theirs)]
				clip(a.x+qx-x, a.y+qy-y, b.x+qx-x, b.y+qy-y)
			}
		}
		c.pa, c.pb = part, next
		var area float64
		for m := range part {
			u, v := part[m], part[(m+1)%len(part)]
			area += u.x*v.y - v.x*u.y
		}
		if len(part) >= 3 && area > 0 {
			sum += area * float64(q.Height)
			total += area
		}
	}
	if total <= 0 {
		return l.Sites[own].Height, read
	}
	return float32(sum / total), read
}

// anyStep keys a cell cut among the points of every step
const anyStep = math.MaxUint32

// HeightAt reads the layer's surface at a place: the fan of the cell it lies in.
func (l *Layer) HeightAt(at geom.Vec) (float32, bool) {
	i, ok := l.CellAt(at)
	if !ok {
		return 0, false
	}
	c, shape := l.Sites[i], l.Shapes[i]
	for k := range shape.Poly {
		u, v := shape.Poly[k], shape.Poly[(k+1)%len(shape.Poly)]
		d := float64(u.X-c.At.X)*float64(v.Y-c.At.Y) - float64(v.X-c.At.X)*float64(u.Y-c.At.Y)
		if d == 0 {
			continue
		}
		px, py := float64(at.X-c.At.X), float64(at.Y-c.At.Y)
		wu := (px*float64(v.Y-c.At.Y) - float64(v.X-c.At.X)*py) / d
		wv := (float64(u.X-c.At.X)*py - px*float64(u.Y-c.At.Y)) / d
		if wu >= -1e-6 && wv >= -1e-6 && wu+wv <= 1+1e-6 {
			hu, hv := l.CornerHeight(u, i), l.CornerHeight(v, i)
			return c.Height + float32(wu)*(hu-c.Height) + float32(wv)*(hv-c.Height), true
		}
	}
	return c.Height, true
}

// ownKey is a site's cell among the sites of one step, cut within as many rings
type ownKey struct {
	i, step uint32
	rings   int32
}

// ownCell is a site's cell among the sites of one step as within gives it, kept while no
// site comes or goes: the corners round a step read their neighbours' cells many times over
func (c *cutter) ownCell(i, step uint32, rings int32, same func(*Site) bool) []vec {
	if c.ownSince != c.l.changes {
		clear(c.owns)
		c.ownVerts = c.ownVerts[:0]
		c.ownSince = c.l.changes
	}
	key := ownKey{i, step, rings}
	if span, ok := c.owns[key]; ok {
		return c.ownVerts[span[0]:span[1]]
	}
	at := c.l.Sites[i].At
	cell, _ := c.within(float64(at.X), float64(at.Y), int64(i), same, rings)
	from := len(c.ownVerts)
	c.ownVerts = append(c.ownVerts, cell...)
	if c.owns == nil {
		c.owns = map[ownKey][2]int{}
	}
	c.owns[key] = [2]int{from, len(c.ownVerts)}
	return c.ownVerts[from:]
}
