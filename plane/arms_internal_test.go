package plane

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
)

// the rounding and the lead the proof built its junctions with
const testRadius, testLead = 5, 3

type meetCase struct {
	Rule, Place string
	Arms        []struct {
		Half float32
		Path [][2]float32
	}
	// Radius is what the meeting is rounded at where it is not the proof's
	Radius float32
}

func (c meetCase) meet() Meeting {
	r := c.Radius
	if r == 0 {
		r = testRadius
	}
	return Meet(geom.Vec{}, c.arms(), r, testLead)
}

func (c meetCase) arms() []Arm {
	arms := make([]Arm, len(c.Arms))
	for k, a := range c.Arms {
		arms[k].Half = a.Half
		for _, p := range a.Path {
			arms[k].Path = append(arms[k].Path, geom.NewVec(p[0], p[1]))
		}
	}
	return arms
}

// meetings are the junctions of real maps where the rule fired, the arms' geometry as the
// proof laid them, the place at the origin
func meetings(t *testing.T, rule string) []meetCase {
	t.Helper()
	b, err := os.ReadFile("testdata/meetings.json")
	if err != nil {
		t.Fatal(err)
	}
	var all, out []meetCase
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if c.Rule == rule {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no meeting of the rule %q", rule)
	}
	return out
}

// made is a made-up meeting of arms along paths, each a half and its points
func made(place string, arms ...any) meetCase {
	c := meetCase{Place: place}
	for n := 0; n < len(arms); n += 2 {
		a := struct {
			Half float32
			Path [][2]float32
		}{Half: float32(arms[n].(float64))}
		a.Path = append([][2]float32{{0, 0}}, arms[n+1].([][2]float32)...)
		c.Arms = append(c.Arms, a)
	}
	return c
}

func toward(deg, long float64) [2]float32 {
	a := deg * math.Pi / 180
	return [2]float32{float32(long * math.Cos(a)), float32(long * math.Sin(a))}
}

func ends64(m Meeting) []float64 {
	out := make([]float64, len(m.Ends))
	for k, e := range m.Ends {
		out[k] = float64(e)
	}
	return out
}

// reaching is how deep each of two neighbouring arms' end lines reach into the other's ground
func reaching(m Meeting, ends []float64, k int) (float64, float64) {
	j := (k + 1) % len(ends)
	u, v := m.ways[k], m.ways[j]
	return v.depth(u.edge(1, 0, ends[k])), u.depth(v.edge(-1, 0, ends[j]))
}

// crossesItself reports where a path crosses itself, closed round where it is a ring
func crossesItself(p []vec, ring bool) error {
	n := len(p)
	last := n - 1
	if ring {
		last = n
	}
	for i := 0; i < last; i++ {
		a, ab := p[i], p[(i+1)%n].sub(p[i])
		for j := i + 2; j < last; j++ {
			if ring && i == 0 && j == n-1 {
				continue
			}
			c, cd := p[j], p[(j+1)%n].sub(p[j])
			den := ab.cross(cd)
			if math.Abs(den) < 1e-12 {
				continue
			}
			s, q := c.sub(a).cross(cd)/den, c.sub(a).cross(ab)/den
			if s > 1e-6 && s < 1-1e-6 && q > 1e-6 && q < 1-1e-6 {
				return fmt.Errorf("it crosses itself at %v", a.add(ab.mul(s)))
			}
		}
	}
	return nil
}

func vecs(p []geom.Vec) []vec {
	out := make([]vec, len(p))
	for i, q := range p {
		out[i] = vecOf(q)
	}
	return out
}

// whole says how a meeting's outline or a block of it is not a simple polygon
func whole(m Meeting) error {
	if err := crossesItself(vecs(m.Outline()), true); err != nil {
		return fmt.Errorf("the outline: %w", err)
	}
	for k := range m.Corners {
		if err := crossesItself(vecs(m.Block(k, 6)), true); err != nil {
			return fmt.Errorf("the block %d: %w", k, err)
		}
	}
	return nil
}

func TestASharpForksArmsEndWhereTheirSidesPart(t *testing.T) {
	cases := append(meetings(t, "fork"), made("two arms four degrees apart",
		3.0, [][2]float32{{120, 0}}, 3.0, [][2]float32{toward(4, 120)},
		3.0, [][2]float32{{-100, 0}}))
	for _, c := range cases {
		t.Run(c.Place, func(t *testing.T) {
			m := c.meet()
			fork := -1
			for k, b := range m.bends {
				if b.shape == crossed && math.Max(b.c.su, b.c.sv) > cornerReach {
					fork = k
				}
			}
			if fork < 0 {
				t.Fatal("no two arms part farther than a corner is looked for")
			}
			j := (fork + 1) % len(m.Ends)
			b := m.bends[fork]
			parted := func(ends []float64) error {
				if ends[fork] < b.c.su || ends[j] < b.c.sv {
					return fmt.Errorf("arms %d and %d end at %.2f and %.2f, short of where "+
						"their sides part, %.2f and %.2f", fork, j, ends[fork], ends[j], b.c.su,
						b.c.sv)
				}
				if du, dv := reaching(m, ends, fork); du > overlap || dv > overlap {
					return fmt.Errorf("their end lines reach %.2f and %.2f into each other", du, dv)
				}
				return nil
			}
			if err := parted(ends64(m)); err != nil {
				t.Fatal(err)
			}
			if err := whole(m); err != nil {
				t.Fatal(err)
			}
			// ended where two arms end that never part, they lie in each other
			nosed := ends64(m)
			nosed[fork], nosed[j] = unparted+testLead, unparted+testLead
			if parted(nosed) == nil {
				t.Fatal("the arms ended short of where they part are apart all the same")
			}
			t.Logf("sides part %.1f and %.1f m out; arms end at %.1f and %.1f", b.c.su, b.c.sv,
				m.Ends[fork], m.Ends[j])
		})
	}
}

func TestAnArmComingBackBesideItsNeighbourEndsShortOfIt(t *testing.T) {
	back := [][2]float32{{2, 2.5}, {4, 5}, {6, 7.5}, {8, 7.5}, {10, 6}, {12, 5}, {120, 5}}
	cases := append(meetings(t, "back"), made("an arm parting and coming back",
		3.0, [][2]float32{{120, 0}}, 3.0, back, 3.0, [][2]float32{{-100, 0}}))
	for _, c := range cases {
		t.Run(c.Place, func(t *testing.T) {
			m := c.meet()
			n := len(m.Ends)
			// no end line reaches into the neighbour's ground where the two come together
			// past their corner short of the end; an arm ending its comeBack short of where
			// they do is counted
			short := func(ends []float64) (int, error) {
				ended := 0
				for k, b := range m.bends {
					if b.shape != crossed {
						continue
					}
					j := (k + 1) % n
					du, dv := reaching(m, ends, k)
					for _, x := range b.xs[1:] {
						if x.su < ends[k] && du > overlap || x.sv < ends[j] && dv > overlap {
							return 0, fmt.Errorf("arms %d and %d come together short of their "+
								"ends and reach %.2f and %.2f into each other", k, j, du, dv)
						}
						if math.Abs(ends[k]-(x.su-comeBack)) < 1e-3 {
							ended++
						}
						if math.Abs(ends[j]-(x.sv-comeBack)) < 1e-3 {
							ended++
						}
					}
				}
				return ended, nil
			}
			ended, err := short(ends64(m))
			if err != nil {
				t.Fatal(err)
			}
			if ended == 0 {
				t.Fatal("no arm ends short of where it comes back beside its neighbour")
			}
			if err := whole(m); err != nil {
				t.Fatal(err)
			}
			// ended past where they come together, they lie in each other
			past := ends64(m)
			for k, b := range m.bends {
				if len(b.xs) > 1 {
					past[k] = math.Max(past[k], b.xs[1].su+1)
					past[(k+1)%n] = math.Max(past[(k+1)%n], b.xs[1].sv+1)
				}
			}
			if _, err := short(past); err == nil {
				t.Fatal("the arms ended past where they come together are apart all the same")
			}
			t.Logf("%d arm ends %.1f m short of where it comes back; ends %v", ended, comeBack,
				m.Ends)
		})
	}
}

// folded is an arm turning a quarter circle no wider than its half: its inner side folds
func folded() [][2]float32 {
	path := [][2]float32{{4, 0}}
	for a := 0.1; a <= math.Pi/2; a += 0.1 {
		path = append(path, [2]float32{float32(4 + 3*math.Sin(a)), float32(3 - 3*math.Cos(a))})
	}
	return append(path, [2]float32{7, 3.5}, [2]float32{7, 60})
}

func TestACornerCrossingItselfHasItsLoopCutOut(t *testing.T) {
	bent := made("an arm turning no wider than it is", 3.0, folded(),
		3.0, [][2]float32{toward(135, 50)}, 3.0, [][2]float32{{-60, 0}},
		3.0, [][2]float32{{0, -60}})
	bent.Radius = 8
	cases := append(meetings(t, "loop"), bent)
	for _, c := range cases {
		t.Run(c.Place, func(t *testing.T) {
			m := c.meet()
			looped := 0
			for k, corner := range m.Corners {
				if err := crossesItself(vecs(corner), false); err != nil {
					t.Fatalf("corner %d: %v", k, err)
				}
				if crossesItself(trimmed(m.corner(k, ends64(m))), false) != nil {
					looped++
				}
			}
			if err := whole(m); err != nil {
				t.Fatal(err)
			}
			if looped == 0 {
				t.Fatal("no corner crossed itself before its loops were cut out")
			}
		})
	}
}

func TestArmsThatNeverPartMeetAtOnePointAmid(t *testing.T) {
	cases := append(meetings(t, "amid"), made("two arms two degrees apart",
		3.0, [][2]float32{{60, 0}}, 3.0, [][2]float32{toward(2, 60)},
		3.0, [][2]float32{{-60, 0}}))
	for _, c := range cases {
		t.Run(c.Place, func(t *testing.T) {
			m := c.meet()
			k := -1
			for n, b := range m.bends {
				if b.shape == amid {
					k = n
				}
			}
			if k < 0 {
				t.Fatal("no two arms meet amid")
			}
			j := (k + 1) % len(m.Ends)
			u, v := m.ways[k], m.ways[j]
			ends := ends64(m)
			if du, dv := reaching(m, ends, k); du <= overlap || dv <= overlap {
				t.Fatalf("arms %d and %d reach only %.2f and %.2f into each other", k, j, du, dv)
			}
			for _, e := range []int{k, j} {
				if want := math.Min(unparted+testLead, m.ways[e].total); ends[e] < want-1e-3 {
					t.Fatalf("arm %d ends %.2f out, short of %.2f", e, ends[e], want)
				}
			}
			mid := u.point(ends[k]).add(v.point(ends[j])).mul(0.5)
			amidst := func(m Meeting) error {
				if c := m.Corners[k]; len(c) != 1 || vecOf(c[0]).sub(mid).len() > 1e-3 {
					return fmt.Errorf("the corner %v is not the one place amid the lines' "+
						"ends, %v", c, mid)
				}
				return whole(m)
			}
			if err := amidst(m); err != nil {
				t.Fatal(err)
			}
			nosed := m
			nosed.Corners = append([][]geom.Vec(nil), m.Corners...)
			nosed.Corners[k] = []geom.Vec{
				u.edge(1, 0, ends[k]).geom(),
				v.edge(-1, 0, ends[j]).geom(),
			}
			if amidst(nosed) == nil {
				t.Fatal("the edges' ends joined straight are one place amid all the same")
			}
		})
	}
}

// slim says where a path runs out and back round ground narrower than a sliver
func slim(p []vec) error {
	for i := range p {
		long := 0.0
		for j := i + 1; j < len(p); j++ {
			long += p[j].sub(p[j-1]).len()
			if j < i+3 || p[j].sub(p[i]).len() >= sliver || long < sliverRuns {
				continue
			}
			if 2*math.Abs(areaOf(p[i:j+1]))/long < sliver {
				return fmt.Errorf("it runs out and back round %.2f m² from %v to %v",
					math.Abs(areaOf(p[i:j+1])), p[i], p[j])
			}
		}
	}
	return nil
}

func TestASliverAtANoseIsCutAtItsMouth(t *testing.T) {
	thin := [][2]float32{
		{2, 2.4}, {4, 4.6}, {6, 6.1}, {8, 6.35}, {10, 6.4}, {12, 6}, {14, 5.6}, {16, 5.4},
		{120, 5.4},
	}
	cases := append(meetings(t, "sliver"), made("two arms a thin nose apart",
		3.0, [][2]float32{{120, 0}}, 3.0, thin, 3.0, [][2]float32{{-100, 0}}))
	for _, c := range cases {
		t.Run(c.Place, func(t *testing.T) {
			m := c.meet()
			cut := 0
			for k, corner := range m.Corners {
				if err := slim(vecs(corner)); err != nil {
					t.Fatalf("corner %d: %v", k, err)
				}
				if slim(untangled(trimmed(m.corner(k, ends64(m))))) != nil {
					cut++
				}
			}
			if err := whole(m); err != nil {
				t.Fatal(err)
			}
			if cut == 0 {
				t.Fatal("no corner ran round a sliver before it was cut")
			}
		})
	}
}
