package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/yt-larn/internal/library"
)

// The skill text and the verifier must name the same sections and fields;
// otherwise an agent following SKILL.md writes files that verify rejects.
func TestSkillMatchesVerifier(t *testing.T) {
	tmpl, _ := Files.ReadFile("references/skill_template.md")
	doc, _ := Files.ReadFile("SKILL.md")
	d, err := library.ParseSkill(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(d.Sections, ",") != strings.Join(library.SkillSections, ",") {
		t.Errorf("template sections %v, verifier wants %v", d.Sections, library.SkillSections)
	}
	if len(d.Principles) == 0 {
		t.Fatal("template has no ### principle under ## Principles")
	}
	for _, p := range d.Principles {
		for _, f := range library.PrincipleFields {
			if _, ok := p.Fields[f]; !ok {
				t.Errorf("template principle %q lacks field - %s:", p.Heading, f)
			}
		}
	}
	for _, s := range library.SkillSections {
		if !strings.Contains(string(doc), "| "+s+" |") {
			t.Errorf("SKILL.md section table lacks %s", s)
		}
	}
	for _, f := range library.PrincipleFields {
		if !strings.Contains(string(doc), "| "+f+" |") {
			t.Errorf("SKILL.md field table lacks %s", f)
		}
	}
	if d.Meta.Metadata.Source == "" || d.Meta.Metadata.VideoID == "" || d.Meta.Metadata.Speaker == "" {
		t.Errorf("template metadata lacks source, video_id or speaker: %+v", d.Meta.Metadata)
	}
	var meta library.SkillMeta
	if _, err := library.ParseMeta(doc, &meta); err != nil || meta.Name != Name {
		t.Errorf("SKILL.md frontmatter name = %q (%v), want %s", meta.Name, err, Name)
	}
	ev, err := Files.ReadFile("references/evals_template.md")
	if err != nil {
		t.Fatal(err)
	}
	e, err := library.ParseEvals(ev)
	if err != nil || len(e.Tasks) == 0 {
		t.Fatalf("evals template has no ## task: %v", err)
	}
	for _, f := range library.EvalFields {
		if _, ok := e.Tasks[0].Fields[f]; !ok {
			t.Errorf("evals template lacks field - %s:", f)
		}
	}
	for _, s := range []string{"`" + library.SourcePrefix + "`", "references/audit.md", "references/evals_template.md", library.EvalsFile, "ytl skill show", "Grade blind", "Trigger", "Never audit the skill yourself", "a fresh subagent", "## 8. Install, then report", "ytl skill install \"<dir>\"    #"} {
		if !strings.Contains(string(doc), s) {
			t.Errorf("SKILL.md never mentions %s", s)
		}
	}
	if !strings.Contains(string(tmpl), "   "+library.SourcePrefix) {
		t.Errorf("skill template has no indented %s line", library.SourcePrefix)
	}
	if !library.ReservedSkillNames[Name] {
		t.Errorf("%s is not reserved, so a generated skill could replace it", Name)
	}
}

func TestInstallWritesAllFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), Name)
	if err := Install(dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"SKILL.md", "references/skill_template.md", "references/speaker_template.md", "references/evals_template.md", "references/audit.md"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(err)
		}
	}
}

func TestInstallRemovesFilesThatNoLongerShip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), Name)
	os.MkdirAll(filepath.Join(dir, "references"), 0o755)
	stale := filepath.Join(dir, "references", "analysis_template.md")
	os.WriteFile(stale, []byte("old"), 0o644)
	if err := Install(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("template from an earlier version kept; an agent would follow it")
	}
}

func generated(name, videoID string) []byte {
	return []byte("---\nname: " + name + "\ndescription: d\nmetadata:\n  video_id: " + videoID + "\n---\n# T\n")
}

func TestInstallGenerated(t *testing.T) {
	skills := t.TempDir()
	dir, err := InstallGenerated(generated("ship-weekly", "v1"), skills, false)
	if err != nil || dir != filepath.Join(skills, "ship-weekly") {
		t.Fatalf("install = %s, %v", dir, err)
	}
	// reinstalling the skill made from the same video replaces it
	if _, err := InstallGenerated(generated("ship-weekly", "v1"), skills, false); err != nil {
		t.Errorf("reinstall from the same video refused: %v", err)
	}
	// a skill of the same name from another video, or written by hand, is kept
	if _, err := InstallGenerated(generated("ship-weekly", "v2"), skills, false); err == nil {
		t.Error("replaced a skill made from another video without --force")
	}
	own := filepath.Join(skills, "my-own")
	os.MkdirAll(own, 0o755)
	os.WriteFile(filepath.Join(own, "notes.md"), []byte("mine"), 0o644)
	if _, err := InstallGenerated(generated("my-own", "v1"), skills, false); err == nil {
		t.Error("installed over a folder the user made")
	}
	if _, err := InstallGenerated(generated("ship-weekly", "v2"), skills, true); err != nil {
		t.Errorf("--force refused: %v", err)
	}
	for _, bad := range []string{"yt-learn", "../escape"} {
		if _, err := InstallGenerated(generated(bad, "v1"), skills, true); err == nil {
			t.Errorf("installed a skill named %q", bad)
		}
	}
}
