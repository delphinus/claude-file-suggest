# claude-file-suggest

[日本語](README.ja.md)

A command for the `@` completion of [Claude Code](https://code.claude.com/) that lists directories like Downloads **newest first**, so that a file you have just downloaded or a screenshot you have just taken is at the top.

```
@dl/       → ~/Downloads, newest first
@dl/pdf    → the same, narrowed by "pdf"
@ss/       → the screenshots of macOS, newest first
@          → what you put in those directories in the last 24 hours, then the current directory
```

## Why

Claude Code completes `@~/Downloads/` by itself, in the order of names, and shows only 10 entries. Finding the file you downloaded a minute ago takes typing its name.

Claude Code lets a command decide the candidates of `@` with the `fileSuggestion` setting. This is such a command.

## Install

```sh
go install github.com/delphinus/claude-file-suggest@latest
```

[fd](https://github.com/sharkdp/fd) and [fzf](https://github.com/junegunn/fzf) are used for the files of the project if they are installed (see [Other queries](#other-queries)).

## Setup

Add `fileSuggestion` to `~/.claude/settings.json`:

```json
{
  "fileSuggestion": {
    "type": "command",
    "command": "claude-file-suggest --dir dl=~/Downloads --screenshots ss"
  }
}
```

Restart Claude Code.

## Options

- `--dir NAME=PATH` registers a directory listed newest first with `@NAME/`. It may be repeated, and directories with the same name are listed together. A wildcard (`*` `?` `[`) in the last element of `PATH` narrows the names, as in `--dir 'shots=~/Pictures/Screenshot*'`. Without `--dir` and `--screenshots`, `dl=~/Downloads` is used.
- `--screenshots NAME` registers the directory where macOS saves screenshots. It reads the settings of macOS (`defaults read com.apple.screencapture`): the place is `location` (`~/Desktop` if not set), and if `name` is set, the files starting with it are listed. Otherwise the images with a date in their names are listed, since the default name depends on the language of the system. Screen recordings are left out. On the other systems it registers nothing, so the same settings can be shared.
- `--version` prints the version.

## How it works

- Files are sorted by ctime, the time they were put in the directory. mtime would be old for a file extracted from an archive or one keeping the time of a server.
- A query is matched ignoring case: names containing it come first, then names containing its characters in order.
- The registered directories are read every time, so a file put there just now shows up.

### Other queries

Once `fileSuggestion` is set, Claude Code no longer uses its own file search for `@`. For other queries (`@src/main`), this command matches the files and directories of the project with `fzf --filter`, respecting `.gitignore`.

- The list of files comes from `fd` (`git ls-files` without it), and is cached per directory in the cache directory of the user (`~/Library/Caches/claude-file-suggest` on macOS). A cached list is used as it is, and rebuilt in the background when the git index changes or 10 seconds have passed.
- Nothing is searched in the home directory, to avoid reading all of it.
- Subagents and MCP resources still appear in `@`: Claude Code lists them apart from the files.

Claude Code still completes an input starting with `~/`, `/`, `./` or `../` by itself, without calling this command.

## License

MIT
