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
	for _, s := range []string{"## Skills (1)", "[ship-small-every-week](2026-11-28_ship-small-every-week/skill/SKILL.md)", "[Sample Speaker](speakers/sample-speaker.md) | 1 |"} {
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
		{"invented quote in a step", "quote", edit(sk, "3. Ship it without waiting for approval nobody owns: 「nobody is coming to give it to you」 [01:05].", "3. Ship it: \"approval is overrated\" [01:05].")},
		{"quote with timestamp not right after it", "evidence", edit(sk, "3. Ship it without waiting for approval nobody owns: 「nobody is coming to give it to you」 [01:05].", "3. Ship it: 「nobody is coming to give it to you」 as said at [01:05].")},
		{"step without evidence", "evidence", edit(sk, "4. Next week, compare the result with what you wrote in the log (frame_00m14s), then pick the next slice.", "4. Next week, compare the result with what you wrote; see [03:00].")},
		{"step evidence only in a following item", "evidence", edit(sk, "1. Cut the work to a slice that can ship within this week, and write it as one row\n   of a weekly shipping log like frame_00m14s.", "1. Cut the work to a slice that can ship within this week.")},
		{"pitfall without evidence", "evidence", edit(sk, "- Waiting for permission that no one is going to give (frame_01m10s).", "- Waiting for permission that no one is going to give.")},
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
		{"sections out of order", "skill-sections", func(m fstest.MapFS) {
			s := string(m[folder+"/"+sk].Data)
			s = strings.Replace(s, "## Checks", "## TMP", 1)
			s = strings.Replace(s, "## When to use", "## Checks", 1)
			s = strings.Replace(s, "## TMP", "## When to use", 1)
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
		{"cites a frame that does not exist", "frame-refs", edit(sk, "(frame_01m10s)", "(frame_09m09s)")},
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
		"quote with timestamp not right after it": "cites nothing",
		"reserved skill name":                     "reserved",
		"empty description":                       "description is empty",
		"description too long":                    "at most 1024",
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
	if n := len(d.Items["Steps"]); n != 4 || !strings.Contains(d.Items["Steps"][0].Text, "frame_00m14s") {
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
