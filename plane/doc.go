// Package plane lays a ground on a plane as cells round points. A [Plane] keeps two diagrams
// of one set of points: the game's, whose cells have ids a game counts and walks, and the
// view's, finer where a place is shown finer, for drawing alone. Every length is a metre.
//
// # Plane
//
// A [Plane] takes points ([Plane.Put]) and lines ([Plane.Lay]) under an [Origin], hides the
// terrain's points under what lies on it ([Plane.Mask]) and is told how near the true ground
// each area must be drawn ([Plane.Show]). [Plane.Update] works the cells that changed out
// within a budget and reports the [Changes]; [Plane.Surface] is an area's triangles.
//
// # Point
//
// A [Point] stands at the tolerances from From to Keep: at the game's tolerance it has a cell
// of the game's, unless it is Drawn alone. Its Step sets its cell apart in height from its
// neighbours of another Step, as a pavement over a kerb. Its [Group] makes it a part of one
// cell of the game's with every point of that group, of any origin and any Put: the cell's
// outline is their regions' union ([Plane.Rings]), its neighbours counted once.
//
// # Line
//
// A [Line] is rows of points along a path, each row's mirror across the line it draws laid
// too, so the cells' edges lie on that line. A thing drawn two ways is laid twice on one
// path: in full up to a tolerance and plainly from one.
//
// # Meeting
//
// [Meet] is where lines' ends meet: how far from the place each arm ends, and the path round
// every corner a kerb is laid along. [Plane.Inside] fills its middle without moving the lines
// round it.
//
// Arms along paths meet as real maps draw them. A corner lies where two arms' facing edges
// cross, a sharp fork's however far out, and is rounded no farther along either edge than
// its radius; an arm coming back beside its neighbour ends short of where it does; two arms
// that never part meet at one place amid their lines; a corner's loops and slivers are cut
// out.
//
// # Terrain
//
// [Fill] is points over an area that depend on the seed and the place alone; [Relief] keeps
// each only at the tolerances the heights need it at, and [Coarse] is its sparser rungs
// alone, the same ground told from afar. A ground laid in parts is the ground laid whole:
// each part's points under a [TerrainPart] origin come and go on their own, a mask hiding
// them as it hides [Terrain]'s.
package plane
