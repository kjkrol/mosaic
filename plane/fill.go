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
	const dense = 10 // candidates a disc of radius apart
	side := float64(apart) * 4
	per := int(math.Ceil(dense * side * side / (math.Pi * float64(apart) * float64(apart))))
	type cand struct {
		x, y float64
		pri  uint64
	}
	cache := map[[2]int64][]cand{}
	of := func(sx, sy int64) []cand {
		k := [2]int64{sx, sy}
		if c, ok := cache[k]; ok {
			return c
		}
		c := make([]cand, per)
		for j := range c {
			h := mix(seed ^ mix(uint64(sx)*0x9E3779B97F4A7C15^mix(uint64(sy))) + uint64(j))
			c[j] = cand{
				x:   (float64(sx) + unit(h)) * side,
				y:   (float64(sy) + unit(mix(h))) * side,
				pri: mix(mix(h)),
			}
		}
		cache[k] = c
		return c
	}
	x0 := int64(math.Floor(float64(area.TopLeft.X) / side))
	x1 := int64(math.Floor(float64(area.BottomRight.X) / side))
	y0 := int64(math.Floor(float64(area.TopLeft.Y) / side))
	y1 := int64(math.Floor(float64(area.BottomRight.Y) / side))
	r2 := float64(apart) * float64(apart)
	var out []Point
	var pris []uint64
	for sx := x0; sx <= x1; sx++ {
		for sy := y0; sy <= y1; sy++ {
			for _, c := range of(sx, sy) {
				if c.x < float64(area.TopLeft.X) || c.x >= float64(area.BottomRight.X) ||
					c.y < float64(area.TopLeft.Y) || c.y >= float64(area.BottomRight.Y) {
					continue
				}
				keep := true
			search:
				for dx := int64(-1); dx <= 1; dx++ {
					for dy := int64(-1); dy <= 1; dy++ {
						for _, o := range of(sx+dx, sy+dy) {
							ex, ey := o.x-c.x, o.y-c.y
							if o.pri > c.pri && ex*ex+ey*ey < r2 {
								keep = false
								break search
							}
						}
					}
				}
				if keep {
					at := geom.NewVec(float32(c.x), float32(c.y))
					pt := Point{At: at}
					if height != nil {
						pt.Height = height(at)
					}
					out = append(out, pt)
					pris = append(pris, c.pri)
				}
			}
		}
	}
	thin(out, pris, apart, ladder)
	return out
}

// thin gives each point its Keep: at every rung the strongest stand, none nearer than twice
// the rung before's distance to another standing
func thin(pts []Point, pris []uint64, apart float32, ladder []float32) {
	if len(ladder) < 2 {
		return
	}
	order := make([]int, len(pts))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		switch {
		case pris[a] > pris[b]:
			return -1
		case pris[a] < pris[b]:
			return 1
		}
		return 0
	})
	standing := order
	for rung := 1; rung < len(ladder); rung++ {
		r := float64(apart) * math.Pow(2, float64(rung))
		grid := map[[2]int64][]int{}
		var next []int
		for _, i := range standing {
			x, y := float64(pts[i].At.X), float64(pts[i].At.Y)
			gx, gy := int64(math.Floor(x/r)), int64(math.Floor(y/r))
			free := true
		search:
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for _, j := range grid[[2]int64{gx + dx, gy + dy}] {
						ex, ey := float64(pts[j].At.X)-x, float64(pts[j].At.Y)-y
						if ex*ex+ey*ey < r*r {
							free = false
							break search
						}
					}
				}
			}
			if free {
				grid[[2]int64{gx, gy}] = append(grid[[2]int64{gx, gy}], i)
				next = append(next, i)
				pts[i].Keep = ladder[rung]
			}
		}
		standing = next
	}
	for _, i := range standing {
		pts[i].Keep = float32(math.Inf(1))
	}
}

func mix(z uint64) uint64 {
	z += 0x9E3779B97F4A7C15
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func unit(h uint64) float64 { return float64(h>>11) / float64(1<<53) }
