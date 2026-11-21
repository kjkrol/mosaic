package plane_test

import (
	"fmt"
	"math"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic/plane"
)

// A hill with a road across it, shown whole near and within two metres far off.
func Example() {
	edge := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(256, 256))
	hill := func(at geom.Vec) float32 {
		return 20 * float32(math.Sin(float64(at.X)/60)*math.Cos(float64(at.Y)/70))
	}
	// buckets 10 m a side; the game's diagram keeps to the ground within a metre
	p := plane.New(edge, 10, 1)
	p.Put(plane.Terrain, plane.Relief(edge, 2, 7, hill, 6)...)

	const road plane.Origin = 1
	p.Lay(road, plane.Line{
		Path:    []geom.Vec{geom.NewVec(0, 128), geom.NewVec(256, 128)},
		Spacing: 12,
		Offsets: []float32{-1.75, 1.75},
		Reach:   6,
		Height:  hill,
	})

	near := geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(128, 256))
	far := geom.NewAABB(geom.NewVec(128, 0), geom.NewVec(256, 256))
	p.Show(near, 0)
	p.Show(far, 2)
	for p.Pending() {
		p.Update(1000)
	}

	fine, coarse := p.Surface(near, nil), p.Surface(far, nil)
	fmt.Println(fine.Triangles() > coarse.Triangles())
	// Output: true
}
