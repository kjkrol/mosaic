# kjkrol/mosaic

<p align="center">
  <img src=".github/docs/img/mosaic-logo.svg" alt="mosaic logo" width="300">
  <br>
  <a href="https://go.dev">
    <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go" alt="Go Version">
  </a>
  <a href="https://pkg.go.dev/github.com/kjkrol/mosaic">
    <img src="https://img.shields.io/badge/GoDoc-Reference-007d9c?style=flat-square&logo=go" alt="GoDoc">
  </a>
  <a href="https://opensource.org/licenses/MIT">
    <img src="https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square" alt="License">
  </a>
  <a href="https://github.com/kjkrol/mosaic/actions">
    <img src="https://github.com/kjkrol/mosaic/actions/workflows/go.yml/badge.svg" alt="Go Quality Check">
  </a>
</p>

**mosaic** is a Go library for terrain built as a [Voronoi diagram](https://en.wikipedia.org/wiki/Voronoi_diagram):
you give it points with heights, and the ground is the cells round them, each cell everything
nearer its point than any other. Points stand densely where the ground has a shape to tell and
sparsely where it is plain, so a hillside and a kerb live in one mesh without a regular grid
being fine enough for the smaller of the two everywhere.

A cell's edge lies halfway between two points, so a pair of rows mirrored across a line draws
that line exactly: a lane's edge, a kerb, a junction's rounded corner. The diagram is dynamic,
cut out bucket by bucket and worked out anew only round a point that came or went, and it is
kept twice over one set of points: once as the cells a program counts, addresses by id and
walks from neighbour to neighbour, and once as the surface drawn, finer where it is looked at
closely and coarser far off, with no crack where the two finenesses meet. `plane.Plane` is the
whole of it; the root package holds the mesh it hands out.

> **Status: a prototype.** The geometry is proven by tests; the API will change before v1.

## What it gives

- **Cells from points.** Points are put, laid along lines and removed while the diagram is in
  use; a change redraws its neighbourhood alone, within a budget a call (`Plane.Update`).
- **Exact lines.** A `Line` lays rows of points mirrored across the line it draws, so the edge
  between them is that line: straight where it runs straight, within a tolerance round a bend.
- **Junctions.** `Meet` ends each road where a junction begins and leads the kerb round every
  corner as one path; the middle is filled without bending the lines round it.
- **Terrain by error.** `Relief` keeps a point only where the heights cannot be told from the
  sparser points round it.
- **Tolerance in metres.** `Plane.Show(area, tolerance)` says how far the ground drawn may lie
  from the true one there; a point and a line say between which tolerances they stand
  (`From`, `Keep`), so a road is laid in full for a close look and as a ribbon for a far one.
- **A surface.** `Plane.Surface` gives the triangles of an area with heights, normals smooth
  within a cell and sharp at a step (a kerb), and each triangle's origin; `mosaic.WriteGLB`
  writes one as glTF.

## Installation

mosaic requires **Go 1.27** or newer.

```bash
go get github.com/kjkrol/mosaic
```

## Example

`examples/road` lays a two-lane road with pavements round a bend over hills, then shows the
left half whole and the right half within two metres of the true ground:

<p align="center">
  <img src=".github/docs/img/road.svg" alt="The cells of a road over hills, fine on the left and coarse on the right" width="800">
</p>

The lanes' lines and the kerbs are cells' edges in both halves, straight on the straight and
round the bend; only the hills' points thin out, and the two halves meet without a crack.

```bash
make demo-road        # prints the counts, writes road.svg and road.glb into out/
```

```
the game's cells: 142
the view's cells: 925
triangles shown whole: 4048
triangles within 2 m:  1311
```

The heart of it (`examples/road/main.go`):

```go
// buckets 10 m a side; the game's diagram keeps to the ground within a metre
p := plane.New(area, 10, 1)
p.Put(plane.Terrain, plane.Relief(area, 2, 7, hills, 6)...)

// the hills' points give way under the road, whose rows stand there instead
p.Mask(road, corridor(path, 3*lane))
l := plane.Line{
	Path:    path,
	Spacing: 12,
	Fine:    lane,
	Within:  0.5,
	Smooth:  0.05,
	Reach:   2.5 * lane,
	Height:  grade,
	// the bend's own points stand up to two metres, so the road keeps its curve far off
	Detail:  2,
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
```

The smallest whole program is the package's example, `plane/example_test.go`.

## Packages

| Package | What it holds |
|---|---|
| `mosaic` | what the diagrams share: a `Mesh` of triangles and its writing as glTF |
| `mosaic/plane` | the ground on a plane: `Plane`, `Point`, `Line`, `Meet`, `Relief`, `Fill` |
| `examples/road` | a road over hills, shown fine and coarse: counts, a picture, glTF |
| `cmd/proto` | pictures of the prototype's cases, for looking at |

## Testing

```bash
make build test
```

## License

MIT, see [LICENSE](LICENSE).
