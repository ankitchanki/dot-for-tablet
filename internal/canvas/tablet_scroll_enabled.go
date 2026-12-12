//go:build (android && dottablet) || tabletpreview

package canvas

// The phone also has touchUI, but its separate window loop does not run
// the tablet idle-trim watcher. Opt in only from the tablet build.
const tabletScroll = true
