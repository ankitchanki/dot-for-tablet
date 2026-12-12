//go:build android && dottablet

package ui

/*
#include <jni.h>
static inline jsize metadata(JNIEnv *env, jstring value, jchar *out, jsize cap) {
    jsize n = (*env)->GetStringLength(env, value);
    if (n > cap) return 0;
    (*env)->GetStringRegion(env, value, 0, n, out);
    return n;
}
*/
import "C"

import (
	"time"
	"unicode/utf16"
	"unsafe"
)

func openMetadata(env *C.JNIEnv, value C.jstring) string {
	var buf [1024]uint16
	n := C.metadata(env, value, (*C.jchar)(unsafe.Pointer(&buf[0])), C.jsize(len(buf)))
	return string(utf16.Decode(buf[:int(n)]))
}

//export Java_app_dot_TabletOpen_enqueue
func Java_app_dot_TabletOpen_enqueue(env *C.JNIEnv, cls C.jclass, fd C.jint, name, mime C.jstring, drop C.jboolean) C.jint {
	// No provider path is interpreted as a local path. Non-blocking pipes
	// also have a deadline so a stalled sender cannot hold the import queue.
	f, err := sharedDescriptor(int(fd), 2*time.Minute)
	if err != nil {
		return -1
	}
	if documentInbox.offer(sharedDocument{stream: f, name: openMetadata(env, name), mime: openMetadata(env, mime), drop: drop != 0}) {
		return 1
	}
	return 0
}
