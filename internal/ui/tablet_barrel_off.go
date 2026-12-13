//go:build (!android || !dottablet) && !tabletpreview

package ui

type tabletBarrelUI struct{}

func (*App) pollTabletBarrel(C)                                {}
func (*App) tabletBarrelSettingsClicks(C)                      {}
func (*App) tabletBarrelSettingsRows(rows []setting) []setting { return rows }
