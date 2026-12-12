//go:build android && dottablet

package ui

import (
	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

func init() { launchCirclet = launchAndroidCirclet }

func launchAndroidCirclet() (opened bool) {
	defer func() {
		if recover() != nil {
			opened = false
		}
	}()
	ctx := jni.Object(app.AppContext())
	if ctx == 0 {
		return false
	}
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletCirclet")
		if err != nil {
			return err
		}
		defer jni.DeleteLocalRef(env, jni.Object(cls))
		opened, err = jni.CallStaticBooleanMethod(env, cls, jni.GetStaticMethodID(env, cls, "launch", "(Landroid/content/Context;)Z"), jni.Value(ctx))
		return err
	})
	return err == nil && opened
}
