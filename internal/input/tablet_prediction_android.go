//go:build android && dottablet && tabletinkprediction

package input

/* #include <jni.h> */
import "C"

import (
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

var latestPrediction struct {
	sync.Mutex
	live  bool
	id    pointer.ID
	base  time.Duration
	at    time.Time
	delta f32.Point
}

//export Java_app_dot_TabletMotionPrediction_latest
func Java_app_dot_TabletMotionPrediction_latest(env *C.JNIEnv, cls C.jclass, id C.jint, millis C.jlong, dx, dy C.jfloat) {
	latestPrediction.Lock()
	defer latestPrediction.Unlock()
	latestPrediction.live = id >= 0
	if id < 0 {
		return
	}
	latestPrediction.id = pointer.ID(id)
	latestPrediction.base = time.Duration(millis) * time.Millisecond
	latestPrediction.at = time.Now()
	latestPrediction.delta = f32.Pt(float32(dx), float32(dy))
}

func TabletInkPrediction(id pointer.ID, base time.Duration, now time.Time) (f32.Point, time.Time, bool) {
	latestPrediction.Lock()
	defer latestPrediction.Unlock()
	expires := latestPrediction.at.Add(24 * time.Millisecond)
	ok := latestPrediction.live && latestPrediction.id == id && latestPrediction.base == base &&
		now.Before(expires)
	return latestPrediction.delta, expires, ok
}
