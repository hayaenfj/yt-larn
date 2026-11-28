# yt-larn

English | [日本語](README.ja.md)

**Turn any video into an agent skill.** Give Claude Code or Codex a video URL
(a tech tutorial, a business talk, a conference keynote, a podcast) and the
**yt-learn** skill turns it into a `SKILL.md` that agents can follow: the
speaker's principles, the steps, the pitfalls and how to check the result.
Every principle, step and pitfall points back to the video: the exact words
with their timestamp, or the slide on screen. `ytl verify` checks each quote
against the transcript, so the skill teaches what the video teaches and
nothing made up.

## How it works

In Claude Code or Codex, type:

```
yt-learn https://www.youtube.com/watch?v=VIDEO_ID
```

1. `ytl fetch` downloads the subtitles (or transcribes the audio) and the slide frames.
2. The agent reads the whole transcript, looks at every frame and researches the speaker.
3. It writes `skill/SKILL.md`: When to use, Principles, Steps, Pitfalls, Checks.
4. `ytl verify` checks it. A quote that is not in the transcript, a step that
   cites nothing from the video, or a missing section fails, and the agent fixes it.
5. The agent reviews the skill as a first-time reader would, then shows you a short report.
6. If you say yes, `ytl skill install` installs it into Claude Code and Codex.

A talk about ideas gives strong Principles. A tutorial or business how-to gives
many Steps and Pitfalls. Both become the same kind of skill.

## Example

Part of a skill made from a talk called "Ship Small Every Week"
(the full file is in [internal/library/testdata/lib](internal/library/testdata/lib)):

```markdown
---
name: ship-small-every-week
description: >
  Plan and run a weekly release of a small slice of work, and turn each
  result into a written lesson. Use when a project keeps waiting for the
  right moment, a feature is too big to finish, or the user asks how to
  ship more often.
metadata:
  source: https://example.com/videos/example0001
  video_id: example0001
  speaker: sample-speaker
---

## Principles

### Shipping teaches faster than planning

- Belief: You learn faster by shipping than by thinking
- Evidence: "The best way to learn is to ship something small every single week." [00:12]
- Holds when: trying three designs on real users beats debating them for a month.
- Fails when: one failure is not allowed, such as medical devices.

## Steps

1. Cut the work to a slice that can ship within this week, and write it as one row
   of a weekly shipping log like frame_00m14s.
2. Before shipping, write down what you expect to happen, because
   "Failure is just data if you write down what you expected." [02:10]
```

## Install

Install these with Homebrew first:

| Formula | Needed for |
|---|---|
| `go` | building `ytl` (Go 1.27 or later) |
| `yt-dlp` | downloading subtitles, video and audio |
| `ffmpeg` | extracting frames and cutting audio |
| `whisper-cpp` (optional) | transcribing videos that have no subtitles, on your machine; set `YTL_WHISPER_MODEL` to a ggml model file |

```sh
brew install go yt-dlp ffmpeg
brew install whisper-cpp     # optional
go install github.com/hayaenfj/yt-larn/cmd/ytl@latest
ytl skill install            # installs yt-learn into ~/.claude/skills and/or ~/.codex/skills
ytl doctor                   # shows what is installed and configured
```

Instead of `go install`, you can download a binary from
[Releases](https://github.com/hayaenfj/yt-larn/releases).
`ytl update` later replaces it with the latest release (checked against its
sha256) and refreshes the installed yt-learn skill.

## Your library

Every video you turn into a skill stays in a library:

```
~/yt-learn/
├── _INDEX.md                          every skill, with its speaker and video
├── speakers/sample-speaker.md               speaker profile, with sources
└── 2026-11-28_ship-small-every-week/
    ├── manifest.json                  metadata and timed transcript
    ├── transcript.md                  [MM:SS] paragraphs with frames in place
    ├── frames/frame_00m14s.jpg        named after the time shown
    └── skill/SKILL.md                 the skill
```

Before writing a new skill, the agent reads `_INDEX.md` and tells you when an
existing skill already covers the same ground.

## Commands

| Command | What it does |
|---|---|
| `ytl fetch <url> --slug <name>` | download transcript and frames into a new video folder |
| `ytl transcript <dir> --page N` | print one page of a long transcript |
| `ytl verify <dir>` | check a video's skill (or every skill in the library) |
| `ytl index` | regenerate `_INDEX.md` |
| `ytl skill install` | install the yt-learn skill itself |
| `ytl skill install <dir>` | install the skill made from a video (it must pass `verify`) |
| `ytl doctor` | check tools and settings |
| `ytl update` | install the latest release |

`ytl skill install <dir>` never replaces a skill of the same name that was not
made from that video, such as one you wrote yourself (`--force` to replace it).

Settings are environment variables: `YTL_ROOT` (library folder, default
`~/yt-learn`), `YTL_LANGS` (subtitle languages, default `ja,en`),
`YTL_WHISPER_MODEL`, and `OPENAI_API_KEY` or `GROQ_API_KEY` for
speech-to-text when there are no subtitles. Run `ytl help` for the full list.

## Development

```sh
go test ./...                 # unit tests, plus jscpd: any copied code block fails
python3 scripts/red_check.py  # breaks each guarded behavior and confirms a test fails
```

The duplicate check needs Node.js (`npx`); set `YTL_SKIP_JSCPD=1` to skip it.

## License

MIT
