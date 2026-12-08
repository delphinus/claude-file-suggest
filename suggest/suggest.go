// Package suggest decides the candidates of the @ completion of Claude Code
// (its fileSuggestion setting).
//
// Directories to list newest first are registered with names (Dir; --dir of
// the command). With a directory named dl:
//
//	@            the files put in the registered directories most recently,
//	             then the current directory
//	@dl/<word>   the directory dl, newest first, narrowed by <word> if given
//	@<other>     the files of the project matched fuzzily with fzf (instead of
//	             the default completion, which Claude Code no longer uses once
//	             fileSuggestion is set)
//
// Claude Code completes an input starting with ~/ or / (@~/Downloads/) by
// itself in the order of names, without calling fileSuggestion. Names like
// @dl/ are there to list a directory newest first.
package suggest

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

const (
	// Limit is the number of candidates Claude Code shows.
	Limit = 15
	// recentAge and recentMax: the files of the registered directories put
	// first for a bare @.
	recentAge = 24 * time.Hour
	recentMax = 5
	// fuzzyTimeout bounds fd and fzf.
	fuzzyTimeout = 3 * time.Second
)

// DefaultDirs are used when no directory is registered.
var DefaultDirs = []string{"dl=~/Downloads"}

// Dir is a directory listed newest first.
type Dir struct {
	// Name is typed after @ (@<Name>/).
	Name string
	// Path is the absolute path. Mention is the path put before each
	// candidate (starting with ~/ under the home directory, ending with /).
	Path, Mention string
	// Pattern, if set, lists only the names that match it (filepath.Match).
	Pattern string
	// Regexp, if set, lists only the names that match it.
	Regexp *regexp.Regexp
}

// Entry is a candidate.
type Entry struct {
	// Mention is the path put after @ (~/Downloads/a.pdf, src/main.go).
	// A directory ends with /.
	Mention string
	// Full is the absolute path, and Time when the file was put there
	// (ctime). Full is empty when the file could not be stat'ed.
	Full string
	Time time.Time
	Dir  bool
}

var dirName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// ParseDir reads NAME=PATH. A wildcard (* ? [) in the last element of PATH
// narrows the names (ss=~/Desktop/Screenshot* lists the files of ~/Desktop
// whose names start with Screenshot).
func ParseDir(spec string) (Dir, error) {
	name, path, ok := strings.Cut(spec, "=")
	if !ok || !dirName.MatchString(name) || path == "" {
		return Dir{}, fmt.Errorf("want NAME=PATH (NAME of letters, digits, _ and -): %q", spec)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Dir{}, err
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[1:])
	}
	if !filepath.IsAbs(path) {
		return Dir{}, fmt.Errorf("PATH must be absolute or start with ~/: %q", spec)
	}
	d := Dir{Name: name, Path: filepath.Clean(path)}
	if base := filepath.Base(d.Path); strings.ContainsAny(base, "*?[") {
		if _, err := filepath.Match(base, ""); err != nil {
			return Dir{}, fmt.Errorf("bad wildcard: %q", spec)
		}
		d.Pattern = norm.NFC.String(base)
		d.Path = filepath.Dir(d.Path)
	}
	d.Mention = mention(d.Path, home)
	return d, nil
}

// mention is the path put before the candidates in dir: ~/ under home.
func mention(dir, home string) string {
	if rel, err := filepath.Rel(home, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		if rel == "." {
			return "~/"
		}
		return "~/" + rel + "/"
	}
	return dir + "/"
}

// Suggest returns the candidates for query (typed after @) in cwd.
func Suggest(ctx context.Context, query, cwd string, dirs []Dir) []Entry {
	home, _ := os.UserHomeDir()
	lower := strings.ToLower(query)
	var out []Entry
	if name, word, ok := dirQuery(lower, query, dirs); ok {
		var es []Entry
		for _, d := range dirs {
			if d.Name == name {
				es = append(es, listByTime(d)...)
			}
		}
		out = matching(byTime(es), word)
		return head(out, Limit)
	}
	switch {
	case query == "":
		var es []Entry
		for _, d := range dirs {
			es = append(es, listByTime(d)...)
		}
		now := time.Now()
		for _, e := range head(byTime(es), recentMax) {
			if now.Sub(e.Time) <= recentAge {
				out = append(out, e)
			}
		}
		out = append(out, listByName(cwd)...)
	case cwd == home:
		// fd would read the whole home directory.
	default:
		out = fuzzy(ctx, query, cwd)
	}
	return head(out, Limit)
}

// dirQuery tells whether query names a registered directory (dl, dl/<word>),
// and returns the name and the word. Names are matched ignoring case.
func dirQuery(lower, query string, dirs []Dir) (string, string, bool) {
	for _, d := range dirs {
		n := strings.ToLower(d.Name)
		if lower == n {
			return d.Name, "", true
		}
		if strings.HasPrefix(lower, n+"/") {
			return d.Name, query[len(n)+1:], true
		}
	}
	return "", "", false
}

func head(es []Entry, n int) []Entry {
	if len(es) > n {
		return es[:n]
	}
	return es
}

// byTime sorts by when the files were put, newest first.
func byTime(es []Entry) []Entry {
	slices.SortStableFunc(es, func(a, b Entry) int { return b.Time.Compare(a.Time) })
	return es
}

// listByTime lists d, newest first.
//
// It sorts by ctime: mtime is old for a file extracted from an archive or
// keeping the time of a server, while ctime changes when the file is put in
// the directory.
func listByTime(d Dir) []Entry {
	ents, err := os.ReadDir(d.Path)
	if err != nil {
		return nil
	}
	out := make([]Entry, 0, len(ents))
	for _, de := range ents {
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if d.Pattern != "" {
			if ok, _ := filepath.Match(d.Pattern, norm.NFC.String(name)); !ok {
				continue
			}
		}
		if d.Regexp != nil && !d.Regexp.MatchString(norm.NFC.String(name)) {
			continue
		}
		info, err := de.Info() // does not follow symbolic links (lstat)
		if err != nil {
			continue
		}
		e := Entry{Mention: d.Mention + name, Full: filepath.Join(d.Path, name), Time: ctime(info), Dir: de.IsDir()}
		if e.Dir {
			e.Mention += "/"
		}
		out = append(out, e)
	}
	return byTime(out)
}

// listByName lists dir in the order of names (what Claude Code shows for a
// bare @).
func listByName(dir string) []Entry {
	ents, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return nil
	}
	var out []Entry
	for _, d := range ents {
		if strings.HasPrefix(d.Name(), ".") {
			continue
		}
		out = append(out, stat(filepath.Join(dir, d.Name()), d.Name()))
	}
	return out
}

// matching narrows es by word, keeping the order (newest first): the names
// containing word come first, then those containing its characters in order
// (a loose match like fzf's). Case is ignored.
func matching(es []Entry, word string) []Entry {
	if word == "" {
		return es
	}
	w := strings.ToLower(word)
	var exact, loose []Entry
	for _, e := range es {
		name := strings.ToLower(filepath.Base(strings.TrimSuffix(e.Mention, "/")))
		switch {
		case strings.Contains(name, w):
			exact = append(exact, e)
		case subsequence(w, name):
			loose = append(loose, e)
		}
	}
	return append(exact, loose...)
}

func subsequence(needle, haystack string) bool {
	rest := haystack
	for _, r := range needle {
		i := strings.IndexRune(rest, r)
		if i < 0 {
			return false
		}
		rest = rest[i+len(string(r)):]
	}
	return true
}

// fuzzy matches the files and directories of the project fuzzily with fzf.
// The list comes from the cache (cache.go).
func fuzzy(ctx context.Context, query, cwd string) []Entry {
	list := projectList(ctx, cwd)
	ctx, cancel := context.WithTimeout(ctx, fuzzyTimeout)
	defer cancel()
	if len(list) == 0 {
		return nil
	}
	var lines []string
	if fzf, err := exec.LookPath("fzf"); err == nil {
		out, _ := run(ctx, cwd, list, fzf, "--filter", query, "--scheme", "path")
		lines = strings.Split(string(out), "\n")
	} else {
		q := strings.ToLower(query)
		for l := range strings.SplitSeq(string(list), "\n") {
			if strings.Contains(strings.ToLower(l), q) {
				lines = append(lines, l)
			}
		}
	}
	var out []Entry
	for _, l := range lines {
		if l == "" {
			continue
		}
		e := stat(filepath.Join(cwd, l), l)
		if e.Full == "" {
			// Removed after the cache was made.
			continue
		}
		out = append(out, e)
		if len(out) == Limit {
			break
		}
	}
	return out
}

func run(ctx context.Context, dir string, stdin []byte, name string, args ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = dir
	if stdin != nil {
		c.Stdin = bytes.NewReader(stdin)
	}
	return c.Output()
}

// stat makes the Entry of full. fd does not end a directory with /, so it is
// added here.
func stat(full, mention string) Entry {
	mention = strings.TrimSuffix(mention, "/")
	e := Entry{Mention: mention}
	info, err := os.Stat(full)
	if err != nil {
		return e
	}
	e.Full, e.Time, e.Dir = full, ctime(info), info.IsDir()
	if e.Dir {
		e.Mention += "/"
	}
	return e
}

// EntryOf makes the Entry of a line printed by a fileSuggestion command
// (~/a.pdf, src/main.go). A relative path is taken from cwd.
func EntryOf(line, cwd string) Entry {
	full := strings.TrimSuffix(line, "/")
	switch {
	case full == "~" || strings.HasPrefix(full, "~/"):
		home, _ := os.UserHomeDir()
		full = filepath.Join(home, full[1:])
	case !filepath.IsAbs(full):
		full = filepath.Join(cwd, full)
	}
	return stat(full, line)
}
