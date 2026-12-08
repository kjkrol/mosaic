# cmd/proto

The workbench the library's geometry was proven on: a program that builds the cases worth
looking at, draws each as pictures and prints what it cost. It is a tool for whoever works on
mosaic, not an example of using it; for that see [`examples/terrain`](../../examples/terrain).

```bash
make proto OUT=/tmp/pictures     # or: go run ./cmd/proto /tmp/pictures
```

## Why it is here

A Voronoi diagram is hard to judge from numbers alone: a test says a kerb strays no more than
half a metre, a picture says whether the bend looks like a bend. Each decision about the
library's shape was made by drawing its variants here and counting their cells, and a change
to the geometry is checked the same way: run it before and after, compare the pictures and
the counts. A claim about the geometry that no test carries is measured here before it is made.

It stays until v1. What it measures moves into tests as the API settles, and what is worth
showing becomes an example.

## What it draws

A picture named `-game` is the game's diagram (the cells with ids), `-view` the view's (what
the surface is made of), `-surface` the triangles seen from aside.

| Files | The case |
|---|---|
| `1-game`, `2-view`, `3-game-bend` | a road with pavements and a bend laid over hills, the bend close up |
| `4-surface`, `ground.glb` | its surface at the finest tolerance, as a picture and as glTF |
| `5-view-detail`, `6-surface-detail` | the same ground shown from 0 to 2 m square by square, as a camera in the corner would ask |
| `7-crossing`, `8-skew`, `9-side-road` | junctions of four arms at right angles, four askew and three, the kerbs within 0.5 m |
| `10-crossing-fine` | the crossing again with the kerbs within 0.05 m |
| `a-verge-kept` … `d-verge-as-ground` | the ground beside the pavement laid four ways, each on the road and on the crossing |

## What it prints

- the ground alone: the cells of each diagram and the time to build them;
- the road laid: the time, the game's cells before and after, how many were born and gone, how
  many cells of each diagram were worked out anew;
- the surface: its triangles and the time to make them, at the finest tolerance and with the
  tolerance falling off;
- a junction: the time, the game's cells before and after, the cells worked out anew;
- a verge's variant: the game's cells by what they belong to (lanes, pavement, verge, bank,
  meeting, terrain).

The times are a single run on whatever machine it is: they tell an order of magnitude, never
a regression.
