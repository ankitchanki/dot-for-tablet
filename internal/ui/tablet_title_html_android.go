//go:build android && dottablet

package ui

/*
#include <jni.h>
static inline jstring nameResult(JNIEnv *env, const jchar *s, jsize count) {
 return (*env)->NewString(env, s, count);
}
*/
import "C"

import (
	"errors"
	"unicode/utf16"
	"unsafe"
)

//export Java_app_dot_TabletHTML_renameLocal
func Java_app_dot_TabletHTML_renameLocal(env *C.JNIEnv, _ C.jclass, path, title C.jstring) C.jstring {
	result := renameTabletHTML(openMetadata(env, path), openMetadata(env, title))
	data := utf16.Encode([]rune(result))
	return C.nameResult(env, (*C.jchar)(unsafe.Pointer(&data[0])), C.jsize(len(data)))
}

func renameTabletHTML(path, title string) string {
	if !isStyledHTMLPath(path) {
		return ":Could not rename the saved HTML copy."
	}
	dst, err := renamedTabletPath(path, title)
	if err != nil {
		return ":" + err.Error()
	}
	if path == dst {
		return path
	}
	select {
	case htmlRenameQueue.admit <- struct{}{}:
	default:
		return ":Try again after the current rename."
	}
	if err = renameTabletCopy(path, dst); err != nil {
		<-htmlRenameQueue.admit
		if errors.Is(err, errRenameTabletTaken) {
			return ":That name is already in use."
		}
		return ":Could not rename the saved HTML copy."
	}
	htmlRenameQueue.result <- [2]string{path, dst}
	if w := documentInbox.window.Load(); w != nil {
		w.Invalidate()
	}
	return dst
}
