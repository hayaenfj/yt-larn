package fsstore

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hayaenfj/yt-larn/internal/core"
)

func TestLocateReusesFolderOfSameVideo(t *testing.T) {
	root := t.TempDir()
	s := &Store{Root: root}
	first, err := s.Locate("vid1", "2026-11-01_talk")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveManifest(first, core.Manifest{Video: core.Video{ID: "vid1"}}); err != nil {
		t.Fatal(err)
	}
	again, _ := s.Locate("vid1", "2026-11-28_talk")
	if again != first {
		t.Errorf("refetch on another day made %s, want %s", again, first)
	}
	other, _ := s.Locate("vid2", "2026-11-28_other")
	if other != filepath.Join(root, "2026-11-28_other") {
		t.Errorf("new video folder = %s", other)
	}
	m, ok, err := s.LoadManifest(first)
	if !ok || err != nil || m.Video.ID != "vid1" {
		t.Errorf("LoadManifest = %+v %v %v", m, ok, err)
	}
}

func TestSaveFramesReplacesOldFrames(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "cand.jpg")
	os.WriteFile(src, []byte("jpg"), 0o644)
	os.MkdirAll(filepath.Join(dir, "frames"), 0o755)
	os.WriteFile(filepath.Join(dir, "frames", "frame_009.jpg"), []byte("old"), 0o644)
	s := &Store{Root: dir}
	frames, err := s.SaveFrames(dir, []core.FrameCandidate{{Path: src, Time: 3}, {Path: src, Time: 3.5}, {Path: src, Time: 64}})
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || frames[0].File != "frames/frame_00m03s.jpg" || frames[0].Time != 3 || frames[1].File != "frames/frame_01m04s.jpg" {
		t.Errorf("frames = %+v", frames)
	}
	if _, err := os.Stat(filepath.Join(dir, "frames", "frame_009.jpg")); !os.IsNotExist(err) {
		t.Error("stale frame from an earlier fetch kept")
	}
}
