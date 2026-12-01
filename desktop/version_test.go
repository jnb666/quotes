package main

import (
	"os"
	"regexp"
	"testing"
)

// TestInfoPlistVersion checks that the macOS Info.plist, which Wake copies
// into the app bundle as is, has the same version as version.go.
func TestInfoPlistVersion(t *testing.T) {
	data, err := os.ReadFile("assets/darwin/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`).FindSubmatch(data)
	if m == nil {
		t.Fatal("no CFBundleShortVersionString in assets/darwin/Info.plist")
	}
	if got := string(m[1]); got != version {
		t.Errorf("assets/darwin/Info.plist has version %q, version.go has %q", got, version)
	}
}
