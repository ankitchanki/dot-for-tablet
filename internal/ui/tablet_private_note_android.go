//go:build android && dottablet && tabletvault

package ui

import (
	"gioui.org/app"
	"git.wow.st/gmp/jni"
	"sync"
)

const tabletPrivateNoteEnabled = true

var privateNoteAPICheck sync.Once
var privateNoteAPIAvailable bool

func tabletPrivateNoteAvailable() bool {
	privateNoteAPICheck.Do(func() {
		privateNoteAPIAvailable = callTabletPrivateNote("available", false)
	})
	return privateNoteAPIAvailable
}

func openTabletPrivateNote() bool { return callTabletPrivateNote("launch", true) }

func callTabletPrivateNote(name string, contextArgument bool) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	ctx := jni.Object(app.AppContext())
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		class, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletPrivateNoteActivity")
		if err != nil {
			return err
		}
		if contextArgument {
			method := jni.GetStaticMethodID(env, class, name, "(Landroid/content/Context;)Z")
			ok, err = jni.CallStaticBooleanMethod(env, class, method, jni.Value(ctx))
		} else {
			method := jni.GetStaticMethodID(env, class, name, "()Z")
			ok, err = jni.CallStaticBooleanMethod(env, class, method)
		}
		return err
	})
	return ok && err == nil
}
