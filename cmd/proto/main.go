// Command proto draws the prototype's pictures: a ground of points, a road laid over it as
// rows of points, and the stretch an edit leaves waiting.
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/mosaic"
	"github.com/kjkrol/mosaic/plane"
	"github.com/kjkrol/uid"
)

const (
	apart = 2.0
	side  = 10.0
	game  = 1.0
	lane  = 3.5
	road  = plane.Origin(1)
	walk  = plane.Origin(2)
	verge = plane.Origin(3)
)

var area = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(160, 100))

func path() []geom.Vec {
	var p []geom.Vec
	for x := float32(-5); x <= 70; x += 2 {
		p = append(p, geom.NewVec(x, 30))
	}
	for a := 0.0; a <= math.Pi/2; a += 0.02 {
		p = append(p, geom.NewVec(70+40*float32(math.Sin(a)), 70-40*float32(math.Cos(a))))
	}
	for y := float32(72); y <= 105; y += 2 {
		p = append(p, geom.NewVec(110, y))
	}
	return p
}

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

func hills(at geom.Vec) float32 {
	x, y := float64(at.X), float64(at.Y)
	return float32(5*math.Sin(x/26)*math.Cos(y/31) + 2.5*math.Sin((x+y)/13))
}

// the road's height where it passes at: the ground's, evened over a stretch either way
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

// how the ground beside the pavement is laid: as the game's cells, in the view alone, or as
// the game's with a row of the ground's own closing it
const (
	vergeKept = iota
	vergeDrawn
	vergeClosed
)

const bank = plane.Origin(5)

func lay(p *plane.Plane, verges int) {
	pth := path()
	p.Mask(road, corridor(pth, 3*lane+6.5))
	l := plane.Line{
		Path: pth, Spacing: 12, Fine: lane, Within: 0.5, Smooth: 0.05, Reach: 4.5 * lane,
		Height: grade,
	}
	l.Offsets, l.Step = []float32{-1.5 * lane, -0.5 * lane, 0.5 * lane, 1.5 * lane}, 1
	p.Lay(road, l)
	l.Step, l.Lift = 0, 0.15
	l.Offsets = []float32{-2.5 * lane, 2.5 * lane}
	p.Lay(walk, l)
	l.Offsets, l.Drawn = []float32{-3.5 * lane, 3.5 * lane}, verges == vergeDrawn
	p.Lay(verge, l)
	if verges == vergeClosed {
		l.Offsets, l.Lift, l.Height = []float32{-4.5 * lane, 4.5 * lane}, 0, hills
		p.Lay(bank, l)
	}
}

// the game takes the row beside the pavement for ground of the road's own
var vergeIsGround bool

func paint(o plane.Origin) [3]float32 {
	if o == verge && vergeIsGround {
		o = bank
	}
	switch o {
	case road:
		return [3]float32{0.33, 0.35, 0.36}
	case walk:
		return [3]float32{0.73, 0.70, 0.65}
	case verge:
		return [3]float32{0.56, 0.68, 0.38}
	case bank:
		return [3]float32{0.45, 0.63, 0.33}
	case hub:
		return [3]float32{0.42, 0.42, 0.47}
	}
	return [3]float32{0.36, 0.60, 0.30}
}

// oblique draws the mesh from the south-east, its triangles from the farthest to the nearest
func oblique(m mosaic.Mesh, file string) {
	type tri struct {
		pts   [3][2]float64
		depth float64
		col   [3]float64
	}
	const (
		scale = 7.0
		rise  = 2.2
	)
	lx, ly, lz := -0.45, -0.35, 0.82
	var tris []tri
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for t := 0; t+8 < len(m.Positions); t += 9 {
		var v [3][3]float64
		var out tri
		for k := range 3 {
			v[k] = [3]float64{
				float64(m.Positions[t+3*k]),
				float64(m.Positions[t+3*k+1]),
				float64(m.Positions[t+3*k+2]),
			}
			sx := (v[k][0] - v[k][1]) * 0.866 * scale
			sy := ((v[k][0]+v[k][1])*0.5 - v[k][2]*rise) * scale * 0.7
			out.pts[k] = [2]float64{sx, sy}
			out.depth += v[k][0] + v[k][1]
			minX, maxX = math.Min(minX, sx), math.Max(maxX, sx)
			minY, maxY = math.Min(minY, sy), math.Max(maxY, sy)
		}
		e1 := [3]float64{v[1][0] - v[0][0], v[1][1] - v[0][1], v[1][2] - v[0][2]}
		e2 := [3]float64{v[2][0] - v[0][0], v[2][1] - v[0][1], v[2][2] - v[0][2]}
		nx, ny, nz := e1[1]*e2[2]-e1[2]*e2[1], e1[2]*e2[0]-e1[0]*e2[2], e1[0]*e2[1]-e1[1]*e2[0]
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l == 0 {
			continue
		}
		if nz < 0 {
			nx, ny, nz = -nx, -ny, -nz
		}
		light := 0.35 + 0.75*math.Max(0, (nx*lx+ny*ly+nz*lz)/l)
		for k := range 3 {
			out.col[k] = math.Min(1, float64(m.Colors[t+k])*light)
		}
		tris = append(tris, out)
	}
	slices.SortFunc(tris, func(a, b tri) int {
		switch {
		case a.depth < b.depth:
			return -1
		case a.depth > b.depth:
			return 1
		}
		return 0
	})
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" `+
		`viewBox="%.1f %.1f %.1f %.1f"><rect x="%.1f" y="%.1f" width="100%%" height="100%%" `+
		`fill="#101418"/>`+"\n", maxX-minX+20, maxY-minY+20, minX-10, minY-10,
		maxX-minX+20, maxY-minY+20, minX-10, minY-10)
	for _, t := range tris {
		c := fmt.Sprintf("#%02x%02x%02x", int(t.col[0]*255), int(t.col[1]*255), int(t.col[2]*255))
		fmt.Fprintf(&b, `<polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="%s" stroke="%s" `+
			`stroke-width="0.4"/>`+"\n", t.pts[0][0], t.pts[0][1], t.pts[1][0], t.pts[1][1],
			t.pts[2][0], t.pts[2][1], c, c)
	}
	b.WriteString("</svg>\n")
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
}

func shade(col [3]float32, at geom.Vec) string {
	h := (math.Float32bits(at.X)*2654435761 ^ math.Float32bits(at.Y)*40503) >> 7 % 64
	k := 0.8 + 0.4*float32(h)/64
	return fmt.Sprintf("#%02x%02x%02x", int(min(1, col[0]*k)*255), int(min(1, col[1]*k)*255),
		int(min(1, col[2]*k)*255))
}

func open(b *strings.Builder, view geom.AABB, scale float64) {
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" `+
		`viewBox="%.2f %.2f %.2f %.2f"><rect x="%.2f" y="%.2f" width="100%%" height="100%%" `+
		`fill="#1d2b1f"/>`+"\n", float64(view.BottomRight.X-view.TopLeft.X)*scale,
		float64(view.BottomRight.Y-view.TopLeft.Y)*scale, view.TopLeft.X, view.TopLeft.Y,
		view.BottomRight.X-view.TopLeft.X, view.BottomRight.Y-view.TopLeft.Y,
		view.TopLeft.X, view.TopLeft.Y)
}

func cell(b *strings.Builder, poly []geom.Vec, at geom.Vec, o plane.Origin, scale float64) {
	if len(poly) < 3 {
		return
	}
	col := paint(o)
	fill := shade(col, at)
	if o != plane.Terrain {
		fill = shade(col, geom.Vec{})
	}
	b.WriteString(`<polygon points="`)
	for _, v := range poly {
		fmt.Fprintf(b, "%.3f,%.3f ", v.X, v.Y)
	}
	fmt.Fprintf(b, `" fill="%s" stroke="#10160f" stroke-width="%.3f"/>`+"\n", fill, 0.6/scale)
	fmt.Fprintf(b, `<circle cx="%.3f" cy="%.3f" r="%.3f" fill="#0b0f0a"/>`+"\n",
		at.X, at.Y, 1.4/scale)
}

func save(b *strings.Builder, file string) {
	b.WriteString("</svg>\n")
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
}

// drawGame draws the game's diagram: the cells that are entities
func drawGame(p *plane.Plane, file string, view geom.AABB, scale float64) {
	var b strings.Builder
	open(&b, view, scale)
	p.CellsUnder(view, func(c uid.UID64) {
		poly, at, o := p.Outline(c)
		cell(&b, poly, at, o, scale)
	})
	save(&b, file)
}

// drawView draws the view's diagram: what the surface is made of
func drawView(p *plane.Plane, file string, view geom.AABB, scale float64) {
	var b strings.Builder
	open(&b, view, scale)
	p.Walk(area, func(c plane.Cell) { cell(&b, c.Poly, c.At, c.Origin, scale) })
	save(&b, file)
}

func main() {
	out := "."
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	bend := geom.NewAABB(geom.NewVec(62, 18), geom.NewVec(122, 62))
	p := plane.New(area, side, game)
	p.Show(area, 0)
	t := time.Now()
	p.Put(plane.Terrain, plane.Relief(area, apart, 7, hills, 6)...)
	p.Update(math.MaxInt)
	fmt.Printf("ground: %d cells of the game's, %d of the view's, in %v\n", p.Cells(), p.Drawn(),
		time.Since(t).Round(time.Microsecond))

	t = time.Now()
	before := p.Cells()
	lay(p, vergeKept)
	ch := p.Update(math.MaxInt)
	fmt.Printf("road: %v; the game's cells %d → %d (born %d, gone %d), worked out %d of the "+
		"game's and %d of the view's\n", time.Since(t).Round(time.Microsecond), before,
		p.Cells(), len(ch.Born), len(ch.Gone), ch.Rebuilt, ch.Drawn)
	drawGame(p, filepath.Join(out, "1-game.svg"), area, 8)
	drawView(p, filepath.Join(out, "2-view.svg"), area, 8)
	drawGame(p, filepath.Join(out, "3-game-bend.svg"), bend, 22)

	t = time.Now()
	surface := p.Surface(area, paint)
	fmt.Printf("surface at its finest: %d triangles in %v\n", surface.Triangles(),
		time.Since(t).Round(time.Microsecond))
	oblique(surface, filepath.Join(out, "4-surface.svg"))
	glb, err := os.Create(filepath.Join(out, "ground.glb"))
	if err != nil {
		panic(err)
	}
	if err := mosaic.WriteGLB(glb, surface); err != nil {
		panic(err)
	}
	glb.Close()

	// the detail a camera in the plane's corner would ask for, sector by sector
	t = time.Now()
	for x := float32(0); x < 160; x += 20 {
		for y := float32(0); y < 100; y += 20 {
			tol := float32(2)
			switch d := math.Hypot(float64(x+10), float64(y+10)); {
			case d < 70:
				tol = 0
			case d < 110:
				tol = 0.5
			case d < 150:
				tol = 1
			}
			p.Show(geom.NewAABB(geom.NewVec(x, y), geom.NewVec(x+20, y+20)), tol)
		}
	}
	ch = p.Update(math.MaxInt)
	far := p.Surface(area, paint)
	fmt.Printf("detail falling off: %d cells of the view's, %d triangles, shown and drawn in %v; "+
		"the game's cells %d, changed %d\n", p.Drawn(), far.Triangles(),
		time.Since(t).Round(time.Microsecond), p.Cells(),
		len(ch.Born)+len(ch.Gone)+len(ch.Reshaped))
	drawView(p, filepath.Join(out, "5-view-detail.svg"), area, 8)
	oblique(far, filepath.Join(out, "6-surface-detail.svg"))
	junctions(out)
	verges(out)
}
