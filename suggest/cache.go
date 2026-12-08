package suggest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The cache of the list of the files of a project (what fuzzy gives fzf).
//
// Reading the whole project with fd on every keystroke is slow in a large
// repository. The default completion of Claude Code keeps the list in memory
// and rebuilds it when the git index changes or every few seconds. The
// command runs as a new process each time, so the list is kept on disk per
// directory instead.
//
// A cached list is used as it is. When it is old (the git index is newer, or
// cacheMaxAge has passed), it is rebuilt in the background
// (RefreshInBackground), and the next keystroke gets the new list. fd runs in
// the foreground only when there is no cache.
//
// The registered directories (@dl/, and the head of a bare @) are not
// cached: they are read every time, so a file put there just now shows up.

const (
	// cacheMaxAge: an older cache is rebuilt even if the git index has not
	// changed (for files git does not track, and directories without git).
	cacheMaxAge = 10 * time.Second
	// lockMaxAge: an older lock is from a rebuild that died.
	lockMaxAge = time.Minute
)

// RefreshInBackground rebuilds the cache in the background. It is a
// goroutine by default, for a long-running process. The command, which exits
// right after answering, replaces it with one that starts itself detached
// (main.go).
var RefreshInBackground = func(cwd string) {
	go func() { _ = Refresh(context.Background(), cwd) }()
}

// projectList returns the files and directories under cwd, one per line.
func projectList(ctx context.Context, cwd string) []byte {
	p := cachePath(cwd)
	if st, err := os.Stat(p); err == nil {
		if data, err := os.ReadFile(p); err == nil {
			if stale(cwd, st.ModTime()) {
				RefreshInBackground(cwd)
			}
			return data
		}
	}
	data := scan(ctx, cwd)
	if len(data) > 0 {
		_ = write(p, data)
	}
	return data
}

// Refresh rebuilds the cache, unless another process is rebuilding it.
func Refresh(ctx context.Context, cwd string) error {
	p := cachePath(cwd)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	lock := p + ".lock"
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		st, serr := os.Stat(lock)
		if serr != nil || time.Since(st.ModTime()) < lockMaxAge {
			return nil
		}
		_ = os.Remove(lock)
		if f, err = os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err != nil {
			return nil
		}
	}
	f.Close()
	defer os.Remove(lock)
	data := scan(ctx, cwd)
	if len(data) == 0 {
		return nil
	}
	return write(p, data)
}

// scan lists with fd, or git ls-files without fd. Like the default
// completion of Claude Code, it respects .gitignore.
func scan(ctx context.Context, cwd string) []byte {
	ctx, cancel := context.WithTimeout(ctx, fuzzyTimeout)
	defer cancel()
	var list []byte
	if fd, err := exec.LookPath("fd"); err == nil {
		list, _ = run(ctx, cwd, nil, fd, "--hidden", "--exclude", ".git", "--type", "f", "--type", "d",
			"--strip-cwd-prefix", "--max-results", "50000")
	} else {
		list, _ = run(ctx, cwd, nil, "git", "ls-files", "--cached", "--others", "--exclude-standard")
	}
	return list
}

// stale tells whether the cache made at at is old.
func stale(cwd string, at time.Time) bool {
	if time.Since(at) > cacheMaxAge {
		return true
	}
	if idx := gitIndex(cwd); idx != "" {
		if st, err := os.Stat(idx); err == nil && st.ModTime().After(at) {
			return true
		}
	}
	return false
}

// gitIndex returns the path of the index of the git repository containing
// cwd, or "" outside a repository. It runs on every keystroke, so it walks up
// looking for .git instead of starting git. In a worktree, .git is a file
// whose gitdir: line points to the real place.
func gitIndex(cwd string) string {
	for dir := cwd; ; dir = filepath.Dir(dir) {
		dotgit := filepath.Join(dir, ".git")
		st, err := os.Stat(dotgit)
		if err == nil {
			if st.IsDir() {
				return filepath.Join(dotgit, "index")
			}
			b, err := os.ReadFile(dotgit)
			if err != nil {
				return ""
			}
			gitdir, ok := strings.CutPrefix(string(bytes.TrimSpace(b)), "gitdir: ")
			if !ok {
				return ""
			}
			if !filepath.IsAbs(gitdir) {
				gitdir = filepath.Join(dir, gitdir)
			}
			return filepath.Join(gitdir, "index")
		}
		if parent := filepath.Dir(dir); parent == dir {
			return ""
		}
	}
}

func cachePath(cwd string) string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	sum := sha256.Sum256([]byte(cwd))
	return filepath.Join(base, "claude-file-suggest", hex.EncodeToString(sum[:8])+".txt")
}

// write writes a temporary file and renames it, so that a reader never sees
// a half-written cache.
func write(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return err
	}
	return os.Rename(f.Name(), p)
}
