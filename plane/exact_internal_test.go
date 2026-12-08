package plane

import (
	"cmp"
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// crossingsOfEvery is crossings the plain way: every segment of one edge against every segment
// of the other
func crossingsOfEvery(u, v *way, grown float64) []crossing {
	pu, au := u.side(1, grown, u.reach())
	pv, av := v.side(-1, grown, v.reach())
	apart := func(a, b, c, d vec) bool {
		return math.Max(c.x, d.x) < math.Min(a.x, b.x) || math.Min(c.x, d.x) > math.Max(a.x, b.x) ||
			math.Max(c.y, d.y) < math.Min(a.y, b.y) || math.Min(c.y, d.y) > math.Max(a.y, b.y)
	}
	var out []crossing
	for i := 0; i+1 < len(pu); i++ {
		a, b := pu[i], pu[i+1]
		ab := b.sub(a)
		for j := 0; j+1 < len(pv); j++ {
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
				su: au[i] + t*(au[i+1]-au[i]), sv: av[j] + q*(av[j+1]-av[j]), at: a.add(ab.mul(t)),
			}))
		}
	}
	slices.SortFunc(out, func(a, b crossing) int { return cmp.Compare(a.su+a.sv, b.su+b.sv) })
	return out
}

func TestEdgesCrossWhereEveryPairOfTheirSegmentsSays(t *testing.T) {
	b, err := os.ReadFile("testdata/meetings.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []meetCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	cases = append(cases, made("a cross of straight arms", 3.0, [][2]float32{toward(0, 80)},
		4.0, [][2]float32{toward(90, 60)}, 3.0, [][2]float32{toward(180, 90)},
		5.0, [][2]float32{toward(270, 70)}))
	found := 0
	for _, c := range cases {
		m := c.meet()
		for k, u := range m.ways {
			for j, v := range m.ways {
				if j == k {
					continue
				}
				for _, grown := range []float64{0, 0.5, 1.5, 3, 5} {
					got, want := crossings(u, v, grown), crossingsOfEvery(u, v, grown)
					if !slices.Equal(got, want) {
						t.Fatalf("%s: arms %d and %d grown %g cross at %v, every pair says %v",
							c.Place, k, j, grown, got, want)
					}
					found += len(got)
				}
			}
		}
	}
	if found == 0 {
		t.Fatal("no edges crossed")
	}
}

func TestShorterIsWhatTheLengthSays(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	near := 0
	for range 200000 {
		a := vec{rnd.NormFloat64() * 10, rnd.NormFloat64() * 10}
		r := a.len() * (1 + (rnd.Float64()-0.5)*1e-8)
		if rnd.IntN(4) == 0 {
			r = rnd.NormFloat64() * 10
		}
		if rnd.IntN(8) == 0 {
			r = a.len()
		}
		if shorter(a, r) != (a.len() < r) {
			t.Fatalf("%v is shorter than %v: %v, its length %v", a, r, shorter(a, r), a.len())
		}
		if math.Abs(a.len()-r) < 1e-7*r {
			near++
		}
	}
	if near == 0 {
		t.Fatal("no length within a hair of what it is held to")
	}
}

// nearEvery is near the plain way: every one of the nine squares read
func nearEvery(
	of func(sq [2]int64) []spot, sq [2]int64, c spot, r float64, stronger bool,
) bool {
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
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

func TestASpotIsNearWhatEveryOneOfTheNineSquaresSays(t *testing.T) {
	s := newScatter(2, 7, 6)
	asked, nears := 0, 0
	for rung := range s.rungs {
		r := s.radius(rung)
		all := func(sq [2]int64) []spot { return s.candidates(rung, sq) }
		firsts := func(sq [2]int64) []spot { return s.first(rung, sq) }
		for x := int64(-3); x <= 3; x++ {
			for y := int64(-3); y <= 3; y++ {
				sq := [2]int64{x, y}
				for _, c := range all(sq) {
					for _, stronger := range []bool{false, true} {
						for _, of := range []func([2]int64) []spot{all, firsts} {
							got := s.near(of, sq, c, r, stronger)
							if got != nearEvery(of, sq, c, r, stronger) {
								t.Fatalf("a spot of rung %d at %v near another: %v, every "+
									"square says %v", rung, c, got, !got)
							}
							asked++
							if got {
								nears++
							}
						}
					}
				}
			}
		}
	}
	if nears == 0 || nears == asked {
		t.Fatalf("%d of %d spots near another", nears, asked)
	}
}
