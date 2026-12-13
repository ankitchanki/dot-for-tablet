package ui

// #include <jni.h>
import "C"

import (
	"log"
	"sync"

	"dot/internal/document"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

// Android has one Gio window. Java sends only progress and a generation;
// all application state is read and changed on the Go frame loop.
var nativeBack struct {
	sync.Mutex
	backGesture
	wake func()
}

//export Java_app_dot_TabletBack_change
func Java_app_dot_TabletBack_change(env *C.JNIEnv, cls C.jclass, token C.jint, progress C.jfloat, commit C.jboolean) {
	nativeBack.Lock()
	wake := nativeBack.wake
	ok := nativeBack.change(int32(token), float32(progress), commit != 0)
	nativeBack.Unlock()
	if ok && wake != nil {
		wake()
	}
}

type windowBack struct {
	view  uintptr
	route backRoute
	doc   *document.Document
	path  string
}

func (b *windowBack) attach(e app.ViewEvent) {
	v, _ := e.(app.AndroidViewEvent)
	b.view, b.route, b.doc, b.path = v.View, backSystem, nil, ""
	captureTabletDebugDevice(v.View)
	nativeBack.Lock()
	nativeBack.reset()
	nativeBack.wake = nil
	nativeBack.Unlock()
}

func (b *windowBack) frame(a *App) {
	nativeBack.Lock()
	g := nativeBack.backGesture
	if g.commit {
		// A cross-document history can still have another entry after Back.
		// Consume this committed callback once, even if the route enum did
		// not change and the same Android binding stays active.
		nativeBack.commit, nativeBack.progress = false, 0
	}
	nativeBack.Unlock()
	if readerBackOwnsDocument(b.route) && (b.doc != a.doc || b.path != a.path) {
		a.readerBack.reset()
		return
	}
	g.apply(a, b.route)
}

// Rebind only when the destination changes, never for each progress sample.
func (b *windowBack) sync(a *App) {
	route := a.backDestination()
	if b.view == 0 || b.route == route && (!readerBackOwnsDocument(route) || b.doc == a.doc && b.path == a.path) {
		return
	}
	b.route = route
	if readerBackOwnsDocument(route) {
		b.doc, b.path = a.doc, a.path
	} else {
		b.doc, b.path = nil, ""
	}
	nativeBack.Lock()
	nativeBack.reset()
	var id int32
	nativeBack.wake = nil
	if route != backSystem {
		id = nativeBack.token
		nativeBack.wake = a.w.Invalidate
	}
	nativeBack.Unlock()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("predictive back: %v", r)
		}
	}()
	if err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletBack")
		if err != nil {
			return err
		}
		m := jni.GetStaticMethodID(env, cls, "bind", "(Landroid/view/View;I)V")
		return jni.CallStaticVoidMethod(env, cls, m, jni.Value(b.view), jni.Value(id))
	}); err != nil {
		log.Printf("predictive back: %v", err)
	}
}
