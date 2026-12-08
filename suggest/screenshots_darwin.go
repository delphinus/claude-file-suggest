package suggest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
	"howett.net/plist"
)

// screenshotPrefs is where macOS keeps the settings of screenshots
// (defaults read com.apple.screencapture). It is read directly, since
// starting defaults on every keystroke is slow.
const screenshotPrefs = "Library/Preferences/com.apple.screencapture.plist"

// datedImage matches the default names of screenshots in any language
// ("Screenshot 2026-01-02 at 3.04.05.png"): an image with a date. It leaves
// out screen recordings (.mov), which Claude cannot read.
var datedImage = regexp.MustCompile(`(?i)\d{4}-\d{2}-\d{2}.*\.(png|jpe?g|heic|tiff?|gif|pdf)$`)

// ScreenshotDir is the directory where macOS saves screenshots, named name.
// The place is the location setting (~/Desktop if not set). If the name
// setting is set, it lists the files starting with it; otherwise the images
// with a date in their names, since the default name depends on the language
// of the system.
func ScreenshotDir(name string) (Dir, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Dir{}, false
	}
	var prefs struct {
		Location string `plist:"location"`
		Name     string `plist:"name"`
	}
	if b, err := os.ReadFile(filepath.Join(home, screenshotPrefs)); err == nil {
		_, _ = plist.Unmarshal(b, &prefs)
	}
	dir := filepath.Join(home, "Desktop")
	if l := prefs.Location; l != "" {
		if l == "~" || strings.HasPrefix(l, "~/") {
			l = filepath.Join(home, l[1:])
		}
		if filepath.IsAbs(l) {
			dir = filepath.Clean(l)
		}
	}
	d := Dir{Name: name, Path: dir, Mention: mention(dir, home), Regexp: datedImage}
	if prefs.Name != "" {
		d.Regexp = regexp.MustCompile("^" + regexp.QuoteMeta(norm.NFC.String(prefs.Name)))
	}
	return d, true
}
