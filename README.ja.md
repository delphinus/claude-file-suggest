# claude-file-suggest

[English](README.md)

[Claude Code](https://code.claude.com/) の `@` の補完で、ダウンロードなどのディレクトリを**新しい順**に出すコマンドです。ダウンロードしたばかりのファイルや、撮ったばかりのスクリーンショットが先頭に来ます。

```
@dl/       → ~/Downloads を新しい順に
@dl/pdf    → 同じく、「pdf」で絞り込んで
@ss/       → macOS のスクリーンショットを新しい順に
@          → それらのディレクトリに直近 24 時間に置かれたもの、続けてカレントディレクトリ
```

## 作った理由

Claude Code は `@~/Downloads/` を自分で補完し、名前順に 10 件だけ出します。1 分前にダウンロードしたファイルを探すのに、名前を打つ必要があります。

Claude Code は、`fileSuggestion` の設定で `@` の候補をコマンドに決めさせることができます。これはそのためのコマンドです。

## インストール

```sh
go install github.com/delphinus/claude-file-suggest@latest
```

プロジェクトのファイルを探すのに、[fd](https://github.com/sharkdp/fd) と [fzf](https://github.com/junegunn/fzf) が入っていれば使います ([それ以外の入力](#それ以外の入力) を参照)。

## 設定

`~/.claude/settings.json` に `fileSuggestion` を足します。

```json
{
  "fileSuggestion": {
    "type": "command",
    "command": "claude-file-suggest --dir dl=~/Downloads --screenshots ss"
  }
}
```

Claude Code を起動し直します。

## オプション

- `--dir 名前=パス` で、新しい順に出すディレクトリを `@名前/` で登録します。繰り返せて、同じ名前のディレクトリはまとめて出します。`パス` の最後の要素にワイルドカード (`*` `?` `[`) があれば、名前で絞ります (`--dir 'shots=~/Pictures/Screenshot*'` など)。`--dir` も `--screenshots` も無ければ `dl=~/Downloads` を使います。
- `--screenshots 名前` で、macOS がスクリーンショットを保存するディレクトリを登録します。macOS の設定 (`defaults read com.apple.screencapture`) を読みます。場所は `location` (無ければ `~/Desktop`) で、`name` が設定されていれば、それで始まるファイルを出します。設定されていなければ、既定の名前はシステムの言語で変わるので、名前に日付を含む画像を出します。画面収録は出しません。ほかの OS では何も登録しないので、同じ設定を共有できます。
- `--version` でバージョンを出します。

## 仕組み

- ファイルは ctime (ディレクトリに置かれた時刻) で並べます。mtime は、アーカイブから展開したものや、サーバの時刻を引き継いだものでは古くなります。
- 入力は大文字と小文字を区別せずに比べます。入力を含む名前を先に、入力の文字が順に現れる名前を後に出します。
- 登録したディレクトリは毎回読むので、置いたばかりのファイルもすぐ出ます。

### それ以外の入力

`fileSuggestion` を設定すると、Claude Code は `@` で自分のファイル検索を使わなくなります。それ以外の入力 (`@src/main` など) では、このコマンドがプロジェクトのファイルとディレクトリを `fzf --filter` で探します。`.gitignore` は守ります。

- ファイルの一覧は `fd` (無ければ `git ls-files`) で作り、ディレクトリごとにユーザのキャッシュのディレクトリ (macOS では `~/Library/Caches/claude-file-suggest`) に置きます。一覧があればそれを使い、git の index が変わったか 10 秒が過ぎたら裏で作り直します。
- ホームディレクトリでは、全体を読まないよう探しません。
- サブエージェントと MCP のリソースは、今までどおり `@` に出ます。Claude Code はファイルとは別に並べています。

`~/`・`/`・`./`・`../` で始まる入力は、今までどおり Claude Code が自分で補完し、このコマンドを呼びません。

## ライセンス

MIT
