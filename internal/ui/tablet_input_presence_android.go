//go:build android && dottablet

package ui

/*
#include <jni.h>
*/
import "C"

//export Java_app_dot_TabletInputDevices_updateNative
func Java_app_dot_TabletInputDevices_updateNative(env *C.JNIEnv, cls C.jclass, mask C.jint) {
	next := uint32(mask) & (tabletInputKeyboard | tabletInputMouse)
	if tabletInputMask.Swap(next) != next {
		if w := documentInbox.window.Load(); w != nil {
			w.Invalidate()
		}
	}
}
