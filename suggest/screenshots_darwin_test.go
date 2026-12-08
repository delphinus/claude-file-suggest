package suggest

import (
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
)

func writePrefs(t *testing.T, home string, prefs map[string]string) {
	t.Helper()
	b, err := plist.Marshal(prefs, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(home, screenshotPrefs)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScreenshotDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Without settings: ~/Desktop, the images with a date.
	d, ok := ScreenshotDir("ss")
	if !ok || d.Path != filepath.Join(home, "Desktop") || d.Mention != "~/Desktop/" {
		t.Fatalf("no settings: %+v, %v", d, ok)
	}
	for name, want := range map[string]bool{
		"Screenshot 2026-01-02 at 3.04.05.png": true,
		"スクリーンショット 2026-01-02 3.04.05.png":     true,
		"Screen Recording 2026-01-02.mov":      false,
		"notes.md":                             false,
	} {
		if got := d.Regexp.MatchString(name); got != want {
			t.Errorf("no settings: match %q = %v; want %v", name, got, want)
		}
	}

	// With location and name.
	writePrefs(t, home, map[string]string{"location": "~/Pictures/Shots", "name": "Shot"})
	d, ok = ScreenshotDir("ss")
	if !ok || d.Path != filepath.Join(home, "Pictures", "Shots") || d.Mention != "~/Pictures/Shots/" {
		t.Fatalf("settings: %+v, %v", d, ok)
	}
	if !d.Regexp.MatchString("Shot 1.png") || d.Regexp.MatchString("Screenshot 2026-01-02.png") {
		t.Errorf("settings: regexp %v", d.Regexp)
	}
}
