package floormap

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShapeValidate(t *testing.T) {
	poly := func(pts ...Point) Shape {
		s := Shape{Points: pts}
		s.Normalize()
		return s
	}

	tests := []struct {
		name  string
		shape Shape
		ok    bool
	}{
		{"rectangle", Shape{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}, true},
		{"zero size", Shape{X: 0.1, Y: 0.1, W: 0, H: 0.2}, false},
		{"off canvas", Shape{X: 0.9, Y: 0.1, W: 0.2, H: 0.2}, false},
		{"L shape", poly(Point{0, 0}, Point{0.4, 0}, Point{0.4, 0.2}, Point{0.2, 0.2}, Point{0.2, 0.4}, Point{0, 0.4}), true},
		{"triangle", poly(Point{0, 0}, Point{0.4, 0}, Point{0, 0.4}), true},
		{"two points", poly(Point{0, 0}, Point{0.4, 0.4}), false},
		{"flat polygon", poly(Point{0, 0}, Point{0.2, 0.2}, Point{0.4, 0.4}), false},
		{"point off canvas", poly(Point{0, 0}, Point{1.5, 0}, Point{0, 0.4}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.shape.Validate()
			if tt.ok {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrInvalidShape)
			}
		})
	}
}

func TestShapeNormalize(t *testing.T) {
	s := Shape{X: 0.9, Y: 0.9, W: 0.9, H: 0.9, Points: []Point{{0.1, 0.2}, {0.5, 0.2}, {0.3, 0.7}}}
	s.Normalize()
	assert.InDelta(t, 0.1, s.X, 1e-9)
	assert.InDelta(t, 0.2, s.Y, 1e-9)
	assert.InDelta(t, 0.4, s.W, 1e-9)
	assert.InDelta(t, 0.5, s.H, 1e-9)
}

func TestReframe(t *testing.T) {
	// A 10 m × 5 m room on a 30 m × 20 m floor, holding a 2 m × 1 m sofa 3 m from its left wall.
	room := Shape{X: 0.1, Y: 0.1, W: 10.0 / 30, H: 5.0 / 20}
	sofa := Shape{X: 0.3, Y: 0.8, W: 0.2, H: 0.2, Color: "#fff"}
	sofaWorld := func(r, s Shape) (x, y, w, h float64) {
		return (r.X + s.X*r.W) * 30, (r.Y + s.Y*r.H) * 20, s.W * r.W * 30, s.H * r.H * 20
	}

	t.Run("growing the room keeps the sofa's real size and place", func(t *testing.T) {
		bigger := Shape{X: room.X, Y: room.Y, W: 15.0 / 30, H: room.H} // right wall moved out 5 m
		got := Reframe(sofa, room, bigger)
		x0, y0, w0, h0 := sofaWorld(room, sofa)
		x1, y1, w1, h1 := sofaWorld(bigger, got)
		assert.InDelta(t, x0, x1, 1e-9)
		assert.InDelta(t, y0, y1, 1e-9)
		assert.InDelta(t, w0, w1, 1e-9)
		assert.InDelta(t, h0, h1, 1e-9)
		assert.Equal(t, "#fff", got.Color)
	})

	t.Run("moving the left wall keeps the sofa where it was", func(t *testing.T) {
		shifted := Shape{X: room.X - 2.0/30, Y: room.Y, W: 12.0 / 30, H: room.H}
		got := Reframe(sofa, room, shifted)
		x0, _, w0, _ := sofaWorld(room, sofa)
		x1, _, w1, _ := sofaWorld(shifted, got)
		assert.InDelta(t, x0, x1, 1e-9)
		assert.InDelta(t, w0, w1, 1e-9)
	})

	t.Run("shrinking past the sofa pushes it back inside", func(t *testing.T) {
		smaller := Shape{X: room.X, Y: room.Y, W: 4.0 / 30, H: room.H} // room now 4 m wide, sofa started at 3 m
		got := Reframe(sofa, room, smaller)
		assert.NoError(t, got.Validate())
		assert.InDelta(t, 0.5, got.W, 1e-9) // still 2 m of a 4 m room
		assert.InDelta(t, 0.5, got.X, 1e-9) // pushed against the right wall
	})

	t.Run("polygon furniture keeps its corners in place", func(t *testing.T) {
		l := Shape{Points: []Point{{0.1, 0.1}, {0.3, 0.1}, {0.3, 0.2}, {0.1, 0.3}}}
		l.Normalize()
		bigger := Shape{X: room.X, Y: room.Y, W: room.W * 2, H: room.H * 2}
		got := Reframe(l, room, bigger)
		assert.NoError(t, got.Validate())
		assert.InDelta(t, 0.05, got.Points[0].X, 1e-9)
		assert.InDelta(t, 0.15, got.Points[1].X, 1e-9)
		assert.InDelta(t, 0.15, got.Points[3].Y, 1e-9)
		assert.InDelta(t, 0.05, got.X, 1e-9)
	})
}
