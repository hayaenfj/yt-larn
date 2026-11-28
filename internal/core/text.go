package core

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// clock splits whole seconds (negative counts as 0) into hours, minutes and seconds.
func clock(sec float64) (h, m, s int) {
	t := max(int(math.Floor(sec)), 0)
	return t / 3600, (t % 3600) / 60, t % 60
}

// FormatTS formats seconds as MM:SS, or H:MM:SS from one hour on.
func FormatTS(sec float64) string {
	h, m, ss := clock(sec)
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, ss)
	}
	return fmt.Sprintf("%02d:%02d", m, ss)
}

// ParseTS parses MM:SS or H:MM:SS (fractional seconds allowed).
func ParseTS(s string) (float64, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var total float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || v < 0 {
			return 0, false
		}
		if i > 0 && v >= 60 {
			return 0, false
		}
		total = total*60 + v
	}
	return total, true
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify makes a lowercase ASCII kebab-case slug of at most 60 bytes.
// Non-ASCII text is dropped, so the result may be empty.
func Slugify(s string) string {
	s = nonSlug.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	if len(s) > 60 {
		s = s[:60]
		if i := strings.LastIndex(s, "-"); i > 20 {
			s = s[:i]
		}
		s = strings.Trim(s, "-")
	}
	return s
}

// SlugPattern is the allowed form of every slug in the library.
var SlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// FolderPattern is the allowed form of a video folder name.
var FolderPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}_[a-z0-9][a-z0-9-]*$`)

// FolderName builds YYYY-MM-DD_<slug>, falling back to the video ID when
// neither the given slug nor the title yields one.
func FolderName(day time.Time, slug, title, videoID string) string {
	s := Slugify(slug)
	if len(s) < 3 {
		s = Slugify(title)
	}
	if len(s) < 3 {
		s = "v-" + Slugify(videoID)
	}
	return day.Format("2006-01-02") + "_" + s
}

// FrameName names the still taken at sec seconds, e.g. frame_04m09s or
// frame_1h02m03s. The name is the time, so fetching again never makes an
// skill point at a different picture, and a reader sees when it was shown.
func FrameName(sec float64) string {
	h, m, ss := clock(sec)
	if h > 0 {
		return fmt.Sprintf("frame_%dh%02dm%02ds", h, m, ss)
	}
	return fmt.Sprintf("frame_%02dm%02ds", m, ss)
}

// FrameNamePattern matches a FrameName.
var FrameNamePattern = regexp.MustCompile(`frame_(?:\d+h)?\d{2}m\d{2}s`)

var tagRe = regexp.MustCompile(`<[^>]*>`)

func cleanCueText(s string) string {
	s = tagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

// ParseVTT parses WebVTT. Rolling automatic captions repeat the previous
// line in every cue; a line equal to one of the last two emitted lines is dropped.
func ParseVTT(data string) []Segment {
	data = strings.ReplaceAll(data, "\r\n", "\n")
	var segs []Segment
	var last1, last2 string
	for _, block := range strings.Split(data, "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		ti := -1
		for i, l := range lines {
			if strings.Contains(l, "-->") {
				ti = i
				break
			}
		}
		if ti < 0 {
			continue
		}
		start, end, ok := parseCueTiming(lines[ti])
		if !ok {
			continue
		}
		for _, l := range lines[ti+1:] {
			t := cleanCueText(l)
			if t == "" || t == last1 || t == last2 {
				continue
			}
			segs = append(segs, Segment{Start: start, End: end, Text: t})
			last2, last1 = last1, t
		}
	}
	return segs
}

func parseCueTiming(line string) (float64, float64, bool) {
	f := strings.Fields(line)
	if len(f) < 3 || f[1] != "-->" {
		return 0, 0, false
	}
	a, ok1 := ParseTS(f[0])
	b, ok2 := ParseTS(f[2])
	return a, b, ok1 && ok2
}

// NormalizeForMatch lowercases and keeps only letters and digits, so a quote
// can be matched against captions that lack punctuation or spacing.
func NormalizeForMatch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
