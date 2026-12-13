//go:build android && dottablet

package ui

/*
#include <jni.h>
*/
import "C"

import "image"

//export Java_app_dot_TabletBarrelButtons_sample
func Java_app_dot_TabletBarrelButtons_sample(env *C.JNIEnv, cls C.jclass, kind, button, device C.jint, when C.jlong, x, y C.jfloat) {
	firstSeen := kind == barrelPress && !tabletBarrelInbox.seen.Swap(true)
	armed := tabletBarrelInbox.armed.Load()
	if armed {
		tabletBarrelInbox.offer(int(kind), int(button), int(device), int64(when), image.Pt(int(x), int(y)))
	}
	if !armed && !firstSeen {
		return
	}
	if w := documentInbox.window.Load(); w != nil {
		w.Invalidate()
	}
}
