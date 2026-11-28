package core

import (
	"image"
	"math"
	"sort"
	"strings"
)

// ChooseSubtitle picks the track most likely to be a verbatim transcript:
// manual subtitles in the spoken language, then automatic captions in the
// spoken language, then manual subtitles in a preferred language, then any
// "-orig" automatic captions. Translated automatic captions are never chosen.
func ChooseSubtitle(tracks []SubtitleTrack, videoLang string, prefLangs []string) (SubtitleTrack, bool) {
	base := func(l string) string { return strings.ToLower(strings.SplitN(l, "-", 2)[0]) }
	find := func(auto bool, ok func(SubtitleTrack) bool) (SubtitleTrack, bool) {
		for _, t := range tracks {
			if t.Auto == auto && t.Lang != "live_chat" && ok(t) {
				return t, true
			}
		}
		return SubtitleTrack{}, false
	}
	if videoLang != "" {
		vl := base(videoLang)
		if t, ok := find(false, func(t SubtitleTrack) bool { return base(t.Lang) == vl }); ok {
			return t, true
		}
		if t, ok := find(true, func(t SubtitleTrack) bool { return strings.EqualFold(t.Lang, vl+"-orig") }); ok {
			return t, true
		}
		if t, ok := find(true, func(t SubtitleTrack) bool { return strings.EqualFold(t.Lang, vl) }); ok {
			return t, true
		}
	}
	for _, p := range prefLangs {
		pl := base(p)
		if t, ok := find(false, func(t SubtitleTrack) bool { return base(t.Lang) == pl }); ok {
			return t, true
		}
	}
	return find(true, func(t SubtitleTrack) bool { return strings.HasSuffix(strings.ToLower(t.Lang), "-orig") })
}

// ThumbSize is the side of the gray thumbnail used to compare frames.
const ThumbSize = 16

// Thumb is a ThumbSize x ThumbSize gray thumbnail. Unlike a gradient hash it
// keeps absolute brightness, so a white slide and a black slide differ.
type Thumb [ThumbSize * ThumbSize]uint8

// MakeThumb box-samples img down to a Thumb.
func MakeThumb(img image.Image) Thumb {
	var t Thumb
	b := img.Bounds()
	for y := 0; y < ThumbSize; y++ {
		y0, y1 := cellRange(b.Min.Y, b.Dy(), y, ThumbSize)
		for x := 0; x < ThumbSize; x++ {
			x0, x1 := cellRange(b.Min.X, b.Dx(), x, ThumbSize)
			sy, sx := max(1, (y1-y0)/6), max(1, (x1-x0)/6)
			var sum float64
			var n int
			for yy := y0; yy < y1; yy += sy {
				for xx := x0; xx < x1; xx += sx {
					r, g, bb, _ := img.At(xx, yy).RGBA()
					sum += (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bb)) / 257
					n++
				}
			}
			if n > 0 {
				t[y*ThumbSize+x] = uint8(sum / float64(n))
			}
		}
	}
	return t
}

func cellRange(min, size, i, n int) (int, int) {
	a := min + i*size/n
	b := min + (i+1)*size/n
	if b <= a {
		b = a + 1
	}
	return a, b
}

// cellDelta is the gray-level change at which a thumbnail cell counts as changed.
const cellDelta = 24

// ThumbDiff counts the cells whose gray level differs by more than cellDelta.
func ThumbDiff(a, b Thumb) int {
	n := 0
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d > cellDelta || d < -cellDelta {
			n++
		}
	}
	return n
}

// DupCells is the largest ThumbDiff at which two consecutive frames count as
// the same picture (about 3% of the thumbnail). It is low on purpose: a
// missing slide costs more than one extra image.
const DupCells = 7

// SlideScore counts near-white thumbnail cells. A full-screen slide scores
// close to ThumbSize*ThumbSize; a stage shot, a face or the audience close to 0.
func SlideScore(t Thumb) int {
	n := 0
	for _, p := range t {
		if p > 200 {
			n++
		}
	}
	return n
}

// slideLike is the SlideScore from which a frame counts as a slide.
const slideLike = ThumbSize * ThumbSize / 2

// Blank reports a screen with nothing on it: every cell within cellDelta of
// the others, as in a black intro, a fade or a white flash.
func Blank(t Thumb) bool {
	lo, hi := t[0], t[0]
	for _, p := range t {
		lo, hi = min(lo, p), max(hi, p)
	}
	return int(hi)-int(lo) <= cellDelta
}

// SelectFrames drops blank screens, then merges runs of frames that look the same, keeping the last of
// each run (a slide whose bullets appear one by one ends complete). When more
// than maxFrames remain, it keeps the best frame of each of maxFrames/4 time
// buckets for coverage, then fills the rest with slide-like frames first,
// each time taking the frame farthest from those already kept.
func SelectFrames(cands []FrameCandidate, maxFrames int) []FrameCandidate {
	c := append([]FrameCandidate(nil), cands...)
	sort.SliceStable(c, func(i, j int) bool { return c[i].Time < c[j].Time })
	var kept []FrameCandidate
	for _, f := range c {
		if Blank(f.Thumb) {
			continue
		}
		if n := len(kept); n > 0 && ThumbDiff(kept[n-1].Thumb, f.Thumb) <= DupCells {
			kept[n-1] = f
			continue
		}
		kept = append(kept, f)
	}
	n := len(kept)
	if maxFrames <= 0 || n <= maxFrames {
		return kept
	}
	score := make([]int, n)
	for i, f := range kept {
		score[i] = SlideScore(f.Thumb)
	}
	chosen := make([]bool, n)
	count := 0
	buckets := max(1, maxFrames/4)
	t0, span := kept[0].Time, kept[n-1].Time-kept[0].Time
	for b := 0; b < buckets; b++ {
		lo, hi := t0+span*float64(b)/float64(buckets), t0+span*float64(b+1)/float64(buckets)
		best := -1
		for i, f := range kept {
			in := f.Time >= lo && (f.Time < hi || (b == buckets-1 && f.Time <= hi))
			if in && (best < 0 || score[i] > score[best]) {
				best = i
			}
		}
		if best >= 0 && !chosen[best] {
			chosen[best] = true
			count++
		}
	}
	for count < maxFrames {
		best, bestSlide, bestGap := -1, false, -1.0
		for i, f := range kept {
			if chosen[i] {
				continue
			}
			gap := math.Inf(1)
			for j, g := range kept {
				if chosen[j] {
					gap = math.Min(gap, math.Abs(f.Time-g.Time))
				}
			}
			slide := score[i] >= slideLike
			if best < 0 || (slide && !bestSlide) || (slide == bestSlide && gap > bestGap) {
				best, bestSlide, bestGap = i, slide, gap
			}
		}
		chosen[best] = true
		count++
	}
	out := make([]FrameCandidate, 0, maxFrames)
	for i, f := range kept {
		if chosen[i] {
			out = append(out, f)
		}
	}
	return out
}

// FrameInterval is the longest gap allowed between candidate frames, chosen
// so that even a video with no scene changes yields minFrames stills.
func FrameInterval(duration float64, minFrames int) float64 {
	if duration <= 0 || minFrames <= 0 {
		return 60
	}
	return math.Max(2, duration/float64(minFrames))
}
