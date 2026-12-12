// Package inksearch prepares explicit vector-ink regions for a future offline
// handwriting recognizer. It does not recognise images, change notebooks,
// perform network operations or collect ink at drawing time.
package inksearch

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash"
	"math"

	"dot/internal/document"
	"gioui.org/f32"
)

const (
	maxScannedItems  = 32768
	maxScannedPoints = 262144
	maxStrokes       = 512
	maxPoints        = 24000
)

var (
	ErrRegion = errors.New("choose a valid region of the current page")
	ErrNoInk  = errors.New("there is no eligible handwriting in this region")
	ErrLarge  = errors.New("choose a smaller handwriting region")
	ErrEdge   = errors.New("a stroke crosses the selection edge, adjust the region")
	ErrLayers = errors.New("handwriting from more than one visible layer is present, choose one layer")
)

// Model identifies a user-selected language. Keep language handling explicit:
// a Hindi model and an English model are separate downloads in ML Kit.
type Model string

const (
	Hindi        Model = "hi"
	EnglishIndia Model = "en-IN"
)

func (m Model) Valid() bool { return m == Hindi || m == EnglishIndia }

// Selection owns copied, region-local point sequences. It deliberately has no
// fabricated timestamps: saved Dot/Xournal strokes do not carry point times.
// One visible layer is used so file item order is an unambiguous sequence.
type Selection struct {
	Region      document.Rect
	Strokes     [][]f32.Point
	Fingerprint [32]byte
}

// Select gathers full pen strokes from the requested region of one page. A
// crossing stroke prevents indexing instead of guessing at clipped characters.
// Hidden ink, highlighter marks, vector shapes, and zero-opacity ink are omitted.
func Select(ctx context.Context, p *document.Page, r document.Rect) (Selection, error) {
	return collect(ctx, p, r, true)
}

func collect(ctx context.Context, p *document.Page, r document.Rect, keep bool) (Selection, error) {
	if p == nil || !finitePoint(r.Min) || !finitePoint(r.Max) || r.Min.X < 0 || r.Min.Y < 0 ||
		r.Max.X > p.Width || r.Max.Y > p.Height || r.Min.X >= r.Max.X || r.Min.Y >= r.Max.Y {
		return Selection{}, ErrRegion
	}
	q := Selection{Region: r}
	h := sha256.New()
	putPoint(h, r.Min)
	putPoint(h, r.Max)
	items, scanned, pts, groups := 0, 0, 0, 0
	foundLayer := -1
	for li, layer := range p.Layers {
		if err := ctx.Err(); err != nil {
			return Selection{}, err
		}
		if layer == nil || layer.Hidden {
			continue
		}
		for _, item := range layer.Items {
			items++
			if items > maxScannedItems {
				return Selection{}, ErrLarge
			}
			if items&63 == 0 {
				if err := ctx.Err(); err != nil {
					return Selection{}, err
				}
			}
			s, ok := item.(*document.Stroke)
			if !ok || s == nil || s.Tool != document.ToolPen || s.Shape != "" || s.Fill.A > 0 || s.Color.A == 0 || len(s.Points) == 0 {
				continue
			}
			scanned += len(s.Points)
			if scanned > maxScannedPoints {
				return Selection{}, ErrLarge
			}
			all, inside, crosses, valid := true, false, false, true
			for j, at := range s.Points {
				if j&255 == 0 {
					if err := ctx.Err(); err != nil {
						return Selection{}, err
					}
				}
				if !finitePoint(at) {
					valid = false
					break
				}
				atIn := within(r, at)
				all = all && atIn
				inside = inside || atIn
				if j > 0 && !crosses && !all {
					crosses = segmentInRect(r, s.Points[j-1], at)
				}
			}
			if !valid || (!inside && !crosses) {
				continue
			}
			if !all {
				return Selection{}, ErrEdge
			}
			if foundLayer != -1 && foundLayer != li {
				return Selection{}, ErrLayers
			}
			foundLayer = li
			groups++
			pts += len(s.Points)
			if groups > maxStrokes || pts > maxPoints {
				return Selection{}, ErrLarge
			}
			putU32(h, uint32(len(s.Points)))
			var stroke []f32.Point
			if keep {
				stroke = make([]f32.Point, 0, len(s.Points))
			}
			for _, at := range s.Points {
				putPoint(h, at)
				if keep {
					stroke = append(stroke, at.Sub(r.Min))
				}
			}
			if keep {
				q.Strokes = append(q.Strokes, stroke)
			}
		}
	}
	if groups == 0 {
		return Selection{}, ErrNoInk
	}
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}
	copy(q.Fingerprint[:], h.Sum(nil))
	return q, nil
}

func finitePoint(p f32.Point) bool {
	return !math.IsNaN(float64(p.X)) && !math.IsNaN(float64(p.Y)) && !math.IsInf(float64(p.X), 0) && !math.IsInf(float64(p.Y), 0)
}

func within(r document.Rect, p f32.Point) bool {
	return r.Min.X <= p.X && p.X <= r.Max.X && r.Min.Y <= p.Y && p.Y <= r.Max.Y
}

// Liang–Barsky clipping catches a stroke crossing the selection even when none
// of its sampled points fall inside it.
func segmentInRect(r document.Rect, a, b f32.Point) bool {
	x, y := float64(a.X), float64(a.Y)
	dx, dy := float64(b.X)-x, float64(b.Y)-y
	l, h := 0.0, 1.0
	p := [4]float64{-dx, dx, -dy, dy}
	q := [4]float64{x - float64(r.Min.X), float64(r.Max.X) - x, y - float64(r.Min.Y), float64(r.Max.Y) - y}
	for i, d := range p {
		if d == 0 {
			if q[i] < 0 {
				return false
			}
			continue
		}
		t := q[i] / d
		if d < 0 {
			l = max(l, t)
		} else {
			h = min(h, t)
		}
		if l > h {
			return false
		}
	}
	return true
}

func putU32(h hash.Hash, u uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], u)
	h.Write(b[:])
}
func putPoint(h hash.Hash, p f32.Point) {
	putU32(h, math.Float32bits(p.X))
	putU32(h, math.Float32bits(p.Y))
}
