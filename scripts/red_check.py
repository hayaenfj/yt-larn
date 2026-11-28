"""Break the code one spot at a time and confirm a test fails (RED).

Run from the repository root: python3 scripts/red_check.py
Each entry is (file, original, broken, package, name). The file is restored
after each run. A build failure does not count as RED. Exit code = number of
injected bugs that no test caught.
"""
import subprocess, sys
M = [
 # library: verify and index
 ("internal/library/verify.go", 'if idx < 0 {', 'if false {', "./internal/library", "invented quote"),
 ("internal/library/verify.go", '\t\tdefault:\n\t\t\tv.fail("layout"', '\t\tdefault:\n\t\t\t_ = 0 // v.fail("layout"', "./internal/library", "unexpected file allowlist"),
 ("internal/library/verify.go", 'f.Name() != path.Base(SkillFile)', 'false', "./internal/library", "skill/ holds only SKILL.md"),
 ("internal/library/verify.go", 'if err != nil || !bytes.Equal(got, want) {', 'if err != nil && !bytes.Equal(got, want) {', "./internal/library", "stale index"),
 ("internal/library/verify.go", 'if n := width(belief); n > MaxBeliefWidth {', 'if n := width(belief); n > 10*MaxBeliefWidth {', "./internal/library", "belief length"),
 ("internal/library/verify.go", r'\s*\[(\d{1,2}', r'.*?\[(\d{1,2}', "./internal/library", "timestamp right after quote"),
 ("internal/library/verify.go", '\t\t\tcase video:\n', '\t\t\tcase true:\n', "./internal/library", "every step and pitfall cites the video"),
 ("internal/library/verify.go", 'video = video || speechRe.MatchString(l) || core.FrameNamePattern.MatchString(l)', 'video = video || speechRe.MatchString(l) || core.FrameNamePattern.MatchString(l) || true', "./internal/library", "a Source line must cite something"),
 ("internal/library/verify.go", 'if c := citation.FindString(string(body)); c != "" {', 'if c := citation.FindString(string(body)); false {', "./internal/library", "citations only on Source lines"),
 ("internal/library/docs.go", 'if strings.HasPrefix(trimmed, SourcePrefix) || strings.HasPrefix(trimmed, "- Evidence:") {', 'if strings.HasPrefix(trimmed, SourcePrefix) {', "./internal/library", "install drops Evidence"),
 ("internal/library/docs.go", 'if dropIndent >= 0 && trimmed != "" && indent > dropIndent {', 'if dropIndent >= 0 && trimmed != "" && indent > dropIndent && false {', "./internal/library", "install drops citation continuation lines"),
 ("internal/library/verify.go", 'if strings.TrimSpace(d.Bodies["Goal"]) == "" {', 'if false {', "./internal/library", "goal required"),
 ("internal/library/verify.go", '} else if without != with {', '} else if false {', "./internal/library", "evals scored on the same checks"),
 ("internal/library/verify.go", 'if positive < MinEvals {', 'if positive < 1 {', "./internal/library", "at least two eval tasks"),
 ("internal/library/coverage.go", 'covered = covered || (t >= b.Start-5 && t < b.End+5)', 'covered = covered || (t >= b.Start-5 && t < b.End+5) || true', "./internal/library", "coverage reports uncited parts"),
 ("internal/library/coverage.go", 'if len(m.Chapters) > 0 {', 'if false {', "./internal/library", "coverage by chapter"),
 ("internal/library/index.go", 'return fmt.Sprintf("%d/%d vs %d/%d", with, total, without, total)', 'return "-"', "./internal/library", "eval score in index"),
 ("internal/library/verify.go", 'for i, line := range strings.Split(text, "\\n") {', 'for i, line := range strings.Split(text, "\\n") {\n\t\tif !strings.Contains(line, "Evidence") {\n\t\t\tcontinue\n\t\t}', "./internal/library", "quotes checked outside Evidence"),
 ("internal/library/verify.go", 'if n := len(d.Principles); n < 1 || n > MaxPrinciples {', 'if n := len(d.Principles); n > MaxPrinciples {', "./internal/library", "at least one principle"),
 ("internal/library/verify.go", 'if strings.Join(found, ",") != strings.Join(SkillSections, ",") {', 'if len(found) < len(SkillSections)-1 {', "./internal/library", "sections exact and in order"),
 ("internal/library/verify.go", 'case ReservedSkillNames[name]:', 'case false:', "./internal/library", "yt-learn name reserved"),
 ("internal/library/verify.go", '} else if n := utf8.RuneCountInString(desc); n > MaxSkillDescription {', '} else if n := utf8.RuneCountInString(desc); n > 10*MaxSkillDescription {', "./internal/library", "description length"),
 ("internal/library/verify.go", 'if meta.Metadata.VideoID != m.Video.ID {', 'if false {', "./internal/library", "skill tied to its video"),
 ("internal/library/verify.go", 'if len(m.Frames) > 0 && len(refs) == 0 {', 'if false {', "./internal/library", "frames must be cited"),
 ("internal/library/docs.go", '\t\t\td.Items[cur][len(d.Items[cur])-1].Text += "\\n" + line\n', '', "./internal/library", "continuation lines belong to their item"),
 ("internal/library/index.go", 'sort.Slice(rows, func(i, j int) bool { return rows[i].folder > rows[j].folder })', '', "./internal/library", "index order"),
 # skill: embedded text and installs
 ("skill/references/skill_template.md", '- Belief:', '- Hidden belief:', "./skill", "skill/verifier drift"),
 ("skill/skill.go", '\t\treturn os.Remove(p)\n', '\t\treturn nil\n', "./skill", "stale templates removed on install"),
 ("skill/skill.go", 'if prev.Meta.Metadata.VideoID != d.Meta.Metadata.VideoID {', 'if prev.Meta.Metadata.VideoID != d.Meta.Metadata.VideoID && false {', "./skill", "keep a skill from another video"),
 ("skill/skill.go", '} else if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 && !force {', '} else if false {', "./skill", "keep a folder the user made"),
 ("skill/skill.go", 'library.ReservedSkillNames[name] || ', '', "./skill", "never install over yt-learn"),
 ("internal/core/text.go", 'if t == "" || t == last1 || t == last2 {', 'if t == "" || (false && (t == last1 || t == last2)) {', "./internal/core", "VTT rolling dedupe"),
 ("internal/core/select.go", 'return find(true, func(t SubtitleTrack) bool { return strings.HasSuffix(strings.ToLower(t.Lang), "-orig") })', 'return find(true, func(t SubtitleTrack) bool { return true })', "./internal/core", "no translated captions"),
 ("internal/core/select.go", '\t\t\tkept[n-1] = f\n', '', "./internal/core", "keep last of a run"),
 ("internal/core/select.go", 'if d > cellDelta || d < -cellDelta {', 'if d > cellDelta {', "./internal/core", "thumb brightness both ways"),
 ("internal/core/fetch.go", '\t\t\ts.Start += c.Offset\n', '', "./internal/core", "chunk offset"),
 ("internal/core/render.go", 'if n > 0 && n+bn > maxChars {', 'if false {', "./internal/core", "pagination"),
 ("internal/adapter/fsstore/fsstore.go", 'm.Video.ID == videoID {', 'false {', "./internal/adapter/fsstore", "reuse folder"),
 ("internal/adapter/openaistt/openaistt.go", 'for attempt := 0; attempt < 3; attempt++ {', 'for attempt := 0; attempt < 1; attempt++ {', "./internal/adapter/openaistt", "retry 429"),
 ("internal/adapter/ffmpeg/ffmpeg.go", 'return core.MakeThumb(img), nil', '_ = img; return core.Thumb{}, nil', "./internal/adapter/ffmpeg", "real slides distinct"),
 ("internal/core/select.go", 'slide := score[i] >= slideLike', 'slide := score[i] < 0', "./internal/core", "prefer slides when thinning"),
 ("internal/adapter/fsstore/fsstore.go", 'rel := "frames/" + core.FrameName(c.Time) + ".jpg"', 'rel := fmt.Sprintf("frames/frame_%02dm00s.jpg", len(out))', "./internal/adapter/fsstore", "frames named by time"),
 ("internal/adapter/fsstore/fsstore.go", 'if used[rel] { // two stills in the same second: keep the first\n\t\t\tcontinue\n\t\t}', '_ = used[rel]', "./internal/adapter/fsstore", "same-second frames"),
 ("internal/update/update.go", 'return t[i] > c[i]', 'return strconv.Itoa(t[i]) > strconv.Itoa(c[i])', "./internal/update", "versions compared as numbers"),
 ("internal/update/update.go", 'if got := hex.EncodeToString(sum[:]); got != want {', 'if got := hex.EncodeToString(sum[:]); false && got != want {', "./internal/update", "checksum checked before install"),
 ("internal/update/update.go", 'if !Newer(rel.Tag, current) {', 'if false && !Newer(rel.Tag, current) {', "./internal/update", "no reinstall when up to date"),
 ("internal/update/update.go", 'if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {', 'if len(f) == 2 && strings.HasPrefix(f[1], name) {', "./internal/update", "checksum by whole name"),
 ("internal/update/update.go", 'if err := os.Chmod(tmp.Name(), 0o755); err != nil {', 'if err := os.Chmod(tmp.Name(), 0o644); err != nil {', "./internal/update", "installed binary executable"),
 ("internal/adapter/github/github.go", 'if resp.StatusCode != http.StatusOK {', 'if resp.StatusCode >= 500 {', "./internal/adapter/github", "http error is not a download"),
 ("internal/core/select.go", '\t\tif Blank(f.Thumb) {\n\t\t\tcontinue\n\t\t}\n', '', "./internal/core", "blank screens dropped"),
 ("internal/library/index.go", 'func cell(s string) string {', 'func joinNormalized2(segs []core.Segment) (string, []int) {\n\tvar b strings.Builder\n\tstarts := make([]int, len(segs))\n\tfor i, s := range segs {\n\t\tstarts[i] = b.Len()\n\t\tb.WriteString(core.NormalizeForMatch(s.Text))\n\t}\n\treturn b.String(), starts\n}\n\nfunc cell(s string) string {', ".", "copied code fails go test (jscpd)"),
 ("internal/library/verify.go", 'if n := len(d.Items["Steps"]); n > 0 && fromVideo*2 <= n {', 'if n := len(d.Items["Steps"]); n > 0 && fromVideo*2 <= n && false {', "./internal/library", "most steps cite the video"),
 ("internal/library/verify.go", 'case web && s == "Steps":', 'case web:', "./internal/library", "pitfalls never from the web"),
 ("internal/library/verify.go", 'if strings.TrimSpace(d.Bodies["Example"]) == "" {', 'if false {', "./internal/library", "example required"),
 ("internal/library/verify.go", 'if picked != use {', 'if false {', "./internal/library", "trigger test must match"),
 ("internal/library/verify.go", 'if negative < MinNegativeEvals {', 'if false {', "./internal/library", "a task the skill must not be picked for"),
 ("internal/library/index.go", '\t\t\tcontinue // a request the skill must not be picked for has no score\n', '', "./internal/library", "negative tasks not scored in index"),
 ("skill/SKILL.md", "Never audit the skill yourself", "Audit the skill", "./skill", "audit by a fresh subagent, not yourself"),
 ("skill/SKILL.md", "## 8. Install, then report", "## 8. Report", "./skill", "the flow ends with install"),
]

bad = 0
for f, old, new, pkg, name in M:
    src = open(f).read()
    if old not in src:
        print(f"!! {name}: pattern not found"); bad += 1; continue
    open(f, "w").write(src.replace(old, new, 1))
    try:
        r = subprocess.run(["go", "test", "-count=1", pkg], capture_output=True, text=True)
    finally:
        open(f, "w").write(src)
    if "build failed" in r.stdout or "[build failed]" in r.stderr:
        print(f"!! BUILD FAILED (not a RED) {name}"); bad += 1; continue
    fails = [l.strip() for l in r.stdout.splitlines() if l.strip().startswith("--- FAIL")]
    status = "RED " if r.returncode != 0 else "!! STILL GREEN"
    if r.returncode == 0: bad += 1
    print(f"{status} {name}: {'; '.join(fails[:3]) or r.stdout.strip().splitlines()[-1]}")
sys.exit(bad)
