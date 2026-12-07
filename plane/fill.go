package plane

import (
	"math"
	"slices"

	"github.com/kjkrol/aabbworld/geom"
)

// Fill is the terrain's points over an area, no two nearer than apart: a set that depends on
// the seed and the place alone, never on the area asked for. With a ladder of tolerances,
// finest first, the points thin out rung by rung, twice as far apart at each: a point's Keep
// is the last rung it stands at, and the points of the last rung stand at any tolerance.
func Fill(
	area geom.AABB, apart float32, seed uint64, height func(geom.Vec) float32, ladder ...float32,
) []Point {
	s := newScatter(apart, seed, max(len(ladder), 1))
	var out []Point
	for rung := s.rungs - 1; rung >= 0; rung-- {
		keep := float32(0)
		switch {
		case len(ladder) > 1 && rung == s.rungs-1:
			keep = float32(math.Inf(1))
		case len(ladder) > 1:
			keep = ladder[rung]
		}
		s.each(rung, area, func(at geom.Vec) {
			pt := Point{At: at, Keep: keep}
			if height != nil {
				pt.Height = height(at)
			}
			out = append(out, pt)
		})
	}
	return out
}

// scatter is the points of a seed, rung by rung from the sparsest: a rung's stand twice as
// far apart as the one's under it, each rung scattered on its own and giving way to those
// over it, so a rung is known without the ones under it and a place without the rest
type scatter struct {
	apart  float64
	seed   uint64
	rungs  int
	cands  []map[[2]int64][]spot
	firsts []map[[2]int64][]spot
	lefts  []map[[2]int64][]spot
	held   []map[[2]int64][]spot
}

type spot struct {
	x, y float64
	pri  uint64
}

func newScatter(apart float32, seed uint64, rungs int) *scatter {
	s := &scatter{apart: float64(apart), seed: seed, rungs: rungs}
	s.cands = make([]map[[2]int64][]spot, rungs)
	s.firsts = make([]map[[2]int64][]spot, rungs)
	s.lefts = make([]map[[2]int64][]spot, rungs)
	s.held = make([]map[[2]int64][]spot, rungs)
	for k := range s.held {
		s.cands[k], s.firsts[k] = map[[2]int64][]spot{}, map[[2]int64][]spot{}
		s.lefts[k] = map[[2]int64][]spot{}
		s.held[k] = map[[2]int64][]spot{}
	}
	return s
}

func (s *scatter) radius(rung int) float64 { return s.apart * math.Pow(2, float64(rung)) }

// candidates are a square's own of a rung, ten a disc of the rung's radius, but those a point
// of a rung over it stands too near
func (s *scatter) candidates(rung int, sq [2]int64) []spot {
	if c, ok := s.cands[rung][sq]; ok {
		return c
	}
	const dense = 10
	r := s.radius(rung)
	side := 4 * r
	per := int(math.Ceil(dense * side * side / (math.Pi * r * r)))
	c := make([]spot, 0, per)
	salt := mix(s.seed + uint64(rung)*0xD6E8FEB86659FD93)
	for j := range per {
		h := mix(salt ^ mix(uint64(sq[0])*0x9E3779B97F4A7C15^mix(uint64(sq[1]))) + uint64(j))
		at := spot{
			x:   (float64(sq[0]) + unit(h)) * side,
			y:   (float64(sq[1]) + unit(mix(h))) * side,
			pri: mix(mix(h)),
		}
		// the finest are many: there the rungs over it take the points that stand, later
		if rung == 0 || !s.taken(rung+1, at, r) {
			c = append(c, at)
		}
	}
	s.cands[rung][sq] = c
	return c
}

// near reports whether one of the spots a square and those round it have, as of gives them,
// lies within r of c and, where stronger is set, is stronger than it
func (s *scatter) near(
	of func(sq [2]int64) []spot, sq [2]int64, c spot, r float64, stronger bool,
) bool {
	// a square of the rung, 4r a side, a hair wider, holds no spot within r of c unless it
	// reaches within r of it
	side := 4 * r
	slack := side * 1e-6
	reaches := func(k int64, at float64) bool {
		return float64(k)*side-slack < at+r && float64(k+1)*side+slack > at-r
	}
	for dx := int64(-1); dx <= 1; dx++ {
		if !reaches(sq[0]+dx, c.x) {
			continue
		}
		for dy := int64(-1); dy <= 1; dy++ {
			if !reaches(sq[1]+dy, c.y) {
				continue
			}
			for _, o := range of([2]int64{sq[0] + dx, sq[1] + dy}) {
				ex, ey := o.x-c.x, o.y-c.y
				if (o.x != c.x || o.y != c.y) && (!stronger || o.pri > c.pri) &&
					ex*ex+ey*ey < r*r {
					return true
				}
			}
		}
	}
	return false
}

// first are a square's candidates of a rung with none stronger within the rung's radius
func (s *scatter) first(rung int, sq [2]int64) []spot {
	if h, ok := s.firsts[rung][sq]; ok {
		return h
	}
	r := s.radius(rung)
	all := func(sq [2]int64) []spot { return s.candidates(rung, sq) }
	out := []spot{}
	for _, c := range all(sq) {
		if !s.near(all, sq, c, r, true) {
			out = append(out, c)
		}
	}
	s.firsts[rung][sq] = out
	return out
}

// left are a square's candidates of a rung none of the first stands within the radius of
func (s *scatter) left(rung int, sq [2]int64) []spot {
	if l, ok := s.lefts[rung][sq]; ok {
		return l
	}
	r := s.radius(rung)
	firsts := func(sq [2]int64) []spot { return s.first(rung, sq) }
	own := s.first(rung, sq)
	out := []spot{}
	for _, c := range s.candidates(rung, sq) {
		if !slices.Contains(own, c) && !s.near(firsts, sq, c, r, false) {
			out = append(out, c)
		}
	}
	s.lefts[rung][sq] = out
	return out
}

// standing are a square's points of a rung: the first and, of a rung over the finest, of the
// candidates they leave room for those with none stronger of them within the radius. The
// sparser rungs are so nearly as full as their radius lets them be, and tell the heights
// between them the better; the finest is as thin as the ground's cost lets it be.
func (s *scatter) standing(rung int, sq [2]int64) []spot {
	if h, ok := s.held[rung][sq]; ok {
		return h
	}
	r := s.radius(rung)
	if rung == 0 {
		out := []spot{}
		for _, c := range s.first(rung, sq) {
			if !s.taken(rung+1, c, r) {
				out = append(out, c)
			}
		}
		s.held[rung][sq] = out
		return out
	}
	left := func(sq [2]int64) []spot { return s.left(rung, sq) }
	out := slices.Clone(s.first(rung, sq))
	for _, c := range left(sq) {
		if !s.near(left, sq, c, r, true) {
			out = append(out, c)
		}
	}
	s.held[rung][sq] = out
	return out
}

// taken reports whether a point of the rungs from rung up stands within r of c
func (s *scatter) taken(rung int, c spot, r float64) bool {
	for ; rung < s.rungs; rung++ {
		side := 4 * s.radius(rung)
		x0, x1 := int64(math.Floor((c.x-r)/side)), int64(math.Floor((c.x+r)/side))
		y0, y1 := int64(math.Floor((c.y-r)/side)), int64(math.Floor((c.y+r)/side))
		for sx := x0; sx <= x1; sx++ {
			for sy := y0; sy <= y1; sy++ {
				for _, o := range s.standing(rung, [2]int64{sx, sy}) {
					ex, ey := o.x-c.x, o.y-c.y
					if ex*ex+ey*ey < r*r {
						return true
					}
				}
			}
		}
	}
	return false
}

// each calls fn with every point of a rung in an area
func (s *scatter) each(rung int, area geom.AABB, fn func(at geom.Vec)) {
	side := 4 * s.radius(rung)
	x0 := int64(math.Floor(float64(area.TopLeft.X) / side))
	x1 := int64(math.Floor(float64(area.BottomRight.X) / side))
	y0 := int64(math.Floor(float64(area.TopLeft.Y) / side))
	y1 := int64(math.Floor(float64(area.BottomRight.Y) / side))
	for sx := x0; sx <= x1; sx++ {
		for sy := y0; sy <= y1; sy++ {
			for _, c := range s.standing(rung, [2]int64{sx, sy}) {
				at := geom.NewVec(float32(c.x), float32(c.y))
				if at.X < area.TopLeft.X || at.X >= area.BottomRight.X ||
					at.Y < area.TopLeft.Y || at.Y >= area.BottomRight.Y {
					continue
				}
				fn(at)
			}
		}
	}
}

func mix(z uint64) uint64 {
	z += 0x9E3779B97F4A7C15
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func unit(h uint64) float64 { return float64(h>>11) / float64(1<<53) }
