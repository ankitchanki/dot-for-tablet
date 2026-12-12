// Package update checks for Android tablet releases of this fork.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Version is this build's version. Release builds set it with
// -ldflags "-X dot/internal/update.Version=0.7.0" (see android_tab/build.sh).
var Version = devVersion

// devVersion is the version of a build that didn't set one (go run, tests).
const devVersion = "0.6.0"

// Released reports whether this is a release build, with its version set.
func Released() bool { return Version != devVersion }

// latestURL is GitHub's "latest release" for dot!.
const latestURL = releasesURL + "/latest"

// releasesURL lists dot!'s releases.
const releasesURL = "https://api.github.com/repos/ankitchanki/dot-for-tablet/releases"

// Release is a published version.
type Release struct {
	Version string  // "0.7.0"
	URL     string  // its page, with the downloads
	Assets  []Asset // the files to download
}

// Asset is one downloadable file of a release.
type Asset struct {
	Name   string // "dot-android-tab.apk"
	URL    string // where to download it
	Digest string // "sha256:…", when GitHub gives one
	Size   int64
}

// Latest asks GitHub for the newest release.
func Latest(ctx context.Context) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "dot-app")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub said %s", resp.Status)
	}
	var r struct {
		Tag    string `json:"tag_name"`
		URL    string `json:"html_url"`
		Pre    bool   `json:"prerelease"`
		Draf   bool   `json:"draft"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return Release{}, err
	}
	if r.Pre || r.Draf || r.Tag == "" {
		return Release{}, fmt.Errorf("no release")
	}
	rel := Release{Version: strings.TrimPrefix(r.Tag, "v"), URL: r.URL}
	for _, a := range r.Assets {
		rel.Assets = append(rel.Assets, Asset{Name: a.Name, URL: a.URL, Digest: a.Digest, Size: a.Size})
	}
	return rel, nil
}

// Newer reports whether version a is newer than b ("0.10.0" > "0.9.2").
// Parts that aren't numbers count as 0.
func Newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := range max(len(pa), len(pb)) {
		x, y := at(pa, i), at(pb, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func parts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 { // "0.7.0-beta"
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		out = append(out, n)
	}
	return out
}

func at(p []int, i int) int {
	if i < len(p) {
		return p[i]
	}
	return 0
}
