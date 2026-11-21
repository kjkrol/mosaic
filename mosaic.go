// Package mosaic is what its halves share: a mesh of triangles and its writing as glTF.
package mosaic

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
)

// Mesh is triangles, three vertices each: a position x, y, z and a colour r, g, b a vertex,
// z the height.
type Mesh struct {
	Positions []float32
	Colors    []float32
	// Normals, where given, is the way up off the surface at each vertex, smooth over a face
	// that is one and sharp at a step.
	Normals []float32
	// Tags is a mark a triangle, its maker's: a plane's the origin of the cell it lies in.
	Tags []uint64
}

// Triangles is how many triangles the mesh holds.
func (m Mesh) Triangles() int { return len(m.Positions) / 9 }

// WriteGLB writes the mesh as a binary glTF, its height turned to glTF's Y.
func WriteGLB(w io.Writer, m Mesh) error {
	n := len(m.Positions) / 3
	pos := make([]float32, 0, len(m.Positions))
	nor := make([]float32, 0, len(m.Positions))
	lo := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	hi := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for t := 0; t+8 < len(m.Positions); t += 9 {
		var v [3][3]float32
		for k := range 3 {
			v[k] = [3]float32{m.Positions[t+3*k], m.Positions[t+3*k+2], m.Positions[t+3*k+1]}
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], v[k][a]), max(hi[a], v[k][a])
			}
		}
		e1 := [3]float32{v[1][0] - v[0][0], v[1][1] - v[0][1], v[1][2] - v[0][2]}
		e2 := [3]float32{v[2][0] - v[0][0], v[2][1] - v[0][1], v[2][2] - v[0][2]}
		nx := e1[1]*e2[2] - e1[2]*e2[1]
		ny := e1[2]*e2[0] - e1[0]*e2[2]
		nz := e1[0]*e2[1] - e1[1]*e2[0]
		l := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz)))
		if l == 0 {
			nx, ny, nz, l = 0, 1, 0, 1
		}
		for k := range 3 {
			pos = append(pos, v[k][:]...)
			nor = append(nor, nx/l, ny/l, nz/l)
		}
	}
	var bin bytes.Buffer
	for _, part := range [][]float32{pos, nor, m.Colors} {
		if err := binary.Write(&bin, binary.LittleEndian, part); err != nil {
			return err
		}
	}
	size := 12 * n
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0", "generator": "mosaic prototype"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"materials": []any{map[string]any{
			"doubleSided": true,
			"pbrMetallicRoughness": map[string]any{
				"metallicFactor":  0,
				"roughnessFactor": 1,
			},
		}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "COLOR_0": 2},
			"material":   0,
		}}}},
		"buffers": []any{map[string]any{"byteLength": bin.Len()}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": size},
			map[string]any{"buffer": 0, "byteOffset": size, "byteLength": size},
			map[string]any{"buffer": 0, "byteOffset": 2 * size, "byteLength": size},
		},
		"accessors": []any{
			map[string]any{
				"bufferView": 0, "componentType": 5126, "count": n, "type": "VEC3",
				"min": lo, "max": hi,
			},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": n, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": n, "type": "VEC3"},
		},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	head := []uint32{
		0x46546C67, 2, uint32(12 + 8 + len(js) + 8 + bin.Len()),
		uint32(len(js)), 0x4E4F534A,
	}
	if err := binary.Write(w, binary.LittleEndian, head); err != nil {
		return err
	}
	if _, err := w.Write(js); err != nil {
		return err
	}
	chunk := []uint32{uint32(bin.Len()), 0x004E4942}
	if err := binary.Write(w, binary.LittleEndian, chunk); err != nil {
		return err
	}
	_, err = w.Write(bin.Bytes())
	return err
}
