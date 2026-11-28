package core

import (
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// ParagraphSec is the longest span of one transcript paragraph.
const ParagraphSec = 30

// RenderTranscript writes transcript.md: paragraphs headed by [MM:SS],
// chapter headings, and each frame placed right after the paragraph it falls in.
func RenderTranscript(m Manifest) []byte {
	var b strings.Builder
	v := m.Video
	fmt.Fprintf(&b, "# %s\n\n", v.Title)
	fmt.Fprintf(&b, "- URL: %s\n- Channel: %s\n- Duration: %s\n", v.URL, v.Channel, FormatTS(v.Duration))
	src := m.Transcript.Source
	if m.Transcript.Language != "" {
		src += " (" + m.Transcript.Language + ")"
	}
	fmt.Fprintf(&b, "- Transcript: %s\n- Frames: %d\n\n", src, len(m.Frames))

	ci, fi := 0, 0
	var para []string
	var paraStart float64
	emitFrames := func(before float64) {
		for fi < len(m.Frames) && m.Frames[fi].Time < before {
			f := m.Frames[fi]
			fmt.Fprintf(&b, "![%s](%s)\n\n", strings.TrimSuffix(path.Base(f.File), ".jpg"), f.File)
			fi++
		}
	}
	flush := func(next float64) {
		if len(para) > 0 {
			fmt.Fprintf(&b, "[%s] %s\n\n", FormatTS(paraStart), strings.Join(para, " "))
			para = nil
		}
		emitFrames(next)
	}
	for _, s := range m.Segments {
		for ci < len(m.Chapters) && m.Chapters[ci].Start <= s.Start {
			flush(m.Chapters[ci].Start)
			fmt.Fprintf(&b, "## [%s] %s\n\n", FormatTS(m.Chapters[ci].Start), m.Chapters[ci].Title)
			ci++
		}
		if len(para) > 0 && s.Start-paraStart >= ParagraphSec {
			flush(s.Start)
		}
		if len(para) == 0 {
			paraStart = s.Start
		}
		para = append(para, s.Text)
	}
	flush(1e18)
	return []byte(b.String())
}

// PageChars is the default page size of `ytl transcript`, small enough for
// one agent file read even for Japanese text.
const PageChars = 40000

// Paginate splits text at blank lines into pages of at most maxChars
// characters. A single block longer than maxChars becomes its own page.
func Paginate(text string, maxChars int) []string {
	var pages []string
	var cur strings.Builder
	n := 0
	for _, block := range strings.SplitAfter(text, "\n\n") {
		bn := utf8.RuneCountInString(block)
		if n > 0 && n+bn > maxChars {
			pages = append(pages, cur.String())
			cur.Reset()
			n = 0
		}
		cur.WriteString(block)
		n += bn
	}
	if n > 0 || len(pages) == 0 {
		pages = append(pages, cur.String())
	}
	return pages
}
