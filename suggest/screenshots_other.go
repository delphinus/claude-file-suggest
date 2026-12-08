//go:build !darwin

package suggest

// ScreenshotDir reports no directory on the systems other than macOS.
func ScreenshotDir(string) (Dir, bool) { return Dir{}, false }
