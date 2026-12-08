package plane_test

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// town is a ground of hills 512 m a side crossed by roads every 64 m either way, each its
// lanes and pavements in rows mirrored across its kerbs, the ground masked under them: as
// dense as a town's board, shown at its finest
func town() (*plane.Plane, geom.AABB) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 512))
	p := plane.New(over, side, game)
	p.Show(over, 0)
	p.Put(plane.Terrain, plane.Relief(over, apart, 7, hills, rungs)...)
	for k := range 7 {
		at := float32(64*k + 64)
		for n, path := range [][]geom.Vec{
			{geom.NewVec(0, at), geom.NewVec(512, at)},
			{geom.NewVec(at, 0), geom.NewVec(at, 512)},
		} {
			o := plane.Origin(1 + 2*k + n)
			p.Mask(o, corridor(path, 3*lane+margin))
			p.Lay(o, plane.Line{
				Path: path, Spacing: far, Fine: lane, Reach: 3.5 * lane, Height: hills,
				Offsets: []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane}, Step: 1,
				Keep: 1, Detail: 0.25,
			})
			p.Lay(o, plane.Line{
				Path: path, Spacing: far, Fine: lane, Reach: 3.5 * lane, Height: hills,
				Offsets: []float32{-3.5 * lane, -2.5 * lane, 2.5 * lane, 3.5 * lane},
				Lift:    0.15, Keep: 1, Detail: 0.25,
			})
		}
	}
	return p, over
}

// BenchmarkUpdate works out both diagrams of a town laid whole.
func BenchmarkUpdate(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		p, _ := town()
		b.StartTimer()
		p.Update(math.MaxInt)
	}
}

// BenchmarkSurface is a town's triangles, its corners' heights worked out the first time.
func BenchmarkSurface(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		p, over := town()
		p.Update(math.MaxInt)
		b.StartTimer()
		p.Surface(over, nil)
	}
}

// BenchmarkCellAt finds the cells of the game's at places over a town.
func BenchmarkCellAt(b *testing.B) {
	p, _ := town()
	p.Update(math.MaxInt)
	rnd := rand.New(rand.NewPCG(1, 2))
	places := make([]geom.Vec, 4096)
	for k := range places {
		places[k] = geom.NewVec(rnd.Float32()*512, rnd.Float32()*512)
	}
	k := 0
	for b.Loop() {
		p.CellAt(places[k%len(places)])
		k++
	}
}

// BenchmarkRelief scatters a ground's points over 512 m a side.
func BenchmarkRelief(b *testing.B) {
	over := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(512, 512))
	for b.Loop() {
		plane.Relief(over, apart, 7, hills, rungs)
	}
}

// BenchmarkMeet meets the arms of the junctions of real maps the tests keep.
func BenchmarkMeet(b *testing.B) {
	raw, err := os.ReadFile("testdata/meetings.json")
	if err != nil {
		b.Fatal(err)
	}
	var cases []struct {
		Arms []struct {
			Half float32
			Path [][2]float32
		}
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		b.Fatal(err)
	}
	var meetings [][]plane.Arm
	for _, c := range cases {
		arms := make([]plane.Arm, len(c.Arms))
		for k, a := range c.Arms {
			arms[k].Half = a.Half
			for _, at := range a.Path {
				arms[k].Path = append(arms[k].Path, geom.NewVec(at[0], at[1]))
			}
		}
		meetings = append(meetings, arms)
	}
	for b.Loop() {
		for _, arms := range meetings {
			m := plane.Meet(geom.Vec{}, arms, 5, 3)
			for k := range arms {
				m.Block(k, 1.5)
			}
		}
	}
}
