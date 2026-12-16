# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [v0.2.1]

### Changed

- `github.com/kjkrol/aabbworld` v1.21.4 and `github.com/kjkrol/uid` v1.3.1, neither changing any
  code. Go 1.27.5 is the oldest version supported, up from 1.27.1.

## [v0.2.0]

The ground laid in parts, cells of the game's made of groups of points, and junctions as real
maps draw them.

### Added

- `plane.TerrainPart`: origins for the terrain's points laid in parts, each taken away alone
  with `Remove`; a mask hides them as it hides `Terrain`'s, whichever comes first.
- `plane.Coarse`: `Relief`'s rungs from one up alone, the same points, for a ground told from
  afar.
- `Line.Points`: the points `Lay` puts, worked out apart from a plane.
- `plane.Group`, `Point.Group` and `Line.Group`: the points naming one group, of any origin and
  any `Put`, are one cell of the game's: one id, its outline their regions' union, once in
  `Cells`, `CellAt`, `CellsUnder`, `Each`, `Neighbours` and `Changes`. A mask and `Remove`
  take its points away one by one; the cell stands, its id kept, while one is left.
- `Plane.Rings`: every ring of a cell's outline, round each piece and each hole.
- `Cell.Group`: a cell of the view's tells the group its point names.
- `Arm.Path`: an arm along the line a map draws, `Meet` working the meeting out along the
  paths. A corner lies where two arms' facing edges cross, a sharp fork's however far out (up
  to 150 m), rounded no farther along either edge than the radius.
- An arm whose end would lie in its neighbour where the two come back beside each other ends
  0.5 m short of where they come together.
- Two arms still in each other at their ends meet at one place amid their lines; a corner's
  loops are cut out (round ground beyond it only under 2 m²), and a run out and back round
  ground narrower than 0.6 m is cut at its mouth.
- `examples/terrain`: a hill, a ridge, a gully and a plain as points with heights, shown whole
  and at a metre's tolerance, drawn from aside and from above; the README's example and
  pictures, where the road's were.

### Changed

- `Fill` scatters its points rung by rung from the sparsest down, each rung on its own and
  giving way to those over it, so a point's rung is its place's alone: the thinning before
  depended on the area asked, and a ground built in parts was not the ground built whole.
  The points of a seed are others than before.
- `Relief` reads the sparser points round its area, so a part's points keep what the whole's
  do.
- Masks are found by place and hold where two overlap: what one hid stays hidden as the
  other goes.
- `Put` returns a grouped point's cell, its group's id; `Changes.Rebuilt` counts the regions
  of the game's points worked out anew.
- An `Update` costs its budget, not everything waiting: the cells wait in a kept order, a
  point come is cut once and its cut says whose cells it changed.
- A cell among points far apart is cut without looking through the empty ground between
  them (the buckets kept in blocks).
- The points taken away with `Remove` leave their places to the next.
- A cell is cut by its points nearest first, a bucket at a time as near as it comes, passing
  by the points that can no longer cut it, rather than every point round it sorted; `CellAt`
  reads the buckets nearest first too. The cells, the corners' heights and the cells found
  are those they were, to the bit.
- `Update` works the two diagrams out side by side, and the cells of each on every processor;
  `Surface` its corners' heights alike: each as one cut after another would, to the bit.
- The corners' heights a change lets go of are found through a grid of the points that came
  or went, each bucket of them gone through once; the edges of a meeting's arms are crossed
  run by run of their segments, and a ground's points scattered without reading the squares
  out of a point's reach.
- Points that came or went spread wider than that grid are taken a square of it at a time, no
  longer box by box as far as the farthest corner reads: a plane as wide as an island stood
  still for tens of seconds when pieces of it far apart changed at once.
- `examples/road` lays its road in cells as long as it runs straight (`Spacing` 96 where it
  was 12), keeps the game's diagram within four metres of the ground where it was one, and
  draws the game's cells too, `game.svg`: 69 of them where there were 142.

### Fixed

- An area shown, masked or unmasked over more squares than the plane holds brings its points
  into the view in the order of its squares, as an area over fewer does: the ground drawn there
  is the same on every run, where the faces of its steps went to either cell beside them.
- A corner beside a step's face takes its height from the cells of its own step meeting at it,
  no longer from every point of that step round it: a stretch of pavement lowered to its lane
  meets the lane with no step, where the pavement farther along and across the lane raised it.

## [v0.1.0]

The prototype of the ground on a plane.

### Added

- `plane.Plane`: two diagrams of one set of points, the game's with cell ids and the view's
  for drawing, their cells cut out bucket by bucket and worked out anew within a budget where
  a point came or went (`Put`, `Lay`, `Remove`, `Mask`, `Update`, `Changes`).
- `plane.Line`: rows of points mirrored across the lines they draw, so the cells' edges lie on
  them; stations graded round a bend within a tolerance for the game (`Within`) and the view
  (`Smooth`), a line's ends held straight (`Head`, `Tail`).
- `plane.Meet`: a junction of arms, each ended where the junction begins, a path round every
  corner, and `Plane.Inside` filling its middle.
- `plane.Fill` and `plane.Relief`: the terrain's points from a seed and the place alone, each
  kept at the tolerances the heights need it at.
- Tolerances in metres: `Plane.Show` an area, a point's and a line's `From` and `Keep`, with
  no crack where two tolerances meet; `Changes.Redrawn` the boxes the view changed in.
- `Plane.Surface`: an area's triangles with heights at the cells' corners, a kerb as a step,
  normals smooth within a cell and sharp at a step, each triangle's origin; `mosaic.WriteGLB`.
