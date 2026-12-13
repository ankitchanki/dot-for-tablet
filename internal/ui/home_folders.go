package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/marks"
)

// Home's notebooks and PDFs, as cards, and the folders they're in (in the
// sidebar, or above the cards in a narrow window). Clicking a folder opens
// it; Back, or a step of the path, goes up again.

var gFolder = iconGlyph(icons.FileFolder)

// crumb is one step of the path from the notebook folder to the open one.
type crumb struct{ name, path string }

func (a *App) homeCrumbs() []crumb {
	root := filepath.Clean(a.cfg.Dir())
	cur := a.homeDir()
	out := []crumb{{filepath.Base(root), root}}
	if rel, err := filepath.Rel(root, cur); err == nil && rel != "." {
		p := root
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			p = filepath.Join(p, part)
			out = append(out, crumb{part, p})
		}
	}
	return out
}

// folderClicks opens folders, goes back, and follows the path.
func (a *App) folderClicks(gtx C) {
	h := &a.homeUI
	for _, f := range h.folders {
		if f.click.Clicked(gtx) {
			a.openFolder(f.path)
			return
		}
	}
	if h.upBtn.Clicked(gtx) {
		a.openFolder(filepath.Dir(a.homeDir()))
		return
	}
	crumbs := a.homeCrumbs()
	for i := range h.crumbs {
		if h.crumbs[i].Clicked(gtx) && i < len(crumbs)-1 {
			a.openFolder(crumbs[i].path)
			return
		}
	}
}

// homeBrowse lays out the files, below the folders if there's no sidebar
// wide enough for them.
func (a *App) homeBrowse(gtx C, shown []*noteInfo, query string, rail bool) D {
	if (!rail && !touchUI) || len(a.homeUI.folders) == 0 && !tabletHomePenPreview || touchUI && query != "" {
		return a.homeFiles(gtx, shown, query, 0)
	}
	above := 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			folders := a.homeFolders
			if touchUI {
				folders = a.tabletFolderGrid
			}
			d := layout.Inset{Bottom: 16}.Layout(gtx, folders)
			above = d.Size.Y
			return d
		}),
		layout.Rigid(func(gtx C) D { return a.homeFiles(gtx, shown, query, above) }),
	)
}

// homeFiles is the notebooks and PDFs as tiles: under Today,
// Previous 7 days and Earlier (after the pinned ones), or in one run when sorted by name.
func (a *App) homeFiles(gtx C, shown []*noteInfo, query string, above int) D {
	if len(shown) == 0 {
		a.homeUI.sel.grid = nil
		return a.homeEmpty(gtx, query)
	}
	cols, w, gap := a.homeGridGeometry(gtx)
	avail := gtx.Constraints.Max.X
	now := time.Now()
	sel := &a.homeUI.sel
	sel.grid = sel.grid[:0]
	at := above // how far down the next row is
	title := func(id, s string) layout.FlexChild {
		return layout.Rigid(func(gtx C) D {
			d := a.libraryDateGroupTitle(gtx, id, s)
			at += d.Size.Y
			return d
		})
	}
	var rows []layout.FlexChild
	for i := 0; i < len(shown); {
		end := len(shown)
		if pinned := a.homeUI.pinned; i < pinned {
			end = min(pinned, len(shown))
			rows = append(rows, title("", "Pinned"))
		} else if a.homeUI.byName {
			if pinned > 0 {
				rows = append(rows, title("", "Notebooks"))
			}
		} else if mode := a.homeUI.dateGroups.mode; tabletHomePenPreview && mode != "" {
			id, label := modifiedLibraryGroup(shown[i].mod, now.Location(), mode)
			for end = i + 1; end < len(shown); end++ {
				key, _ := modifiedLibraryGroup(shown[end].mod, now.Location(), mode)
				if key != id {
					break
				}
			}
			rows = append(rows, title(id, label))
		} else {
			when := noteGroup(shown[i].mod, now)
			for end = i + 1; end < len(shown) && noteGroup(shown[end].mod, now) == when; {
				end++
			}
			rows = append(rows, title("", when))
		}
		for ; i < end; i += cols {
			row := shown[i:min(i+cols, end)]
			var paths []string
			for _, n := range row {
				paths = append(paths, n.path)
			}
			sel.grid = append(sel.grid, paths)
			tagged := slices.ContainsFunc(row, func(n *noteInfo) bool { return len(marks.Of(n.path).Tags) > 0 })
			rows = append(rows, layout.Rigid(func(gtx C) D {
				for k, n := range row {
					t := offset(gtx, k*(w+gap), 0)
					a.noteCard(gtx, n, w)
					t.Pop()
				}
				y := thumbHeight(w) + gtx.Dp(50) + gtx.Dp(14)
				if tagged {
					y += tagLineH(gtx)
				}
				if slices.Contains(paths, sel.path) {
					sel.top, sel.bottom = at-gtx.Dp(34), at+y
				}
				at += y
				return D{Size: image.Pt(avail, y)}
			}))
		}
		i = end
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) homeGridGeometry(gtx C) (cols, w, gap int) {
	small, big := unit.Dp(140), unit.Dp(180)
	switch a.cfg.CardSize {
	case -1:
		small, big = 128, 142
	case 1:
		small, big = 200, 250
	}
	minW, gap := gtx.Dp(small), gtx.Dp(18)
	avail := gtx.Constraints.Max.X
	cols = max(1, (avail+gap)/(minW+gap))
	w = min((avail-(cols-1)*gap)/cols, gtx.Dp(big))
	return
}

func (a *App) tabletFolderGrid(gtx C) D {
	w := gtx.Constraints.Max.X
	y := a.libraryFolderHeader(gtx).Size.Y
	cols, card, gap := a.homeGridGeometry(gtx)
	folders := a.libraryFoldersShown()
	for i := 0; i < len(folders); i += cols {
		h := 0
		for j, f := range folders[i:min(i+cols, len(folders))] {
			t := offset(gtx, j*(card+gap), y)
			fg := gtx
			fg.Constraints.Min.X, fg.Constraints.Max.X = card, card
			h = max(h, a.folderRow(fg, f).Size.Y)
			t.Pop()
		}
		y += h + gtx.Dp(8)
	}
	return D{Size: image.Pt(w, y)}
}

// noteGroup is the heading a notebook last changed at t goes under.
func noteGroup(t, now time.Time) string {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return "Today"
	case !t.Before(today.AddDate(0, 0, -7)):
		return "Previous 7 days"
	}
	return "Earlier"
}

// homePath: Back (inside a folder), then the path, each step clickable.
func (a *App) homePath(gtx C) D {
	h := &a.homeUI
	crumbs := a.homeCrumbs()
	if len(h.crumbs) < len(crumbs) {
		h.crumbs = make([]widget.Clickable, len(crumbs)+4)
	}
	ch := []layout.FlexChild{}
	if len(crumbs) > 1 {
		ch = append(ch, layout.Rigid(func(gtx C) D {
			return layout.Inset{Right: 12}.Layout(gtx, func(gtx C) D { return a.flatButton(gtx, &h.upBtn, gLeft, "Back", false) })
		}))
	}
	for i, c := range crumbs {
		last := i == len(crumbs)-1
		if i > 0 {
			ch = append(ch, layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx C) D { return a.text(gtx, "›", cMuted, 18) })
			}))
		}
		ch = append(ch, layout.Rigid(func(gtx C) D {
			label := func(gtx C) D {
				name := c.name
				if touchUI && i == 0 {
					name = "Library"
				}
				l := material.Body2(a.th, name)
				l.TextSize, l.Font.Weight, l.MaxLines = unit.Sp(20), font.SemiBold, 1
				l.Color = cText
				if !last {
					l.Color, l.Font.Weight = cMuted, font.Normal
					if h.crumbs[i].Hovered() {
						l.Color = cAccent
					}
				}
				return l.Layout(gtx)
			}
			if last {
				return label(gtx)
			}
			return h.crumbs[i].Layout(gtx, label)
		}))
	}
	ch = append(ch, layout.Rigid(func(gtx C) D {
		n := len(h.notes)
		return layout.Inset{Left: 12}.Layout(gtx, func(gtx C) D {
			if touchUI && a.loading != "" {
				return a.text(gtx, "Opening…", cAccent, 12.5)
			}
			return a.text(gtx, fmt.Sprintf("%d %s", n, plural2(n, "file", "files")), cMuted, 12.5)
		})
	}))
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, ch...)
}

// homeFolders: the folders in the open one, as a list of rows.
func (a *App) homeFolders(gtx C) D {
	h := &a.homeUI
	rows := []layout.FlexChild{layout.Rigid(func(gtx C) D {
		return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D { return a.sectionTitle(gtx, "Folders", hueOrange, hueYellow) }),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: 10}.Layout(gtx, func(gtx C) D {
						return a.text(gtx, fmt.Sprint(len(h.folders)), cMuted, 12.5)
					})
				}),
			)
		})
	})}
	if len(h.folders) == 0 {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return panel(gtx, gtx.Constraints.Max.X, func(gtx C) D {
				return a.text(gtx, "No folders here.", cMuted, 12)
			})
		}))
	}
	for _, f := range h.folders {
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D { return a.folderRow(gtx, f) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) folderRow(gtx C, f *folderInfo) D {
	style := marks.FolderStyle{}
	if tabletHomePenPreview {
		style = marks.Of(f.path).Folder
	}
	d := f.click.Layout(gtx, func(gtx C) D {
		w := gtx.Constraints.Max.X
		m := recordWidget(gtx, func(gtx C) D {
			return layout.UniformInset(9).Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = w - gtx.Dp(18)
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						sz := gtx.Dp(32)
						if touchUI {
							sz = gtx.Dp(25)
						}
						r := image.Rectangle{Max: image.Pt(sz, sz)}
						first, last := hueOrange, hueYellow
						if style.Color > 0 && style.Color < len(folderTone) {
							first, last = folderTone[style.Color], folderTone[style.Color]
						}
						gradient(gtx, r, withAlpha(first, 0xd0), withAlpha(last, 0xd0), clip.UniformRRect(r, gtx.Dp(9)).Op(gtx.Ops))
						isz := gtx.Dp(17)
						t := offset(gtx, (sz-isz)/2, (sz-isz)/2)
						icon := gFolder
						if style.Icon >= 0 && style.Icon < len(libraryIcons) {
							icon = libraryIcons[style.Icon].g
						}
						if style.Symbol != "" {
							g := gtx
							g.Constraints = layout.Constraints{Max: image.Pt(isz, isz)}
							a.text(g, style.Symbol, cWhite, 11)
						} else {
							icon(gtx, isz, cWhite)
						}
						t.Pop()
						return D{Size: r.Max}
					}),
					layout.Flexed(1, func(gtx C) D {
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx C) D {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									if tabletHomePenPreview {
										gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(26))
									}
									l := material.Body2(a.th, f.name)
									l.Font.Weight, l.Color, l.TextSize, l.MaxLines = font.SemiBold, cText, unit.Sp(14), 1
									return l.Layout(gtx)
								}),
								layout.Rigid(func(gtx C) D {
									if tabletHomePenPreview {
										gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(26))
									}
									label := folderMeta(f)
									switch style.Kind {
									case "book":
										label = "Book · " + label
									case "category":
										label = "Category · " + label
									}
									l := material.Body2(a.th, label)
									l.Color, l.TextSize, l.MaxLines = cMuted, unit.Sp(12), 1
									return l.Layout(gtx)
								}),
							)
						})
					}),
					layout.Rigid(func(gtx C) D {
						if touchUI {
							return D{}
						}
						sz := gtx.Dp(18)
						gRight(gtx, sz, cMuted)
						return D{Size: image.Pt(sz, sz)}
					}),
				)
			})
		})
		r := image.Rectangle{Max: image.Pt(w, m.dims.Size.Y)}
		rad := gtx.Dp(12)
		bg, line := cardBG, cardLine
		if f.click.Hovered() {
			bg, line = cardHover, withAlpha(hueOrange, 0xa0)
		}
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, rad).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, line, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(gtx.Ops), Width: 1}.Op())
		m.call.Add(gtx.Ops)
		return D{Size: r.Max}
	})
	if tabletHomePenPreview && d.Size.X >= gtx.Dp(70) {
		t := offset(gtx, d.Size.X-gtx.Dp(32), (d.Size.Y-gtx.Dp(25))/2)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(gtx.Dp(25), gtx.Dp(25)))
		semantic.DescriptionOp("Folder settings: " + f.name).Add(g.Ops)
		a.iconBtn(g, &f.settings, gRename, false, "Folder settings")
		t.Pop()
	}
	return d
}

var folderTone = []color.NRGBA{
	{}, {R: 55, G: 111, B: 207, A: 255}, {R: 46, G: 140, B: 93, A: 255}, {R: 116, G: 81, B: 186, A: 255}, {R: 172, G: 67, B: 72, A: 255}, {R: 101, G: 107, B: 126, A: 255},
}

// folderMeta is "3 notebooks · 1 folder", or "Empty".
func folderMeta(f *folderInfo) string {
	var parts []string
	if f.notes > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", f.notes, plural2(f.notes, "file", "files")))
	}
	if f.subs > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", f.subs, plural2(f.subs, "folder", "folders")))
	}
	if len(parts) == 0 {
		return "Empty"
	}
	return strings.Join(parts, " · ")
}
