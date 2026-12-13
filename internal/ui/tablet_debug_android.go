//go:build tabletdebug

package ui

import (
	"strconv"
	"strings"

	"gioui.org/app"
	"git.wow.st/gmp/jni"

	"dot/internal/diagnostics"
)

// Read only preview-relevant device facts when Android attaches the view.
// Diagnostics records the initial display rate, not actual presented FPS.
func captureTabletDebugDevice(view uintptr) {
	if view == 0 {
		return
	}
	defer func() { _ = recover() }()
	_ = jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletDiagnostics")
		if err != nil {
			return err
		}
		m := jni.GetStaticMethodID(env, cls, "metadata", "(Landroid/view/View;)Ljava/lang/String;")
		obj, err := jni.CallStaticObjectMethod(env, cls, m, jni.Value(view))
		if err != nil || obj == 0 {
			return err
		}
		defer jni.DeleteLocalRef(env, obj)
		fields := strings.SplitN(jni.GoString(env, jni.String(obj)), "\t", 3)
		if len(fields) == 3 {
			hz, _ := strconv.ParseFloat(fields[2], 32)
			diagnostics.SetDevice(fields[0], "API "+fields[1], "", float32(hz))
		}
		return nil
	})
}

func init() { diagnostics.SetResourceSampler(readTabletResourceSample) }

// JNI / proc accounting is deliberately called only on a diagnostics worker.
func readTabletResourceSample() (sample diagnostics.Resources, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	err := jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		if ctx == 0 {
			return nil
		}
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletDiagnostics")
		if err != nil {
			return err
		}
		defer jni.DeleteLocalRef(env, jni.Object(cls))
		m := jni.GetStaticMethodID(env, cls, "resources", "(Landroid/content/Context;)Ljava/lang/String;")
		obj, err := jni.CallStaticObjectMethod(env, cls, m, jni.Value(ctx))
		if err != nil || obj == 0 {
			return err
		}
		defer jni.DeleteLocalRef(env, obj)
		sample, ok = diagnostics.ParseResources(jni.GoString(env, jni.String(obj)))
		return nil
	})
	return sample, ok && err == nil
}

// Called only when exporting a diagnostic report after a restart.
func tabletPreviousExit() (reason string) {
	defer func() {
		if recover() != nil {
			reason = ""
		}
	}()
	_ = jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		if ctx == 0 {
			return nil
		}
		cls, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletDiagnostics")
		if err != nil {
			return err
		}
		defer jni.DeleteLocalRef(env, jni.Object(cls))
		m := jni.GetStaticMethodID(env, cls, "previousExit", "(Landroid/content/Context;)Ljava/lang/String;")
		obj, err := jni.CallStaticObjectMethod(env, cls, m, jni.Value(ctx))
		if err == nil && obj != 0 {
			defer jni.DeleteLocalRef(env, obj)
			reason = jni.GoString(env, jni.String(obj))
		}
		return err
	})
	return reason
}
