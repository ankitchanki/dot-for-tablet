//go:build (!android || !dottablet) && !tabletpreview

package ui

func (*App) readerShareButton(C, bool, ...bool) D { return D{} }
