// SPDX-License-Identifier: Unlicense OR MIT

package main

import (
	"flag"
	"testing"
)

func TestOnlyPackagesAndroid(t *testing.T) {
	saved, original := flag.CommandLine, *target
	defer func() { flag.CommandLine, *target = saved, original }()
	flag.CommandLine = flag.NewFlagSet("target", flag.ContinueOnError)
	if err := flag.CommandLine.Parse([]string{"./android_tab"}); err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []string{"android", "windows", "macos", "linux", "ios", "tvos", "js", ""} {
		*target = candidate
		if got := flagValidate() == nil; got != (candidate == "android") {
			t.Fatalf("target=%q accepted=%t", candidate, got)
		}
	}
}
