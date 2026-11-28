# yt-larn

English | [日本語](README.ja.md)

**Turn any video into an agent skill.** Give Claude Code or Codex a video URL
(a tech tutorial, a business talk, a conference keynote, a podcast) and the
**yt-learn** skill turns it into a `SKILL.md` that agents can follow: a goal,
the speaker's principles, the steps, the pitfalls and how to check the result.

While the skill is made, every principle, step and pitfall cites the video
(the exact words with their timestamp, or the slide on screen) and
`ytl verify` checks each quote against the transcript. The installed copy
drops the citations, so the agent that uses it reads only what it needs.

## How it works

In Claude Code or Codex, type:

```
yt-learn https://www.youtube.com/watch?v=VIDEO_ID
```

1. **Fetch:** `ytl fetch` downloads the subtitles (or transcribes the audio) and the slide frames.
2. **Read:** the agent reads the whole transcript, looks at every frame and researches the speaker.
3. **Goal:** it fixes the one outcome the skill delivers.
4. **Write:** it writes `skill/SKILL.md`: Goal, When to use, Principles, Steps, Example,
   Pitfalls, Checks. Where the video names a step but not how to do it, the step
   is made concrete from a public source such as official docs, with its URL;
   most steps must still come from the video.
5. **Verify:** `ytl verify` fails on a quote that is not in the transcript, a step
   with no `Source:` line, or a missing section, and notes the parts of the video
   the skill never uses.
6. **Audit:** a fresh subagent that never saw the video looks for contradictions
   (goal vs checks, principles vs steps, step order, vague steps).
7. **Test:** a fresh subagent is shown only the skills' descriptions and must pick
   this skill for the tasks it is for, and not for a nearby request it is not for.
   Then subagents answer the tasks with and without the skill, and a separate
   grader scores both against the Checks without knowing which used it. All of
   it is kept in `skill/evals.md`.
8. **Install and report:** once it passes `verify`, the audit and the tests,
   `ytl skill install` installs it into Claude Code and Codex, and you get a
   short report with the scores.

A talk about ideas gives strong Principles. A tutorial or business how-to gives
many Steps and Pitfalls. Both become the same kind of skill.

## Example

Part of a skill made from a talk called "Ship Small Every Week"
(the full file is in [internal/library/testdata/lib](internal/library/testdata/lib)):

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

`ytl skill show <dir>` prints the installed copy: the same skill without the
`Source:` lines and `Evidence:` fields. The index shows how it scored:

```
| Skill                 | Eval (with vs without skill) |
| ship-small-every-week | 4/4 vs 1/4                   |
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
    └── skill/
        ├── SKILL.md                   the skill, with citations
        └── evals.md                   test tasks and scores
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
| `ytl skill show <dir>` | print the skill as it would be installed |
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
