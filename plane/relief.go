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
	return Coarse(area, apart, seed, height, rungs, 0)
}

// Coarse is Relief's points of the rungs from from up alone, twice as far apart at each: the
// same ground told from afar, at the cost of its sparser points.
func Coarse(
	area geom.AABB, apart float32, seed uint64, height func(geom.Vec) float32, rungs, from int,
) []Point {
	s := newScatter(apart, seed, max(rungs, 1))
	var pts []Point
	var rung []int
	inside := 0
	// the points of the area first, then those round it a rung's surplus reads
	for k := s.rungs - 1; k >= from; k-- {
		s.each(k, area, func(at geom.Vec) {
			pts = append(pts, Point{At: at, Height: height(at), Keep: float32(math.Inf(1))})
			rung = append(rung, k)
		})
	}
	inside = len(pts)
	for k := s.rungs - 1; k > from; k-- {
		reach := float32(2 * s.radius(k))
		grown := geom.NewAABB(
			area.TopLeft.Sub(geom.NewVec(reach, reach)), area.BottomRight.Add(geom.NewVec(reach, reach)))
		s.each(k, grown, func(at geom.Vec) {
			if at.X >= area.TopLeft.X && at.X < area.BottomRight.X &&
				at.Y >= area.TopLeft.Y && at.Y < area.BottomRight.Y {
				return
			}
			pts = append(pts, Point{At: at, Height: height(at)})
			rung = append(rung, k)
		})
	}
	for k := s.rungs - 2; k >= from; k-- {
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
		for i := range pts[:inside] {
			if rung[i] == k {
				pts[i].Keep = surplus(pts, grid, side, i)
			}
		}
	}
	return pts[:inside]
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
