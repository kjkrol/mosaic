# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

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
