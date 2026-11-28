package library

import (
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

var update = flag.Bool("update", false, "rewrite testdata/lib/_INDEX.md")

const lib = "testdata/lib"
const folder = "2026-11-28_ship-small-every-week"

func loadLib(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	err := filepath.WalkDir(lib, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(lib, p)
		m[filepath.ToSlash(rel)] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestIndexGolden(t *testing.T) {
	got, err := BuildIndex(os.DirFS(lib))
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join(lib, IndexFile)
	if *update {
		os.WriteFile(golden, got, 0o644)
	}
	want, _ := os.ReadFile(golden)
	if string(got) != string(want) {
		t.Errorf("BuildIndex =\n%s\nwant (go test -update to accept)\n%s", got, want)
	}
	for _, s := range []string{"## Skills (1)", "[ship-small-every-week](2026-11-28_ship-small-every-week/skill/SKILL.md)", "[Sample Speaker](speakers/sample-speaker.md) | 1 |", "| 4/4 vs 1/4 |"} {
		if !strings.Contains(string(got), s) {
			t.Errorf("index lacks %q", s)
		}
	}
}

func TestValidLibraryPasses(t *testing.T) {
	if got := Verify(loadLib(t), folder); len(got) != 0 {
		for _, f := range got {
			t.Error(f)
		}
	}
}

func edit(file, old, new string) func(fstest.MapFS) {
	return func(m fstest.MapFS) {
		p := folder + "/" + file
		if strings.HasPrefix(file, "/") {
			p = file[1:]
		}
		s := string(m[p].Data)
		if !strings.Contains(s, old) {
			panic("fixture lacks " + old)
		}
		m[p] = &fstest.MapFile{Data: []byte(strings.Replace(s, old, new, 1))}
	}
}

func add(p, data string) func(fstest.MapFS) {
	return func(m fstest.MapFS) { m[p] = &fstest.MapFile{Data: []byte(data)} }
}

const sk = "skill/SKILL.md"

func TestVerifyCatchesEachDefect(t *testing.T) {
	cases := []struct {
		name  string
		check string
		mut   func(fstest.MapFS)
	}{
		{"invented quote", "quote", edit(sk, "「nobody is coming to give it to you」 [01:05];", "「nobody will ever help you」 [01:05];")},
		{"quote far from its timestamp", "quote", edit(sk, "every single week.\" [00:12]", "every single week.\" [02:30]")},
		{"evidence paraphrased", "quote", edit(sk, "- Evidence: 「nobody is coming to give it to you」 [01:05]; frame_01m10s is an empty waiting room.", "- Evidence: nobody is coming.")},
		{"invented quote in a step", "quote", edit(sk, "   Source: 「nobody is coming to give it to you」 [01:05]", "   Source: \"approval is overrated\" [01:05]")},
		{"quote with timestamp not right after it", "evidence", edit(sk, "   Source: 「nobody is coming to give it to you」 [01:05]", "   Source: 「nobody is coming to give it to you」 as said at [01:05]")},
		{"step without Source line", "evidence", edit(sk, "4. Next week, compare the result with what you wrote in the log, then pick the next slice.\n   Source: frame_00m14s\n", "4. Next week, compare the result with what you wrote in the log, then pick the next slice.\n")},
		{"citation inline in a step", "citation-placement", edit(sk, "2. Before shipping, write down what you expect to happen.", "2. Before shipping, write down what you expect to happen, as in frame_00m14s.")},
		{"pitfall without Source line", "evidence", edit(sk, "- Waiting for permission that no one is going to give.\n  Source: frame_01m10s\n", "- Waiting for permission that no one is going to give.\n")},
		{"timestamp inline in a check", "citation-placement", edit(sk, "- Something shipped this week, and it has a row in the log.", "- Something shipped this week [00:12], and it has a row in the log.")},
		{"Source line with nothing cited", "evidence", edit(sk, "  Source: frame_01m10s", "  Source: the waiting room photo")},
		{"evals missing", "evals", func(m fstest.MapFS) { delete(m, folder+"/skill/evals.md") }},
		{"one eval task", "evals", func(m fstest.MapFS) {
			s := string(m[folder+"/skill/evals.md"].Data)
			m[folder+"/skill/evals.md"] = &fstest.MapFile{Data: []byte(s[:strings.Index(s, "## Waiting for sign-off")])}
		}},
		{"eval without score", "evals", edit("skill/evals.md", "- With skill: 2/2. Published", "- With skill: good. Published")},
		{"eval scored on different checks", "evals", edit("skill/evals.md", "- Without skill: 1/2.", "- Without skill: 1/3.")},
		{"eval missing a run", "evals", edit("skill/evals.md", "- Without skill: 0/2. Suggested a two-week hardening sprint; no slice, no written expectation.\n", "")},
		{"evals for another skill", "evals", edit("skill/evals.md", "skill: ship-small-every-week", "skill: other")},
		{"unexpected file in skill besides evals", "layout", add(folder+"/skill/notes.md", "x")},
		{"missing principle field", "principle-fields", edit(sk, "- Fails when: the permission itself matters, as with legal or safety sign-off.\n", "")},
		{"no principles", "principles", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			i, j := strings.Index(s, "### Shipping"), strings.Index(s, "## Steps")
			m[folder+"/"+sk] = &fstest.MapFile{Data: []byte(s[:i] + s[j:])}
		}},
		{"belief is an essay", "belief-length", edit(sk, "- Belief: Whoever waits never gets a turn",
			"- Belief: People generally tend to wait for social approval, which is structurally never given, so acting first is rational")},
		{"Japanese belief is an essay", "belief-length", edit(sk, "- Belief: Whoever waits never gets a turn",
			"- Belief: 人は社会的な承認を待つ傾向があるが、その承認は構造的に与えられないため、主体的に行動を始めることが合理的な戦略である")},
		{"section missing", "skill-sections", edit(sk, "## Pitfalls\n", "")},
		{"example empty", "example", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			i, j := strings.Index(s, "The user says:"), strings.Index(s, "## Pitfalls")
			m[folder+"/"+sk] = &fstest.MapFile{Data: []byte(s[:i] + s[j:])}
		}},
		{"most steps from the web", "evidence", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			for _, src := range []string{"   Source: frame_00m14s\n2.", "   Source: \"Failure is just data if you write down what you expected.\" [02:10]\n3."} {
				s = strings.Replace(s, src, "   Source: https://example.com/docs/x\n"+src[len(src)-2:], 1)
			}
			m[folder+"/"+sk] = &fstest.MapFile{Data: []byte(s)}
		}},
		{"pitfall from the web", "evidence", edit(sk, "  Source: frame_01m10s", "  Source: https://example.com/docs/waiting")},
		{"no negative eval", "evals", func(m fstest.MapFS) {
			s := string(m[folder+"/skill/evals.md"].Data)
			m[folder+"/skill/evals.md"] = &fstest.MapFile{Data: []byte(s[:strings.Index(s, "## A release that needs legal sign-off")])}
		}},
		{"skill picked when it should not be", "trigger", edit("skill/evals.md", "- Picked: no", "- Picked: yes")},
		{"skill missed when it should be used", "trigger", edit("skill/evals.md", "- Should use: yes\n- Picked: yes", "- Should use: yes\n- Picked: no")},
		{"should use not yes or no", "evals", edit("skill/evals.md", "- Should use: no. A failure", "- Should use: maybe. A failure")},
		{"goal empty", "goal", edit(sk, "The user ships one small slice of their stalled work this week and learns from\nthe result by comparing it with what they expected.\n", "")},
		{"sections out of order", "skill-sections", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			s = strings.Replace(s, "## Checks", "## TMP", 1)
			s = strings.Replace(s, "## Goal", "## Checks", 1)
			s = strings.Replace(s, "## TMP", "## Goal", 1)
			m[folder+"/"+sk] = &fstest.MapFile{Data: []byte(s)}
		}},
		{"checks empty", "skill-sections", edit(sk, "- Something shipped this week, and it has a row in the log.\n- Each row has an expectation written before shipping and a result written after.\n", "")},
		{"bad skill name", "skill-meta", edit(sk, "name: ship-small-every-week", "name: Ship_Small")},
		{"reserved skill name", "skill-meta", edit(sk, "name: ship-small-every-week", "name: yt-learn")},
		{"empty description", "skill-meta", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			i, j := strings.Index(s, "description: >"), strings.Index(s, "metadata:")
			m[folder+"/"+sk] = &fstest.MapFile{Data: []byte(s[:i] + "description: \"\"\n" + s[j:])}
		}},
		{"description too long", "skill-meta", edit(sk, "  ship more often.", "  ship more often. "+strings.Repeat("x", MaxSkillDescription))},
		{"video id mismatch", "skill-meta", edit(sk, "video_id: example0001", "video_id: zzz")},
		{"source is not a URL", "skill-meta", edit(sk, "source: https://example.com/videos/example0001", "source: the talk")},
		{"frames ignored", "frame-refs", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			s = strings.ReplaceAll(s, "frame_00m14s", "the slide")
			s = strings.ReplaceAll(s, "frame_01m10s", "the photo")
			m[folder+"/"+sk] = &fstest.MapFile{Data: []byte(s)}
		}},
		{"cites a frame that does not exist", "frame-refs", edit(sk, "  Source: frame_01m10s", "  Source: frame_09m09s")},
		{"skill missing", "skill", func(m fstest.MapFS) { delete(m, folder+"/"+sk) }},
		{"unexpected file in folder", "layout", add(folder+"/notes.txt", "x")},
		{"old analysis file", "layout", add(folder+"/analysis.md", "x")},
		{"unexpected file in skill", "layout", add(folder+"/skill/notes.md", "x")},
		{"unexpected file in frames", "layout", add(folder+"/frames/extra.png", "x")},
		{"frame not in manifest", "layout", add(folder+"/frames/frame_02m00s.jpg", "x")},
		{"speaker without sources", "speaker", edit("/speakers/sample-speaker.md", "sources:\n  - https://example.com/sample-speaker/about\n", "")},
		{"speaker file missing", "speaker", func(m fstest.MapFS) { delete(m, "speakers/sample-speaker.md") }},
		{"index edited by hand", "index", edit("/_INDEX.md", "| 1 |", "| 2 |")},
		{"manifest missing", "manifest", func(m fstest.MapFS) { delete(m, folder+"/manifest.json") }},
		{"folder named after raw id", "folder-name", func(m fstest.MapFS) {
			for k, v := range m {
				if strings.HasPrefix(k, folder+"/") {
					delete(m, k)
					m["2026-11-28_Example0001"+k[len(folder):]] = v
				}
			}
		}},
	}
	// Where a check has several causes, the finding must name the right one.
	msgs := map[string]string{
		"invented quote":                          "not in the transcript",
		"invented quote in a step":                "not in the transcript",
		"quote far from its timestamp":            "is at [00:12] in the transcript",
		"evidence paraphrased":                    "Evidence must quote",
		"quote with timestamp not right after it": "Source: line",
		"Source line with nothing cited":          "Source: line",
		"eval without score":                      "must start with a score",
		"eval scored on different checks":         "totals 3 and 2 differ",
		"eval missing a run":                      "- Without skill: is missing",
		"evals for another skill":                 "does not match",
		"one eval task":                           "at least 2",
		"no negative eval":                        "Should use: no",
		"most steps from the web":                 "most steps must come from it",
		"pitfall from the web":                    "Pitfalls item needs",
		"should use not yes or no":                "yes or no",
		"reserved skill name":                     "reserved",
		"empty description":                       "description is empty",
		"description too long":                    "at most 1024",
		"sections out of order":                   "in this order",
		"checks empty":                            "## Checks has no list items",
		"frames ignored":                          "cites none",
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := loadLib(t)
			c.mut(m)
			name := folder
			if c.check == "folder-name" {
				name = "2026-11-28_Example0001"
			}
			got := Verify(m, name)
			for _, f := range got {
				if f.Check == c.check && strings.Contains(f.Msg, msgs[c.name]) {
					return
				}
			}
			t.Errorf("no %q finding saying %q; got %v", c.check, msgs[c.name], got)
		})
	}
}

func TestParseSkill(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join(lib, folder, "skill", "SKILL.md"))
	d, err := ParseSkill(data)
	if err != nil {
		t.Fatal(err)
	}
	if d.Meta.Name != "ship-small-every-week" || d.Meta.Metadata.Speaker != "sample-speaker" || !strings.HasPrefix(d.Meta.Description, "Plan and run") {
		t.Errorf("meta = %+v", d.Meta)
	}
	if len(d.Principles) != 2 || d.Principles[1].Heading != "Permission does not come" || d.Principles[0].Fields["Belief"] != "You learn faster by shipping than by thinking" {
		t.Fatalf("principles = %+v", d.Principles)
	}
	if !strings.Contains(d.Principles[0].Fields["Evidence"], "WEEKLY SHIPPING LOG") {
		t.Errorf("continuation line not joined: %q", d.Principles[0].Fields["Evidence"])
	}
	if n := len(d.Items["Steps"]); n != 5 || !strings.Contains(d.Items["Steps"][0].Text, "frame_00m14s") {
		t.Errorf("steps = %+v", d.Items["Steps"])
	}
}

func TestIndexListsNewestFirst(t *testing.T) {
	m := loadLib(t)
	older := "2026-10-01_older-talk"
	m[older+"/manifest.json"] = &fstest.MapFile{Data: []byte(`{"schema_version":1,"video":{"id":"old11111111","title":"Older Talk"}}`)}
	m["2026-12-01_newer-talk/manifest.json"] = &fstest.MapFile{Data: []byte(`{"schema_version":1,"video":{"id":"new11111111","title":"Newer Talk"}}`)}
	got, err := BuildIndex(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	a, b, c := strings.Index(s, "Newer Talk"), strings.Index(s, "Ship Small Every Week"), strings.Index(s, "Older Talk")
	if a < 0 || b < 0 || c < 0 || !(a < b && b < c) {
		t.Errorf("rows not newest first:\n%s", s)
	}
	if !strings.Contains(s, "| (not written yet) |") {
		t.Errorf("a fetched video without a skill is not listed as such:\n%s", s)
	}
}

func TestStripLeavesNoCitations(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join(lib, folder, "skill", "SKILL.md"))
	out := Strip(data)
	_, body, err := SplitFrontmatter(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"Source:", "Evidence:", "frame_", "[00:", "[01:", "[02:", "WEEKLY SHIPPING LOG", "example.com/docs"} {
		if strings.Contains(string(body), bad) {
			t.Errorf("installed skill still carries %q:\n%s", bad, body)
		}
	}
	d, err := ParseSkill(out)
	if err != nil || d.Meta.Name != "ship-small-every-week" || d.Meta.Metadata.VideoID != "example0001" {
		t.Fatalf("stripped skill lost its frontmatter: %+v %v", d.Meta, err)
	}
	if len(d.Items["Steps"]) != 5 || len(d.Items["Pitfalls"]) != 2 || len(d.Principles) != 2 || d.Principles[0].Fields["Holds when"] == "" {
		t.Errorf("stripped skill lost content: %d steps, %d pitfalls, principles %+v", len(d.Items["Steps"]), len(d.Items["Pitfalls"]), d.Principles)
	}
	if !strings.Contains(string(body), "what ships, the date, what you expect.") {
		t.Errorf("continuation line of a step dropped:\n%s", body)
	}
	if strings.Contains(string(body), "\n\n\n") {
		t.Errorf("blank lines left where citations were:\n%s", body)
	}
}

func TestCoverage(t *testing.T) {
	m := loadLib(t)
	gaps, err := Coverage(m, folder)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("fixture cites every part, got %v %v", gaps, err)
	}
	// drop every citation of 02:10, the only speech after 02:00
	p := folder + "/" + sk
	m[p] = &fstest.MapFile{Data: []byte(strings.ReplaceAll(string(m[p].Data), `"Failure is just data if you write down what you expected." [02:10]`, "frame_00m14s"))}
	gaps, _ = Coverage(m, folder)
	if len(gaps) != 1 || gaps[0].Start != 120 || !strings.HasPrefix(gaps[0].Preview, "Failure is just data") {
		t.Fatalf("gaps = %v, want the block from 02:00", gaps)
	}
	// with chapters, gaps are named after them
	mp := folder + "/manifest.json"
	m[mp] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[mp].Data), `"segments"`, `"chapters": [{"start": 0, "end": 100, "title": "Ship"}, {"start": 100, "end": 0, "title": "Learn from failure"}], "segments"`, 1))}
	gaps, _ = Coverage(m, folder)
	if len(gaps) != 1 || gaps[0].Title != "Learn from failure" || gaps[0].End != 150 {
		t.Fatalf("gaps = %v, want chapter Learn from failure to 02:30", gaps)
	}
}
