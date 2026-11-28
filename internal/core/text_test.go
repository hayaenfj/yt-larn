package core

import (
	"fmt"
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFormatParseTS(t *testing.T) {
	cases := map[float64]string{0: "00:00", 59.9: "00:59", 754: "12:34", 3723: "1:02:03"}
	for sec, want := range cases {
		if got := FormatTS(sec); got != want {
			t.Errorf("FormatTS(%v) = %q, want %q", sec, got, want)
		}
	}
	for s, want := range map[string]float64{"12:34": 754, "1:02:03": 3723, "00:00:02.500": 2.5} {
		if got, ok := ParseTS(s); !ok || got != want {
			t.Errorf("ParseTS(%q) = %v,%v want %v", s, got, ok, want)
		}
	}
	for _, bad := range []string{"12", "1:60", "a:b", "1:2:3:4"} {
		if _, ok := ParseTS(bad); ok {
			t.Errorf("ParseTS(%q) accepted", bad)
		}
	}
}

func TestFrameName(t *testing.T) {
	for sec, want := range map[float64]string{0: "frame_00m00s", 249.9: "frame_04m09s", 3723: "frame_1h02m03s"} {
		if got := FrameName(sec); got != want || !FrameNamePattern.MatchString(got) {
			t.Errorf("FrameName(%v) = %q, want %q", sec, got, want)
		}
	}
}

func TestFolderName(t *testing.T) {
	day := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	if got := FolderName(day, "", "How LLMs Think: A Deep Dive!", "x"); got != "2026-11-28_how-llms-think-a-deep-dive" {
		t.Errorf("title slug: %q", got)
	}
	if got := FolderName(day, "my-slug", "ignored", "x"); got != "2026-11-28_my-slug" {
		t.Errorf("explicit slug: %q", got)
	}
	if got := FolderName(day, "", "日本語だけのタイトル", "dQw4w9WgXcQ"); got != "2026-11-28_v-dqw4w9wgxcq" {
		t.Errorf("fallback: %q", got)
	}
	long := strings.Repeat("word ", 30)
	if got := FolderName(day, "", long, "x"); !FolderPattern.MatchString(got) || len(got) > 71 {
		t.Errorf("long title: %q", got)
	}
}

func TestParseVTTRollingAutoCaptions(t *testing.T) {
	vtt := "WEBVTT\nKind: captions\nLanguage: en\n\n" +
		"00:00:00.000 --> 00:00:02.390 align:start position:0%\n \nhello<00:00:00.480><c> world</c>\n\n" +
		"00:00:02.390 --> 00:00:02.400 align:start position:0%\nhello world\n \n\n" +
		"00:00:02.400 --> 00:00:05.000 align:start position:0%\nhello world\nthis is<00:00:03.000><c> next</c>\n\n" +
		"00:00:05.000 --> 00:00:07.000\nthis is next\nTom &amp; Jerry\n"
	got := ParseVTT(vtt)
	want := []Segment{
		{0, 2.39, "hello world"},
		{2.4, 5, "this is next"},
		{5, 7, "Tom & Jerry"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseVTT =\n%+v\nwant\n%+v", got, want)
	}
}

func TestChooseSubtitle(t *testing.T) {
	tr := func(l string, auto bool) SubtitleTrack { return SubtitleTrack{Lang: l, Auto: auto} }
	all := []SubtitleTrack{tr("live_chat", false), tr("en", false), tr("ja", true), tr("ja-orig", true), tr("fr", true)}
	cases := []struct {
		name   string
		tracks []SubtitleTrack
		lang   string
		want   SubtitleTrack
		ok     bool
	}{
		{"manual in spoken language wins", all, "en", tr("en", false), true},
		{"auto -orig in spoken language beats manual translation", all, "ja", tr("ja-orig", true), true},
		{"translated auto captions are never chosen", []SubtitleTrack{tr("fr", true)}, "ja", SubtitleTrack{}, false},
		{"unknown language: preferred manual", all, "", tr("en", false), true},
		{"unknown language: any -orig", []SubtitleTrack{tr("de", true), tr("de-orig", true)}, "", tr("de-orig", true), true},
		{"live chat is not a subtitle", []SubtitleTrack{tr("live_chat", false)}, "", SubtitleTrack{}, false},
	}
	for _, c := range cases {
		got, ok := ChooseSubtitle(c.tracks, c.lang, []string{"ja", "en"})
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %+v,%v want %+v,%v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func split(w, h int, left, right color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, left)
			} else {
				img.Set(x, y, right)
			}
		}
	}
	return img
}

func flat(w, h int, c color.Color) image.Image {
	return split(w, h, c, c)
}

func TestThumbDiff(t *testing.T) {
	lr := MakeThumb(split(320, 180, color.White, color.Black))
	cases := []struct {
		name string
		b    Thumb
		dup  bool
	}{
		{"same picture at another size", MakeThumb(split(640, 360, color.White, color.Black)), true},
		{"halves swapped", MakeThumb(split(320, 180, color.Black, color.White)), false},
		{"flat black vs split", MakeThumb(flat(320, 180, color.Black)), false},
	}
	for _, c := range cases {
		if got := ThumbDiff(lr, c.b) <= DupCells; got != c.dup {
			t.Errorf("%s: dup=%v want %v (diff %d)", c.name, got, c.dup, ThumbDiff(lr, c.b))
		}
	}
	// A plain white slide and a plain black slide have no edges at all; a
	// gradient hash sees them as equal, the thumbnail must not.
	if ThumbDiff(MakeThumb(flat(64, 64, color.White)), MakeThumb(flat(64, 64, color.Black))) <= DupCells {
		t.Error("white and black slides treated as duplicates")
	}
	// A small change (a 10x10 dot on 320x180) is the same picture.
	img := split(320, 180, color.White, color.Black).(*image.RGBA)
	for y := 50; y < 60; y++ {
		for x := 50; x < 60; x++ {
			img.Set(x, y, color.Black)
		}
	}
	if d := ThumbDiff(lr, MakeThumb(img)); d > DupCells {
		t.Errorf("small change counted as new picture (diff %d)", d)
	}
}

// th is a screen of gray level v with a few cells of text in the opposite
// shade, as on a real slide. A perfectly flat thumbnail is a blank screen.
func th(v uint8) Thumb {
	var t Thumb
	for i := range t {
		t[i] = v
	}
	for i := 0; i < 4; i++ {
		t[i] = 255 - v
	}
	return t
}

func TestSelectFramesDropsBlankScreens(t *testing.T) {
	dark, white := Thumb{}, Thumb{}
	for i := range dark {
		dark[i], white[i] = 38, 250
	}
	dark[5] = 50 // sensor noise is still blank
	c := []FrameCandidate{
		{Path: "intro", Time: 0, Thumb: dark},
		{Path: "slide", Time: 10, Thumb: th(250)},
		{Path: "flash", Time: 20, Thumb: white},
		{Path: "talk", Time: 30, Thumb: th(0)},
		{Path: "outro", Time: 40, Thumb: dark},
	}
	var got []string
	for _, f := range SelectFrames(c, 0) {
		got = append(got, f.Path)
	}
	if strings.Join(got, ",") != "slide,talk" {
		t.Errorf("kept %v, want only the frames that show something", got)
	}
}

func TestSelectFrames(t *testing.T) {
	c := []FrameCandidate{
		{Path: "c", Time: 20, Thumb: th(250)},
		{Path: "a", Time: 0, Thumb: th(0)},
		{Path: "a2", Time: 10, Thumb: th(10)}, // same picture as a: the later one is kept
		{Path: "d", Time: 30, Thumb: th(0)},
		{Path: "e", Time: 40, Thumb: th(250)},
	}
	names := func(fs []FrameCandidate) string {
		var p []string
		for _, f := range fs {
			p = append(p, f.Path)
		}
		return strings.Join(p, ",")
	}
	if got := names(SelectFrames(c, 0)); got != "a2,c,d,e" {
		t.Errorf("dedupe: %v", got)
	}
	if got := names(SelectFrames(c, 3)); got != "a2,c,e" {
		t.Errorf("cap prefers the slides c and e, then spreads: %v", got)
	}
}

// A talk cuts between full-screen slides and the speaker. Thinning by time
// alone keeps many speaker shots; the slides must win, and a long stretch
// without slides must still be covered.
func TestSelectFramesPrefersSlides(t *testing.T) {
	var c []FrameCandidate
	for i := 0; i < 40; i++ {
		v := uint8(0) // speaker on a dark stage
		if i%2 == 0 {
			v = 250 // white slide
		}
		th := th(v)
		th[i] = uint8(i * 6) // every frame differs from its neighbours
		if v == 0 {
			th = Thumb{}
			for k := 0; k < 40; k++ {
				th[(i*7+k)%len(th)] = 120 // distinct dark shots
			}
		}
		c = append(c, FrameCandidate{Path: fmt.Sprint(i), Time: float64(i * 10), Thumb: th})
	}
	// a slide-free stretch at the end: 400s..790s, speaker only
	for i := 40; i < 80; i++ {
		th := Thumb{}
		for k := 0; k < 40; k++ {
			th[(i*11+k)%len(th)] = 120
		}
		c = append(c, FrameCandidate{Path: fmt.Sprint(i), Time: float64(i * 10), Thumb: th})
	}
	got := SelectFrames(c, 24)
	if len(got) != 24 {
		t.Fatalf("got %d frames", len(got))
	}
	slides, late := 0, 0
	for _, f := range got {
		if SlideScore(f.Thumb) >= slideLike {
			slides++
		}
		if f.Time >= 400 {
			late++
		}
	}
	if slides != 20 {
		t.Errorf("kept %d of 20 slides", slides)
	}
	if late == 0 {
		t.Error("the slide-free second half got no frame")
	}
}

func TestRenderTranscript(t *testing.T) {
	m := Manifest{
		Video:      Video{Title: "T", URL: "u", Channel: "c", Duration: 100},
		Transcript: TranscriptInfo{Source: "subtitles-manual", Language: "en"},
		Chapters:   []Chapter{{Start: 0, Title: "Intro"}, {Start: 60, Title: "Main"}},
		Segments:   []Segment{{0, 5, "a"}, {10, 15, "b"}, {35, 40, "c"}, {61, 65, "d"}},
		Frames:     []Frame{{File: "frames/frame_00m12s.jpg", Time: 12}, {File: "frames/frame_01m02s.jpg", Time: 62}},
	}
	got := string(RenderTranscript(m))
	want := "## [00:00] Intro\n\n" +
		"[00:00] a b\n\n" +
		"![frame_00m12s](frames/frame_00m12s.jpg)\n\n" +
		"[00:35] c\n\n" +
		"## [01:00] Main\n\n" +
		"[01:01] d\n\n" +
		"![frame_01m02s](frames/frame_01m02s.jpg)\n\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("RenderTranscript body =\n%s\nwant suffix\n%s", got, want)
	}
	if !strings.Contains(got, "- Transcript: subtitles-manual (en)\n") {
		t.Errorf("header missing transcript source:\n%s", got)
	}
}

func TestPaginate(t *testing.T) {
	text := "# T\n\n[00:00] aaaa\n\n[00:30] bbbb\n\n[01:00] cccc\n\n"
	pages := Paginate(text, 30)
	if strings.Join(pages, "") != text {
		t.Fatalf("pages lose text: %q", pages)
	}
	for i, p := range pages {
		if !strings.HasSuffix(p, "\n\n") {
			t.Errorf("page %d splits a paragraph: %q", i+1, p)
		}
		if n := len([]rune(p)); n > 30 {
			t.Errorf("page %d has %d chars > 30", i+1, n)
		}
	}
	if len(pages) != 2 {
		t.Errorf("got %d pages, want 2: %q", len(pages), pages)
	}
	if got := Paginate("", 10); len(got) != 1 {
		t.Errorf("empty text: %q", got)
	}
}
