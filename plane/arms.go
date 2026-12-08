package plane

import (
	"cmp"
	"math"
	"slices"
	"sort"

	"github.com/kjkrol/aabbworld/geom"
)

// The rules of a meeting of arms along paths, each a length in metres.
const (
	// how far along two arms the place their sides part at is looked for: a sharp fork's arms
	// end where their facing edges cross, however far up to this
	parting = 150.0
	// how deep in its neighbour's ground an arm's end line may reach and still be apart
	overlap = 0.02
	// how far short of where two arms come back beside each other the one ends whose end
	// would lie in the other
	comeBack = 0.5
	// the largest ground a corner's loop may run round on its far side and still be cut out,
	// in square metres: a loop on the meeting's side always is
	loopLand = 2.0
	// the mean width of ground under which a corner's run out and back round it is a sliver,
	// cut off at its mouth, and the least length such a run has
	sliver     = 0.6
	sliverRuns = 1.5
)

const (
	// how far along its path an arm's way out of the place is read
	wayRead = 8.0
	// how far out two arms end that do not part within reach
	unparted = 25.0
	// how far along two arms the crossing of their edges is a corner's though the arms begin
	// apart: farther off it is where they come together
	cornerReach = 60.0
	// how far apart the points an edge is followed by stand as it is looked along for a
	// crossing, and as a corner's path runs along it
	sampled = 0.5
	run     = 1.0
	// a crossing this near an arm's end lies at it
	atEnd = 0.3
	// a side as near its own way's line as this short of its half loops back over the way
	folding = 0.15
	// past this turn from an arm to the next the meeting's edge bulges round the place
	reflex = 200 * math.Pi / 180
)

func (a vec) add(b vec) vec       { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec       { return vec{a.x - b.x, a.y - b.y} }
func (a vec) mul(k float64) vec   { return vec{a.x * k, a.y * k} }
func (a vec) len() float64        { return math.Hypot(a.x, a.y) }
func (a vec) left() vec           { return vec{-a.y, a.x} }
func (a vec) cross(b vec) float64 { return a.x*b.y - a.y*b.x }
func (a vec) dot(b vec) float64   { return a.x*b.x + a.y*b.y }
func (a vec) geom() geom.Vec      { return geom.NewVec(float32(a.x), float32(a.y)) }

func (a vec) unit() vec {
	if l := a.len(); l > 0 {
		return a.mul(1 / l)
	}
	return vec{1, 0}
}

func vecOf(v geom.Vec) vec { return vec{float64(v.X), float64(v.Y)} }

// turn is the angle from a round to b the way that turns left, in (0, 2π]
func turn(a, b vec) float64 {
	t := math.Atan2(a.cross(b), a.dot(b))
	if t <= 1e-9 {
		t += 2 * math.Pi
	}
	return t
}

// way is an arm's line: straight on from the place, or along its path
type way struct {
	half  float64
	from  vec
	away  vec
	pts   []vec
	lens  []float64
	total float64
}

func newWay(at geom.Vec, a Arm) *way {
	w := &way{half: float64(a.Half)}
	var pts []vec
	for _, v := range a.Path {
		if p := vecOf(v); len(pts) == 0 || p.sub(pts[len(pts)-1]).len() > 1e-6 {
			pts = append(pts, p)
		}
	}
	if len(pts) < 2 {
		w.from, w.away, w.total = vecOf(at), vecOf(a.Away).unit(), math.Inf(1)
		return w
	}
	w.pts, w.lens = pts, make([]float64, len(pts))
	for k := 1; k < len(pts); k++ {
		w.lens[k] = w.lens[k-1] + pts[k].sub(pts[k-1]).len()
	}
	w.total = w.lens[len(pts)-1]
	w.from = pts[0]
	w.away = w.point(min(wayRead, w.total)).sub(w.from).unit()
	return w
}

// point is the way's line s along it, running straight on past its ends
func (w *way) point(s float64) vec {
	if w.pts == nil {
		return w.from.add(w.away.mul(s))
	}
	n := len(w.pts)
	switch {
	case s <= 0:
		return w.pts[0].add(w.pts[1].sub(w.pts[0]).unit().mul(s))
	case s >= w.total:
		return w.pts[n-1].add(w.pts[n-1].sub(w.pts[n-2]).unit().mul(s - w.total))
	}
	k := sort.SearchFloat64s(w.lens, s)
	t := (s - w.lens[k-1]) / (w.lens[k] - w.lens[k-1])
	return w.pts[k-1].add(w.pts[k].sub(w.pts[k-1]).mul(t))
}

// frame is the way's line s along it and the way it runs there, read over a metre as a
// line's rows are laid
func (w *way) frame(s float64) (at, dir vec) {
	if w.pts == nil {
		return w.point(s), w.away
	}
	return w.point(s), w.point(s + 0.5).sub(w.point(s - 0.5)).unit()
}

// edge is a side of the way grown farther out, s along it: its left where side is positive
func (w *way) edge(side, grown, s float64) vec {
	at, dir := w.frame(s)
	return at.add(dir.left().mul(side * (w.half + grown)))
}

// depth is how far inside the way's ground a place lies: its half less how far the place
// lies from its line
func (w *way) depth(p vec) float64 {
	foot := func(a, b vec) float64 {
		ab := b.sub(a)
		t := 0.0
		if l2 := ab.dot(ab); l2 > 0 {
			t = math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
		}
		return p.sub(a.add(ab.mul(t))).len()
	}
	if w.pts == nil {
		along := math.Max(0, p.sub(w.from).dot(w.away))
		return w.half - p.sub(w.from.add(w.away.mul(along))).len()
	}
	best := math.Inf(1)
	for k := 1; k < len(w.pts); k++ {
		best = math.Min(best, foot(w.pts[k-1], w.pts[k]))
	}
	return w.half - best
}

// folded reports whether a side of the way grown farther out lies in the way's own ground s
// along it: inside a bend tighter than that the side loops back over the way
func (w *way) folded(side, grown, s float64) bool {
	if w.pts == nil {
		return false
	}
	p, near := w.edge(side, grown, s), 3*(w.half+grown)+2
	a := w.point(s - near)
	for x := s - near + run; x < s+near+run; x += run {
		b := w.point(x)
		ab := b.sub(a)
		t := 0.0
		if l2 := ab.dot(ab); l2 > 0 {
			t = math.Max(0, math.Min(1, p.sub(a).dot(ab)/l2))
		}
		if shorter(p.sub(a.add(ab.mul(t))), w.half+grown-folding) {
			return true
		}
		a = b
	}
	return false
}

// shorter reports whether a is shorter than r as its len tells it, its square read first:
// only a length within a hair of r is worked out
func shorter(a vec, r float64) bool {
	q := a.dot(a)
	switch {
	case r <= 0:
		return false
	case q < r*r*(1-1e-9):
		return true
	case q > r*r*(1+1e-9):
		return false
	}
	return a.len() < r
}

// side is a side of the way grown farther out as a line of points, from as far behind its
// start as it is wide up to lim, and how far along each stands
func (w *way) side(side, grown, lim float64) (pts []vec, at []float64) {
	back := -2 * w.half
	if w.pts == nil {
		return []vec{w.edge(side, grown, back), w.edge(side, grown, lim)}, []float64{back, lim}
	}
	pts, at = append(pts, w.edge(side, grown, back)), append(at, back)
	for s := 0.0; ; s += sampled {
		s = math.Min(s, lim)
		if s == 0 || s >= lim || !w.folded(side, grown, s) {
			pts, at = append(pts, w.edge(side, grown, s)), append(at, s)
		}
		if s >= lim {
			return pts, at
		}
	}
}

// reach is how far along a way its crossings are looked for
func (w *way) reach() float64 { return math.Min(w.total, parting) }

type crossing struct {
	su, sv float64
	at     vec
}

// crossings are where u's left edge meets v's right edge, each grown, nearest the place first
func crossings(u, v *way, grown float64) []crossing {
	pu, au := u.side(1, grown, u.reach())
	pv, av := v.side(-1, grown, v.reach())
	// apart reports whether the boxes round two segments do not meet
	apart := func(a, b, c, d vec) bool {
		return math.Max(c.x, d.x) < math.Min(a.x, b.x) || math.Min(c.x, d.x) > math.Max(a.x, b.x) ||
			math.Max(c.y, d.y) < math.Min(a.y, b.y) || math.Min(c.y, d.y) > math.Max(a.y, b.y)
	}
	// the boxes round runs of v's segments: a segment of u passes by a run whose box it does
	// not meet, as it would each segment of it
	const runs = 8
	var boxes [][2]vec
	for j := 0; j+1 < len(pv); j += runs {
		lo, hi := pv[j], pv[j]
		for _, p := range pv[j+1 : min(j+runs+1, len(pv))] {
			lo, hi = vec{math.Min(lo.x, p.x), math.Min(lo.y, p.y)},
				vec{math.Max(hi.x, p.x), math.Max(hi.y, p.y)}
		}
		boxes = append(boxes, [2]vec{lo, hi})
	}
	var out []crossing
	for i := 0; i+1 < len(pu); i++ {
		a, b := pu[i], pu[i+1]
		ab := b.sub(a)
		for r, box := range boxes {
			if apart(a, b, box[0], box[1]) {
				continue
			}
			for j := r * runs; j < min(r*runs+runs, len(pv)-1); j++ {
				c, d := pv[j], pv[j+1]
				if apart(a, b, c, d) {
					continue
				}
				cd := d.sub(c)
				den := ab.cross(cd)
				if math.Abs(den) < 1e-12 {
					continue
				}
				t, q := c.sub(a).cross(cd)/den, c.sub(a).cross(ab)/den
				if t < 0 || t > 1 || q < 0 || q > 1 {
					continue
				}
				out = append(out, refined(u, v, grown, crossing{
					su: au[i] + t*(au[i+1]-au[i]), sv: av[j] + q*(av[j+1]-av[j]),
					at: a.add(ab.mul(t)),
				}))
			}
		}
	}
	slices.SortFunc(out, func(a, b crossing) int { return cmp.Compare(a.su+a.sv, b.su+b.sv) })
	return out
}

// refined is a crossing found between the points an edge is followed by moved onto the
// edges themselves, where they cross there
func refined(u, v *way, grown float64, x crossing) crossing {
	const h = 0.05
	su, sv := x.su, x.sv
	for range 4 {
		a, b := u.edge(1, grown, su), v.edge(-1, grown, sv)
		ta := u.edge(1, grown, su+h).sub(u.edge(1, grown, su-h)).mul(0.5 / h)
		tb := v.edge(-1, grown, sv+h).sub(v.edge(-1, grown, sv-h)).mul(0.5 / h)
		den := ta.cross(tb)
		if math.Abs(den) < 1e-9 {
			return x
		}
		d := b.sub(a)
		du, dv := d.cross(tb)/den, d.cross(ta)/den
		if math.Abs(du)+math.Abs(dv) > 2*sampled {
			return x
		}
		su, sv = su+du, sv+dv
	}
	a, b := u.edge(1, grown, su), v.edge(-1, grown, sv)
	if a.sub(b).len() > 1e-3 {
		return x
	}
	return crossing{su: su, sv: sv, at: a.add(b).mul(0.5)}
}

type shape uint8

const (
	crossed shape = iota // the facing edges cross where the arms part
	stepped              // one edge begins outside the other arm: they step at the place
	bulged               // the arms leave the place more than a straight angle apart
	open                 // the arms do not part within reach
	nose                 // open, the line between their ends
	amid                 // open, still in each other at their ends: one place between them
)

// bend is a corner along paths worked out: how it is shaped, the facing edges' crossings,
// the corner's own, and its rounding: where it meets each edge, its centre and radius
type bend struct {
	shape  shape
	xs     []crossing
	c      crossing
	gu, gv float64
	o      vec
	r      float64
}

// round rounds a crossed bend within tangent of its crossing along each edge, no farther
// than the radius lets it, and within the ground between the edges up to where they cross
// again: none where they meet at a straight angle or wider
func (b *bend) round(u, v *way, radius, tangent float64) {
	b.gu, b.gv, b.r = b.c.su, b.c.sv, 0
	_, du := u.frame(b.c.su)
	_, dv := v.frame(b.c.sv)
	angle := turn(du, dv)
	if angle >= math.Pi-0.02 || tangent <= 0 {
		return
	}
	upto := b.upto()
	// a rounding too wide for the ground the edges close round is drawn in till it fits;
	// grown edges crossing farther off than it reaches are another corner's
	for r := math.Min(radius, tangent*math.Tan(angle/2)); r > 0.05; r /= 2 {
		best, reach := math.Inf(1), 2*r/math.Tan(angle/2)+1
		for _, x := range crossings(u, v, r) {
			d := x.at.sub(b.c.at).len()
			if d < best && x.su > b.c.su-1e-6 && x.sv > b.c.sv-1e-6 && x.su < upto.su &&
				x.sv < upto.sv && x.su < b.c.su+reach && x.sv < b.c.sv+reach &&
				sweep(u.edge(1, 0, x.su), v.edge(-1, 0, x.sv), x.at) < math.Pi {
				best, b.gu, b.gv, b.o = d, x.su, x.sv, x.at
			}
		}
		if !math.IsInf(best, 1) {
			b.r = r
			return
		}
	}
	b.gu, b.gv = b.c.su, b.c.sv
}

// upto is where the edges cross again past the corner's own crossing, as far as they part
func (b *bend) upto() crossing {
	for _, x := range b.xs {
		if x.su > b.c.su+atEnd && x.sv > b.c.sv+atEnd {
			return x
		}
	}
	return crossing{su: math.Inf(1), sv: math.Inf(1)}
}

// need is how far along u and v the bend reaches
func (b *bend) need(u, v *way) (float64, float64) {
	switch b.shape {
	case crossed:
		return math.Max(0, math.Max(b.gu, b.c.su)), math.Max(0, math.Max(b.gv, b.c.sv))
	case open:
		return math.Min(unparted, u.total), math.Min(unparted, v.total)
	}
	return 0, 0
}

// meetAlong is Meet where an arm runs along a path
func meetAlong(at geom.Vec, arms []Arm, radius, lead float32) Meeting {
	n := len(arms)
	m := Meeting{at: at, arms: arms, Ends: make([]float32, n)}
	m.ways = make([]*way, n)
	for k, a := range arms {
		m.ways[k] = newWay(at, a)
	}
	r, ld := float64(radius), float64(lead)
	m.bends = make([]bend, n)
	for k := range arms {
		u, v := m.ways[k], m.ways[(k+1)%n]
		b := &m.bends[k]
		b.xs = crossings(u, v, 0)
		a0, b0 := u.edge(1, 0, 0), v.edge(-1, 0, 0)
		inside := v.away.cross(a0.sub(b0)) > 0 && u.away.cross(b0.sub(a0)) < 0
		near := len(b.xs) > 0 && b.xs[0].su < cornerReach && b.xs[0].sv < cornerReach
		switch {
		case turn(u.away, v.away) > reflex:
			b.shape = bulged
		case near || inside && len(b.xs) > 0:
			b.shape, b.c = crossed, b.xs[0]
			_, du := u.frame(b.c.su)
			_, dv := v.frame(b.c.sv)
			half := turn(du, dv) / 2
			b.round(u, v, r, math.Min(r/math.Tan(half), r))
		case inside:
			b.shape = open
		default:
			b.shape = stepped
		}
	}
	ends := m.needs(ld, nil)
	ends = m.needs(ld, m.comeBack(ends, ld))
	for k := range arms {
		j := (k + 1) % n
		u, v, b := m.ways[k], m.ways[j], &m.bends[k]
		switch {
		case v.depth(u.edge(1, 0, ends[k])) > overlap && u.depth(v.edge(-1, 0, ends[j])) > overlap:
			b.shape = amid
		case b.shape == open:
			b.shape = nose
		}
	}
	for k := range ends {
		m.Ends[k] = float32(ends[k])
	}
	for k := range arms {
		path := cut(m.corner(k, ends))
		c := make([]geom.Vec, len(path))
		for i, p := range path {
			c[i] = p.geom()
		}
		m.Corners = append(m.Corners, c)
	}
	return m
}

// needs is how far along each arm its corners reach and its lead past that, as far as its
// path runs, but where kept is a number
func (m *Meeting) needs(lead float64, kept []float64) []float64 {
	n := len(m.ways)
	ends := make([]float64, n)
	for k := range m.bends {
		nu, nv := m.bends[k].need(m.ways[k], m.ways[(k+1)%n])
		ends[k] = math.Max(ends[k], nu+lead)
		ends[(k+1)%n] = math.Max(ends[(k+1)%n], nv+lead)
	}
	for k, w := range m.ways {
		ends[k] = math.Min(ends[k], w.total)
		if kept != nil && !math.IsNaN(kept[k]) {
			ends[k] = kept[k]
		}
	}
	return ends
}

// comeBack ends short an arm whose end lies in its neighbour's ground where the two come
// together after their corner: short of where they do, no nearer the place than its
// corners, their rounding drawn in to fit. It gives the ends it moved, the rest not numbers.
func (m *Meeting) comeBack(ends []float64, lead float64) []float64 {
	n := len(ends)
	least := make([]float64, n)
	for k := range m.bends {
		if b := &m.bends[k]; b.shape == crossed {
			least[k] = math.Max(least[k], b.c.su)
			least[(k+1)%n] = math.Max(least[(k+1)%n], b.c.sv)
		}
	}
	kept := make([]float64, n)
	for k := range kept {
		kept[k] = math.NaN()
	}
	for k := range m.bends {
		j := (k + 1) % n
		u, v, b := m.ways[k], m.ways[j], &m.bends[k]
		after := b.xs
		if b.shape == crossed {
			after = after[1:]
		}
		// the last place along an arm short of its end where the edges come together
		back := func(along func(crossing) float64, end float64) (float64, bool) {
			last, ok := 0.0, false
			for _, x := range after {
				if s := along(x); s < end && (!ok || s > last) {
					last, ok = s, true
				}
			}
			return last, ok
		}
		su := func(x crossing) float64 { return x.su }
		sv := func(x crossing) float64 { return x.sv }
		if s, ok := back(su, ends[k]); ok && v.depth(u.edge(1, 0, ends[k])) > overlap {
			ends[k] = math.Min(ends[k], math.Max(s-comeBack, least[k]))
			kept[k] = ends[k]
		}
		if s, ok := back(sv, ends[j]); ok && u.depth(v.edge(-1, 0, ends[j])) > overlap {
			ends[j] = math.Min(ends[j], math.Max(s-comeBack, least[j]))
			kept[j] = ends[j]
		}
	}
	for k := range m.bends {
		j := (k + 1) % n
		b := &m.bends[k]
		if b.shape != crossed || math.IsNaN(kept[k]) && math.IsNaN(kept[j]) {
			continue
		}
		if b.gu > ends[k]-lead || b.gv > ends[j]-lead {
			room := math.Min(ends[k]-b.c.su, ends[j]-b.c.sv)
			b.round(m.ways[k], m.ways[j], b.r, room-lead)
		}
	}
	return kept
}

// along appends a way's edge grown farther out from one place along it to another, a point
// every metre between where the way is a path and the edge does not loop back over it
func (w *way) along(path []vec, side, grown, from, to float64) []vec {
	return w.follow(path, from, to, func(s float64) bool { return !w.folded(side, grown, s) },
		func(s float64) vec { return w.edge(side, grown, s) })
}

// follow appends the points of a way's line, at from, every metre between where keep says
// and at to
func (w *way) follow(path []vec, from, to float64, keep func(float64) bool, at func(float64) vec,
) []vec {
	path = append(path, at(from))
	if w.pts != nil {
		lo, hi := math.Min(from, to), math.Max(from, to)
		var between []float64
		for s := math.Ceil(lo/run) * run; s < hi; s += run {
			if s-lo > atEnd && hi-s > atEnd && (keep == nil || keep(s)) {
				between = append(between, s)
			}
		}
		if from > to {
			slices.Reverse(between)
		}
		for _, s := range between {
			path = append(path, at(s))
		}
	}
	return append(path, at(to))
}

// bulge is where a meeting's edge stands round the place between two arms more than a
// straight angle apart, grown farther out
func (m *Meeting) bulge(u, v *way, grown float64) vec {
	a := math.Atan2(u.away.y, u.away.x) + turn(u.away, v.away)/2
	return vecOf(m.at).add(vec{math.Cos(a), math.Sin(a)}.mul(math.Max(u.half, v.half) + grown))
}

// corner is the edge's path round the corner after arm k as the arms' edges run, the place
// on its left, before its loops and slivers are cut out
func (m *Meeting) corner(k int, ends []float64) []vec {
	j := (k + 1) % len(ends)
	u, v, b := m.ways[k], m.ways[j], m.bends[k]
	var path []vec
	switch b.shape {
	case amid:
		return []vec{u.point(ends[k]).add(v.point(ends[j])).mul(0.5)}
	case nose:
		return []vec{u.edge(1, 0, ends[k]), v.edge(-1, 0, ends[j])}
	case crossed:
		path = u.along(path, 1, 0, ends[k], b.gu)
		if b.r > 0 {
			path = append(path, arc(path[len(path)-1], v.edge(-1, 0, b.gv), b.o, b.r)...)
		} else {
			path = append(path, b.c.at)
		}
		return v.along(path, -1, 0, b.gv, ends[j])
	}
	path = u.along(path, 1, 0, ends[k], 0)
	if b.shape == bulged {
		path = append(path, m.bulge(u, v, 0))
	}
	return v.along(path, -1, 0, 0, ends[j])
}

// cut is a corner's path with its loops and slivers cut out
func cut(path []vec) []vec { return slivered(untangled(trimmed(path))) }

// arc is the rounding from one point to another round a centre, its first and last left out
func arc(from, to, o vec, r float64) []vec {
	a0 := math.Atan2(from.y-o.y, from.x-o.x)
	swept := sweep(from, to, o)
	steps := max(2, int(math.Ceil(swept*r/0.1)))
	var out []vec
	for s := 1; s < steps; s++ {
		ang := a0 - swept*float64(s)/float64(steps)
		out = append(out, vec{o.x + r*math.Cos(ang), o.y + r*math.Sin(ang)})
	}
	return out
}

// sweep is how far a rounding turns from one point to another round a centre, clockwise:
// the meeting on its left
func sweep(from, to, o vec) float64 {
	a0 := math.Atan2(from.y-o.y, from.x-o.x)
	a1 := math.Atan2(to.y-o.y, to.x-o.x)
	return math.Mod(a0-a1+4*math.Pi, 2*math.Pi)
}

// trimmed is a path without its points as near as a centimetre to the one before
func trimmed(p []vec) []vec {
	out := p[:0:0]
	for _, q := range p {
		if len(out) == 0 || q.sub(out[len(out)-1]).len() > 0.01 {
			out = append(out, q)
		}
	}
	return out
}

func areaOf(p []vec) float64 {
	var a float64
	for i := range p {
		a += p[i].cross(p[(i+1)%len(p)])
	}
	return a / 2
}

// untangled is a corner's path with every loop it closes by crossing itself cut out: on the
// meeting's side whatever its size, round the ground beyond only where it is a crumb
func untangled(p []vec) []vec {
	for range 64 {
		cut := false
		for i := 0; i+3 < len(p) && !cut; i++ {
			a, ab := p[i], p[i+1].sub(p[i])
			// the farthest segment that crosses this one: the whole loop goes at once
			for j := len(p) - 2; j >= i+2; j-- {
				c, cd := p[j], p[j+1].sub(p[j])
				den := ab.cross(cd)
				if math.Abs(den) < 1e-12 {
					continue
				}
				t, q := c.sub(a).cross(cd)/den, c.sub(a).cross(ab)/den
				if t <= 1e-9 || t >= 1-1e-9 || q <= 1e-9 || q >= 1-1e-9 {
					continue
				}
				x := a.add(ab.mul(t))
				loop := append(append([]vec{x}, p[i+1:j+1]...), x)
				if area := areaOf(loop); area < 0 && -area >= loopLand {
					continue
				}
				p = append(append(append([]vec(nil), p[:i+1]...), x), p[j+1:]...)
				cut = true
				break
			}
		}
		if !cut {
			break
		}
	}
	return p
}

// slivered is a corner's path with every run out and back round ground narrower than a sliver
// cut off at its mouth
func slivered(p []vec) []vec {
	for i := 0; i+3 < len(p); i++ {
		for j := len(p) - 1; j >= i+3; j-- {
			if p[j].sub(p[i]).len() >= sliver {
				continue
			}
			loop, long := p[i:j+1], 0.0
			for k := 1; k < len(loop); k++ {
				long += loop[k].sub(loop[k-1]).len()
			}
			if long < sliverRuns || math.Abs(areaOf(loop))/long > sliver/2 {
				continue
			}
			p = append(append([]vec(nil), p[:i+1]...), p[j:]...)
			break
		}
	}
	return p
}

// blockAlong is Block where an arm runs along a path
func (m Meeting) blockAlong(k int, grown float32) []geom.Vec {
	j := (k + 1) % len(m.ways)
	u, v, b := m.ways[k], m.ways[j], m.bends[k]
	g := float64(grown)
	eu, ev := float64(m.Ends[k]), float64(m.Ends[j])
	shape, c := b.shape, b.c
	if shape == crossed {
		upto := b.upto()
		best := math.Inf(1)
		for _, x := range crossings(u, v, g) {
			d := x.at.sub(b.c.at).len()
			if d < best && x.su > b.c.su-1e-6 && x.sv > b.c.sv-1e-6 && x.su < upto.su &&
				x.sv < upto.sv {
				best, c = d, x
			}
		}
		_, du := u.frame(b.c.su)
		_, dv := v.frame(b.c.sv)
		switch {
		// the arms run on as one: the edges step across where they meet
		case math.IsInf(best, 1) && turn(du, dv) >= math.Pi-0.02:
			shape = stepped
			eu, ev = math.Max(eu, b.c.su), math.Max(ev, b.c.sv)
		// the ground between the edges too narrow to grow into: the block is the one
		// between the arms' lines
		case math.IsInf(best, 1):
			shape = amid
		default:
			eu, ev = math.Max(eu, c.su), math.Max(ev, c.sv)
		}
	}
	var edge []vec
	switch shape {
	case crossed:
		edge = v.along(append(u.along(edge, 1, g, eu, c.su), c.at), -1, g, c.sv, ev)
	case nose:
		edge = []vec{u.edge(1, g, eu), v.edge(-1, g, ev)}
	case stepped, bulged:
		from, to := 0.0, 0.0
		if b.shape == crossed {
			from, to = b.c.su, b.c.sv
		}
		edge = u.along(edge, 1, g, eu, from)
		if b.shape == bulged {
			edge = append(edge, m.bulge(u, v, g))
		}
		edge = v.along(edge, -1, g, to, ev)
	}
	out := u.follow([]vec{vecOf(m.at)}, 0, eu, nil, u.point)
	out = append(out, untangled(trimmed(edge))...)
	out = v.follow(out, ev, 0, nil, v.point)
	poly := make([]geom.Vec, 0, len(out))
	for _, p := range trimmed(out) {
		poly = append(poly, p.geom())
	}
	return poly
}
