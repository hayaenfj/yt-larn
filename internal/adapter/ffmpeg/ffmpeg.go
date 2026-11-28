// Package ffmpeg adapts the ffmpeg CLI to the core FrameExtractor and
// AudioChunker ports.
package ffmpeg

import (
	"context"
	"encoding/csv"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/hayaenfj/yt-larn/internal/adapter/cmdrun"
	"github.com/hayaenfj/yt-larn/internal/core"
)

// SceneThreshold is the ffmpeg scene score above which a frame counts as a new scene.
const SceneThreshold = 0.30

// FFmpeg calls the ffmpeg binary.
type FFmpeg struct {
	Bin string
	Run cmdrun.Runner
}

var ptsRe = regexp.MustCompile(`pts_time:\s*([0-9.]+)`)

// Candidates implements core.FrameExtractor. Only keyframes are decoded,
// which keeps a one-hour video to well under a minute; a frame is kept at the
// first keyframe, at every scene change, and whenever interval seconds passed.
func (f *FFmpeg) Candidates(ctx context.Context, video, dir string, interval float64) ([]core.FrameCandidate, error) {
	sel := fmt.Sprintf("select='isnan(prev_selected_t)+gt(scene,%.2f)+gte(t-prev_selected_t,%.1f)',showinfo,scale='min(1280,iw)':-2",
		SceneThreshold, interval)
	_, stderr, err := f.Run(ctx, f.Bin, "-hide_banner", "-nostdin", "-skip_frame", "nokey", "-i", video,
		"-vf", sel, "-fps_mode", "vfr", "-q:v", "3", filepath.Join(dir, "cand_%05d.jpg"))
	if err != nil {
		return nil, err
	}
	var times []float64
	for _, m := range ptsRe.FindAllStringSubmatch(string(stderr), -1) {
		if t, err := strconv.ParseFloat(m[1], 64); err == nil {
			times = append(times, t)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "cand_*.jpg"))
	sort.Strings(files)
	if len(files) != len(times) {
		return nil, fmt.Errorf("ffmpeg wrote %d frames but logged %d timestamps", len(files), len(times))
	}
	out := make([]core.FrameCandidate, 0, len(files))
	for i, p := range files {
		th, err := thumbFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, core.FrameCandidate{Path: p, Time: times[i], Thumb: th})
	}
	return out, nil
}

func thumbFile(p string) (core.Thumb, error) {
	fh, err := os.Open(p)
	if err != nil {
		return core.Thumb{}, err
	}
	defer fh.Close()
	img, err := jpeg.Decode(fh)
	if err != nil {
		return core.Thumb{}, fmt.Errorf("decode %s: %w", filepath.Base(p), err)
	}
	return core.MakeThumb(img), nil
}

// Chunk implements core.AudioChunker.
func (f *FFmpeg) Chunk(ctx context.Context, audio, dir string, chunkSec int) ([]core.AudioChunk, error) {
	list := filepath.Join(dir, "chunks.csv")
	_, _, err := f.Run(ctx, f.Bin, "-hide_banner", "-nostdin", "-i", audio, "-vn", "-ac", "1", "-ar", "16000",
		"-c:a", "pcm_s16le", "-f", "segment", "-segment_time", strconv.Itoa(chunkSec),
		"-segment_list", list, "-segment_list_type", "csv", filepath.Join(dir, "chunk_%03d.wav"))
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(list)
	if err != nil {
		return nil, err
	}
	return ParseSegmentList(string(data), dir)
}

// ParseSegmentList reads ffmpeg's csv segment list: file,start,end.
func ParseSegmentList(data, dir string) ([]core.AudioChunk, error) {
	rows, err := csv.NewReader(strings.NewReader(data)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("segment list: %w", err)
	}
	var out []core.AudioChunk
	for _, r := range rows {
		if len(r) < 2 {
			continue
		}
		start, err := strconv.ParseFloat(r[1], 64)
		if err != nil {
			return nil, fmt.Errorf("segment list start %q: %w", r[1], err)
		}
		out = append(out, core.AudioChunk{Path: filepath.Join(dir, r[0]), Offset: start})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ffmpeg produced no audio chunks")
	}
	return out, nil
}
