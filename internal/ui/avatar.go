package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"golang.org/x/exp/shiny/materialdesign/icons"
	xdraw "golang.org/x/image/draw"
)

// The local profile picture is stored beside the tablet settings.

var gPerson = iconGlyph(icons.SocialPerson)

const avatarPx = 320 // the kept picture's size

func avatarPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "dot", "avatar.png")
}

// avatar caches the picture, read once and again after it changes.
var avatar = struct {
	sync.Mutex
	op     paint.ImageOp
	size   image.Point
	loaded bool
}{}

func avatarImage() (paint.ImageOp, image.Point, bool) {
	avatar.Lock()
	defer avatar.Unlock()
	if !avatar.loaded {
		avatar.loaded = true
		if b, err := os.ReadFile(avatarPath()); err == nil {
			if img, err := png.Decode(bytes.NewReader(b)); err == nil {
				avatar.op, avatar.size = paint.NewImageOp(img), img.Bounds().Size()
			}
		}
	}
	return avatar.op, avatar.size, avatar.size.X > 0
}

func forgetAvatar() {
	avatar.Lock()
	avatar.loaded, avatar.size = false, image.Point{}
	avatar.Unlock()
}

// saveAvatar crops the middle square of a picture, makes it small and
// keeps it.
func saveAvatar(r io.Reader) error {
	src, _, err := image.Decode(r)
	if err != nil {
		return fmt.Errorf("not a picture dot! can read: %w", err)
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	from := image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2)
	crop := image.Rectangle{Min: from, Max: from.Add(image.Pt(side, side))}
	dst := image.NewRGBA(image.Rect(0, 0, avatarPx, avatarPx))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, xdraw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return err
	}
	p := avatarPath()
	if p == "" {
		return fmt.Errorf("no folder for it")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := writeAtomic(p, buf.Bytes()); err != nil {
		return err
	}
	forgetAvatar()
	return nil
}

func removeAvatar() {
	os.Remove(avatarPath())
	forgetAvatar()
}

// chooseAvatar asks for a picture and makes it the profile picture.
func (a *App) chooseAvatar() {
	a.async(func() func() {
		rc, err := a.chooseFile("png", "jpg", "jpeg", "gif")
		if err != nil {
			return nil // cancelled
		}
		defer rc.Close()
		err = saveAvatar(rc)
		if err != nil {
			return func() { a.notify("Couldn't use that picture: " + err.Error()) }
		}
		return func() { a.notify("Profile picture set") }
	})
}

func (a *App) avatarPicture(gtx C, sz int, hover bool) D {
	pic := image.Rect(0, 0, sz, sz).Inset(gtx.Dp(3))
	if img, size, ok := avatarImage(); ok {
		func() {
			defer clip.Ellipse(pic).Push(gtx.Ops).Pop()
			s := float32(pic.Dx()) / float32(size.X)
			defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(pic.Min.X), float32(pic.Min.Y)))).Push(gtx.Ops).Pop()
			img.Filter = paint.FilterLinear
			img.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		}()
	} else {
		gradient(gtx, pic, withAlpha(hueViolet, 0x90), withAlpha(huePink, 0x90), clip.Ellipse(pic).Op(gtx.Ops))
		isz := pic.Dx() * 11 / 20
		t := offset(gtx, pic.Min.X+(pic.Dx()-isz)/2, pic.Min.Y+(pic.Dx()-isz)/2)
		gPerson(gtx, isz, cWhite)
		t.Pop()
	}
	if hover { // "change picture"
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Ellipse(pic).Op(gtx.Ops))
		isz := pic.Dx() * 2 / 5
		t := offset(gtx, pic.Min.X+(pic.Dx()-isz)/2, pic.Min.Y+(pic.Dx()-isz)/2)
		iconGlyph(icons.ImageCameraAlt)(gtx, isz, cWhite)
		t.Pop()
	}
	return D{Size: image.Pt(sz, sz)}
}
