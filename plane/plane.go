package plane

import (
	"cmp"
	"math"
	"slices"
	"sync"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane/internal/diagram"
	"github.com/kjkrol/uid"
)

// Origin is what a point belongs to: the terrain or a thing lying on the plane.
type Origin uint64

// Terrain is the origin of the ground's own points.
const Terrain Origin = 0

// TerrainPart is the origin of the ground's own points laid as its n-th part: a mask hides
// them as it hides Terrain's, and Remove takes the part away alone.
func TerrainPart(n uint64) Origin { return Origin(diagram.Part(n)) }

func (o Origin) ground() bool { return diagram.Origin(o).Ground() }

// Group names a cell of the game's made of several points: every point naming it, of any
// origin and any Put, is a part of that one cell. Zero is none: the point is a cell by itself.
type Group uint64

// Point is a point of the plane as its caller states it.
type Point struct {
	At     geom.Vec
	Height float32
	// Keep is the coarsest tolerance the point still stands at, From the finest: a thing laid
	// twice, in full for the fine and plainly for the coarse, shows as either.
	Keep float32
	From float32
	// Drawn keeps the point out of the game's diagram.
	Drawn bool
	// Step sets the point's cell apart in height from its neighbours of another Step: a kerb.
	Step uint32
	// Group is the cell of the game's the point is a part of.
	Group Group
}

// Line is rows of points along a path, aligned across it: two rows as far either side of a
// line put the cells' edges on that line, in the game's diagram and in the view's alike.
type Line struct {
	Path []geom.Vec
	// Spacing is how far apart along the path the game's points lie at most, Fine the view's;
	// Fine zero lays none of the view's own.
	Spacing float32
	Fine    float32
	// Within is how far the game's cells' edges may stray from the path's own curve: on a
	// bend the game's points close up until they keep to it. Zero leaves them Spacing apart.
	Within float32
	// Smooth is how far the view's cells' edges may stray from it: the view's points close up
	// on a bend the game's cells take in a few. Zero leaves the view's Fine apart.
	Smooth float32
	// Reach is the farthest row of everything laid along this path, where it is laid in
	// several lines: they must agree on it to stand across from each other. Zero is the
	// farthest of Offsets.
	Reach float32
	// Head and Tail are how long the stretch at the path's start and at its end is, where
	// set: two lines meeting end to end with the same one stand across that end from each
	// other, and the cells' edges lie on it.
	Head, Tail float32
	// Offsets are the rows' distances from the path, to its left where positive.
	Offsets []float32
	// Height is the rows' height where the path passes at; nil lays them at zero.
	Height func(at geom.Vec) float32
	// Lift is added to Height.
	Lift float32
	// Step is the rows' points' Step, Group their Group.
	Step  uint32
	Group Group
	// Drawn lays the rows in the view alone: none of their points is the game's.
	Drawn bool
	// From and Keep are the tolerances the rows stand between, Keep zero at any coarser;
	// Detail is the coarsest the view's own points between the game's stand at.
	From, Keep float32
	Detail     float32
}

// Changes is what the edits and an Update did to the game's cells.
type Changes struct {
	Born     []uid.UID64
	Gone     []uid.UID64
	Reshaped []uid.UID64
	// Rebuilt counts the regions of the game's points worked out anew, Drawn the view's.
	Rebuilt int
	Drawn   int
	// Redrawn are boxes that hold every place the view's ground changed at.
	Redrawn []geom.AABB
}

type rec struct {
	pt     Point
	origin Origin
	view   uid.UID64
	inView bool
	live   bool
}

type shown struct {
	area geom.AABB
	tol  float32
}

// an area of more squares than this is found by going through the wide ones
const wideArea = 4096

// Plane holds the points and both diagrams.
type Plane struct {
	game, view *diagram.Layer
	tolerance  float32
	recs       []rec
	free       []int
	store      map[diagram.Square][]int
	side       float32
	origins    map[Origin][]int
	masks      *diagram.Masks
	shown      []shown
	shownAt    map[geom.AABB]int
	shownIn    map[diagram.Square][]int
	wide       []int
	asked      []diagram.Corner
}

// New is a plane ending at edge. The view's points are expected about side apart at their
// finest; the points whose Keep is no less than game are the game's.
func New(edge geom.AABB, side, game float32) *Plane {
	masks := diagram.NewMasks(4 * side)
	g := diagram.NewLayer(edge, 2*side, masks)
	g.Joins = true
	return &Plane{
		game:      g,
		view:      diagram.NewLayer(edge, side, nil),
		tolerance: game,
		store:     map[diagram.Square][]int{},
		side:      4 * side,
		origins:   map[Origin][]int{},
		masks:     masks,
		shownAt:   map[geom.AABB]int{},
		shownIn:   map[diagram.Square][]int{},
	}
}

func (p *Plane) squareOf(at geom.Vec) diagram.Square {
	return diagram.Square{
		int32(math.Floor(float64(at.X / p.side))),
		int32(math.Floor(float64(at.Y / p.side))),
	}
}

// toleranceAt is the tolerance of the area shown last among those holding a place
func (p *Plane) toleranceAt(at geom.Vec) float32 {
	best := -1
	holds := func(k int) bool {
		a := p.shown[k].area
		return at.X >= a.TopLeft.X && at.X < a.BottomRight.X &&
			at.Y >= a.TopLeft.Y && at.Y < a.BottomRight.Y
	}
	for _, k := range p.shownIn[p.squareOf(at)] {
		if k > best && holds(k) {
			best = k
		}
	}
	for _, k := range p.wide {
		if k > best && holds(k) {
			best = k
		}
	}
	if best < 0 {
		return p.tolerance
	}
	return p.shown[best].tol
}

// sync puts a point into the view or takes it out, as the place is shown and masked now
func (p *Plane) sync(k int) {
	r := &p.recs[k]
	tol := p.toleranceAt(r.pt.At)
	want := r.live && r.pt.Keep >= tol && r.pt.From <= tol
	want = want && !(r.origin.ground() && p.masks.Covers(r.pt.At))
	switch {
	case want && !r.inView:
		r.view, r.inView = put(p.view, r.origin, r.pt), true
	case !want && r.inView:
		p.view.Drop(r.view)
		r.inView = false
	}
}

func (p *Plane) refresh(lo, hi geom.Vec) {
	within := func(k int) {
		at := p.recs[k].pt.At
		if at.X >= lo.X && at.X <= hi.X && at.Y >= lo.Y && at.Y <= hi.Y {
			p.sync(k)
		}
	}
	a, b := p.squareOf(lo), p.squareOf(hi)
	if int(b[0]-a[0]+1)*int(b[1]-a[1]+1) > len(p.store) {
		// the squares held walked in the order the box's are, so the same points come into
		// the view in the same order either way
		held := make([]diagram.Square, 0, len(p.store))
		for sq := range p.store {
			held = append(held, sq)
		}
		slices.SortFunc(held, func(s, u diagram.Square) int {
			return cmp.Or(cmp.Compare(s[0], u[0]), cmp.Compare(s[1], u[1]))
		})
		for _, sq := range held {
			for _, k := range p.store[sq] {
				within(k)
			}
		}
		return
	}
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, k := range p.store[diagram.Square{sx, sy}] {
				within(k)
			}
		}
	}
}

// Put adds points of an origin. It returns for each of the game's among them the id of its
// cell, its group's where it names one, and the zero id for the view's own.
func (p *Plane) Put(o Origin, points ...Point) []uid.UID64 {
	ids := make([]uid.UID64, len(points))
	for n, pt := range points {
		if pt.Keep >= p.tolerance && pt.From <= p.tolerance && !pt.Drawn {
			ids[n] = p.game.CellOf(put(p.game, o, pt).Index())
		}
		k := len(p.recs)
		if n := len(p.free); n > 0 {
			k, p.free = p.free[n-1], p.free[:n-1]
			p.recs[k] = rec{pt: pt, origin: o, live: true}
		} else {
			p.recs = append(p.recs, rec{pt: pt, origin: o, live: true})
		}
		sq := p.squareOf(pt.At)
		p.store[sq] = append(p.store[sq], k)
		p.origins[o] = append(p.origins[o], k)
		p.sync(k)
	}
	return ids
}

// Lay puts a line's rows of points for an origin: the game's, standing at any tolerance, and
// between them the view's own.
func (p *Plane) Lay(o Origin, l Line) []uid.UID64 { return p.Put(o, l.Points()...) }

// Points are the points Lay puts for the line: worked out apart from a plane, they are put
// when it suits.
func (l Line) Points() []Point {
	reach := l.Reach
	for _, off := range l.Offsets {
		reach = max(reach, float32(math.Abs(float64(off))))
	}
	var pts []Point
	for _, st := range stations(l, reach) {
		keep := l.Detail
		if st.game {
			keep = l.Keep
			if keep == 0 {
				keep = float32(math.Inf(1))
			}
		}
		h := l.Lift
		if l.Height != nil {
			h += l.Height(st.at)
		}
		for _, off := range l.Offsets {
			pts = append(pts, Point{
				At:     geom.NewVec(st.at.X+st.left.X*off, st.at.Y+st.left.Y*off),
				Height: h,
				Step:   l.Step,
				Group:  l.Group,
				Keep:   keep,
				From:   l.From,
				Drawn:  l.Drawn || !st.game,
			})
		}
	}
	return pts
}

// Remove takes an origin's points away and lifts what it masked.
func (p *Plane) Remove(o Origin) {
	p.game.Remove(diagram.Origin(o))
	for _, k := range p.origins[o] {
		p.recs[k].live = false
		p.sync(k)
		sq := p.squareOf(p.recs[k].pt.At)
		held := p.store[sq]
		if i := slices.Index(held, k); i >= 0 {
			held[i] = held[len(held)-1]
			held = held[:len(held)-1]
		}
		if len(held) == 0 {
			delete(p.store, sq)
		} else {
			p.store[sq] = held
		}
		p.free = append(p.free, k)
	}
	delete(p.origins, o)
	for _, out := range p.masks.Remove(diagram.Origin(o)) {
		lo, hi := diagram.Bounds(out)
		p.game.Unmask(lo, hi)
		p.refresh(lo, hi)
	}
}

// Mask hides the terrain's points inside an outline for as long as o stands.
func (p *Plane) Mask(o Origin, outline []geom.Vec) {
	p.masks.Add(diagram.Origin(o), outline)
	p.game.Mask(outline)
	lo, hi := diagram.Bounds(outline)
	p.refresh(lo, hi)
}

// Show sets the tolerance an area is drawn at; where none was set the game's holds.
func (p *Plane) Show(area geom.AABB, tolerance float32) {
	if k, ok := p.shownAt[area]; ok {
		p.shown[k].tol = tolerance
	} else {
		k = len(p.shown)
		p.shown = append(p.shown, shown{area, tolerance})
		p.shownAt[area] = k
		a, b := p.squareOf(area.TopLeft), p.squareOf(area.BottomRight)
		if int(b[0]-a[0]+1)*int(b[1]-a[1]+1) > wideArea {
			p.wide = append(p.wide, k)
		} else {
			for sx := a[0]; sx <= b[0]; sx++ {
				for sy := a[1]; sy <= b[1]; sy++ {
					sq := diagram.Square{sx, sy}
					p.shownIn[sq] = append(p.shownIn[sq], k)
				}
			}
		}
	}
	p.refresh(area.TopLeft, area.BottomRight)
}

// Update works out the cells the edits touched, up to budget of them in each diagram, and
// says what changed in the game's.
func (p *Plane) Update(budget int) Changes {
	ch := Changes{Born: p.game.Born, Gone: p.game.Gone}
	p.game.Born, p.game.Gone = nil, nil
	p.view.Born, p.view.Gone = p.view.Born[:0], p.view.Gone[:0]
	// the diagrams share nothing: worked out side by side
	var game sync.WaitGroup
	game.Go(func() { ch.Reshaped, ch.Rebuilt = p.game.Update(budget) })
	_, ch.Drawn = p.view.Update(budget)
	game.Wait()
	ch.Redrawn, p.view.Redrawn = p.view.Redrawn, nil
	return ch
}

// Pending reports whether cells still wait for an Update.
func (p *Plane) Pending() bool { return len(p.game.Dirty) > 0 || len(p.view.Dirty) > 0 }

// Cells is how many cells the game's diagram holds: a group counts once.
func (p *Plane) Cells() int { return p.game.Count }

// Drawn is how many cells the view's diagram holds.
func (p *Plane) Drawn() int { return p.view.Count }

// CellAt is the game's cell a place lies in: its nearest point's.
func (p *Plane) CellAt(at geom.Vec) (uid.UID64, bool) {
	i, ok := p.game.CellAt(at)
	if !ok {
		return 0, false
	}
	return p.game.CellOf(i), true
}

// CellsUnder calls fn for every cell of the game's the box touches, each once.
func (p *Plane) CellsUnder(box geom.AABB, fn func(uid.UID64)) {
	l := p.game
	l.Mark()
	grow := geom.NewVec(l.Side, l.Side)
	a, b := l.SquareOf(box.TopLeft.Sub(grow)), l.SquareOf(box.BottomRight.Add(grow))
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			for _, i := range l.Bucket(diagram.Square{sx, sy}) {
				if diagram.Touches(l.Shapes[i].Poly, box) && l.First(i) {
					fn(l.CellOf(i))
				}
			}
		}
	}
}

func (p *Plane) index(id uid.UID64) (uint32, bool) {
	i := id.Index()
	return i, int(i) < len(p.game.Sites) && p.game.Sites[i].ID == id && p.game.Visible(i)
}

// Neighbours appends to buf the game's cells sharing an edge with c, each once.
func (p *Plane) Neighbours(c uid.UID64, buf []uid.UID64) []uid.UID64 {
	l := p.game
	from := len(buf)
	near := func(i uint32) {
		for _, j := range l.Shapes[i].Near {
			if n := l.CellOf(j); n != c && !slices.Contains(buf[from:], n) {
				buf = append(buf, n)
			}
		}
	}
	if g, ok := l.Joined(c); ok {
		l.Members(g, near)
	} else if i, ok := p.index(c); ok {
		near(i)
	}
	return buf
}

// Outline is a game's cell: its polygon, its point and its origin. A group's are the ring
// round its points' regions (its largest piece's where they fall apart) and its least point.
func (p *Plane) Outline(c uid.UID64) (poly []geom.Vec, at geom.Vec, o Origin) {
	l := p.game
	if g, ok := l.Joined(c); ok {
		best := 0.0
		for _, ring := range l.Rings(g) {
			if a := area(ring); a > best {
				poly, best = ring, a
			}
		}
		lead := l.Lead(g)
		return poly, l.Sites[lead].At, Origin(l.Sites[lead].Origin)
	}
	i, ok := p.index(c)
	if !ok {
		return nil, geom.Vec{}, 0
	}
	return l.Shapes[i].Poly, l.Sites[i].At, Origin(l.Sites[i].Origin)
}

// Rings appends to buf the rings of a game's cell's outline: round each of its pieces the way
// round that turns left, round each hole the other way. A cell of one point has one ring.
func (p *Plane) Rings(c uid.UID64, buf [][]geom.Vec) [][]geom.Vec {
	if g, ok := p.game.Joined(c); ok {
		return append(buf, p.game.Rings(g)...)
	}
	if i, ok := p.index(c); ok {
		buf = append(buf, p.game.Shapes[i].Poly)
	}
	return buf
}

func area(ring []geom.Vec) float64 {
	var a float64
	for k, u := range ring {
		v := ring[(k+1)%len(ring)]
		a += float64(u.X)*float64(v.Y) - float64(v.X)*float64(u.Y)
	}
	return a / 2
}

// Each calls fn for every cell of the game's.
func (p *Plane) Each(fn func(uid.UID64)) {
	l := p.game
	l.Mark()
	for i := range l.Sites {
		if l.Visible(uint32(i)) && l.First(uint32(i)) {
			fn(l.CellOf(uint32(i)))
		}
	}
}

// Cell is a cell of the view's, round one point: its Group is the point's.
type Cell struct {
	At     geom.Vec
	Height float32
	Origin Origin
	Step   uint32
	Group  Group
	// Poly is the cell's corners, Heights theirs for this cell, Over the place of the point
	// across the edge from each corner to the next and Edged whether there is one.
	Poly    []geom.Vec
	Heights []float32
	Over    []geom.Vec
	Edged   []bool
}

// Walk calls fn for every cell of the view's whose point lies in an area. The Cell and its
// slices hold until fn returns.
func (p *Plane) Walk(area geom.AABB, fn func(Cell)) {
	l := p.view
	var c Cell
	l.Each(area, func(i uint32) {
		pt, shape := l.Sites[i], l.Shapes[i]
		c.At, c.Height, c.Origin, c.Step = pt.At, pt.Height, Origin(pt.Origin), pt.Step
		c.Group = Group(pt.Group)
		c.Poly = append(c.Poly[:0], shape.Poly...)
		c.Heights, c.Over, c.Edged = c.Heights[:0], c.Over[:0], c.Edged[:0]
		for k, corner := range c.Poly {
			c.Heights = append(c.Heights, l.CornerHeight(corner, i))
			j := shape.Over[k]
			c.Edged = append(c.Edged, j >= 0)
			if j >= 0 {
				c.Over = append(c.Over, l.Sites[j].At)
			} else {
				c.Over = append(c.Over, geom.Vec{})
			}
		}
		fn(c)
	})
}

// Surface is the ground over an area as triangles, as the view shows it: the cells whose
// points lie in the area, each a fan from its point to its corners, and a face down every
// step between two cells. paint, where given, colours a cell by its origin.
func (p *Plane) Surface(area geom.AABB, paint func(Origin) [3]float32) mosaic.Mesh {
	l := p.view
	var m mosaic.Mesh
	var tag uint64
	tri := func(col [3]float32, v ...[3]float32) {
		m.Tags = append(m.Tags, tag)
		for _, x := range v {
			m.Positions = append(m.Positions, x[:]...)
			m.Colors = append(m.Colors, col[:]...)
		}
	}
	normal := func(n up) {
		m.Normals = append(m.Normals, float32(n.x), float32(n.y), float32(n.z))
	}
	// the corners' heights first, side by side, in the order the cells ask for them
	asked := p.asked[:0]
	l.Each(area, func(i uint32) {
		c, shape := l.Sites[i], l.Shapes[i]
		for _, u := range shape.Poly {
			asked = append(asked, diagram.Corner{At: u, Own: i})
		}
		for k, j := range shape.Over {
			if j < 0 || l.Sites[j].Step == c.Step || uint32(j) < i {
				continue
			}
			u, v := shape.Poly[k], shape.Poly[(k+1)%len(shape.Poly)]
			asked = append(asked, diagram.Corner{At: u, Own: uint32(j)},
				diagram.Corner{At: v, Own: uint32(j)})
		}
	})
	p.asked = asked
	l.Heights(asked)
	var fan []up
	var heights []float64
	l.Each(area, func(i uint32) {
		c, shape := l.Sites[i], l.Shapes[i]
		col := [3]float32{0.5, 0.5, 0.5}
		if paint != nil {
			col = paint(Origin(c.Origin))
		}
		tag = uint64(c.Origin)
		mid := [3]float32{c.At.X, c.At.Y, c.Height}
		n := len(shape.Poly)
		// each face of the cell's fan, and the way up off it; a corner's is its two faces'
		fan, heights = fan[:0], heights[:0]
		var all up
		for _, u := range shape.Poly {
			heights = append(heights, float64(l.CornerHeight(u, i)))
		}
		for k := range shape.Poly {
			u, v := shape.Poly[k], shape.Poly[(k+1)%n]
			ax, ay, az := float64(u.X-c.At.X), float64(u.Y-c.At.Y), heights[k]-float64(c.Height)
			bx, by, bz := float64(v.X-c.At.X), float64(v.Y-c.At.Y), heights[(k+1)%n]-float64(c.Height)
			f := up{x: ay*bz - az*by, y: az*bx - ax*bz, z: ax*by - ay*bx}
			if f.z < 0 {
				f = up{x: -f.x, y: -f.y, z: -f.z}
			}
			if d := math.Sqrt(f.x*f.x + f.y*f.y + f.z*f.z); d > 0 {
				f = up{x: f.x / d, y: f.y / d, z: f.z / d}
			}
			fan = append(fan, f)
			all = up{x: all.x + f.x, y: all.y + f.y, z: all.z + f.z}
		}
		sum := func(a, b up) up { return up{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z} }
		for k := range shape.Poly {
			u, v := shape.Poly[k], shape.Poly[(k+1)%n]
			hu, hv := float32(heights[k]), float32(heights[(k+1)%n])
			tri(col, mid, [3]float32{u.X, u.Y, hu}, [3]float32{v.X, v.Y, hv})
			normal(all)
			normal(sum(fan[(k+n-1)%n], fan[k]))
			normal(sum(fan[k], fan[(k+1)%n]))
			j := shape.Over[k]
			if j < 0 || l.Sites[j].Step == c.Step || uint32(j) < i {
				continue
			}
			ju, jv := l.CornerHeight(u, uint32(j)), l.CornerHeight(v, uint32(j))
			tri(col, [3]float32{u.X, u.Y, hu}, [3]float32{u.X, u.Y, ju}, [3]float32{v.X, v.Y, jv})
			tri(col, [3]float32{u.X, u.Y, hu}, [3]float32{v.X, v.Y, jv}, [3]float32{v.X, v.Y, hv})
			// a step's face stands upright along its edge
			side := up{x: float64(v.Y - u.Y), y: float64(u.X - v.X)}
			for range 6 {
				normal(side)
			}
		}
	})
	return m
}

// up is a way off a surface
type vec struct{ x, y float64 }

func put(l *diagram.Layer, o Origin, pt Point) uid.UID64 {
	return l.Put(diagram.Origin(o), pt.At, pt.Height, pt.Keep, pt.Step, diagram.Group(pt.Group))
}

type up struct{ x, y, z float64 }

// HeightAt is the ground's height at a place as the view shows it there.
func (p *Plane) HeightAt(at geom.Vec) (float32, bool) { return p.view.HeightAt(at) }

type station struct {
	at, left geom.Vec
	game     bool
}

// stations are the places along a path its rows' points stand across: the game's as far
// apart as spacing lets and, on a bend, as the edges between them keep within of the curve the
// farthest row runs, reach from the path; between each two the view's own, about fine apart.
func stations(l Line, reach float32) []station {
	spacing, fine, within := l.Spacing, l.Fine, l.Within
	head, tail := float64(l.Head), float64(l.Tail)
	path := slices.Compact(slices.Clone(l.Path))
	var total float64
	lens := make([]float64, len(path))
	for k := 1; k < len(path); k++ {
		total += math.Hypot(float64(path[k].X-path[k-1].X), float64(path[k].Y-path[k-1].Y))
		lens[k] = total
	}
	along := func(s float64) vec {
		s = math.Max(0, math.Min(total, s))
		k := 1
		for k < len(path)-1 && lens[k] < s {
			k++
		}
		t := (s - lens[k-1]) / (lens[k] - lens[k-1])
		return vec{
			float64(path[k-1].X) + t*float64(path[k].X-path[k-1].X),
			float64(path[k-1].Y) + t*float64(path[k].Y-path[k-1].Y),
		}
	}
	heading := func(s float64) float64 {
		a, b := along(s-0.5), along(s+0.5)
		return math.Atan2(b.y-a.y, b.x-a.x)
	}
	// how long a stretch from s may be: its chord's edges, a polygon round the curve, stand
	// off the farthest row's arc by its radius times half the turn squared, halved
	allowed := func(s float64, within float32) float64 {
		if within <= 0 {
			return float64(spacing)
		}
		const span = 2.0
		s = math.Max(span+0.5, math.Min(total-span-0.5, s))
		turn := math.Abs(math.Remainder(heading(s+span)-heading(s-span), 2*math.Pi))
		if turn < 1e-4 {
			return float64(spacing)
		}
		r := 2 * span / turn
		return math.Min(float64(spacing), 2*r*math.Sqrt(2*float64(within)/(r+float64(reach))))
	}
	var out []station
	put := func(s float64, game bool) {
		at, a, b := along(s), along(s-0.5), along(s+0.5)
		tx, ty := b.x-a.x, b.y-a.y
		l := math.Hypot(tx, ty)
		out = append(out, station{
			at:   geom.NewVec(float32(at.x), float32(at.y)),
			left: geom.NewVec(float32(-ty/l), float32(tx/l)),
			game: game,
		})
	}
	for s := 0.0; s < total-1e-6; {
		var step float64
		switch body := total - tail; {
		case s == 0 && head > 0:
			step = head
		case tail > 0 && s >= body-1e-6:
			step = total - s
		default:
			// the longest stretch that neither it nor a stretch as long either side of it
			// asks to be shorter: a cell beside a bend's reaches as far as its own
			least := float64(spacing)
			for q := 0.0; s+q < body; q += 0.25 {
				least = min(least, allowed(s+q, within), allowed(s-q, within),
					allowed(s+2*q, within), allowed(s+2*q-0.25, within))
				if q >= least {
					break
				}
				step = q
			}
			step = math.Max(step+0.25, 1)
			if left := body - s; left < 1.5*step {
				step = left
			}
		}
		m := 1
		if fine > 0 {
			m = max(1, int(math.Ceil(step/float64(fine)-0.25)))
		}
		if l.Smooth > 0 {
			least := step
			for q := s; q <= s+step; q += 0.25 {
				least = math.Min(least, allowed(q, l.Smooth))
			}
			m = max(m, int(math.Ceil(step/least-0.25)))
		}
		m |= 1 // odd: the game's lies amid
		for j := 0; j < m; j++ {
			put(s+(float64(j)+0.5)*step/float64(m), j == m/2)
		}
		s += step
	}
	return out
}
