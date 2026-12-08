package diagram

import (
	"math"

	"github.com/kjkrol/aabbworld/geom"
)

// ground marks the origins of the terrain's points laid in parts
const ground Origin = 1 << 63

// Part is the origin of the terrain's points laid as its n-th part, taken away on their own.
func Part(n uint64) Origin { return Origin(n) | ground }

// Ground reports whether an origin's points are the terrain's: what a mask hides.
func (o Origin) Ground() bool { return o == Terrain || o&ground != 0 }

type mask struct {
	origin  Origin
	outline []geom.Vec
}

// Masks are the outlines the terrain's points are hidden inside, found by place.
type Masks struct {
	side float32
	by   map[Origin][]*mask
	at   map[Square][]*mask
}

func NewMasks(side float32) *Masks {
	return &Masks{side: side, by: map[Origin][]*mask{}, at: map[Square][]*mask{}}
}

func (m *Masks) square(v geom.Vec) Square {
	return Square{
		int32(math.Floor(float64(v.X / m.side))),
		int32(math.Floor(float64(v.Y / m.side))),
	}
}

func (m *Masks) Add(o Origin, outline []geom.Vec) {
	k := &mask{origin: o, outline: outline}
	m.by[o] = append(m.by[o], k)
	lo, hi := Bounds(outline)
	a, b := m.square(lo), m.square(hi)
	for sx := a[0]; sx <= b[0]; sx++ {
		for sy := a[1]; sy <= b[1]; sy++ {
			m.at[Square{sx, sy}] = append(m.at[Square{sx, sy}], k)
		}
	}
}

// Remove takes an origin's outlines away and gives them back.
func (m *Masks) Remove(o Origin) [][]geom.Vec {
	var out [][]geom.Vec
	for _, k := range m.by[o] {
		out = append(out, k.outline)
		lo, hi := Bounds(k.outline)
		a, b := m.square(lo), m.square(hi)
		for sx := a[0]; sx <= b[0]; sx++ {
			for sy := a[1]; sy <= b[1]; sy++ {
				sq := Square{sx, sy}
				held := m.at[sq]
				for i := range held {
					if held[i] == k {
						held[i] = held[len(held)-1]
						held = held[:len(held)-1]
						break
					}
				}
				if len(held) == 0 {
					delete(m.at, sq)
				} else {
					m.at[sq] = held
				}
			}
		}
	}
	delete(m.by, o)
	return out
}

func (m *Masks) Covers(at geom.Vec) bool {
	for _, k := range m.at[m.square(at)] {
		if Inside(k.outline, at) {
			return true
		}
	}
	return false
}
