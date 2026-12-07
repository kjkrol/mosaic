// Command terrain lays a hill, a ridge, a gully and a plain as points with heights and shows
// the left half whole and the right half at a tolerance of a metre: it prints what that costs
// and writes the ground as pictures, from aside and from above, and as glTF.
package main

import (
	"cmp"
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

var (
	area = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(320, 200))
	near = geom.NewAABB(geom.NewVec(0, 0), geom.NewVec(160, 200))
	far  = geom.NewAABB(geom.NewVec(160, 0), geom.NewVec(320, 200))
)

func mound(x, y, cx, cy, wx, wy float64) float64 {
	dx, dy := (x-cx)/wx, (y-cy)/wy
	return math.Exp(-(dx*dx + dy*dy) / 2)
}

// ground is the land's height: a hill, a ridge beyond it, a gully down the hill's side and
// a plain at their feet
func ground(at geom.Vec) float32 {
	x, y := float64(at.X), float64(at.Y)
	h := 38*mound(x, y, 100, 78, 46, 40) + 26*mound(x, y, 262, 50, 26, 58)
	h += 1.2 * math.Sin(x/23) * math.Cos(y/29)
	// the gully runs from the hill's side down to the plain's corner
	ax, ay, bx, by := 118.0, 96.0, 300.0, 196.0
	t := ((x-ax)*(bx-ax) + (y-ay)*(by-ay)) / ((bx-ax)*(bx-ax) + (by-ay)*(by-ay))
	t = min(1, max(0, t))
	d := math.Hypot(x-ax-t*(bx-ax), y-ay-t*(by-ay))
	return float32(h - 7*math.Sin(math.Pi*min(1, 1.6*t))*math.Exp(-d*d/60))
}

// tint is the land's colour at a place: meadow low, dry grass and rock higher, lit from the
// picture's upper left
func tint(at geom.Vec) string {
	const d = 2
	gx := float64(ground(geom.NewVec(at.X+d, at.Y))-ground(geom.NewVec(at.X-d, at.Y))) / (2 * d)
	gy := float64(ground(geom.NewVec(at.X, at.Y+d))-ground(geom.NewVec(at.X, at.Y-d))) / (2 * d)
	lit := 0.42 + 0.72*max(0, (0.5*gx+0.6*gy+0.62)/math.Sqrt(gx*gx+gy*gy+1))
	stops := [][4]float64{
		{0, 0.40, 0.60, 0.30},
		{0.4, 0.60, 0.68, 0.36},
		{0.75, 0.66, 0.58, 0.40},
		{1, 0.74, 0.72, 0.68},
	}
	t := min(1, max(0, float64(ground(at))/38))
	k := 1
	for k < len(stops)-1 && t > stops[k][0] {
		k++
	}
	a, b := stops[k-1], stops[k]
	f := (t - a[0]) / (b[0] - a[0])
	var c [3]int
	for i := range c {
		c[i] = int(min(1, max(0, (a[i+1]+f*(b[i+1]-a[i+1]))*lit)) * 255)
	}
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}

func main() {
	out := flag.String("out", ".", "the folder the pictures and terrain.glb are written into")
	flag.Parse()

	// buckets 12 m a side; the game's cells are of the points standing at a metre's tolerance
	p := plane.New(area, 12, 1)
	// points three metres apart at their finest and twice as far at each of six rungs: a point
	// stands down to the tolerance the ground would stray from its height by without it
	p.Put(plane.Terrain, plane.Relief(area, 3, 7, ground, 6)...)

	p.Show(near, 0)
	p.Show(far, 1)
	for p.Pending() {
		p.Update(1000)
	}

	fine, coarse := p.Surface(near, nil), p.Surface(far, nil)
	fmt.Printf("the game's cells: %d\n", p.Cells())
	fmt.Printf("the view's cells: %d\n", p.Drawn())
	fmt.Printf("triangles shown whole: %d\n", fine.Triangles())
	fmt.Printf("triangles at 1 m:       %d\n", coarse.Triangles())

	glb, err := os.Create(filepath.Join(*out, "terrain.glb"))
	if err != nil {
		panic(err)
	}
	defer glb.Close()
	paint := func(plane.Origin) [3]float32 { return [3]float32{0.45, 0.63, 0.33} }
	if err := mosaic.WriteGLB(glb, p.Surface(area, paint)); err != nil {
		panic(err)
	}
	pictures := map[string]string{
		"terrain.svg":      aside(p),
		"terrain-view.svg": above(p),
		"terrain-game.svg": played(p),
	}
	for name, picture := range pictures {
		if err := os.WriteFile(filepath.Join(*out, name), []byte(picture), 0o644); err != nil {
			panic(err)
		}
	}
}

// aside draws the view's cells as the ground lies, seen from over its left lower corner: the
// farthest first, then the ground's two near sides cut down to its foot.
func aside(p *plane.Plane) string {
	const foot = -14
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	at := func(v geom.Vec, h float32) (x, y float64) {
		x, y = float64(v.X+v.Y)*0.866, float64(v.Y-v.X)*0.44-float64(h)*0.95
		lo, hi = [2]float64{min(lo[0], x), min(lo[1], y)}, [2]float64{max(hi[0], x), max(hi[1], y)}
		return x, y
	}
	type face struct {
		depth float32
		path  string
	}
	var faces, sides []face
	p.Walk(area, func(c plane.Cell) {
		if len(c.Poly) < 3 {
			return
		}
		var b strings.Builder
		for k, v := range c.Poly {
			x, y := at(v, c.Heights[k])
			fmt.Fprintf(&b, "%.1f %.1f ", x, y)
			n := (k + 1) % len(c.Poly)
			w := c.Poly[n]
			west := v.X == area.TopLeft.X && w.X == area.TopLeft.X
			south := v.Y == area.BottomRight.Y && w.Y == area.BottomRight.Y
			if !west && !south {
				continue
			}
			x1, y1 := at(w, c.Heights[n])
			x2, y2 := at(w, foot)
			x3, y3 := at(v, foot)
			fill := "#4a3a2b"
			if south {
				fill = "#5f4b37"
			}
			sides = append(sides, face{path: fmt.Sprintf(
				`<path d="M%.1f %.1f %.1f %.1f %.1f %.1f %.1f %.1fZ" fill="%s" stroke="%s"/>`,
				x, y, x1, y1, x2, y2, x3, y3, fill, fill)})
		}
		faces = append(faces, face{
			depth: c.At.X - c.At.Y,
			path:  fmt.Sprintf(`<path d="M%sZ" fill="%s"/>`, b.String(), tint(c.At)),
		})
	})
	slices.SortFunc(faces, func(a, b face) int { return cmp.Compare(b.depth, a.depth) })
	const edge = 6
	w, h := hi[0]-lo[0]+2*edge, hi[1]-lo[1]+2*edge
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" `+
		`viewBox="%.1f %.1f %.1f %.1f"><rect x="%.1f" y="%.1f" width="100%%" height="100%%" `+
		`fill="#1d2b1f"/>`+"\n", 2*w, 2*h, lo[0]-edge, lo[1]-edge, w, h, lo[0]-edge, lo[1]-edge)
	b.WriteString(`<g stroke="#10160f" stroke-width="0.2" stroke-linejoin="round">` + "\n")
	for _, f := range append(faces, sides...) {
		b.WriteString(f.path + "\n")
	}
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

func open(b *strings.Builder, stroke float32) {
	const scale = 3
	w, h := area.BottomRight.X-area.TopLeft.X, area.BottomRight.Y-area.TopLeft.Y
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" `+
		`viewBox="0 0 %.0f %.0f"><rect width="100%%" height="100%%" fill="#1d2b1f"/>`+"\n",
		w*scale, h*scale, w, h)
	fmt.Fprintf(b, `<g stroke="#10160f" stroke-width="%.2f" stroke-linejoin="round">`+"\n", stroke)
}

func cell(b *strings.Builder, poly []geom.Vec, at geom.Vec) {
	if len(poly) < 3 {
		return
	}
	b.WriteString(`<path d="M`)
	for _, v := range poly {
		fmt.Fprintf(b, "%.1f %.1f ", v.X, v.Y)
	}
	fmt.Fprintf(b, `Z" fill="%s"/>`+"\n", tint(at))
}

// above draws the view's cells from above: what the ground is drawn in.
func above(p *plane.Plane) string {
	var b strings.Builder
	open(&b, 0.2)
	p.Walk(area, func(c plane.Cell) { cell(&b, c.Poly, c.At) })
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

// played draws the game's cells from above: what a game counts, walks and builds on.
func played(p *plane.Plane) string {
	var b strings.Builder
	open(&b, 0.5)
	p.Each(func(c uid.UID64) {
		poly, at, _ := p.Outline(c)
		cell(&b, poly, at)
	})
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}
