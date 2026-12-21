package main

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"testing"
)

// matches returns what the pattern's group matches in the file.
func matches(t *testing.T, file, pattern string) []string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, m := range regexp.MustCompile(pattern).FindAllSubmatch(b, -1) {
		found = append(found, string(m[1]))
	}
	return found
}

func TestPackagesHaveTheSameVersionAsTheApp(t *testing.T) {
	for _, tc := range []struct {
		file, pattern, want string
		count               int
	}{
		{"builds/macos/Fingertip.app/Contents/Info.plist", `<key>CFBundle(?:ShortVersionString|Version)</key>\s*<string>([^<]*)`, Version, 2},
		{"builds/windows/manifest.xml", `<assemblyIdentity version="([^"]*)"`, Version + ".0", 1},
	} {
		got := matches(t, tc.file, tc.pattern)
		if len(got) != tc.count {
			t.Errorf("%s: found %d versions, want %d", tc.file, len(got), tc.count)
		}
		for _, v := range got {
			if v != tc.want {
				t.Errorf("%s has version %s, want %s", tc.file, v, tc.want)
			}
		}
	}
}

func TestMacAppStatesTheVersionItIsBuiltFor(t *testing.T) {
	built := matches(t, "builds/macos/build.sh", `MACOSX_DEPLOYMENT_TARGET=([\d.]+)`)
	stated := matches(t, "builds/macos/Fingertip.app/Contents/Info.plist", `<key>LSMinimumSystemVersion</key>\s*<string>([^<]*)`)
	if len(built) != 1 || len(stated) != 1 || built[0] != stated[0] {
		t.Errorf("built for macOS %v, Info.plist says %v", built, stated)
	}
}

func TestPackagesUseTheSameHnsd(t *testing.T) {
	mac := matches(t, "builds/macos/build.sh", `hnsd_commit=([0-9a-f]{40})`)
	windows := matches(t, "builds/windows/build.sh", `hnsd_commit=([0-9a-f]{40})`)
	linux := matches(t, ".github/workflows/build-linux.yml", `ref: ([0-9a-f]{40})`)
	if len(mac) != 1 || len(windows) != 1 || len(linux) != 1 || mac[0] != windows[0] || mac[0] != linux[0] {
		t.Errorf("hnsd commits: macOS %v, Windows %v, Linux %v", mac, windows, linux)
	}
}

func TestMacAndWindowsUseTheSameLibraries(t *testing.T) {
	const pattern = `(?m)^((?:openssl|unbound)_(?:version|sha256)=\S+)`
	mac := matches(t, "builds/macos/build.sh", pattern)
	windows := matches(t, "builds/windows/build.sh", pattern)
	if len(mac) != 4 || !slices.Equal(mac, windows) {
		t.Errorf("macOS %v, Windows %v", mac, windows)
	}
}

type fakeLoginItem struct {
	enabled   bool
	enableErr error
}

func (f *fakeLoginItem) IsEnabled() bool { return f.enabled }
func (f *fakeLoginItem) Disable() error  { f.enabled = false; return nil }
func (f *fakeLoginItem) Enable() error {
	if f.enableErr == nil {
		f.enabled = true
	}
	return f.enableErr
}

func TestMoveLoginItem(t *testing.T) {
	failed := errors.New("failed")
	for name, tc := range map[string]struct {
		old, current         fakeLoginItem
		wantOld, wantCurrent bool
		wantErr              error
	}{
		"enabled before":         {old: fakeLoginItem{enabled: true}, wantCurrent: true},
		"never enabled":          {},
		"already moved":          {current: fakeLoginItem{enabled: true}, wantCurrent: true},
		"new one can't be added": {old: fakeLoginItem{enabled: true}, current: fakeLoginItem{enableErr: failed}, wantOld: true, wantErr: failed},
	} {
		t.Run(name, func(t *testing.T) {
			err := moveLoginItem(&tc.old, &tc.current)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.old.enabled != tc.wantOld || tc.current.enabled != tc.wantCurrent {
				t.Errorf("old enabled = %v, new enabled = %v, want %v and %v", tc.old.enabled, tc.current.enabled, tc.wantOld, tc.wantCurrent)
			}
		})
	}
}
