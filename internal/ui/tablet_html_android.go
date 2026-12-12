//go:build android && dottablet

package ui

import (
	"errors"
	"io/fs"
	"os"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

func presentStyledHTML(path string) (err error) {
	defer func() {
		if problem := recover(); problem != nil {
			err = errors.New("Android reader not available")
		}
	}()
	// Imported and Home paths are local app copies, never provider URLs.
	// Bound file size before handing it to the Android reader.
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxStyledHTMLBytes || info.Size() <= 0 {
		return fs.ErrInvalid
	}
	return jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, jni.Object(app.AppContext())), "app.dot.TabletHTML")
		if err != nil {
			return err
		}
		arg := jni.JavaString(env, path)
		defer jni.DeleteLocalRef(env, jni.Object(arg))
		var light jni.Value
		if lightTheme {
			light = 1
		}
		ok, err := jni.CallStaticBooleanMethod(env, cls, jni.GetStaticMethodID(env, cls, "open", "(Ljava/lang/String;Z)Z"), jni.Value(arg), light)
		if err == nil && !ok {
			return errors.New("Android reader isn't ready")
		}
		return err
	})
}
