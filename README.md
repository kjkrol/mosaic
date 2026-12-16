# kjkrol/mosaic

<p align="center">
  <img src=".github/docs/img/mosaic-logo.svg" alt="mosaic logo" width="300">
  <br>
  <a href="https://go.dev">
    <img src="https://img.shields.io/badge/Go-1.27.5+-00ADD8?style=flat-square&logo=go" alt="Go Version">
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
- **Cells of many points.** Points naming one `Group` are one cell of the game's, its outline
  their regions' union: a lane from end to end or a patch of ground is one cell however many
  points hold its edges exact.
- **Junctions.** `Meet` ends each road where a junction begins and leads the kerb round every
  corner as one path; the middle is filled without bending the lines round it. Arms along the
  lines a real map draws meet as they lie: a sharp fork ends where its sides part, an arm
  coming back beside its neighbour ends short of it, two that never part meet amid them.
- **Terrain by error.** `Relief` keeps a point only where the heights cannot be told from the
  sparser points round it.
- **Tolerance in metres.** `Plane.Show(area, tolerance)` says how far the ground drawn may lie
  from the true one there; a point and a line say between which tolerances they stand
  (`From`, `Keep`), so a road is laid in full for a close look and as a ribbon for a far one.
- **A surface.** `Plane.Surface` gives the triangles of an area with heights, normals smooth
  within a cell and sharp at a step (a kerb), and each triangle's origin; `mosaic.WriteGLB`
  writes one as glTF.

## Installation

mosaic requires **Go 1.27.5** or newer.

```bash
go get github.com/kjkrol/mosaic
```

## Example

`examples/terrain` lays a hill, a ridge, a gully and a plain as points with heights, then shows
the left half whole and the right half at a tolerance of one metre:

<p align="center">
  <img src=".github/docs/img/terrain.svg" alt="A hill and a ridge as a mosaic of cells seen from aside, fine on the near half and coarse on the far one" width="800">
</p>

From above, the left half keeps every point. In the right half the points stand where the
ground bends, on the ridge and down the gully, and thin out over the plain; the two halves
meet without a crack:

<p align="center">
  <img src=".github/docs/img/terrain-view.svg" alt="The same ground's cells from above: small ones on the left, on the right small on the ridge and large on the plain" width="800">
</p>

That is the view, the cells the ground is drawn in. The game's cells, the ones a game counts,
walks and builds on, are far fewer and stay as they are however closely a place is shown:
small where the ground has a shape to tell, large where it is plain:

<p align="center">
  <img src=".github/docs/img/terrain-game.svg" alt="The game's cells of the same ground: small on the hill, the ridge and in the gully, large on the plain" width="800">
</p>

```bash
make demo-terrain     # prints the counts, writes the three pictures and terrain.glb into out/
```

```
the game's cells: 178
the view's cells: 1257
triangles shown whole: 6819
triangles at 1 m:       610
```

The heart of it (`examples/terrain/main.go`):

```go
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
```

`examples/road` lays a two-lane road with pavements round a bend over hills, its lanes' lines
and kerbs the cells' edges (`make demo-road`).

The smallest whole program is the package's example, `plane/example_test.go`.

## Packages

| Package | What it holds |
|---|---|
| `mosaic` | what the diagrams share: a `Mesh` of triangles and its writing as glTF |
| `mosaic/plane` | the ground on a plane: `Plane`, `Point`, `Line`, `Meet`, `Relief`, `Fill` |
| `examples/terrain` | hills and a plain, shown fine and coarse: counts, pictures, glTF |
| `examples/road` | a road over hills, shown fine and coarse: counts, pictures, glTF |
| `cmd/proto` | pictures of the prototype's cases, for looking at |

## Testing

```bash
make build test
```

## License

MIT, see [LICENSE](LICENSE).
