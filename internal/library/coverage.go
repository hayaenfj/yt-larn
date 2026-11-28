package library

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/hayaenfj/yt-larn/internal/core"
)

// CoverageBlockSec splits a video without chapters into blocks of this length.
const CoverageBlockSec = 120

// Gap is a part of the video (a chapter, or a block when there are none)
// that has speech but that the skill never cites.
type Gap struct {
	Start, End float64
	Title      string // chapter title, or "" for a block
	Preview    string // the first words spoken in it
}

func (g Gap) String() string {
	label := fmt.Sprintf("[%s-%s]", core.FormatTS(g.Start), core.FormatTS(g.End))
	if g.Title != "" {
		label += " " + g.Title
	}
	return fmt.Sprintf("%s: %q", label, g.Preview)
}

// Coverage lists the parts of the video that skill/SKILL.md cites nothing
// from, by quote timestamp or frame. It is advice, not a check: an intro or an
// outro may hold nothing to teach.
func Coverage(root fs.FS, folder string) ([]Gap, error) {
	data, err := fs.ReadFile(root, path.Join(folder, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m core.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	data, err = fs.ReadFile(root, path.Join(folder, SkillFile))
	if err != nil {
		return nil, err
	}
	d, err := ParseSkill(data)
	if err != nil {
		return nil, err
	}
	var cited []float64
	for _, q := range speechRe.FindAllStringSubmatch(d.Text, -1) {
		if t, ok := core.ParseTS(q[4]); ok {
			cited = append(cited, t)
		}
	}
	frameTime := map[string]float64{}
	for _, f := range m.Frames {
		frameTime[strings.TrimSuffix(path.Base(f.File), ".jpg")] = f.Time
	}
	for _, r := range core.FrameNamePattern.FindAllString(d.Text, -1) {
		if t, ok := frameTime[r]; ok {
			cited = append(cited, t)
		}
	}

	var gaps []Gap
	for _, b := range blocks(m) {
		covered := false
		for _, t := range cited {
			// a quote's timestamp may be a little early or late; accept it near the block
			covered = covered || (t >= b.Start-5 && t < b.End+5)
		}
		if covered {
			continue
		}
		var words []string
		for _, s := range m.Segments {
			if s.Start >= b.Start && s.Start < b.End {
				words = append(words, strings.Fields(s.Text)...)
			}
		}
		if len(words) == 0 {
			continue // nothing said here
		}
		b.Preview = strings.Join(words[:min(len(words), 12)], " ")
		gaps = append(gaps, b)
	}
	return gaps, nil
}

// blocks are the chapters, or CoverageBlockSec pieces when there are none.
func blocks(m core.Manifest) []Gap {
	end := m.Video.Duration
	for _, s := range m.Segments {
		end = max(end, s.End)
	}
	var out []Gap
	if len(m.Chapters) > 0 {
		for i, c := range m.Chapters {
			e := c.End
			if e <= c.Start {
				e = end
				if i+1 < len(m.Chapters) {
					e = m.Chapters[i+1].Start
				}
			}
			out = append(out, Gap{Start: c.Start, End: e, Title: c.Title})
		}
		return out
	}
	for t := 0.0; t < end; t += CoverageBlockSec {
		out = append(out, Gap{Start: t, End: min(t+CoverageBlockSec, end)})
	}
	return out
}
