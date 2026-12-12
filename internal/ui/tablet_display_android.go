//go:build tabletdebug

package ui

import (
	"gioui.org/app"
	"git.wow.st/gmp/jni"

	"dot/internal/diagnostics"
)

type androidDisplayRecorder struct{}

func init() { diagnostics.SetDisplayRecorder(androidDisplayRecorder{}) }

func tabletDisplayCall(name, sig string, invoke func(jni.Env, jni.Class, jni.MethodID)) {
	defer func() { _ = recover() }()
	_ = jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		if ctx == 0 {
			return nil
		}
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletFrameMetrics")
		if err != nil {
			return err
		}
		defer jni.DeleteLocalRef(env, jni.Object(cls))
		m := jni.GetStaticMethodID(env, cls, name, sig)
		invoke(env, cls, m)
		return nil
	})
}
func (androidDisplayRecorder) Start() {
	tabletDisplayCall("start", "()V", func(e jni.Env, c jni.Class, m jni.MethodID) { _ = jni.CallStaticVoidMethod(e, c, m) })
}
func (androidDisplayRecorder) Phase(p int) {
	tabletDisplayCall("phase", "(I)V", func(e jni.Env, c jni.Class, m jni.MethodID) { _ = jni.CallStaticVoidMethod(e, c, m, jni.Value(p)) })
}
func (androidDisplayRecorder) Stop() (data string) {
	tabletDisplayCall("stop", "()Ljava/lang/String;", func(e jni.Env, c jni.Class, m jni.MethodID) {
		o, err := jni.CallStaticObjectMethod(e, c, m)
		if err == nil && o != 0 {
			defer jni.DeleteLocalRef(e, o)
			data = jni.GoString(e, jni.String(o))
		}
	})
	return
}
