//go:build !tabletdebug || (!android && !tabletpreview)

package pdf

func profilePDF(string) func(error) { return nil }
