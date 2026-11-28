package ffmpeg

import (
	"context"
	"math"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/hayaenfj/yt-larn/internal/adapter/cmdrun"
	"github.com/hayaenfj/yt-larn/internal/core"
)

func needFFmpeg(t *testing.T) string {
	p, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	return p
}

// A 12 s video of three 4 s "slides" (left/right, top/bottom, inverted halves)
// (the third is a flat-edge inverse a gradient hash cannot tell apart) with
// keyframes every 2 s must yield exactly one frame per slide.
func TestCandidatesFindSlides(t *testing.T) {
	bin := needFFmpeg(t)
	dir := t.TempDir()
	video := filepath.Join(dir, "in.mp4")
	slide := func(expr string) string {
		return "nullsrc=s=320x240:d=4:r=25,geq=lum='" + expr + "':cb=128:cr=128"
	}
	_, _, err := cmdrun.Exec(context.Background(), bin, "-hide_banner", "-nostdin", "-y",
		"-f", "lavfi", "-i", slide("if(lt(X,W/2),235,16)"),
		"-f", "lavfi", "-i", slide("if(lt(Y,H/2),235,16)"),
		"-f", "lavfi", "-i", slide("if(lt(X,W/2),16,235)"),
		"-filter_complex", "[0][1][2]concat=n=3:v=1[v]", "-map", "[v]",
		"-c:v", "libx264", "-g", "50", "-pix_fmt", "yuv420p", video)
	if err != nil {
		t.Fatal(err)
	}
	f := &FFmpeg{Bin: bin, Run: cmdrun.Exec}
	cands, err := f.Candidates(context.Background(), video, dir, core.FrameInterval(12, 8))
	if err != nil {
		t.Fatal(err)
	}
	picked := core.SelectFrames(cands, 30)
	if len(picked) != 3 {
		t.Fatalf("picked %d frames from %d candidates, want 3: %+v", len(picked), len(cands), picked)
	}
	for i, p := range picked {
		if lo := float64(4 * i); p.Time < lo-0.1 || p.Time >= lo+4 {
			t.Errorf("frame %d at %.2fs, want within slide %d [%.0f,%.0f)", i, p.Time, i+1, lo, lo+4)
		}
	}
}

func TestChunkSplitsAudioWithOffsets(t *testing.T) {
	bin := needFFmpeg(t)
	dir := t.TempDir()
	audio := filepath.Join(dir, "a.m4a")
	if _, _, err := cmdrun.Exec(context.Background(), bin, "-hide_banner", "-nostdin", "-y",
		"-f", "lavfi", "-i", "sine=f=440:d=25", audio); err != nil {
		t.Fatal(err)
	}
	f := &FFmpeg{Bin: bin, Run: cmdrun.Exec}
	chunks, err := f.Chunk(context.Background(), audio, dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 3 || math.Abs(chunks[1].Offset-10) > 0.1 || math.Abs(chunks[2].Offset-20) > 0.1 {
		t.Errorf("chunks = %+v", chunks)
	}
}

func TestParseSegmentList(t *testing.T) {
	got, err := ParseSegmentList("chunk_000.wav,0.000000,600.000000\nchunk_001.wav,600.000000,754.1\n", "/w")
	if err != nil || len(got) != 2 || got[1].Offset != 600 || got[1].Path != filepath.Join("/w", "chunk_001.wav") {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := ParseSegmentList("", "/w"); err == nil {
		t.Error("empty list accepted")
	}
}
