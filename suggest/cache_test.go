package suggest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGitIndex(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := gitIndex(sub), filepath.Join(repo, ".git", "index"); got != want {
		t.Errorf("gitIndex(sub) = %q; want %q", got, want)
	}
	// .git is a file in a worktree
	wt := filepath.Join(root, "wt")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	gitdir := filepath.Join(repo, ".git", "worktrees", "wt")
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := gitIndex(wt), filepath.Join(gitdir, "index"); got != want {
		t.Errorf("gitIndex(wt) = %q; want %q", got, want)
	}
	if got := gitIndex(filepath.Join(root, "none")); got != "" {
		t.Errorf("gitIndex(outside) = %q; want empty", got)
	}
}

// A cached list is returned, and rebuilt in the background when the git index
// is newer.
func TestProjectListUsesCache(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	var refreshed []string
	orig := RefreshInBackground
	RefreshInBackground = func(cwd string) { refreshed = append(refreshed, cwd) }
	defer func() { RefreshInBackground = orig }()

	if err := write(cachePath(repo), []byte("cached.txt\n")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if got := string(projectList(ctx, repo)); got != "cached.txt\n" || len(refreshed) != 0 {
		t.Fatalf("fresh cache: list %q, refreshed %v", got, refreshed)
	}
	// the index gets newer than the cache
	idx := filepath.Join(repo, ".git", "index")
	if err := os.WriteFile(idx, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Second)
	if err := os.Chtimes(idx, future, future); err != nil {
		t.Fatal(err)
	}
	if got := string(projectList(ctx, repo)); got != "cached.txt\n" || len(refreshed) != 1 {
		t.Fatalf("stale cache: list %q, refreshed %v", got, refreshed)
	}
}
