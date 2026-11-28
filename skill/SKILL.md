---
name: yt-learn
description: >
  Turn a video (YouTube, X, TikTok, podcasts, anything yt-dlp opens) into an
  agent skill: principles, steps, pitfalls and checks, each cited from the
  video and verified against its transcript. For talks, business advice and
  tech tutorials. Use when the user shares a video URL and says "yt-learn",
  "make a skill from this video", "learn this video", "動画をスキル化",
  "skill にして", "この動画を学ぶ".
---

# yt-learn: turn a video into a skill

Write a skill another agent can follow, not a summary. Every principle, step
and pitfall cites the video. `ytl verify` decides when it is done.

Headings and field labels stay as in the template. Write prose in the user's
language; keep quotes in the video's language.

## 1. Fetch and read

```sh
ytl doctor                                   # stop if ytdlp.ok or ffmpeg.ok is false
ytl fetch "<URL>" --slug <2-5-english-words>
```

- The JSON gives `dir`, `read_transcript` and `warnings`. Tell the user every warning.
- Read the transcript with `read_transcript`, page by page, to `end of transcript`.
- Look at every frame image. `frame_12m34s` is the screen at 12:34.

## 2. Research the speaker

Search the web and write `<root>/speakers/<slug>.md` from
`references/speaker_template.md` (extend it if it exists). Only facts with a
source URL in `sources:`.

## 3. Write `<dir>/skill/SKILL.md`

Start from `references/skill_template.md`.

- `name`: verb-first kebab-case, at most 64 characters, not `yt-learn`.
- `description`: what it does and when to use it, in the words a user would say. At most 1024 characters.
- `metadata`: `source` (URL), `video_id` (from `manifest.json`), `speaker` (slug).

| Section | Content |
|---------|---------|
| When to use | Situations where the skill applies |
| Principles | 1 to 3 `### <name>` blocks with the fields below |
| Steps | Numbered, imperative actions, each citing the video |
| Pitfalls | Mistakes the speaker warns about, each citing the video |
| Checks | How to tell the result is right |

| Field | Content |
|-------|---------|
| Belief | What the speaker must believe. Proverb length (about 40 Japanese characters or 15 English words) |
| Evidence | The speaker's exact words as `"..." [MM:SS]`, plus a frame name if one supports it |
| Holds when | A concrete case where it is right |
| Fails when | A concrete case where it breaks |

**Citing:** speech is `"exact words" [MM:SS]`, timestamp right after the
quote. Screen text goes next to its frame name, without a timestamp. Every
step and pitfall needs one or the other. Teach only what the video teaches.

## 4. Verify, review, report

```sh
ytl index && ytl verify "<dir>"
```

Fix each `FAIL` and run both again. Never dodge a check by dropping a quote,
moving a timestamp or deleting a step. A translation is not a quote.

Then reread the skill as an agent that never saw the video:
would `description` trigger on the right requests? Can each step be done as
written? Is anything not from the video, repeated or contradictory? Can each
check be observed? Fix, then verify again. Also tell the user if
`<root>/_INDEX.md` lists a skill on the same topic.

Report in at most about 15 lines:

```
<name>: <description in one line>

Principles
- <Belief>

Steps
1. <step, one line, no quotes>

Review
- Strong: <...>
- Weak: <...>
- Fixed: <...>   (omit if nothing)

Install this skill into Claude Code / Codex?
```

## 5. Install only if the user says yes

```sh
ytl skill install "<dir>"    # --claude or --codex to choose; active from the next session
```

## Never

- Invent a quote, or present a translation as one.
- Add steps the video does not teach.
- Install without the user's yes.
- Edit `_INDEX.md` by hand, or put other files in a video folder.
