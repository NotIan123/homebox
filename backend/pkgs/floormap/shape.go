// Package floormap holds the shape a location occupies on its parent's floor map.
package floormap

import (
	"errors"
	"math"
)

// MaxPoints caps how many corners an irregular room may have.
const MaxPoints = 100

// Point is a polygon corner, as fractions (0–1) of the parent canvas.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Shape is where a location sits on the parent location's map. Coordinates and
// sizes are fractions of the parent canvas (0–1), so the map scales with the
// screen. A plain room is the rectangle X/Y/W/H; an irregular room (an L-shape,
// a room with a cut corner) also lists its corners in Points, and X/Y/W/H is
// then that polygon's bounding box.
type Shape struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
	Color  string  `json:"color,omitempty"`
	Points []Point `json:"points,omitempty" extensions:"x-nullable,x-omitempty"`
}

// ErrInvalidShape is returned when a shape falls outside the canvas.
var ErrInvalidShape = errors.New("map shape must lie within the 0-1 canvas, have positive size and at most 100 corners")

const eps = 0.0001

// Normalize sets X/Y/W/H to the bounding box of Points when the shape is a polygon.
func (s *Shape) Normalize() {
	if len(s.Points) == 0 {
		return
	}
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range s.Points {
		minX, maxX = math.Min(minX, p.X), math.Max(maxX, p.X)
		minY, maxY = math.Min(minY, p.Y), math.Max(maxY, p.Y)
	}
	s.X, s.Y, s.W, s.H = minX, minY, maxX-minX, maxY-minY
}

// Validate checks the shape fits on the canvas.
func (s Shape) Validate() error {
	if s.W <= 0 || s.H <= 0 || s.X < 0 || s.Y < 0 || s.X+s.W > 1+eps || s.Y+s.H > 1+eps {
		return ErrInvalidShape
	}
	if len(s.Color) > 32 {
		return ErrInvalidShape
	}
	if len(s.Points) == 0 {
		return nil
	}
	if len(s.Points) < 3 || len(s.Points) > MaxPoints {
		return ErrInvalidShape
	}
	for _, p := range s.Points {
		if p.X < -eps || p.Y < -eps || p.X > 1+eps || p.Y > 1+eps || math.IsNaN(p.X) || math.IsNaN(p.Y) {
			return ErrInvalidShape
		}
	}
	if polygonArea(s.Points) < eps*eps {
		return ErrInvalidShape
	}
	return nil
}

// polygonArea is the shoelace area of the polygon (always positive).
func polygonArea(pts []Point) float64 {
	sum := 0.0
	for i := range pts {
		j := (i + 1) % len(pts)
		sum += pts[i].X*pts[j].Y - pts[j].X*pts[i].Y
	}
	return math.Abs(sum) / 2
}

// SameSize reports whether two shapes have the same bounding-box size.
func SameSize(a, b Shape) bool {
	return math.Abs(a.W-b.W) < 1e-6 && math.Abs(a.H-b.H) < 1e-6
}

// Reframe re-expresses a child shape after its parent changed from oldParent to
// newParent, so the child keeps its real size and real position on the map.
// Child shapes are stored as fractions of the parent's bounding box, so without
// this, resizing a room would stretch the furniture inside it.
//
// A child that would end up partly outside the parent's new box is pushed back
// inside; one larger than the new box is clipped to it.
func Reframe(child, oldParent, newParent Shape) Shape {
	if newParent.W <= 0 || newParent.H <= 0 {
		return child
	}
	mapX := func(x float64) float64 { return (oldParent.X + x*oldParent.W - newParent.X) / newParent.W }
	mapY := func(y float64) float64 { return (oldParent.Y + y*oldParent.H - newParent.Y) / newParent.H }

	out := Shape{
		X:     mapX(child.X),
		Y:     mapY(child.Y),
		W:     child.W * oldParent.W / newParent.W,
		H:     child.H * oldParent.H / newParent.H,
		Color: child.Color,
	}
	if len(child.Points) > 0 {
		out.Points = make([]Point, len(child.Points))
		for i, p := range child.Points {
			out.Points[i] = Point{X: mapX(p.X), Y: mapY(p.Y)}
		}
	}

	// Push back inside the box (or clip, when it no longer fits).
	dx := shiftInto(out.X, out.W)
	dy := shiftInto(out.Y, out.H)
	out.X, out.Y = out.X+dx, out.Y+dy
	for i := range out.Points {
		out.Points[i].X = clamp01(out.Points[i].X + dx)
		out.Points[i].Y = clamp01(out.Points[i].Y + dy)
	}
	if len(out.Points) > 0 {
		out.Normalize()
	} else {
		out.X, out.Y = clamp01(out.X), clamp01(out.Y)
		out.W = math.Min(out.W, 1-out.X)
		out.H = math.Min(out.H, 1-out.Y)
	}
	return out
}

// shiftInto is how far to move a span starting at pos with length size so it sits within 0–1.
func shiftInto(pos, size float64) float64 {
	switch {
	case size >= 1:
		return -pos
	case pos < 0:
		return -pos
	case pos+size > 1:
		return 1 - (pos + size)
	default:
		return 0
	}
}

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }
