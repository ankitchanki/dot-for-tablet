//go:build !android || !dottablet || !tabletinkprediction

package input

import (
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TabletInkPrediction(pointer.ID, time.Duration, time.Time) (f32.Point, time.Time, bool) {
	return f32.Point{}, time.Time{}, false
}
