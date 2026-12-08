# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this
repository.

## What this is

**mosaic** (module `github.com/kjkrol/mosaic`) is a Go library for terrain built as a Voronoi
diagram: points with heights, the ground the cells round them, built and rebuilt as points come
and go. A prototype: the API changes before v1.

- `mosaic` (root): what the halves share, a `Mesh` of triangles and its writing as glTF.
- `mosaic/plane`: the ground on a plane (2.5D): `Plane`, `Point`, `Line`, `Meet`, `Fill`,
  `Relief`; its machinery (a diagram's buckets, cells and corner heights) in
  `plane/internal/diagram`.
- `examples/terrain`: the README's example, a hill, a ridge, a gully and a plain shown fine
  and coarse (`make demo-terrain`); `.github/docs/img/terrain.svg`, `terrain-view.svg` and
  `terrain-game.svg` are the pictures it writes, kept in step with it.
- `examples/road`: a road with pavements round a bend over hills (`make demo-road`).
- `cmd/proto`: the workbench, pictures and counts of the prototype's cases (`make proto`);
  its `README.md` says what it is for.

Its first user is [gram](https://github.com/kjkrol/gram) (locally `/home/karol/CODE/gram`,
joined with this repository by `/home/karol/CODE/go.work`; gram's side is `plugins/mosaic`).

## Commands

```bash
go build ./... && go vet ./... && gofmt -l . && go test ./...   # standard verification sequence
go test ./plane/ -run TestName -v                                # a single test
make proto OUT=/tmp/pictures                                     # the prototype's pictures
```

Under `/home/karol/CODE` the workspace joins the siblings' working trees; a run against the
tagged ones is `GOWORK=off go test ./...`.

## Rules of the house

- **The library speaks metres alone.** A tolerance is how far the ground drawn may lie from the
  true one. No level of detail, sector, camera or any other notion of a program using it enters
  the code, the comments, the tests, the README or the changelog: a user turns its own levels
  into tolerances on its own side.
- **The README is about this library**: what it is and what it gives, as the siblings' are
  (goke, aabbworld, uid, ceremony, hpastar, gram). Who uses it is not its description.
- **Two diagrams of one set of points**: the game's (cells with ids, counted, walked, built on)
  and the view's (for drawing alone). What is only seen (`Drawn`) never makes a cell of the
  game's; the game's cell count is what makes real maps possible, so it is watched.
- **A line drawn is exact**: rows mirrored across it. Never approximate a line by fine cells.
- **No crack where two tolerances meet**, and a place shown anew is the plane built so: both
  are tested, and a change keeps them.
- **The points come from the seed and the place alone** (`Fill`), never from the area asked
  for, so a ground built in parts is the ground built whole.
- **A world number is a float32**, as aabbworld's and the GPU's; float64 stays inside a
  computation.
- **A claim about the geometry is measured before it is made**: a test or a count from
  `cmd/proto`, never an estimate.
- **Comments say only what the code cannot**: an exported name gets at most two sentences,
  what it is and what it is for; unexported code and tests none unless it carries a
  non-obvious why. **Lines stay within 100 columns**, a tab counted as 4.
- **The user tags and publishes releases**; commit and push only when asked. Commit messages
  use the conventional prefixes (`feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `chore`)
  and carry no `Co-Authored-By` trailer. `CHANGELOG.md` gets an entry per tag.

## Testing conventions

A geometric property is tested on several layouts and with a mutation that must break it (a
row moved, a lead shortened), so a test that cannot fail is noticed. `examples/terrain`
is the README's example: change it first, then the README's listing, counts and the pictures in
`.github/docs/img`.
