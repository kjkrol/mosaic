package diagram

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/uid"
)

// Group names the cell several sites make together; zero is none.
type Group uint64

// joined marks a cell's id as a group's: the rest of it is the group's own index
var joined = uid.NewMetaSegment(1, 0)

// group is a cell of several sites: its id, its live sites and how many of them are visible
type group struct {
	id    uid.UID64
	label Group
	sites []uint32
	shown int
	// born since the last update, and a site of it come or gone since while it stood
	fresh, moved bool
	mark         uint32
	rings        [][]geom.Vec
	worked       bool
}

// joins are a layer's groups: by label, and by the index their ids carry
type joins struct {
	byLabel map[Group]uint32
	groups  []group
	gpool   uid.UID64Pool
	movers  []uint32
	born    []uint32
	epoch   uint32
}

func (l *Layer) grouped(i uint32) bool { return l.Joins && l.Sites[i].Group != 0 }

func (l *Layer) groupOf(i uint32) *group { return &l.groups[l.byLabel[l.Sites[i].Group]] }

// join puts a live site into its group, the group made where it is the first
func (l *Layer) join(i uint32) {
	if l.byLabel == nil {
		l.byLabel = map[Group]uint32{}
		l.gpool.Init(64, 64)
	}
	label := l.Sites[i].Group
	k, ok := l.byLabel[label]
	if !ok {
		id := l.gpool.Next()
		k = id.Index()
		for uint32(len(l.groups)) <= k {
			l.groups = append(l.groups, group{})
		}
		l.groups[k] = group{id: id.WithMetaSegment(joined, 1), label: label}
		l.byLabel[label] = k
	}
	l.groups[k].sites = append(l.groups[k].sites, i)
}

// leave takes a site out of its group for good, the group gone with its last
func (l *Layer) leave(i uint32) {
	k := l.byLabel[l.Sites[i].Group]
	g := &l.groups[k]
	if n := slices.Index(g.sites, i); n >= 0 {
		g.sites[n] = g.sites[len(g.sites)-1]
		g.sites = g.sites[:len(g.sites)-1]
	}
	if len(g.sites) == 0 {
		delete(l.byLabel, g.label)
		l.gpool.Release(g.id)
		*g = group{}
	}
}

func (l *Layer) joinShown(i uint32) {
	g := l.groupOf(i)
	g.shown++
	g.worked = false
	if g.shown == 1 {
		l.Born = append(l.Born, g.id)
		l.Count++
		g.fresh = true
		l.born = append(l.born, l.byLabel[g.label])
		return
	}
	l.moving(g)
}

func (l *Layer) joinHidden(i uint32) {
	g := l.groupOf(i)
	g.shown--
	g.worked = false
	if g.shown == 0 {
		l.Gone = append(l.Gone, g.id)
		l.Count--
		return
	}
	l.moving(g)
}

func (l *Layer) moving(g *group) {
	if !g.moved && !g.fresh {
		g.moved = true
		l.movers = append(l.movers, l.byLabel[g.label])
	}
}

// unworked marks a group's outline to be worked out anew: a site of it was cut again
func (l *Layer) unworked(i uint32) { l.groupOf(i).worked = false }

// regrouped begins an update: the groups a site came to or left while they stood are
// reshaped, each once
func (l *Layer) regrouped(reshaped []uid.UID64) []uid.UID64 {
	l.epoch++
	for _, k := range l.movers {
		g := &l.groups[k]
		if g.moved && g.shown > 0 && !g.fresh {
			g.mark = l.epoch
			reshaped = append(reshaped, g.id)
		}
		g.moved = false
	}
	l.movers = l.movers[:0]
	return reshaped
}

// reshape adds the cell of a site whose region changed, a group's once and none born anew
func (l *Layer) reshape(reshaped []uid.UID64, i uint32) []uid.UID64 {
	if !l.grouped(i) {
		return append(reshaped, l.Sites[i].ID)
	}
	g := l.groupOf(i)
	if g.fresh || g.mark == l.epoch {
		return reshaped
	}
	g.mark = l.epoch
	return append(reshaped, g.id)
}

// settled ends an update: the groups born before it are born no more
func (l *Layer) settled() {
	for _, k := range l.born {
		l.groups[k].fresh = false
	}
	l.born = l.born[:0]
}

// CellOf is the id of the cell a site is of: its own, or its group's.
func (l *Layer) CellOf(i uint32) uid.UID64 {
	if l.grouped(i) {
		return l.groupOf(i).id
	}
	return l.Sites[i].ID
}

// Joined is the group a cell's id names, if it names a standing one.
func (l *Layer) Joined(id uid.UID64) (*group, bool) {
	if id.MetaSegment(joined) == 0 {
		return nil, false
	}
	k := id.Index()
	if int(k) >= len(l.groups) || l.groups[k].id != id || l.groups[k].shown == 0 {
		return nil, false
	}
	return &l.groups[k], true
}

// Mark begins a walk over the cells that reports each group once.
func (l *Layer) Mark() { l.epoch++ }

// First reports whether a site's cell is met the first time in the walk Mark began.
func (l *Layer) First(i uint32) bool {
	if !l.grouped(i) {
		return true
	}
	g := l.groupOf(i)
	if g.mark == l.epoch {
		return false
	}
	g.mark = l.epoch
	return true
}

// Members calls fn for the visible sites of a group.
func (l *Layer) Members(g *group, fn func(i uint32)) {
	for _, i := range g.sites {
		if l.Visible(i) {
			fn(i)
		}
	}
}

// Lead is the site a group is told by: the least of its visible sites by place.
func (l *Layer) Lead(g *group) uint32 {
	lead, first := uint32(0), true
	for _, i := range g.sites {
		if !l.Visible(i) {
			continue
		}
		a, b := l.Sites[i].At, l.Sites[lead].At
		if first || a.X < b.X || a.X == b.X && a.Y < b.Y {
			lead, first = i, false
		}
	}
	return lead
}

// Rings are a group's outline: the edges of its sites' regions with none of its own across,
// a ring round each piece the way round that turns left and round each hole the other way,
// each from its least corner, the rings by their first corners.
func (l *Layer) Rings(g *group) [][]geom.Vec {
	if g.worked {
		return g.rings
	}
	g.rings, g.worked = g.rings[:0], true
	own := func(j int64) bool {
		return j >= 0 && l.Sites[j].Group == g.label && l.Visible(uint32(j))
	}
	type edge struct {
		i uint32
		k int
	}
	var edges []edge
	for _, i := range g.sites {
		if !l.Visible(i) {
			continue
		}
		for k, j := range l.Shapes[i].Over {
			if !own(j) {
				edges = append(edges, edge{i, k})
			}
		}
	}
	used := make(map[edge]bool, len(edges))
	// after is the boundary's next edge: round the corner an edge ends at, through the
	// group's regions meeting there, to the first edge with none of the group across
	after := func(e edge) edge {
		i, k := e.i, (e.k+1)%len(l.Shapes[e.i].Poly)
		for range 64 {
			sh := &l.Shapes[i]
			if !own(sh.Over[k]) {
				return edge{i, k}
			}
			m := uint32(sh.Over[k])
			corner := sh.Poly[k]
			back := &l.Shapes[m]
			q := slices.Index(back.Over, int64(i))
			if q < 0 {
				// the shared edge too short for one of the two to keep: the corner
				// nearest is the one
				best := math.Inf(1)
				for n, v := range back.Poly {
					if d := dist2(v, corner); d < best {
						best, q = d, (n+len(back.Poly)-1)%len(back.Poly)
					}
				}
			}
			i, k = m, (q+1)%len(back.Poly)
		}
		return edge{i, k}
	}
	for _, e := range edges {
		if used[e] {
			continue
		}
		var ring []geom.Vec
		for cur := e; !used[cur] && len(ring) <= len(edges); cur = after(cur) {
			used[cur] = true
			ring = append(ring, l.Shapes[cur.i].Poly[cur.k])
		}
		if ring = straightened(ring); len(ring) >= 3 {
			g.rings = append(g.rings, ring)
		}
	}
	slices.SortFunc(g.rings, func(a, b []geom.Vec) int { return least(a[0], b[0]) })
	return g.rings
}

func dist2(a, b geom.Vec) float64 {
	dx, dy := float64(a.X-b.X), float64(a.Y-b.Y)
	return dx*dx + dy*dy
}

func least(a, b geom.Vec) int {
	switch {
	case a.X < b.X || a.X == b.X && a.Y < b.Y:
		return -1
	case a == b:
		return 0
	}
	return 1
}

// within this a corner lies on the line through its neighbours: the corners are kept to
// the millimetre
const onLine = 1e-3

// straightened is a ring begun at its least corner, without the corners on the line between
// their neighbours
func straightened(ring []geom.Vec) []geom.Vec {
	first := 0
	for k, v := range ring {
		if least(v, ring[first]) < 0 {
			first = k
		}
	}
	ring = append(ring[first:], ring[:first]...)
	off := func(v, a, b geom.Vec) float64 {
		ex, ey := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Hypot(ex, ey)
		if l == 0 {
			return math.Sqrt(dist2(v, a))
		}
		return math.Abs(ex*float64(v.Y-a.Y)-ey*float64(v.X-a.X)) / l
	}
	// the least corner is one of the ring's hull: it stays
	out := ring[:1:1]
	for k := 1; k < len(ring); k++ {
		next := ring[(k+1)%len(ring)]
		if off(ring[k], out[len(out)-1], next) < onLine {
			continue
		}
		out = append(out, ring[k])
	}
	return out
}
