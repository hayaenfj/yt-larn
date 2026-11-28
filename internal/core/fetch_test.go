package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakes struct {
	probe      Probe
	subSegs    []Segment
	subErr     error
	videoErr   error
	chunks     []AudioChunk
	stt        map[string][]Segment // wav path -> segments
	sttErr     error
	cands      []FrameCandidate
	saved      *Manifest
	transcript string
	existing   *Manifest
	calls      []string
}

func (f *fakes) Probe(context.Context, string) (Probe, error) { return f.probe, nil }
func (f *fakes) FetchSubtitle(_ context.Context, _ string, tr SubtitleTrack, _ string) ([]Segment, error) {
	f.calls = append(f.calls, "sub:"+tr.Lang)
	return f.subSegs, f.subErr
}
func (f *fakes) DownloadVideo(context.Context, string, string, int) (string, error) {
	f.calls = append(f.calls, "video")
	return "v.mp4", f.videoErr
}
func (f *fakes) DownloadAudio(context.Context, string, string) (string, error) {
	f.calls = append(f.calls, "audio")
	return "a.m4a", nil
}
func (f *fakes) Candidates(context.Context, string, string, float64) ([]FrameCandidate, error) {
	return f.cands, nil
}
func (f *fakes) Chunk(context.Context, string, string, int) ([]AudioChunk, error) {
	return f.chunks, nil
}
func (f *fakes) Name() string { return "fake-stt" }
func (f *fakes) Transcribe(_ context.Context, wav, _ string) ([]Segment, error) {
	return f.stt[wav], f.sttErr
}
func (f *fakes) Locate(_, folder string) (string, error) { return "/lib/" + folder, nil }
func (f *fakes) LoadManifest(string) (Manifest, bool, error) {
	if f.existing != nil {
		return *f.existing, true, nil
	}
	return Manifest{}, false, nil
}
func (f *fakes) SaveFrames(_ string, p []FrameCandidate) ([]Frame, error) {
	var out []Frame
	for _, c := range p {
		out = append(out, Frame{File: c.Path, Time: c.Time})
	}
	return out, nil
}
func (f *fakes) SaveManifest(_ string, m Manifest) error { f.saved = &m; return nil }
func (f *fakes) SaveTranscript(_ string, b []byte) error { f.transcript = string(b); return nil }

func (f *fakes) fetcher(stt bool) *Fetcher {
	fe := &Fetcher{Meta: f, Subs: f, Media: f, Frames: f, Audio: f, Store: f,
		Now: func() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }}
	if stt {
		fe.STT = []Transcriber{f}
	}
	return fe
}

func req() FetchRequest {
	return FetchRequest{URL: "https://y/v", WorkDir: "", Langs: []string{"ja", "en"}, MinFrames: 8, MaxFrames: 30, MaxHeight: 720}
}

func TestFetchUsesSubtitlesAndFrames(t *testing.T) {
	f := &fakes{
		probe:   Probe{Video: Video{ID: "abc", Title: "Great Talk", Duration: 90, Language: "en"}, Subtitles: []SubtitleTrack{{Lang: "en"}}},
		subSegs: []Segment{{0, 2, "hello"}},
		cands:   []FrameCandidate{{Path: "x", Time: 1, Thumb: th(100)}, {Path: "y", Time: 2, Thumb: th(100)}},
	}
	res, err := f.fetcher(true).Fetch(context.Background(), req())
	if err != nil {
		t.Fatal(err)
	}
	if res.Dir != "/lib/2026-11-28_great-talk" {
		t.Errorf("dir = %s", res.Dir)
	}
	m := f.saved
	if m == nil || m.Transcript.Source != "subtitles-manual" || len(m.Segments) != 1 {
		t.Fatalf("manifest = %+v", m)
	}
	if len(m.Frames) != 1 {
		t.Errorf("duplicate frame not removed: %+v", m.Frames)
	}
	for _, c := range f.calls {
		if c == "audio" {
			t.Error("audio downloaded although subtitles were usable")
		}
	}
	if !strings.Contains(f.transcript, "[00:00] hello") {
		t.Errorf("transcript = %q", f.transcript)
	}
}

func TestFetchFallsBackToSTTWithChunkOffsets(t *testing.T) {
	f := &fakes{
		probe:  Probe{Video: Video{ID: "abc", Title: "Talk", Duration: 1200}},
		chunks: []AudioChunk{{Path: "c0", Offset: 0}, {Path: "c1", Offset: 600}},
		stt:    map[string][]Segment{"c0": {{1, 2, "first"}}, "c1": {{3, 4, "second"}}},
	}
	if _, err := f.fetcher(true).Fetch(context.Background(), req()); err != nil {
		t.Fatal(err)
	}
	segs := f.saved.Segments
	if len(segs) != 2 || segs[1].Start != 603 || segs[1].End != 604 {
		t.Errorf("chunk offset not applied: %+v", segs)
	}
	if f.saved.Transcript.Source != "fake-stt" {
		t.Errorf("source = %s", f.saved.Transcript.Source)
	}
}

func TestFetchBrokenSubtitlesFallBackToSTT(t *testing.T) {
	f := &fakes{
		probe:  Probe{Video: Video{ID: "abc", Title: "Talk", Language: "en"}, Subtitles: []SubtitleTrack{{Lang: "en"}}},
		subErr: errors.New("403"),
		chunks: []AudioChunk{{Path: "c0"}},
		stt:    map[string][]Segment{"c0": {{1, 2, "spoken"}}},
	}
	if _, err := f.fetcher(true).Fetch(context.Background(), req()); err != nil {
		t.Fatal(err)
	}
	if f.saved.Transcript.Source != "fake-stt" || len(f.saved.Warnings) == 0 {
		t.Errorf("manifest = %+v", f.saved)
	}
}

func TestFetchNoTranscriptIsAnError(t *testing.T) {
	f := &fakes{probe: Probe{Video: Video{ID: "abc", Title: "Talk"}}}
	_, err := f.fetcher(false).Fetch(context.Background(), req())
	if !errors.Is(err, ErrNoTranscript) {
		t.Errorf("err = %v, want ErrNoTranscript", err)
	}
	if f.saved != nil {
		t.Error("manifest saved without transcript")
	}
}

func TestFetchFrameFailureIsAWarning(t *testing.T) {
	f := &fakes{
		probe:    Probe{Video: Video{ID: "abc", Title: "Talk", Language: "en"}, Subtitles: []SubtitleTrack{{Lang: "en"}}},
		subSegs:  []Segment{{0, 1, "hi"}},
		videoErr: errors.New("geo blocked"),
	}
	if _, err := f.fetcher(false).Fetch(context.Background(), req()); err != nil {
		t.Fatal(err)
	}
	if len(f.saved.Frames) != 0 || len(f.saved.Warnings) != 1 || !strings.Contains(f.saved.Warnings[0], "geo blocked") {
		t.Errorf("manifest = %+v", f.saved)
	}
}

func TestFetchReturnsCachedManifest(t *testing.T) {
	f := &fakes{
		probe:    Probe{Video: Video{ID: "abc", Title: "Talk"}},
		existing: &Manifest{Video: Video{ID: "abc"}},
	}
	res, err := f.fetcher(false).Fetch(context.Background(), req())
	if err != nil || !res.Cached || f.saved != nil || len(f.calls) != 0 {
		t.Errorf("res=%+v err=%v calls=%v", res, err, f.calls)
	}
}
