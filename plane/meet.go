package plane

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane/internal/diagram"
)

// Arm is a line's end at a meeting: the way it leaves the place and how far from its path
// its edge runs either side.
type Arm struct {
	Away geom.Vec
	Half float32
	// Path is the line the arm runs along, its first point at the place, where it does not run
	// straight on along Away: Away is then read off it.
	Path []geom.Vec
}

// Meeting is where lines' ends come together: how far from the place each arm ends, and the
// edge's path from each arm's end round the corner to the next arm's, the place on its left.
// Two arms that never part meet at one place amid their lines, a corner of one point.
type Meeting struct {
	Ends    []float32
	Corners [][]geom.Vec

	at    geom.Vec
	arms  []Arm
	ways  []*way
	bends []bend
}

func cross(a, b geom.Vec) float64 { return float64(a.X)*float64(b.Y) - float64(a.Y)*float64(b.X) }

func left(v geom.Vec) geom.Vec { return geom.NewVec(-v.Y, v.X) }

func along(from, way geom.Vec, by float64) geom.Vec {
	return geom.NewVec(from.X+way.X*float32(by), from.Y+way.Y*float32(by))
}

// corner is where the edges of an arm and of the next one would cross: how far along each,
// and the angle of the block between them; straight where they run on as one
func corner(at geom.Vec, a, b Arm, grown float32) (da, db, angle float64, straight bool) {
	angle = math.Atan2(cross(a.Away, b.Away), float64(a.Away.X*b.Away.X+a.Away.Y*b.Away.Y))
	if angle <= 0 {
		angle += 2 * math.Pi
	}
	if math.Abs(angle-math.Pi) < 0.02 {
		return 0, 0, angle, true
	}
	if angle > math.Pi {
		panic("plane: arms more than a straight angle apart")
	}
	pa := along(at, left(a.Away), float64(a.Half+grown))
	pb := along(at, left(b.Away), -float64(b.Half+grown))
	d := geom.NewVec(pb.X-pa.X, pb.Y-pa.Y)
	den := cross(a.Away, b.Away)
	return cross(d, b.Away) / den, cross(d, a.Away) / den, angle, false
}

// Meet is the meeting of arms round a place, given the way round it that turns left: each
// corner rounded at a radius, and a lead as long as lead before every arm's end. Arms along
// paths meet as the package's Meeting section tells, as real maps draw them.
func Meet(at geom.Vec, arms []Arm, radius, lead float32) Meeting {
	for _, a := range arms {
		if len(a.Path) > 1 {
			return meetAlong(at, arms, radius, lead)
		}
	}
	m := Meeting{at: at, arms: arms, Ends: make([]float32, len(arms))}
	n := len(arms)
	type fillet struct {
		da, db, tangent, angle float64
		straight               bool
	}
	fillets := make([]fillet, n)
	for k := range arms {
		f := &fillets[k]
		f.da, f.db, f.angle, f.straight = corner(at, arms[k], arms[(k+1)%n], 0)
		if !f.straight {
			f.tangent = float64(radius) / math.Tan(f.angle/2)
		}
		j := (k + 1) % n
		m.Ends[k] = max(m.Ends[k], float32(f.da+f.tangent)+lead)
		m.Ends[j] = max(m.Ends[j], float32(f.db+f.tangent)+lead)
	}
	for k := range arms {
		a, b, f := arms[k], arms[(k+1)%n], fillets[k]
		pa := along(at, left(a.Away), float64(a.Half))
		pb := along(at, left(b.Away), -float64(b.Half))
		path := []geom.Vec{along(pa, a.Away, float64(m.Ends[k]))}
		if f.straight {
			path = append(path, pa)
		} else {
			x := along(pa, a.Away, f.da)
			from, to := along(x, a.Away, f.tangent), along(x, b.Away, f.tangent)
			mid := geom.NewVec(a.Away.X+b.Away.X, a.Away.Y+b.Away.Y)
			l := math.Hypot(float64(mid.X), float64(mid.Y))
			o := along(x, mid, float64(radius)/math.Sin(f.angle/2)/l)
			a0 := math.Atan2(float64(from.Y-o.Y), float64(from.X-o.X))
			sweep := math.Pi - f.angle
			steps := max(2, int(math.Ceil(sweep*float64(radius)/0.1)))
			path = append(path, from)
			for s := 1; s < steps; s++ {
				ang := a0 - sweep*float64(s)/float64(steps)
				path = append(path, geom.NewVec(
					o.X+radius*float32(math.Cos(ang)), o.Y+radius*float32(math.Sin(ang))))
			}
			path = append(path, to)
		}
		m.Corners = append(m.Corners, append(path, along(pb, b.Away, float64(m.Ends[(k+1)%n]))))
	}
	return m
}

// Outline is the meeting's own ground: its corners' edges and, between them, the arms' ends.
func (m Meeting) Outline() []geom.Vec {
	var out []geom.Vec
	for _, c := range m.Corners {
		out = append(out, c...)
	}
	return out
}

// Block is the ground between the arm k and the next out to grown past their edges, as far
// along each as it ends: what a mask of the meeting's takes the terrain's points from.
func (m Meeting) Block(k int, grown float32) []geom.Vec {
	if m.ways != nil {
		return m.blockAlong(k, grown)
	}
	n := len(m.arms)
	j := (k + 1) % n
	a, b := m.arms[k], m.arms[j]
	da, db, _, straight := corner(m.at, a, b, grown)
	ea, eb := max(float64(m.Ends[k]), da), max(float64(m.Ends[j]), db)
	pa := along(m.at, left(a.Away), float64(a.Half+grown))
	pb := along(m.at, left(b.Away), -float64(b.Half+grown))
	out := []geom.Vec{m.at, along(m.at, a.Away, ea), along(pa, a.Away, ea)}
	if !straight {
		out = append(out, along(pa, a.Away, da))
	}
	return append(out, along(pb, b.Away, eb), along(m.at, b.Away, eb))
}

// Inside is those of the points that lie inside an outline and leave it where it is at a
// tolerance: none nearer a place on the outline than the points the plane already holds
// standing there at it.
func (p *Plane) Inside(outline []geom.Vec, points []Point, tolerance float32) []Point {
	const every, slack = 0.25, 0.3
	type sample struct {
		at   geom.Vec
		held float64
	}
	var samples []sample
	for k, a := range outline {
		b := outline[(k+1)%len(outline)]
		l := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
		for s := 0.0; s < l; s += every {
			at := geom.NewVec(a.X+(b.X-a.X)*float32(s/l), a.Y+(b.Y-a.Y)*float32(s/l))
			if held, ok := p.nearest(at, tolerance); ok {
				samples = append(samples, sample{at, held})
			}
		}
	}
	var out []Point
search:
	for _, pt := range points {
		if !diagram.Inside(outline, pt.At) {
			continue
		}
		for _, s := range samples {
			if math.Hypot(float64(pt.At.X-s.at.X), float64(pt.At.Y-s.at.Y)) < s.held+slack {
				continue search
			}
		}
		out = append(out, pt)
	}
	return out
}

// nearest is how far from a place the nearest point standing at a tolerance lies, the
// terrain's under a mask left out
func (p *Plane) nearest(at geom.Vec, tolerance float32) (float64, bool) {
	sq := p.squareOf(at)
	for rings := int32(1); rings <= 8; rings *= 2 {
		best := math.Inf(1)
		for dx := -rings; dx <= rings; dx++ {
			for dy := -rings; dy <= rings; dy++ {
				for _, k := range p.store[diagram.Square{sq[0] + dx, sq[1] + dy}] {
					r := &p.recs[k]
					if !r.live || r.pt.Keep < tolerance || r.pt.From > tolerance ||
						r.origin.ground() && p.masks.Covers(r.pt.At) {
						continue
					}
					d := math.Hypot(float64(r.pt.At.X-at.X), float64(r.pt.At.Y-at.Y))
					best = math.Min(best, d)
				}
			}
		}
		if best <= float64(rings)*float64(p.side) {
			return best, true
		}
	}
	return 0, false
}
