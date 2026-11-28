package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hayaenfj/yt-larn/internal/core"
)

// Finding is one failed check. Verify reports only failures; an empty result passes.
type Finding struct {
	Check string `json:"check"`
	Path  string `json:"path"`
	Msg   string `json:"msg"`
}

func (f Finding) String() string { return fmt.Sprintf("FAIL [%s] %s: %s", f.Check, f.Path, f.Msg) }

// QuoteWindowSec is how far from its timestamp a quote may be found.
const QuoteWindowSec = 90

// ReservedSkillNames may not be generated: installing one would replace yt-learn itself.
var ReservedSkillNames = map[string]bool{"yt-learn": true}

var (
	frameFile = regexp.MustCompile(`^` + core.FrameNamePattern.String() + `\.jpg$`)
	speechRe  = regexp.MustCompile(`(?:「([^」]+)」|“([^”]+)”|"([^"]+)")\s*\[(\d{1,2}:\d{2}(?::\d{2})?)\]`)
	skillName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	webSource = regexp.MustCompile(`https?://\S+`)
	citation  = regexp.MustCompile(core.FrameNamePattern.String() + `|\[\d{1,2}:\d{2}(?::\d{2})?\]`)
)

// ignored are OS clutter files that never fail the layout check.
var ignored = map[string]bool{".DS_Store": true}

type verifier struct {
	root   fs.FS
	folder string
	out    []Finding
}

func (v *verifier) fail(check, p, format string, args ...any) {
	v.out = append(v.out, Finding{Check: check, Path: p, Msg: fmt.Sprintf(format, args...)})
}

// Verify checks one video folder of the library rooted at root.
func Verify(root fs.FS, folder string) []Finding {
	v := &verifier{root: root, folder: folder}
	if !core.FolderPattern.MatchString(folder) {
		v.fail("folder-name", folder, "must be YYYY-MM-DD_lowercase-kebab-slug")
	}
	m, ok := v.manifest()
	v.layout(m)
	if data, err := fs.ReadFile(root, v.p("transcript.md")); err != nil || len(bytes.TrimSpace(data)) == 0 {
		v.fail("transcript", v.p("transcript.md"), "missing or empty; run `ytl fetch` again")
	}
	if ok {
		v.skill(m)
	}
	v.index()
	return v.out
}

func (v *verifier) p(elem ...string) string { return path.Join(append([]string{v.folder}, elem...)...) }

func (v *verifier) manifest() (core.Manifest, bool) {
	var m core.Manifest
	data, err := fs.ReadFile(v.root, v.p("manifest.json"))
	if err != nil {
		v.fail("manifest", v.p("manifest.json"), "missing; run `ytl fetch <url>` first")
		return m, false
	}
	if err := json.Unmarshal(data, &m); err != nil {
		v.fail("manifest", v.p("manifest.json"), "invalid JSON: %v", err)
		return m, false
	}
	if m.SchemaVersion != core.SchemaVersion {
		v.fail("manifest", v.p("manifest.json"), "schema_version %d, want %d", m.SchemaVersion, core.SchemaVersion)
	}
	if len(m.Segments) == 0 {
		v.fail("manifest", v.p("manifest.json"), "no transcript segments")
	}
	return m, true
}

// layout allows only known files: anything else in the folder fails.
func (v *verifier) layout(m core.Manifest) {
	entries, err := fs.ReadDir(v.root, v.folder)
	if err != nil {
		v.fail("layout", v.folder, "cannot read folder: %v", err)
		return
	}
	listed := map[string]bool{}
	for _, f := range m.Frames {
		listed[path.Base(f.File)] = true
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case ignored[name]:
		case !e.IsDir() && (name == "manifest.json" || name == "transcript.md"):
		case e.IsDir() && name == "frames":
			sub, _ := fs.ReadDir(v.root, v.p("frames"))
			for _, f := range sub {
				switch {
				case ignored[f.Name()]:
				case f.IsDir() || !frameFile.MatchString(f.Name()):
					v.fail("layout", v.p("frames", f.Name()), "unexpected file; frames/ holds only frame_MMmSSs.jpg")
				case !listed[f.Name()]:
					v.fail("layout", v.p("frames", f.Name()), "not listed in manifest.json; run `ytl fetch --force`")
				}
			}
		case e.IsDir() && name == path.Dir(SkillFile):
			sub, _ := fs.ReadDir(v.root, v.p(name))
			for _, f := range sub {
				if !ignored[f.Name()] && (f.IsDir() || (f.Name() != path.Base(SkillFile) && f.Name() != path.Base(EvalsFile))) {
					v.fail("layout", v.p(name, f.Name()), "unexpected file; skill/ holds only SKILL.md and evals.md")
				}
			}
		default:
			v.fail("layout", v.p(name), "unexpected file; a video folder holds only manifest.json, transcript.md, frames/ and skill/SKILL.md")
		}
	}
}

// skill checks skill/SKILL.md. Every principle, step and pitfall must cite
// the video (a quote that is in the transcript, or a saved frame), so the
// skill teaches what the video teaches and nothing the agent made up.
func (v *verifier) skill(m core.Manifest) {
	sp := v.p(SkillFile)
	data, err := fs.ReadFile(v.root, sp)
	if err != nil {
		v.fail("skill", sp, "missing; write it from the yt-learn skill's references/skill_template.md")
		return
	}
	d, err := ParseSkill(data)
	if err != nil {
		v.fail("skill-meta", sp, "%v", err)
		return
	}
	v.meta(sp, d.Meta, m)
	if strings.TrimSpace(d.Title) == "" {
		v.fail("skill-sections", sp, "needs a # title line")
	}

	var found []string
	for _, h := range d.Sections {
		for _, s := range SkillSections {
			if h == s {
				found = append(found, s)
			}
		}
	}
	if strings.Join(found, ",") != strings.Join(SkillSections, ",") {
		v.fail("skill-sections", sp, "## sections must be exactly %s in this order, found %s",
			strings.Join(SkillSections, " / "), strings.Join(found, " / "))
	}
	if strings.TrimSpace(d.Bodies["Goal"]) == "" {
		v.fail("goal", sp, "## Goal is empty; write in one sentence who can do what after using the skill")
	}
	if strings.TrimSpace(d.Bodies["Example"]) == "" {
		v.fail("example", sp, "## Example is empty; show one concrete input and the result the skill should produce")
	}
	for _, s := range SkillSections {
		if s != "Goal" && s != "Example" && s != "Principles" && len(d.Items[s]) == 0 {
			v.fail("skill-sections", sp, "## %s has no list items", s)
		}
	}

	v.principles(sp, d)
	fromVideo := 0
	for _, s := range EvidenceSections {
		for _, it := range d.Items[s] {
			video, web := false, false
			for _, l := range strings.Split(it.Text, "\n") {
				l = strings.TrimSpace(l)
				if !strings.HasPrefix(l, SourcePrefix) {
					continue
				}
				video = video || speechRe.MatchString(l) || core.FrameNamePattern.MatchString(l)
				web = web || webSource.MatchString(l)
			}
			if video && s == "Steps" {
				fromVideo++
			}
			switch {
			case video:
			case web && s == "Steps":
			default:
				first, _, _ := strings.Cut(it.Text, "\n")
				want := "\"exact words\" [MM:SS] or a frame name"
				if s == "Steps" {
					want += " (or a public URL that fills a gap the video leaves)"
				}
				v.fail("evidence", fmt.Sprintf("%s:%d", sp, it.Line),
					"%s item needs an indented %s line with %s: %s", s, SourcePrefix, want, strings.TrimSpace(first))
			}
		}
	}
	if n := len(d.Items["Steps"]); n > 0 && fromVideo*2 <= n {
		v.fail("evidence", sp, "only %d of %d steps cite the video; most steps must come from it (URLs only fill gaps)", fromVideo, n)
	}
	// allowlist: citations only where Strip removes them
	if _, body, err := SplitFrontmatter(Strip(data)); err == nil {
		if c := citation.FindString(string(body)); c != "" {
			v.fail("citation-placement", sp, "%q is outside a %s line or Evidence field; the installed skill would carry it", c, SourcePrefix)
		}
	}
	v.speech(sp, d.Text, d.BodyLine, m.Segments)

	refs := uniq(core.FrameNamePattern.FindAllString(d.Text, -1))
	have := map[string]bool{}
	for _, f := range m.Frames {
		have[strings.TrimSuffix(path.Base(f.File), ".jpg")] = true
	}
	for _, r := range refs {
		if !have[r] {
			v.fail("frame-refs", sp, "%s is cited but not in manifest.json", r)
		}
	}
	if len(m.Frames) > 0 && len(refs) == 0 {
		v.fail("frame-refs", sp, "the video has %d frames but the skill cites none (write frame_MMmSSs where a slide or screen supports a point)", len(m.Frames))
	}
	v.speaker(sp, d.Meta.Metadata.Speaker)
	v.evals(d)
}

// evals checks skill/evals.md: the skill was tried on at least MinEvals
// tasks, each answered without and with it and scored against the Checks.
func (v *verifier) evals(d Skill) {
	ep := v.p(EvalsFile)
	data, err := fs.ReadFile(v.root, ep)
	if err != nil {
		v.fail("evals", ep, "missing; test the skill on %d or more tasks and record them from references/evals_template.md", MinEvals)
		return
	}
	e, err := ParseEvals(data)
	if err != nil {
		v.fail("evals", ep, "%v", err)
		return
	}
	if e.Meta.Skill != d.Meta.Name {
		v.fail("evals", ep, "frontmatter skill %q does not match SKILL.md name %q", e.Meta.Skill, d.Meta.Name)
	}
	positive, negative := 0, 0
	for _, t := range e.Tasks {
		where := fmt.Sprintf("%s:%d (## %s)", ep, t.Line, t.Heading)
		for _, f := range []string{"Task", "Should use", "Picked"} {
			if strings.TrimSpace(t.Fields[f]) == "" {
				v.fail("evals", where, "- %s: is missing or empty", f)
			}
		}
		use, ok := ShouldUse(t)
		picked, ok2 := yesNo(t.Fields["Picked"])
		if !ok || !ok2 {
			v.fail("evals", where, "Should use and Picked must start with yes or no")
			continue
		}
		if picked != use {
			v.fail("trigger", where, "Should use is %v but the description test picked %v; fix the description or When to use", yn(use), yn(picked))
		}
		if !use {
			negative++
			continue
		}
		positive++
		for _, f := range ScoredEvalFields {
			if strings.TrimSpace(t.Fields[f]) == "" {
				v.fail("evals", where, "- %s: is missing or empty", f)
			}
		}
		_, without, ok1 := Score(t.Fields["Without skill"])
		_, with, ok2 := Score(t.Fields["With skill"])
		if !ok1 || !ok2 {
			v.fail("evals", where, "Without skill and With skill must start with a score met/total, e.g. 2/3")
		} else if without != with {
			v.fail("evals", where, "both runs must be scored on the same checks: totals %d and %d differ", without, with)
		}
	}
	if positive < MinEvals {
		v.fail("evals", ep, "needs at least %d tasks with Should use: yes, found %d", MinEvals, positive)
	}
	if negative < MinNegativeEvals {
		v.fail("evals", ep, "needs at least %d task with Should use: no (a request the skill must not be picked for), found %d", MinNegativeEvals, negative)
	}
}

func yn(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (v *verifier) meta(sp string, meta SkillMeta, m core.Manifest) {
	name := meta.Name
	switch {
	case !skillName.MatchString(name):
		v.fail("skill-meta", sp, "name %q must be lowercase kebab-case (a-z, 0-9, single hyphens)", name)
	case len(name) > MaxSkillName:
		v.fail("skill-meta", sp, "name is %d characters; at most %d", len(name), MaxSkillName)
	case ReservedSkillNames[name]:
		v.fail("skill-meta", sp, "name %q is reserved", name)
	}
	desc := strings.TrimSpace(meta.Description)
	if desc == "" {
		v.fail("skill-meta", sp, "description is empty; say what the skill does and when to use it")
	} else if n := utf8.RuneCountInString(desc); n > MaxSkillDescription {
		v.fail("skill-meta", sp, "description is %d characters; at most %d", n, MaxSkillDescription)
	}
	if meta.Metadata.VideoID != m.Video.ID {
		v.fail("skill-meta", sp, "metadata.video_id %q does not match manifest.json %q", meta.Metadata.VideoID, m.Video.ID)
	}
	if !strings.HasPrefix(meta.Metadata.Source, "https://") && !strings.HasPrefix(meta.Metadata.Source, "http://") {
		v.fail("skill-meta", sp, "metadata.source must be the video URL")
	}
}

func (v *verifier) principles(sp string, d Skill) {
	if n := len(d.Principles); n < 1 || n > MaxPrinciples {
		v.fail("principles", sp, "## Principles needs 1 to %d ### principles, found %d", MaxPrinciples, n)
	}
	for _, p := range d.Principles {
		where := fmt.Sprintf("%s:%d (### %s)", sp, p.Line, p.Heading)
		for _, f := range PrincipleFields {
			if strings.TrimSpace(p.Fields[f]) == "" {
				v.fail("principle-fields", where, "- %s: is missing or empty", f)
			}
		}
		belief := strings.Trim(strings.TrimSpace(p.Fields["Belief"]), "「」“”\"")
		if n := width(belief); n > MaxBeliefWidth {
			v.fail("belief-length", where, "Belief is %d wide; a proverb is at most %d (about 40 Japanese characters or 15 English words)", n, MaxBeliefWidth)
		}
		if e := p.Fields["Evidence"]; strings.TrimSpace(e) != "" && !speechRe.MatchString(e) {
			v.fail("quote", where, "Evidence must quote the speaker verbatim as \"...\" [MM:SS] (timestamp right after the quote)")
		}
	}
}

// speech checks every quote written as "..." [MM:SS] anywhere in the text:
// the words must be in the transcript, within QuoteWindowSec of that
// timestamp. A quote without a timestamp right after it is read as on-screen
// text and not checked. This is what stops invented quotes.
func (v *verifier) speech(p, text string, bodyLine int, segs []core.Segment) {
	full, starts := joinNormalized(segs)
	for i, line := range strings.Split(text, "\n") {
		for _, m := range speechRe.FindAllStringSubmatch(line, -1) {
			q := m[1] + m[2] + m[3]
			where := fmt.Sprintf("%s:%d", p, bodyLine+i)
			ts, ok := core.ParseTS(m[4])
			if !ok {
				v.fail("quote", where, "bad timestamp [%s]", m[4])
				continue
			}
			nq := core.NormalizeForMatch(q)
			if utf8.RuneCountInString(nq) < 4 {
				v.fail("quote", where, "quote %q is too short to check", q)
				continue
			}
			idx := strings.Index(full, nq)
			if idx < 0 {
				v.fail("quote", where, "quote %q is not in the transcript (quote the spoken language word for word)", q)
				continue
			}
			if w, _ := joinNormalized(window(segs, ts)); !strings.Contains(w, nq) {
				seg := sort.SearchInts(starts, idx+1) - 1
				v.fail("quote", where, "quote %q is at [%s] in the transcript, not near [%s]", q, core.FormatTS(segs[max(seg, 0)].Start), m[4])
			}
		}
	}
}

func width(s string) int {
	n := 0
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0x3000 && r <= 0x303F) {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func joinNormalized(segs []core.Segment) (string, []int) {
	var b strings.Builder
	starts := make([]int, len(segs))
	for i, s := range segs {
		starts[i] = b.Len()
		b.WriteString(core.NormalizeForMatch(s.Text))
	}
	return b.String(), starts
}

func window(segs []core.Segment, t float64) []core.Segment {
	var out []core.Segment
	for _, s := range segs {
		if s.End >= t-QuoteWindowSec && s.Start <= t+QuoteWindowSec {
			out = append(out, s)
		}
	}
	return out
}

func (v *verifier) speaker(sp, slug string) {
	if !core.SlugPattern.MatchString(slug) {
		v.fail("speaker", sp, "metadata.speaker must be a slug naming speakers/<slug>.md, got %q", slug)
		return
	}
	p := path.Join("speakers", slug+".md")
	data, err := fs.ReadFile(v.root, p)
	if err != nil {
		v.fail("speaker", p, "missing; write it from the yt-learn skill's references/speaker_template.md")
		return
	}
	var m SpeakerMeta
	if _, err := ParseMeta(data, &m); err != nil {
		v.fail("speaker", p, "%v", err)
		return
	}
	if m.Type != "speaker" || strings.TrimSpace(m.Name) == "" {
		v.fail("speaker", p, "frontmatter needs type: speaker and a name")
	}
	n := 0
	for _, s := range m.Sources {
		if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
			n++
		}
	}
	if n == 0 {
		v.fail("speaker", p, "sources must list at least one URL that backs the profile (no unsourced facts)")
	}
}

func (v *verifier) index() {
	want, err := BuildIndex(v.root)
	if err != nil {
		v.fail("index", IndexFile, "cannot build: %v", err)
		return
	}
	got, err := fs.ReadFile(v.root, IndexFile)
	if err != nil || !bytes.Equal(got, want) {
		v.fail("index", IndexFile, "out of date; run `ytl index`")
	}
}

func uniq(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}
