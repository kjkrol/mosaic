// Command road lays a road with a bend over hills and shows the half near the origin whole
// and the far half within two metres: it prints what that costs and writes the ground as a
// picture from above and as glTF.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const (
	lane = 3.5

	road  plane.Origin = 1
	walk  plane.Origin = 2
	verge plane.Origin = 3
)

var (
	area = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(160, 100))
	near = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(80, 100))
	far  = geom.NewAABB(geom.NewVec(80, 0), geom.NewVec(160, 100))
)

func hills(at geom.Vec) float32 {
	x, y := float64(at.X), float64(at.Y)
	return float32(5*math.Sin(x/26)*math.Cos(y/31) + 2.5*math.Sin((x+y)/13))
}

// the road's height where it passes at: the hills', evened over a stretch either way
func grade(at geom.Vec) float32 {
	var sum float32
	n := 0
	for dx := float32(-12); dx <= 12; dx += 3 {
		for dy := float32(-12); dy <= 12; dy += 3 {
			sum += hills(geom.NewVec(at.X+dx, at.Y+dy))
			n++
		}
	}
	return sum / float32(n)
}

func route() []geom.Vec {
	var p []geom.Vec
	for x := float32(0); x <= 70; x += 2 {
		p = append(p, geom.NewVec(x, 30))
	}
	for a := 0.0; a <= math.Pi/2; a += 0.02 {
		p = append(p, geom.NewVec(70+40*float32(math.Sin(a)), 70-40*float32(math.Cos(a))))
	}
	for y := float32(72); y <= 100; y += 2 {
		p = append(p, geom.NewVec(110, y))
	}
	return p
}

// corridor is the outline of everything within half of a path.
func corridor(path []geom.Vec, half float32) []geom.Vec {
	var left, right []geom.Vec
	for k := range path {
		a, b := path[max(k-1, 0)], path[min(k+1, len(path)-1)]
		tx, ty := float64(b.X-a.X), float64(b.Y-a.Y)
		l := math.Hypot(tx, ty)
		nx, ny := float32(-ty/l), float32(tx/l)
		left = append(left, geom.NewVec(path[k].X+nx*half, path[k].Y+ny*half))
		right = append(right, geom.NewVec(path[k].X-nx*half, path[k].Y-ny*half))
	}
	slices.Reverse(right)
	return append(left, right...)
}

func paint(o plane.Origin) [3]float32 {
	switch o {
	case road:
		return [3]float32{0.33, 0.35, 0.36}
	case walk:
		return [3]float32{0.73, 0.70, 0.65}
	case verge:
		return [3]float32{0.56, 0.68, 0.38}
	}
	return [3]float32{0.45, 0.63, 0.33}
}

func main() {
	out := flag.String("out", ".", "the folder road.svg, game.svg and road.glb are written into")
	flag.Parse()

	// buckets 10 m a side; the game's diagram keeps to the ground within four metres: a game
	// needs few cells, and the view has its own points for the hills
	p := plane.New(area, 10, 4)
	p.Put(plane.Terrain, plane.Relief(area, 2, 7, hills, 6)...)

	// the hills' points give way under the road, whose rows stand there instead
	path := route()
	p.Mask(road, corridor(path, 3*lane))
	l := plane.Line{
		Path: path,
		// a cell of the game's as long as the road runs straight, up to this
		Spacing: 96,
		Fine:    lane,
		Within:  0.5,
		Smooth:  0.05,
		Reach:   2.5 * lane,
		Height:  grade,
		// the bend's own points stand up to two metres, so the road keeps its curve far off
		Detail: 2,
	}
	// two lanes: a row in the middle of each, so their edges lie on the lanes' lines
	l.Offsets, l.Step = []float32{-0.5 * lane, 0.5 * lane}, 1
	p.Lay(road, l)
	// a pavement either side, a kerb's height over the carriageway
	l.Offsets, l.Step, l.Lift = []float32{-1.5 * lane, 1.5 * lane}, 0, 0.15
	p.Lay(walk, l)
	// a row of ground beyond each pavement, closing its outer edge
	l.Offsets, l.Lift = []float32{-2.5 * lane, 2.5 * lane}, 0
	p.Lay(verge, l)

	p.Show(near, 0)
	p.Show(far, 2)
	for p.Pending() {
		p.Update(1000)
	}

	fine, coarse := p.Surface(near, paint), p.Surface(far, paint)
	fmt.Printf("the game's cells: %d\n", p.Cells())
	fmt.Printf("the view's cells: %d\n", p.Drawn())
	fmt.Printf("triangles shown whole: %d\n", fine.Triangles())
	fmt.Printf("triangles within 2 m:  %d\n", coarse.Triangles())

	whole := p.Surface(area, paint)
	glb, err := os.Create(filepath.Join(*out, "road.glb"))
	if err != nil {
		panic(err)
	}
	defer glb.Close()
	if err := mosaic.WriteGLB(glb, whole); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(*out, "road.svg"), []byte(above(p)), 0o644); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(*out, "game.svg"), []byte(played(p)), 0o644); err != nil {
		panic(err)
	}
}

// played draws the game's cells from above, each in its origin's colour, darker lower down:
// what a game counts, walks and builds on.
func played(p *plane.Plane) string {
	const scale = 6
	w, h := area.BottomRight.X-area.TopLeft.X, area.BottomRight.Y-area.TopLeft.Y
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" `+
		`viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#1d2b1f"/>`+"\n",
		w*scale, h*scale, w, h)
	b.WriteString(`<g stroke="#10160f" stroke-width="0.25" stroke-linejoin="round">` + "\n")
	p.Each(func(c uid.UID64) {
		poly, at, o := p.Outline(c)
		if len(poly) < 3 {
			return
		}
		col, lit := paint(o), 0.75+hills(at)/30
		b.WriteString(`<path d="M`)
		for _, v := range poly {
			fmt.Fprintf(&b, "%.1f %.1f ", v.X, v.Y)
		}
		fmt.Fprintf(&b, `Z" fill="#%02x%02x%02x"/>`+"\n", shade(col[0], lit),
			shade(col[1], lit), shade(col[2], lit))
	})
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

// above draws the view's cells from above, each in its origin's colour, darker lower down.
func above(p *plane.Plane) string {
	const scale = 6
	w, h := area.BottomRight.X-area.TopLeft.X, area.BottomRight.Y-area.TopLeft.Y
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" `+
		`viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#1d2b1f"/>`+"\n",
		w*scale, h*scale, w, h)
	b.WriteString(`<g stroke="#10160f" stroke-width="0.1" stroke-linejoin="round">` + "\n")
	p.Walk(area, func(c plane.Cell) {
		if len(c.Poly) < 3 {
			return
		}
		col, lit := paint(c.Origin), 0.75+c.Height/30
		b.WriteString(`<path d="M`)
		for _, v := range c.Poly {
			fmt.Fprintf(&b, "%.1f %.1f ", v.X, v.Y)
		}
		fmt.Fprintf(&b, `Z" fill="#%02x%02x%02x"/>`+"\n", shade(col[0], lit),
			shade(col[1], lit), shade(col[2], lit))
	})
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

func shade(c, lit float32) int { return int(min(1, max(0, c*lit)) * 255) }
