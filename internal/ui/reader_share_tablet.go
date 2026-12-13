//go:build (android && dottablet) || tabletpreview

package ui

import (
	"gioui.org/io/semantic"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var gReaderShare = iconGlyph(icons.SocialShare)

func (a *App) readerShareButton(g C, labelled bool, tile ...bool) D {
	btn := &a.exportUI.shareButton
	if btn.Clicked(g) && !a.home {
		a.openPDFOutput(true)
	}
	if labelled {
		semantic.DescriptionOp("Share as PDF").Add(g.Ops)
		if len(tile) > 0 && tile[0] {
			return a.readerTileLabel(g, btn, gReaderShare, "Share", false)
		}
		return a.flatButton(g, btn, gReaderShare, "Share", false)
	}
	return a.iconBtnFeedback(g, btn, gReaderShare, false, "Share as PDF", false)
}
