//go:build android && dottablet && tabletinkprediction

package ui

import (
	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

func init() { setTabletLivePenPreview = configureAndroidPenPreview }

func configureAndroidPenPreview(enable bool) (available bool) {
	defer func() {
		if recover() != nil {
			available = false
		}
	}()
	ctx := jni.Object(app.AppContext())
	if ctx == 0 {
		return false
	}
	var desired jni.Value
	if enable {
		desired = 1
	}
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletMotionPrediction")
		if err != nil {
			return err
		}
		defer jni.DeleteLocalRef(env, jni.Object(cls))
		available, err = jni.CallStaticBooleanMethod(env, cls, jni.GetStaticMethodID(env, cls, "setEnabled", "(Z)Z"), desired)
		return err
	})
	return err == nil && available
}
