//go:build android && dottablet

package ui

import (
	"errors"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

func withReaderShareJNI(f func(jni.Env, jni.Class, jni.Object) error) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("Android Share is not available")
		}
	}()
	return jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletShareProvider")
		if err != nil {
			return err
		}
		return f(env, cls, ctx)
	})
}

func readerShareDirectory() (dir string, err error) {
	err = withReaderShareJNI(func(env jni.Env, cls jni.Class, ctx jni.Object) error {
		method := jni.GetStaticMethodID(env, cls, "directory", "(Landroid/content/Context;)Ljava/lang/String;")
		v, err := jni.CallStaticObjectMethod(env, cls, method, jni.Value(ctx))
		if err != nil {
			return err
		}
		if v == 0 {
			return errors.New("private Android cache isn't ready")
		}
		defer jni.DeleteLocalRef(env, v)
		dir = jni.GoString(env, jni.String(v))
		if dir == "" {
			return errors.New("private Android cache isn't ready")
		}
		return nil
	})
	return
}

func openReaderSharesheet(path, name string) error {
	return withReaderShareJNI(func(env jni.Env, cls jni.Class, ctx jni.Object) error {
		p, n := jni.JavaString(env, path), jni.JavaString(env, name)
		defer jni.DeleteLocalRef(env, jni.Object(p))
		defer jni.DeleteLocalRef(env, jni.Object(n))
		method := jni.GetStaticMethodID(env, cls, "present", "(Landroid/content/Context;Ljava/lang/String;Ljava/lang/String;)Z")
		ok, err := jni.CallStaticBooleanMethod(env, cls, method, jni.Value(ctx), jni.Value(p), jni.Value(n))
		if err == nil && !ok {
			return errors.New("no Android app could accept the PDF")
		}
		return err
	})
}
