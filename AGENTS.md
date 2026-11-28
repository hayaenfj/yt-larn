# Working on yt-learn

- Architecture is ports and adapters. `internal/core` must import only the standard
  library and its own ports. External tools live in `internal/adapter/<tool>`. Wiring
  happens only in `cmd/ytl/main.go`.
- `skill/SKILL.md` and `skill/references/*` are embedded into the binary and installed
  for both Claude Code and Codex. Keep them agent-neutral (no tool names that exist in
  only one agent, except where both are named).
- Headings and field labels of `analysis.md` are defined once in
  `internal/library/docs.go` (`SkillSections`, `PrincipleFields`). `skill/skill_test.go` fails when the
  skill text drifts from them.
- All Markdown is in English, except `README.ja.md` (the Japanese README). Keep `README.md` and `README.ja.md` saying the same thing.
- Tests: show RED before GREEN. A new test or check must be seen failing against
  broken code first. Add the case to `scripts/red_check.py` and run it; a build failure is
  not a RED.
- Commit messages: English first, then a blank line, then the same message in Japanese.
