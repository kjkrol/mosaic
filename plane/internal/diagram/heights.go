package diagram

import (
	"math"
	"slices"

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
	h, read := l.sibson(corner, own)
	if l.corners[sq] == nil {
		l.corners[sq] = map[cornerKey]kept{}
	}
	l.corners[sq][key] = kept{h, read}
	l.read = max(l.read, read)
	return h
}

// sibson weighs the heights round a corner by natural neighbours: a point put at the corner
// would take a share of each neighbour's cell, and the shares weigh their heights. Beside a
// step only the points of the corner's own step count.
func (l *Layer) sibson(corner geom.Vec, own uint32) (height, read float32) {
	step := l.Sites[own].Step
	x, y := float64(corner.X), float64(corner.Y)
	cell, tags := l.cutWide(x, y, -1, nil)
	l.mine = append(l.mine[:0], cell...)
	l.met = l.met[:0]
	mixed, far := false, 0.0
	for _, v := range cell {
		far = math.Max(far, math.Hypot(v.x, v.y))
	}
	for _, j := range tags {
		if j < 0 || slices.Contains(l.met, j) {
			continue
		}
		l.met = append(l.met, j)
		if kept := &l.Shapes[j]; l.Sites[j].Step != step || !kept.OK || !kept.Plain {
			mixed = true
		}
	}
	var same func(*Site) bool
	rings := int32(1)
	// alone among its own kind a corner reads the points round it, and its neighbours' cells
	// as they are kept; beside a step it reads every point of the buckets it looks in
	read = float32(2*far) + 1
	if mixed {
		same = func(q *Site) bool { return q.Step == step }
		rings = max(1, int32(math.Ceil(2.5*far/float64(l.Side))))
		read = float32(rings+2) * l.Side
		cell, tags = l.cutWithin(x, y, -1, same, rings)
		l.mine = append(l.mine[:0], cell...)
		l.met = l.met[:0]
		for _, j := range tags {
			if j >= 0 && !slices.Contains(l.met, j) {
				l.met = append(l.met, j)
			}
		}
	}
	var sum, total float64
	for _, j := range l.met {
		q := &l.Sites[j]
		part := append(l.pa[:0], l.mine...)
		next := l.pb[:0]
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
		if !mixed {
			kept := &l.Shapes[j]
			for k := 0; k < len(kept.Poly) && len(part) >= 3; k++ {
				a, b := kept.Poly[k], kept.Poly[(k+1)%len(kept.Poly)]
				clip(float64(a.X)-x, float64(a.Y)-y, float64(b.X)-x, float64(b.Y)-y)
			}
		} else {
			qx, qy := float64(q.At.X), float64(q.At.Y)
			theirs, _ := l.cutWithin(qx, qy, j, same, rings)
			for k := 0; k < len(theirs) && len(part) >= 3; k++ {
				a, b := theirs[k], theirs[(k+1)%len(theirs)]
				clip(a.x+qx-x, a.y+qy-y, b.x+qx-x, b.y+qy-y)
			}
		}
		l.pa, l.pb = part, next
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
