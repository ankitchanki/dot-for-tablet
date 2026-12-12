//go:build !tabletdebug || (!android && !tabletpreview)

// Package diagnostics is a no-op outside of temporary tablet debug builds.
package diagnostics

import "time"

func Active() bool                              { return false }
func SetDevice(string, string, string, float32) {}
func Event(string, time.Time, bool)             {}
