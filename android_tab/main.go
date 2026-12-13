//go:build android

// Command android_tab starts dot for tablet in Android app-private storage.
package main

import (
	"log"
	"os"
	"path/filepath"

	"gioui.org/app"

	"dot/internal/pdf"
	"dot/internal/ui"
	"dot/internal/update"
)

func main() {
	useAppStorage()
	pdf.Compile = true   // Enable PDFium's compiled engine.
	update.ApplyStaged() // an installed update's APK goes
	go func() {
		w := new(app.Window)
		w.Option(app.Title("dot for tablet"))
		if err := ui.Run(w, "", ui.Options{}); err != nil {
			log.Print(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

// useAppStorage points the folders dot! reads from (the config folder,
// ~/Documents for notebooks, the Trash, temporary files) into the app's
// private storage: Android gives an app no home folder of its own.
func useAppStorage() {
	dir, err := app.DataDir()
	if err != nil {
		log.Fatal(err)
	}
	for env, sub := range map[string]string{
		"HOME":            "home",
		"XDG_CONFIG_HOME": "config",
		"XDG_DATA_HOME":   "data",
		"XDG_CACHE_HOME":  "cache",
		"TMPDIR":          "tmp",
	} {
		p := filepath.Join(dir, sub)
		os.MkdirAll(p, 0o700)
		os.Setenv(env, p)
	}
	os.MkdirAll(filepath.Join(dir, "home", "Documents"), 0o700)
}
