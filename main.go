// Command claude-file-suggest lists the candidates of the @ completion of
// Claude Code (its fileSuggestion setting), with directories like Downloads
// listed newest first.
//
// Claude Code gives the query as JSON on the standard input
// ({"query": "...", "cwd": "..."}), and shows the first 15 lines of the
// output in that order.
//
// --dir NAME=PATH registers a directory listed newest first with @NAME/ (may
// be repeated; dl=~/Downloads if none is given). A wildcard in the last
// element of PATH narrows the names. --screenshots NAME registers the
// directory where macOS saves screenshots, read from its settings.
//
//	claude-file-suggest --dir dl=~/Downloads --screenshots ss
//
// claude-file-suggest --refresh <cwd> rebuilds the cache of the list of the
// files of a project. The command starts itself this way, detached, when the
// cache is old (suggest.RefreshInBackground): it exits right after answering,
// before a goroutine could finish.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/delphinus/claude-file-suggest/suggest"
)

type listFlag []string

func (f *listFlag) String() string     { return strings.Join(*f, " ") }
func (f *listFlag) Set(v string) error { *f = append(*f, v); return nil }

func main() {
	ctx := context.Background()
	if len(os.Args) == 3 && os.Args[1] == "--refresh" {
		_ = suggest.Refresh(ctx, os.Args[2])
		return
	}
	suggest.RefreshInBackground = refreshDetached

	var specs, screenshots listFlag
	flag.Var(&specs, "dir", "a directory listed newest first, as `NAME=PATH` (may be repeated)")
	flag.Var(&screenshots, "screenshots", "register the directory of the screenshots of macOS as `NAME`")
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *version {
		fmt.Println(versionString())
		return
	}
	if len(specs) == 0 && len(screenshots) == 0 {
		specs = suggest.DefaultDirs
	}
	var dirs []suggest.Dir
	for _, spec := range specs {
		d, err := suggest.ParseDir(spec)
		if err != nil {
			fmt.Fprintln(os.Stderr, "claude-file-suggest:", err)
			os.Exit(2)
		}
		dirs = append(dirs, d)
	}
	for _, name := range screenshots {
		// Nothing is registered on the systems other than macOS, so that the
		// same settings work everywhere.
		if d, ok := suggest.ScreenshotDir(name); ok {
			dirs = append(dirs, d)
		}
	}

	var in struct {
		Query string `json:"query"`
		Cwd   string `json:"cwd"`
	}
	_ = json.NewDecoder(os.Stdin).Decode(&in)
	if in.Cwd == "" {
		in.Cwd, _ = os.Getwd()
	}
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	for _, e := range suggest.Suggest(ctx, in.Query, in.Cwd, dirs) {
		w.WriteString(e.Mention + "\n")
	}
}

// versionString is the version of the module (set by go install), or
// "devel".
func versionString() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "devel"
}
