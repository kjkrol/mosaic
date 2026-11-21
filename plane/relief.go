package plane

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
)

// Relief is Fill's points over an area, each one's Keep how far the ground would lie from its
// height without it: where the sparser points round it already tell its height it stands at
// the finest tolerances alone. The points thin out over as many rungs, twice as far apart at
// each, and those of the last stand at any tolerance.
func Relief(
	area geom.AABB, apart float32, seed uint64, height func(geom.Vec) float32, rungs int,
) []Point {
	ladder := make([]float32, rungs)
	for k := range ladder {
		ladder[k] = float32(k)
	}
	pts := Fill(area, apart, seed, height, ladder...)
	rung := make([]int, len(pts))
	for i, pt := range pts {
		rung[i] = rungs
		if !math.IsInf(float64(pt.Keep), 1) {
			rung[i] = int(pt.Keep)
		}
	}
	for k := rungs - 1; k >= 0; k-- {
		side := float64(apart) * math.Pow(2, float64(k+1))
		grid := map[[2]int64][]int{}
		for i, pt := range pts {
			if rung[i] > k {
				c := [2]int64{
					int64(math.Floor(float64(pt.At.X) / side)),
					int64(math.Floor(float64(pt.At.Y) / side)),
				}
				grid[c] = append(grid[c], i)
			}
		}
		for i := range pts {
			if rung[i] == k {
				pts[i].Keep = surplus(pts, grid, side, i)
			}
		}
	}
	return pts
}

// surplus is how far a point's height lies from the plane through the sparser points round
// it, the nearer weighing more; none where they do not span a plane
func surplus(pts []Point, grid map[[2]int64][]int, side float64, i int) float32 {
	x, y := float64(pts[i].At.X), float64(pts[i].At.Y)
	gx, gy := int64(math.Floor(x/side)), int64(math.Floor(y/side))
	// the normal equations of z = a·dx + b·dy + c
	var sxx, sxy, sx, syy, sy, s, sxz, syz, sz float64
	n := 0
	for dx := int64(-2); dx <= 2; dx++ {
		for dy := int64(-2); dy <= 2; dy++ {
			for _, j := range grid[[2]int64{gx + dx, gy + dy}] {
				ex, ey := float64(pts[j].At.X)-x, float64(pts[j].At.Y)-y
				d2 := ex*ex + ey*ey
				if d2 > 4*side*side {
					continue
				}
				w := 1 / (d2 * d2)
				z := float64(pts[j].Height)
				sxx, sxy, sx = sxx+w*ex*ex, sxy+w*ex*ey, sx+w*ex
				syy, sy, s = syy+w*ey*ey, sy+w*ey, s+w
				sxz, syz, sz = sxz+w*ex*z, syz+w*ey*z, sz+w*z
				n++
			}
		}
	}
	det := sxx*(syy*s-sy*sy) - sxy*(sxy*s-sy*sx) + sx*(sxy*sy-syy*sx)
	if n < 3 || math.Abs(det) < 1e-12*sxx*syy*s {
		return float32(math.Inf(1))
	}
	c := (sxx*(syy*sz-sy*syz) - sxy*(sxy*sz-sx*syz) + sxz*(sxy*sy-syy*sx)) / det
	return float32(math.Abs(float64(pts[i].Height) - c))
}
