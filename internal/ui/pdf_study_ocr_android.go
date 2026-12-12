//go:build android && tabletocr

package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
)

var studyOCRSlot = make(chan struct{}, 1)

func studyOCRAvailable() bool { return true }

func callStudyOCRJava(fn func(jni.Env, jni.Class, jni.Object) error) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("Local OCR could not start on this device.")
		}
	}()
	return jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		cl, err := jni.LoadClass(env, jni.ClassLoaderFor(env, ctx), "app.dot.TabletOCR")
		if err != nil {
			return err
		}
		return fn(env, cl, ctx)
	})
}

func runStudyOCR(ctx context.Context, crop image.Image, _ string) (string, error) {
	select {
	case studyOCRSlot <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-studyOCRSlot }()
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, crop); err != nil {
		return "", errors.New("Couldn't prepare the private OCR image.")
	}
	var err error
	if err := ctx.Err(); err != nil {
		return "", err
	}
	finished := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-finished:
		case <-ctx.Done():
			_ = callStudyOCRJava(func(env jni.Env, cl jni.Class, _ jni.Object) error {
				return jni.CallStaticVoidMethod(env, cl, jni.GetStaticMethodID(env, cl, "cancel", "()V"))
			})
		}
	}()
	var text string
	err = callStudyOCRJava(func(env jni.Env, cl jni.Class, androidCtx jni.Object) error {
		path := jni.NewByteArray(env, buf.Bytes())
		defer jni.DeleteLocalRef(env, jni.Object(path))
		obj, err := jni.CallStaticObjectMethod(env, cl, jni.GetStaticMethodID(env, cl, "recognise", "(Landroid/content/Context;[B)Ljava/lang/String;"), jni.Value(androidCtx), jni.Value(path))
		if err == nil && obj != 0 {
			defer jni.DeleteLocalRef(env, obj)
			text = jni.GoString(env, jni.String(obj))
		}
		return err
	})
	close(finished)
	<-stopped
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", errors.New("Local OCR failed to read this region.")
	}
	return text, nil
}
