# yt-larn

[English](README.md) | 日本語

**どんな動画も、エージェントの skill に変換します。** Claude Code か Codex に動画の URL を渡すと、
**yt-learn** という skill がその動画を、エージェントが従える `SKILL.md` に変換します。
技術解説、ビジネスの講演、カンファレンスの基調講演、ポッドキャストのどれでも使えます。
中身は、ゴール（Goal）、話し手の考え方（Principles）、手順（Steps）、落とし穴（Pitfalls）、結果の確かめ方（Checks）です。

作るあいだは、考え方・手順・落とし穴の 1 つ 1 つに、動画の元の言葉と時刻、またはそのとき映っていたスライドが付きます。
`ytl verify` がすべての引用を字幕と照らし合わせます。
インストールするときはこれらの出典を外すので、skill を使うエージェントは必要なことだけを読みます。

## 使い方

Claude Code か Codex で、次のように入力します。

```
yt-learn https://www.youtube.com/watch?v=VIDEO_ID
```

1. **取得:** `ytl fetch` が字幕（字幕がなければ音声を文字起こし）とスライドのフレームを取ってきます。
2. **読む:** エージェントが字幕を最後まで読み、フレームをすべて見て、話し手のことを調べます。
3. **ゴール:** skill で達成することを 1 つに決めます。
4. **書く:** `skill/SKILL.md` を書きます。見出しは Goal・When to use・Principles・Steps・Example・Pitfalls・Checks です。動画が手順の名前だけでやり方を説明していないときは、公式ドキュメントなどの公開情報で具体的にし、その URL を付けます。ただし手順の過半数は動画を出典にします。
5. **検査:** `ytl verify` は、字幕にない引用、`Source:` 行のない手順、足りない見出しを FAIL にします。skill がどこも使っていない動画の部分も知らせます。
6. **監査:** 動画を見ていない新しいサブエージェントが、矛盾を探します（ゴールと Checks、考え方と手順、手順の順序、あいまいな手順）。
7. **試す:** 新しいサブエージェントに skill の description だけを見せ、対象の課題ではこの skill を選び、近いが対象外の依頼では選ばないかを確かめます。そのあと課題を skill ありとなしで解かせ、別の採点役が、どちらが skill を使ったかを知らないまま Checks で採点します。結果は `skill/evals.md` に残します。
8. **インストールと報告:** `verify`・監査・試験を通ったら、`ytl skill install` で Claude Code と Codex に入れ、点数付きの短い報告を出します。

考え方を語る講演からは、Principles の厚い skill ができます。技術やビジネスのハウツーからは、Steps と Pitfalls の多い skill ができます。どちらも同じ形の skill です。

見出しと項目名は英語に固定です（`ytl verify` がこれを読むため）。本文は、エージェントに話しかけた言語で書かれます。引用は動画の言語のままです。

## 例

「Ship Small Every Week」という講演から作った skill の一部です（全文は [internal/library/testdata/lib](internal/library/testdata/lib) にあります）。

```markdown
## Goal

The user ships one small slice of their stalled work this week and learns from
the result by comparing it with what they expected.

## Steps

1. Cut the work to a slice that can ship within this week, and write it as one row
   of a weekly shipping log: what ships, the date, what you expect.
   Source: frame_00m14s
2. Before shipping, write down what you expect to happen.
   Source: "Failure is just data if you write down what you expected." [02:10]
```

`ytl skill show <dir>` は、インストールされる形を表示します。`Source:` 行と `Evidence:` 欄を外した同じ skill です。点数は `_INDEX.md` に出ます。

```
| Skill                 | Eval (with vs without skill) |
| ship-small-every-week | 4/4 vs 1/4                   |
```

## 導入

先に Homebrew で次のものを入れておきます。

| Formula | 用途 |
|---|---|
| `go` | `ytl` のビルド（Go 1.27 以上） |
| `yt-dlp` | 字幕・映像・音声の取得 |
| `ffmpeg` | フレームの切り出しと音声の分割 |
| `whisper-cpp`（任意） | 字幕のない動画を、手元のマシンで文字起こしする。ggml のモデルファイルを `YTL_WHISPER_MODEL` に指定する |

```sh
brew install go yt-dlp ffmpeg
brew install whisper-cpp     # 任意
go install github.com/hayaenfj/yt-larn/cmd/ytl@latest
ytl skill install            # ~/.claude/skills と ~/.codex/skills のうち、あるほうに yt-learn を入れる
ytl doctor                   # 何が入っていて、何が設定されているかを表示する
```

`go install` の代わりに、[Releases](https://github.com/hayaenfj/yt-larn/releases) からバイナリを取ってきても使えます。
あとで `ytl update` を実行すると、最新のリリースに入れ替わり（sha256 で確かめてから入れ替えます）、入れてある yt-learn も新しくなります。

## ライブラリ

skill にした動画は、ライブラリに残ります。

```
~/yt-learn/
├── _INDEX.md                          skill の一覧（話し手と動画付き）
├── speakers/sample-speaker.md               話し手のプロフィール（出典付き）
└── 2026-11-28_ship-small-every-week/
    ├── manifest.json                  動画の情報と、時刻付きの字幕
    ├── transcript.md                  [MM:SS] 付きの字幕。フレームは映った場所に入る
    ├── frames/frame_00m14s.jpg        映った時刻が名前になる
    └── skill/
        ├── SKILL.md                   出典付きの skill
        └── evals.md                   試した課題と点数
```

新しい skill を書く前に、エージェントは `_INDEX.md` を読みます。同じ内容の skill がすでにあれば、そのことを知らせます。

## コマンド

| コマンド | すること |
|---|---|
| `ytl fetch <url> --slug <name>` | 字幕とフレームを、新しい動画フォルダに取ってくる |
| `ytl transcript <dir> --page N` | 長い字幕を 1 ページずつ表示する |
| `ytl verify <dir>` | 動画の skill（またはライブラリの全 skill）を確かめる |
| `ytl index` | `_INDEX.md` を作り直す |
| `ytl skill install` | yt-learn そのものを入れる |
| `ytl skill show <dir>` | インストールされる形の skill を表示する |
| `ytl skill install <dir>` | 動画から作った skill を入れる（`verify` を通ったものだけ） |
| `ytl doctor` | ツールと設定を確かめる |
| `ytl update` | 最新のリリースに入れ替える |

`ytl skill install <dir>` は、同じ名前の skill がすでにあっても、それがその動画から作ったものでなければ上書きしません（自分で書いた skill など）。上書きするときは `--force` を付けます。

設定は環境変数で行います。`YTL_ROOT`（ライブラリの場所、既定は `~/yt-learn`）、`YTL_LANGS`（字幕の言語、既定は `ja,en`）、`YTL_WHISPER_MODEL`、字幕がないときの文字起こし用の `OPENAI_API_KEY` か `GROQ_API_KEY` があります。全部の一覧は `ytl help` で見られます。

## 開発

```sh
go test ./...                 # テスト。jscpd も走り、コピーしたコードがあると落ちる
python3 scripts/red_check.py  # 守るべき振る舞いを 1 か所ずつ壊し、テストが落ちることを確かめる
```

重複の検査には Node.js（`npx`）が要ります。飛ばすときは `YTL_SKIP_JSCPD=1` を付けます。

## ライセンス

MIT
