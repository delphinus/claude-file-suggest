package suggest

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func mentions(es []Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Mention)
	}
	return out
}

func TestMatching(t *testing.T) {
	es := []Entry{{Mention: "~/Downloads/new-pdf-notes.txt"}, {Mention: "~/Downloads/report.pdf"}, {Mention: "~/Downloads/p_d_f.png"}, {Mention: "~/Downloads/other"}}
	got := mentions(matching(es, "PDF"))
	want := []string{"~/Downloads/new-pdf-notes.txt", "~/Downloads/report.pdf", "~/Downloads/p_d_f.png"}
	if !slices.Equal(got, want) {
		t.Errorf("matching = %v; want %v", got, want)
	}
}

func TestParseDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct {
		spec string
		want Dir
	}{
		{"dl=~/Downloads", Dir{Name: "dl", Path: home + "/Downloads", Mention: "~/Downloads/"}},
		{"ss=~/Desktop/Screenshot*", Dir{Name: "ss", Path: home + "/Desktop", Mention: "~/Desktop/", Pattern: "Screenshot*"}},
		{"tmp=/var/tmp/", Dir{Name: "tmp", Path: "/var/tmp", Mention: "/var/tmp/"}},
		{"h=~", Dir{Name: "h", Path: home, Mention: "~/"}},
	} {
		got, err := ParseDir(tc.spec)
		if err != nil || got != tc.want {
			t.Errorf("ParseDir(%q) = %+v, %v; want %+v", tc.spec, got, err, tc.want)
		}
	}
	for _, bad := range []string{"dl", "=~/x", "d l=~/x", "dl=relative/path", "dl=~/[x"} {
		if _, err := ParseDir(bad); err == nil {
			t.Errorf("ParseDir(%q) succeeded; want an error", bad)
		}
	}
}

func touch(t *testing.T, dir string, names ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond) // make the ctimes differ
	}
}

// The registered directories are listed by ctime, newest first, and narrowed
// by the word after @name/. A wildcard narrows the names. A bare @ lists all
// of them, newest first. Nothing is searched fuzzily in the home directory.
func TestSuggest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dl := filepath.Join(home, "Downloads")
	desk := filepath.Join(home, "Desktop")
	touch(t, dl, "old.pdf")
	touch(t, desk, "Screenshot 1.png", "memo.md")
	touch(t, dl, "mid.txt", "new.pdf")
	if err := os.Mkdir(filepath.Join(dl, "unzipped"), 0o755); err != nil {
		t.Fatal(err)
	}
	var dirs []Dir
	for _, spec := range []string{"dl=~/Downloads", "ss=~/Desktop/Screenshot*"} {
		d, err := ParseDir(spec)
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, d)
	}
	ctx := context.Background()
	for _, tc := range []struct {
		q    string
		want []string
	}{
		{"dl/", []string{"~/Downloads/unzipped/", "~/Downloads/new.pdf", "~/Downloads/mid.txt", "~/Downloads/old.pdf"}},
		{"DL", []string{"~/Downloads/unzipped/", "~/Downloads/new.pdf", "~/Downloads/mid.txt", "~/Downloads/old.pdf"}},
		{"dl/pdf", []string{"~/Downloads/new.pdf", "~/Downloads/old.pdf"}},
		{"ss/", []string{"~/Desktop/Screenshot 1.png"}},
		{"", []string{"~/Downloads/unzipped/", "~/Downloads/new.pdf", "~/Downloads/mid.txt", "~/Desktop/Screenshot 1.png", "~/Downloads/old.pdf", "Desktop/", "Downloads/"}},
		{"new", nil},
	} {
		if got := mentions(Suggest(ctx, tc.q, home, dirs)); !slices.Equal(got, tc.want) {
			t.Errorf("Suggest(%q) = %v; want %v", tc.q, got, tc.want)
		}
	}
}
