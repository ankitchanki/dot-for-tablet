package ui

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"dot/internal/marks"
	"dot/internal/settings"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type libraryFolderTools struct {
	action, save, cancel widget.Clickable
	filters              [3]widget.Clickable
	filter               int
	edit                 bool
	busy                 bool
	focus                bool
	path                 string
	kind, color, icon    [6]widget.Clickable
	name, tags, symbol   widget.Editor
	style                marks.FolderStyle
	failure              string
	list                 widget.List
}

var libraryKinds = []string{"", "book", "category"}
var libraryKindOptions = []string{"Folder", "Book", "Category"}
var libraryColors = []struct {
	name string
	g    glyph
}{
	{"Amber", gFolder}, {"Blue", gFolder}, {"Green", gFolder}, {"Purple", gFolder}, {"Red", gFolder}, {"Grey", gFolder},
}
var libraryIcons = []struct {
	name string
	g    glyph
}{
	{"Folder", gFolder}, {"Book", gSetup}, {"Tag", gTag}, {"Star", gStar}, {"Pages", gPages},
}

func (a *App) libraryFoldersShown() []*folderInfo {
	h := &a.homeUI
	if !tabletHomePenPreview || h.folderTools.filter == 0 {
		return h.folders
	}
	kind := libraryKinds[h.folderTools.filter]
	var found []*folderInfo
	for _, f := range h.folders {
		if marks.Of(f.path).Folder.Kind == kind {
			found = append(found, f)
		}
	}
	return found
}

func (a *App) libraryFolderHeader(gtx C) D {
	h := &a.homeUI.folderTools
	if !tabletHomePenPreview {
		return a.groupTitle(gtx, "Folders")
	}
	// Two short rows avoid collisions at compact tablet widths.
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(func(g C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Flexed(1, func(g C) D { return a.groupTitle(g, "Library folders") }),
			layout.Rigid(func(g C) D { return a.flatButton(g, &h.action, gAdd, "Folder", false) }))
	}), layout.Rigid(func(g C) D {
		return layout.Inset{Bottom: 5}.Layout(g, func(g C) D {
			return segmented(g, a, []segment{{&h.filters[0], "All", h.filter == 0}, {&h.filters[1], "Books", h.filter == 1}, {&h.filters[2], "Categories", h.filter == 2}})
		})
	}))
}

func (a *App) libraryFolderStart(path string) {
	h := &a.homeUI.folderTools
	h.edit, h.focus, h.path, h.failure = true, true, path, ""
	h.style = marks.FolderStyle{}
	n := ""
	if path != "" {
		h.style = marks.Of(path).Folder
		n = filepath.Base(path)
	}
	h.name.SingleLine, h.name.Submit = true, true
	h.tags.SingleLine, h.symbol.SingleLine = true, true
	h.name.SetText(n)
	h.tags.SetText(h.style.Tags)
	h.symbol.SetText(h.style.Symbol)
	h.name.SetCaret(0, len([]rune(n)))
	h.list.Position = layout.Position{}
}

func (a *App) libraryFolderClicks(gtx C) bool {
	if !tabletHomePenPreview {
		return false
	}
	h := &a.homeUI.folderTools
	if h.edit {
		if h.busy {
			return true
		}
		if h.cancel.Clicked(gtx) {
			h.edit = false
			return true
		}
		if _, ok := gtx.Event(key.Filter{Focus: &h.name, Name: key.NameEscape}, key.Filter{Focus: &h.tags, Name: key.NameEscape}, key.Filter{Focus: &h.symbol, Name: key.NameEscape}); ok {
			h.edit = false
			return true
		}
		for i, v := range libraryKinds {
			if h.kind[i].Clicked(gtx) {
				h.style.Kind = v
			}
		}
		for i := range libraryColors {
			if h.color[i].Clicked(gtx) {
				h.style.Color = i
			}
		}
		for i := range libraryIcons {
			if h.icon[i].Clicked(gtx) {
				h.style.Icon = i
				h.symbol.SetText("")
			}
		}
		save := h.save.Clicked(gtx)
		for {
			e, ok := h.name.Update(gtx)
			if !ok {
				break
			}
			if _, ok := e.(widget.SubmitEvent); ok {
				save = true
			}
		}
		if save {
			a.libraryFolderSave()
		}
		return true
	}
	if a.homePage() != "notebooks" {
		return false
	}
	for i := range h.filters {
		if h.filters[i].Clicked(gtx) {
			h.filter = i
			return true
		}
	}
	if h.action.Clicked(gtx) {
		a.libraryFolderStart("")
		return true
	}
	for _, f := range a.homeUI.folders {
		if f.settings.Clicked(gtx) {
			a.libraryFolderStart(f.path)
			return true
		}
	}
	return false
}

func (a *App) libraryFolderSave() {
	h := &a.homeUI.folderTools
	root, parent := a.cfg.Dir(), a.homeDir()
	name := strings.TrimSpace(h.name.Text())
	if err := validateLibraryFolderName(name); err != nil {
		h.failure = err.Error()
		return
	}
	old := h.path
	if old != "" && filepath.Dir(old) != parent {
		h.failure = "Open the parent folder before changing this folder."
		return
	}
	next := filepath.Join(parent, name)
	if old != "" && old != next && (libraryUnder(old, a.path) || a.pane != nil && libraryUnder(old, a.pane.path)) {
		h.failure = "Close this folder’s open notebook before renaming."
		return
	}
	style := h.style
	style.Tags, style.Symbol = h.tags.Text(), h.symbol.Text()
	symbol := strings.TrimSpace(style.Symbol)
	if len([]rune(symbol)) > 5 || strings.ContainsAny(symbol, " \n\r\t") || strings.IndexFunc(symbol, unicode.IsControl) >= 0 {
		h.failure = "Use a single symbol or emoji for the custom icon."
		return
	}
	from := old
	h.busy, h.failure = true, ""
	a.async(func() func() {
		to, err := storeLibraryFolder(root, parent, from, name, style)
		return func() {
			h.busy = false
			if err != nil {
				h.failure = err.Error()
				return
			}
			h.edit = false
			if from != "" && from != to {
				for i, r := range a.cfg.Recent {
					if rel, err := filepath.Rel(from, r); err == nil && libraryUnder(from, r) {
						a.cfg.Recent[i] = filepath.Join(to, rel)
					}
				}
				if err := settings.Save(a.collectSettings()); err != nil {
					a.notify("Folder renamed, but Recents could not be saved.")
				}
			}
			a.scanNotes()
		}
	})
}

func validateLibraryFolderName(name string) error {
	if name == "" || strings.HasPrefix(name, ".") || len(name) > 180 || strings.ContainsAny(name, `/\:*?"<>|`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("Enter a visible folder name without slashes or special characters.")
	}
	return nil
}

func libraryUnder(root, path string) bool {
	if path == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func storeLibraryFolder(root, parent, old, name string, value marks.FolderStyle) (string, error) {
	if err := validateLibraryFolderName(name); err != nil {
		return "", err
	}
	rr, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", errors.New("Couldn't access the Library folder.")
	}
	rp, err := filepath.EvalSymlinks(parent)
	if err != nil || !libraryUnder(rr, rp) {
		return "", errors.New("Couldn't access a folder inside the Library.")
	}
	next := filepath.Join(parent, name)
	if old == "" {
		if err = os.Mkdir(next, 0700); err != nil {
			if errors.Is(err, os.ErrExist) {
				return "", errors.New("That folder name is already used.")
			}
			return "", errors.New("Couldn't create the folder.")
		}
		if err = marks.SetFolder(next, value); err != nil {
			os.Remove(next) // only remove our empty directory on failure
			return "", errors.New("Couldn't save the folder settings.")
		}
		return next, nil
	}
	if filepath.Dir(old) != parent {
		return "", errors.New("Choose a folder in this Library.")
	}
	info, err := os.Lstat(old)
	if err != nil || !info.IsDir() {
		return "", errors.New("That folder no longer exists.")
	}
	if old == next {
		if err := marks.SetFolder(next, value); err != nil {
			return "", errors.New("Couldn't save the folder settings.")
		}
		return next, nil
	}
	if err := libraryFolderMove(old, next); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", errors.New("That folder name is already used.")
		}
		return "", errors.New("Couldn't safely rename the folder on this device.")
	}
	if err := marks.MoveFolder(old, next, value); err != nil {
		if err := libraryFolderMove(next, old); err != nil {
			return "", errors.New("Folder moved, but its styles and tags couldn't be updated.")
		}
		return "", errors.New("Folder settings couldn't be saved; the original name was restored.")
	}
	return next, nil
}

func (a *App) libraryFolderDialog(gtx C) {
	h := &a.homeUI.folderTools
	if !tabletHomePenPreview || !h.edit {
		return
	}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0x95}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	block(gtx, image.Rectangle{Max: gtx.Constraints.Max}, 0)
	at(gtx, layout.Center, layout.UniformInset(12), func(g C) D {
		g.Constraints.Max.X = min(g.Constraints.Max.X, g.Dp(460))
		return card(g, func(g C) D {
			return layout.UniformInset(10).Layout(g, func(g C) D {
				h.list.Axis = layout.Vertical
				title := "New folder"
				if h.path != "" {
					title = "Folder settings"
				}
				edit := func(name string, ed *widget.Editor) layout.Widget {
					return func(g C) D {
						return layout.Inset{Bottom: 5}.Layout(g, func(g C) D {
							e := material.Editor(a.th, ed, name)
							e.Color, e.HintColor, e.TextSize = cText, cMuted, unit.Sp(14)
							semantic.DescriptionOp(name).Add(g.Ops)
							return e.Layout(g)
						})
					}
				}
				choices := func(labels []string, click []widget.Clickable, selected int) layout.Widget {
					return func(g C) D {
						elems := make([]segment, len(labels))
						for i, label := range labels {
							elems[i] = segment{&click[i], label, selected == i}
						}
						return segmented(g, a, elems)
					}
				}
				rows := []layout.Widget{
					func(g C) D {
						return layout.Inset{Bottom: 8}.Layout(g, func(g C) D { return a.text(g, title, cText, 18) })
					},
					edit("Folder name", &h.name),
					choices(libraryKindOptions, h.kind[:], slices.Index(libraryKinds, h.style.Kind)),
					func(g C) D {
						return layout.Inset{Top: 7}.Layout(g, func(g C) D { return a.text(g, "Color", cMuted, 12) })
					},
					choices([]string{"Amber", "Blue", "Green"}, h.color[:3], h.style.Color),
					choices([]string{"Purple", "Red", "Grey"}, h.color[3:], h.style.Color-3),
					func(g C) D {
						return layout.Inset{Top: 7}.Layout(g, func(g C) D { return a.text(g, "Icon", cMuted, 12) })
					},
					choices([]string{"Folder", "Book", "Tag"}, h.icon[:3], h.style.Icon),
					choices([]string{"Star", "Pages"}, h.icon[3:], h.style.Icon-3),
					edit("Custom symbol or emoji (optional)", &h.symbol),
					edit("Folder tags (e.g. history, exam)", &h.tags),
					func(g C) D {
						if h.failure == "" {
							return D{}
						}
						return layout.Inset{Bottom: 5}.Layout(g, func(g C) D { return a.text(g, h.failure, danger, 12) })
					},
					func(g C) D {
						if h.busy {
							return a.text(g, "Saving…", cMuted, 13)
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(g,
							layout.Rigid(func(g C) D { return a.flatButton(g, &h.cancel, gClose, "Cancel", false) }),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(func(g C) D { return a.flatButton(g, &h.save, gDone, "Save", true) }))
					},
				}
				d := a.scroll(&h.list).Layout(g, len(rows), func(g C, i int) D { return rows[i](g) })
				if h.focus {
					g.Execute(key.FocusCmd{Tag: &h.name})
					h.focus = false
				}
				return d
			})
		})
	})
}
