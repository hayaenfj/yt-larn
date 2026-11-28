---
name: yt-learn
description: >
  Turn a video (YouTube, X, TikTok, podcasts, anything yt-dlp opens) into an
  agent skill with a clear goal, principles, steps, pitfalls and checks,
  grounded in the video, audited for contradictions and tested on tasks.
  For talks, business advice and tech tutorials. Use when the user shares a
  video URL and says "yt-learn", "make a skill from this video", "learn this
  video", "動画をスキル化", "skill にして", "この動画を学ぶ".
---

# yt-learn: turn a video into a skill

Write a skill another agent can follow, not a summary. While you make it,
every principle, step and pitfall cites the video; the installed copy drops
the citations. `ytl verify` decides when it is done.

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

## 3. Fix the goal

Before writing, decide the one outcome the skill delivers: after using it,
who can do what, with what result. If the video supports several, pick the
one it teaches best and tell the user. Everything else in the skill serves
this goal; leave out what does not. If `<root>/_INDEX.md` lists a skill with
a similar goal, tell the user how the new one differs.

## 4. Write `<dir>/skill/SKILL.md`

Start from `references/skill_template.md`.

- `name`: verb-first kebab-case, at most 64 characters, not `yt-learn`.
- `description`: what it does, when to use it in the words a user would say, and what nearby requests it is not for. At most 1024 characters.
- `metadata`: `source` (URL), `video_id` (from `manifest.json`), `speaker` (slug).

| Section | Content |
|---------|---------|
| Goal | The outcome from step 3, one sentence |
| When to use | Situations where the skill applies |
| Principles | 1 to 3 `### <name>` blocks with the fields below |
| Steps | Numbered, imperative actions, each with a `Source:` line |
| Example | One concrete input and the full result the skill should produce |
| Pitfalls | Mistakes the speaker warns about, each with a `Source:` line |
| Checks | Observable signs that the Goal is met |

| Field | Content |
|-------|---------|
| Belief | What the speaker must believe. Proverb length (about 40 Japanese characters or 15 English words) |
| Evidence | The speaker's exact words as `"..." [MM:SS]`, plus a frame name if one supports it |
| Holds when | A concrete case where it is right |
| Fails when | A concrete case where it breaks |

**Citing:** put citations only on an indented `Source:` line under each step
and pitfall, and in `Evidence`. Speech is `"exact words" [MM:SS]`; screen
text is a frame name. The step itself must read complete without its
`Source:` line, because installing removes it.

**Making steps usable:** when the video names a step but not how to do it,
make it concrete (the command, the setting) from a public source and put its
URL on the `Source:` line. Most steps must still cite the video; Principles
and Pitfalls come from the video only.

## 5. Verify and cover

```sh
ytl index && ytl verify "<dir>"
```

Fix each `FAIL` and run both again. Never dodge a check by dropping a quote,
moving a timestamp or deleting a step. A translation is not a quote.
For each `NOTE [coverage]`, either use that part of the video or decide it
teaches nothing toward the Goal (intro, outro, sponsor).

## 6. Audit for contradictions

Never audit the skill yourself: you wrote it, you know what you meant, and
you will read past its gaps. Run `ytl skill show "<dir>"` and give its
output, with the prompt in `references/audit.md`, to a fresh subagent that
has seen neither the video nor this conversation (Claude: the Agent tool;
Codex: `codex exec` in a new process). Fix each problem it reports within
what the video teaches, then verify again.

## 7. Test on tasks

Write `<dir>/skill/evals.md` from `references/evals_template.md`: 2 or 3
tasks the skill is for (from `## When to use`), and at least 1 nearby request
it must not be picked for. Each test uses a fresh subagent (Claude: the
Agent tool; Codex: `codex exec` in a new process).

1. **Trigger:** give one subagent every task and the `name` and `description`
   of this skill and of the skills already installed. Ask which skill, if any,
   it would use for each. Record `Picked: yes` or `no`. A mismatch with
   `Should use` means the description or When to use needs fixing.
2. **Answer:** for each task it is for, one subagent gets the task alone and
   another the task plus the output of `ytl skill show "<dir>"`.
3. **Grade blind:** give a third subagent the task, the two answers labeled A
   and B in random order, and the `## Checks` items. It scores each met/total
   without knowing which used the skill. Record the scores.

Run `ytl index && ytl verify "<dir>"` until it passes. If the skill does not
raise the score, fix it and test again, or report why under Weak.

**Real trigger (when `claude -p` or `codex exec` can run):** in an empty
scratch folder, `ytl skill install "<dir>" --dir .claude/skills` (or
`.codex/skills`), run each task there, and check whether the agent loads the
skill (count a read of its SKILL.md, not a file listing that shows it).
Install refuses a skill that fails `verify`, so check its output.

## 8. Install, then report

Install the skill into the user's agents:

```sh
ytl skill install "<dir>"    # Claude Code and Codex; --claude or --codex for one
```

It is active from the next session. If install refuses (a skill of the same
name from another video, or a folder the user made), tell the user and do
not pass `--force` without their yes.

Then report in at most about 15 lines:

```
<name>: <Goal in one line>

Steps
1. <step, one line>

Eval: with skill <met/total>, without <met/total>; trigger <right>/<tasks>
Audit: <what it found and what changed, or "no contradictions">
Weak: <what the skill cannot do or what the video left out>
Installed: <paths from ytl skill install>; active from the next session
```

## Never

- Invent a quote, or present a translation as one.
- Add steps the video does not teach.
- Audit, trigger-test or grade the skill yourself instead of a fresh subagent.
- Install a skill that has not passed `verify`, the audit and the tests.
- Edit `_INDEX.md` by hand, or put other files in a video folder.
