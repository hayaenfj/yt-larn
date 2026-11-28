// Package library reads the library (video folders with their generated
// skills, and speaker profiles), verifies it and builds _INDEX.md. It works
// on an fs.FS rooted at the library, so tests run on in-memory trees.
package library

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// SkillFile is where the skill made from a video is written, inside its folder.
const SkillFile = "skill/SKILL.md"

// SkillSections are the ## headings every generated SKILL.md has, in this order.
var SkillSections = []string{"Goal", "When to use", "Principles", "Steps", "Example", "Pitfalls", "Checks"}

// PrincipleFields are the fields of each ### principle under ## Principles.
var PrincipleFields = []string{"Belief", "Evidence", "Holds when", "Fails when"}

// EvidenceSections are the sections whose every list item must cite the video.
var EvidenceSections = []string{"Steps", "Pitfalls"}

// SourcePrefix starts the line under a step or pitfall that cites the video.
// Citations (quotes with timestamps, frame names) live only on these lines
// and in the Evidence field, so Strip can drop them for the installed skill.
const SourcePrefix = "Source:"

// Strip returns the skill as installed: Source lines and Evidence fields
// (with their continuation lines) removed. They prove the skill against the
// video while it is made; the agent that uses the skill does not need them.
func Strip(data []byte) []byte {
	front, body, err := SplitFrontmatter(data)
	if err != nil {
		return data
	}
	var out []string
	dropIndent := -1 // drop following lines indented deeper than this
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if dropIndent >= 0 && trimmed != "" && indent > dropIndent {
			continue
		}
		dropIndent = -1
		if strings.HasPrefix(trimmed, SourcePrefix) || strings.HasPrefix(trimmed, "- Evidence:") {
			dropIndent = indent
			continue
		}
		if trimmed == "" && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			continue
		}
		out = append(out, line)
	}
	return []byte("---\n" + string(front) + "\n---\n" + strings.Join(out, "\n"))
}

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

// Block is a heading followed by "- Field: value" lines.
type Block struct {
	Heading string
	Line    int
	Fields  map[string]string
}

// Principle is one ### block under ## Principles.
type Principle = Block

// EvalsFile records how the skill did on test tasks, with and without it.
const EvalsFile = "skill/evals.md"

// EvalFields are the fields of each ## task in evals.md.
var EvalFields = []string{"Task", "Should use", "Picked", "Checks", "Without skill", "With skill"}

// ScoredEvalFields are required only on tasks the skill should be used for.
var ScoredEvalFields = []string{"Checks", "Without skill", "With skill"}

// MinEvals is the fewest tasks the skill should be used for and is scored on;
// MinNegativeEvals is the fewest it should not be picked for.
const (
	MinEvals         = 2
	MinNegativeEvals = 1
)

// ShouldUse reads a task's "Should use" field: yes or no.
func ShouldUse(t Block) (use, ok bool) {
	return yesNo(t.Fields["Should use"])
}

func yesNo(s string) (yes, ok bool) {
	w := strings.ToLower(strings.TrimRight(strings.Fields(s + " x")[0], ".,;:"))
	switch w {
	case "yes":
		return true, true
	case "no":
		return false, true
	}
	return false, false
}

// EvalsMeta is the frontmatter of evals.md.
type EvalsMeta struct {
	Skill string `yaml:"skill"`
}

// Evals is a parsed evals.md.
type Evals struct {
	Meta  EvalsMeta
	Tasks []Block
}

var scoreRe = regexp.MustCompile(`^(\d+)\s*/\s*(\d+)`)

// Score reads a "met/total" score at the start of s, e.g. "3/4. missed X".
func Score(s string) (met, total int, ok bool) {
	m := scoreRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	met, _ = strconv.Atoi(m[1])
	total, _ = strconv.Atoi(m[2])
	return met, total, total > 0 && met <= total
}

// ParseEvals parses evals.md: one ## block per task.
func ParseEvals(data []byte) (Evals, error) {
	var e Evals
	body, err := ParseMeta(data, &e.Meta)
	if err != nil {
		return e, err
	}
	first := 1 + strings.Count(string(data[:len(data)-len(body)]), "\n")
	e.Tasks = parseBlocks(strings.Split(string(body), "\n"), first, "## ", EvalFields)
	return e, nil
}

// parseBlocks reads the blocks that start with a prefix heading ("## ",
// "### ") and their "- Field: value" lines; an indented line continues the
// field above it. Only the given field names are read.
func parseBlocks(lines []string, firstLine int, prefix string, fields []string) []Block {
	var out []Block
	var cur *Block
	last := ""
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			out = append(out, Block{Heading: strings.TrimSpace(line[len(prefix):]), Line: firstLine + i, Fields: map[string]string{}})
			cur, last = &out[len(out)-1], ""
			continue
		}
		if cur == nil {
			continue
		}
		if m := fieldRe.FindStringSubmatch(line); m != nil && slices.Contains(fields, strings.TrimSpace(m[1])) {
			last = strings.TrimSpace(m[1])
			cur.Fields[last] = strings.TrimSpace(m[2])
		} else if last != "" && isContinuation(line) {
			cur.Fields[last] = strings.TrimSpace(cur.Fields[last] + " " + strings.TrimSpace(line))
		}
	}
	return out
}

func isContinuation(line string) bool {
	return strings.TrimSpace(line) != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"))
}

// Skill is a parsed generated SKILL.md.
type Skill struct {
	Meta       SkillMeta
	Title      string            // the # heading
	Sections   []string          // ## headings in order of appearance
	Items      map[string][]Item // section name -> its top-level list items
	Bodies     map[string]string // section name -> its text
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
	d := Skill{Items: map[string][]Item{}, Bodies: map[string]string{}}
	body, err := ParseMeta(data, &d.Meta)
	d.Text = string(body)
	d.BodyLine = 1 + strings.Count(string(data[:len(data)-len(body)]), "\n")
	if err != nil {
		return d, err
	}
	lines := strings.Split(d.Text, "\n")
	cur, prStart, prEnd := "", -1, len(lines)
	for i, line := range lines {
		n := d.BodyLine + i
		switch {
		case strings.HasPrefix(line, "# ") && d.Title == "":
			d.Title = strings.TrimSpace(line[2:])
			continue
		case strings.HasPrefix(line, "## "):
			if cur == "Principles" {
				prEnd = i
			}
			h := strings.TrimSpace(line[3:])
			d.Sections = append(d.Sections, h)
			cur = ""
			if slices.Contains(SkillSections, h) {
				cur = h
			}
			if cur == "Principles" {
				prStart = i + 1
			}
			continue
		case strings.HasPrefix(line, "### ") && cur == "Principles":
			continue
		case strings.HasPrefix(line, "#"):
			cur = ""
			continue
		}
		if cur == "" {
			continue
		}
		d.Bodies[cur] += line + "\n"
		if topItem.MatchString(line) {
			d.Items[cur] = append(d.Items[cur], Item{Line: n, Text: line})
		} else if isContinuation(line) && len(d.Items[cur]) > 0 {
			d.Items[cur][len(d.Items[cur])-1].Text += "\n" + line
		}
	}
	if prStart >= 0 {
		d.Principles = parseBlocks(lines[prStart:prEnd], d.BodyLine+prStart, "### ", PrincipleFields)
	}
	return d, nil
}
