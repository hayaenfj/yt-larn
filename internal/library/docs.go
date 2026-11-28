// Package library reads the library (video folders with their generated
// skills, and speaker profiles), verifies it and builds _INDEX.md. It works
// on an fs.FS rooted at the library, so tests run on in-memory trees.
package library

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// SkillFile is where the skill made from a video is written, inside its folder.
const SkillFile = "skill/SKILL.md"

// SkillSections are the ## headings every generated SKILL.md has, in this order.
var SkillSections = []string{"When to use", "Principles", "Steps", "Pitfalls", "Checks"}

// PrincipleFields are the fields of each ### principle under ## Principles.
var PrincipleFields = []string{"Belief", "Evidence", "Holds when", "Fails when"}

// EvidenceSections are the sections whose every list item must cite the video.
var EvidenceSections = []string{"Steps", "Pitfalls"}

// MaxPrinciples is how many beliefs a skill may carry.
const MaxPrinciples = 3

// MaxBeliefWidth is the longest allowed Belief, counting a wide (CJK)
// character as 2 and any other as 1: about 40 Japanese characters or a
// 15-word English sentence. It must read like a proverb.
const MaxBeliefWidth = 80

// MaxSkillName and MaxSkillDescription follow the Agent Skills format.
const (
	MaxSkillName        = 64
	MaxSkillDescription = 1024
)

// SkillMeta is the frontmatter of a generated SKILL.md. name and description
// are what Claude Code and Codex read; metadata ties the skill to its video.
type SkillMeta struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Metadata    struct {
		Source  string `yaml:"source"`
		VideoID string `yaml:"video_id"`
		Speaker string `yaml:"speaker"`
	} `yaml:"metadata"`
}

// SpeakerMeta is the frontmatter of speakers/<slug>.md.
type SpeakerMeta struct {
	Type    string   `yaml:"type"`
	Name    string   `yaml:"name"`
	Sources []string `yaml:"sources"`
}

// Item is one top-level list item with its indented continuation lines.
type Item struct {
	Line int // line number in the file
	Text string
}

// Principle is one ### block under ## Principles.
type Principle struct {
	Heading string
	Line    int
	Fields  map[string]string
}

// Skill is a parsed generated SKILL.md.
type Skill struct {
	Meta       SkillMeta
	Title      string            // the # heading
	Sections   []string          // ## headings in order of appearance
	Items      map[string][]Item // section name -> its top-level list items
	Principles []Principle
	Text       string
	BodyLine   int // line number of the first body line in the file
}

// SplitFrontmatter separates a leading --- YAML block from the body.
func SplitFrontmatter(data []byte) (front, body []byte, err error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return nil, data, fmt.Errorf("no frontmatter: the file must start with a --- line")
	}
	rest := data[4:]
	end := bytes.Index(rest, []byte("\n---\n"))
	if end < 0 {
		if bytes.HasSuffix(rest, []byte("\n---")) {
			return rest[:len(rest)-4], nil, nil
		}
		return nil, data, fmt.Errorf("frontmatter is not closed by a --- line")
	}
	return rest[:end], rest[end+5:], nil
}

// ParseMeta decodes the frontmatter of data into v and returns the body.
func ParseMeta(data []byte, v any) ([]byte, error) {
	front, body, err := SplitFrontmatter(data)
	if err != nil {
		return body, err
	}
	if err := yaml.Unmarshal(front, v); err != nil {
		return body, fmt.Errorf("frontmatter: %w", err)
	}
	return body, nil
}

var (
	topItem = regexp.MustCompile(`^(?:[-*]|\d+[.)])\s+\S`)
	fieldRe = regexp.MustCompile(`^[-*]\s+(?:\*\*)?([^:：*]+?)(?:\*\*)?\s*[:：]\s*(.*)$`)
)

// ParseSkill parses a generated SKILL.md. Frontmatter errors are returned;
// body problems are left for Verify to report.
func ParseSkill(data []byte) (Skill, error) {
	d := Skill{Items: map[string][]Item{}}
	body, err := ParseMeta(data, &d.Meta)
	d.Text = string(body)
	d.BodyLine = 1 + strings.Count(string(data[:len(data)-len(body)]), "\n")
	if err != nil {
		return d, err
	}
	cur := ""
	var pr *Principle
	lastField := ""
	for i, line := range strings.Split(d.Text, "\n") {
		n := d.BodyLine + i
		switch {
		case strings.HasPrefix(line, "# ") && d.Title == "":
			d.Title = strings.TrimSpace(line[2:])
			continue
		case strings.HasPrefix(line, "## "):
			h := strings.TrimSpace(line[3:])
			d.Sections = append(d.Sections, h)
			cur, pr, lastField = "", nil, ""
			for _, s := range SkillSections {
				if h == s {
					cur = s
				}
			}
			continue
		case strings.HasPrefix(line, "### ") && cur == "Principles":
			d.Principles = append(d.Principles, Principle{Heading: strings.TrimSpace(line[4:]), Line: n, Fields: map[string]string{}})
			pr, lastField = &d.Principles[len(d.Principles)-1], ""
			continue
		case strings.HasPrefix(line, "#"):
			cur, pr = "", nil
			continue
		}
		if cur == "" {
			continue
		}
		cont := strings.TrimSpace(line) != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"))
		if topItem.MatchString(line) {
			d.Items[cur] = append(d.Items[cur], Item{Line: n, Text: line})
		} else if cont && len(d.Items[cur]) > 0 {
			d.Items[cur][len(d.Items[cur])-1].Text += "\n" + line
		}
		if pr == nil {
			continue
		}
		if m := fieldRe.FindStringSubmatch(line); m != nil && isField(m[1]) {
			lastField = strings.TrimSpace(m[1])
			pr.Fields[lastField] = strings.TrimSpace(m[2])
		} else if lastField != "" && cont {
			pr.Fields[lastField] = strings.TrimSpace(pr.Fields[lastField] + " " + strings.TrimSpace(line))
		}
	}
	return d, nil
}

func isField(name string) bool {
	name = strings.TrimSpace(name)
	for _, f := range PrincipleFields {
		if f == name {
			return true
		}
	}
	return false
}
