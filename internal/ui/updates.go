package ui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"gioui.org/op"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"dot/internal/settings"
	"dot/internal/update"
)

// Automatic and manual checks use only this fork's Android releases.
var updates = struct {
	sync.Mutex
	started  time.Time // when the app started
	checked  time.Time // last check
	checking bool
	latest   update.Release
	newer    bool
	told     string // the version announced on this device

	getting  bool    // downloading the new version
	got      string  // the version downloaded, waiting for Android install confirmation
	progress float32 // how far the download is, 0 to 1
	shown    float32 // how far the button's bar shows: it eases after progress
}{started: time.Now()}

// Only the Android build has a package installer.
var canInstall = sync.OnceValue(update.CanInstall)

const (
	updateFirst = 5 * time.Second
	updateEvery = 24 * time.Hour
)

// maybeCheckUpdate starts a check when one is due (in the background).
func (a *App) maybeCheckUpdate(gtx C) {
	if a.cfg.NoUpdateCheck {
		return
	}
	updates.Lock()
	due := !updates.checking && gtx.Now.Sub(updates.started) > updateFirst &&
		(updates.checked.IsZero() || gtx.Now.Sub(updates.checked) > updateEvery)
	if due {
		updates.checking = true
	}
	// A pending check already wakes the window when it finishes. Re-arming
	// its expired startup timer would request a frame on every vsync.
	waiting := updates.checked.IsZero() && !updates.checking
	first := updates.started.Add(updateFirst + time.Second)
	updates.Unlock()
	if due {
		a.checkUpdate(false)
	} else if waiting {
		gtx.Execute(op.InvalidateCmd{At: first})
	}
	// Announce a newer version once.
	updates.Lock()
	tell := updates.newer && updates.told != updates.latest.Version
	if tell && (a.home || !a.focus) && !gtx.Now.Before(a.toastUntil) {
		updates.told = updates.latest.Version
		v := updates.latest.Version
		updates.Unlock()
		where := "Home"
		if touchUI {
			where = "Settings → About"
		}
		a.notify("dot! " + v + " is available in " + where)
		return
	}
	updates.Unlock()
}

// checkUpdate asks GitHub; manual checks say what they found.
func (a *App) checkUpdate(manual bool) {
	a.async(func() func() {
		rel, err := update.Latest(context.Background())
		updates.Lock()
		updates.checking, updates.checked = false, time.Now()
		if err == nil {
			updates.latest, updates.newer = rel, update.Newer(rel.Version, update.Version)
			// Android: an update downloaded before but not installed yet.
			if v, ok := update.Staged(); ok && v == rel.Version {
				updates.got = v
			}
		}
		newer, v := updates.newer, updates.latest.Version
		updates.Unlock()
		return func() {
			if !manual {
				return
			}
			switch {
			case err != nil:
				a.notify("Couldn't check for updates (offline?)")
			case newer:
				a.notify("dot! " + v + " is out · use Update on Home to get it")
			default:
				a.notify("dot! " + update.Version + " is the latest version")
			}
		}
	})
}

// newerRelease is the release to update to, if there is one.
func newerRelease() (update.Release, bool) {
	updates.Lock()
	defer updates.Unlock()
	return updates.latest, updates.newer
}

// toggleUpdateChecks turns automatic checks on or off, and keeps it.
func (a *App) toggleUpdateChecks() {
	a.cfg.NoUpdateCheck = !a.cfg.NoUpdateCheck
	settings.Save(a.collectSettings())
	if a.cfg.NoUpdateCheck {
		a.notify("Automatic update checks off")
	} else {
		a.notify("Automatic update checks on")
	}
}

// Let Android confirm the update; a cancelled install can be retried.
func (a *App) getUpdate(rel update.Release) {
	updates.Lock()
	getting, got := updates.getting, updates.got
	updates.Unlock()
	switch {
	case getting:
		return
	case got == rel.Version: // Android: its install screen again
		if err := update.Install(); err != nil {
			a.notify("Couldn't open the installer: " + err.Error())
		}
		return
	case !canInstall():
		openExternal(rel.URL)
		return
	}
	updates.Lock()
	updates.getting, updates.progress, updates.shown = true, 0, 0
	updates.Unlock()
	a.notify("Downloading dot! " + rel.Version + "…")
	a.async(func() func() {
		var last time.Time
		err := update.Download(context.Background(), rel, func(done, total int64) {
			if total <= 0 || time.Since(last) < 100*time.Millisecond {
				return
			}
			last = time.Now()
			updates.Lock()
			updates.progress = float32(done) / float32(total)
			updates.Unlock()
			a.redraw()
		})
		updates.Lock()
		updates.getting = false
		if err == nil {
			updates.got = rel.Version
		}
		updates.Unlock()
		return func() {
			if err != nil {
				a.notify("Couldn't download the update (" + err.Error() + ") · opening its page instead")
				openExternal(rel.URL)
				return
			}
			msg := "Dot for Tablet " + rel.Version + " is downloaded · confirm the install to update"
			a.notify(msg)
		}
	})
}

// updateLabel describes download and install progress.
func updateLabel(rel update.Release, idle string) string {
	updates.Lock()
	defer updates.Unlock()
	switch {
	case updates.getting:
		return fmt.Sprintf("Downloading… %d%%", int(updates.progress*100))
	case updates.got == rel.Version:
		return "Install update"
	}
	return idle
}

// updateSize is " (15.2 MB)", the download's size, for the button before
// it's clicked; empty where the button only opens the release page.
func updateSize(rel update.Release) string {
	n := update.DownloadSize(rel)
	if n <= 0 || !canInstall() {
		return ""
	}
	return fmt.Sprintf(" (%.1f MB)", float64(n)/1e6)
}

// updateProgress is how far the Update button's bar is filled, and whether
// it is a bar at all (only while downloading). The bar eases towards the
// download's progress, so it slides rather than jumps.
func updateProgress(gtx C) (float32, bool) {
	updates.Lock()
	defer updates.Unlock()
	if !updates.getting {
		return 0, false
	}
	if d := updates.progress - updates.shown; d < 0.002 {
		updates.shown = updates.progress
	} else {
		updates.shown += d * 0.2
		gtx.Execute(op.InvalidateCmd{}) // the next frame moves it on
	}
	return updates.shown, true
}

// updateGlyph is the Update button's icon: a download arrow, then a round
// arrow once Android can install the download.
func updateGlyph(rel update.Release) glyph {
	updates.Lock()
	ready := !updates.getting && updates.got == rel.Version
	updates.Unlock()
	if ready {
		return iconGlyph(icons.NavigationRefresh)
	}
	return gExport
}

// updateTip explains the Update button.
func updateTip(rel update.Release) string {
	updates.Lock()
	defer updates.Unlock()
	switch {
	case updates.getting:
		return "Downloading dot! " + rel.Version
	case updates.got == rel.Version:
		return "dot! " + rel.Version + " is downloaded · tap to open the installer"
	case canInstall():
		return "Download dot! " + rel.Version + " and install it"
	}
	return "Open the dot! " + rel.Version + " download page"
}
