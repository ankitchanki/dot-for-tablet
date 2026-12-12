//go:build android && dottablet

package ui

/*
#include <jni.h>
static inline jsize readPenText(JNIEnv *env, jstring s, jchar *buf, jsize limit) {
    if (s == NULL) return 0;
    jsize n = (*env)->GetStringLength(env, s);
    if (n > limit) return 0;
    (*env)->GetStringRegion(env, s, 0, n, buf);
    return n;
}
*/
import "C"

import (
	"sync"
	"unicode/utf16"
	"unsafe"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

const penTextAvailable = true

var penTextRequest struct {
	sync.Mutex
	token int32
	done  func(string)
}

// openPenText permits one modal composer at a time. The callback is consumed
// only once and is never invoked with unconfirmed text.
func openPenText(light bool, done func(string)) (opened bool) {
	penTextRequest.Lock()
	if penTextRequest.done != nil {
		penTextRequest.Unlock()
		return false
	}
	penTextRequest.token++
	token := penTextRequest.token
	penTextRequest.done = done
	penTextRequest.Unlock()
	defer func() {
		if recover() != nil {
			opened = false
		}
		if !opened {
			finishPenText(token, "")
		}
	}()
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, jni.Object(app.AppContext())), "app.dot.TabletPenText")
		if err != nil {
			return err
		}
		defer jni.DeleteLocalRef(env, jni.Object(cls))
		var theme jni.Value
		if light {
			theme = 1
		}
		opened, err = jni.CallStaticBooleanMethod(env, cls, jni.GetStaticMethodID(env, cls, "open", "(IZ)Z"), jni.Value(uint32(token)), theme)
		return err
	})
	return opened && err == nil
}

func finishPenText(token int32, text string) {
	penTextRequest.Lock()
	if token != penTextRequest.token {
		penTextRequest.Unlock()
		return
	}
	done := penTextRequest.done
	penTextRequest.done = nil
	penTextRequest.Unlock()
	if done != nil && text != "" {
		done(text)
	}
}

//export Java_app_dot_TabletPenText_complete
func Java_app_dot_TabletPenText_complete(env *C.JNIEnv, cls C.jclass, token C.jint, value C.jstring) {
	var buf [8192]uint16
	n := C.readPenText(env, value, (*C.jchar)(unsafe.Pointer(&buf[0])), C.jsize(len(buf)))
	finishPenText(int32(token), string(utf16.Decode(buf[:int(n)])))
}
