package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ChunkSec is the length of audio chunks sent to a Transcriber. Ten minutes
// of 16 kHz mono WAV is about 19 MB, under the 25 MB limit of Whisper APIs.
const ChunkSec = 600

// ErrNoTranscript means no subtitle track was usable and no Transcriber succeeded.
var ErrNoTranscript = errors.New("no transcript: the video has no usable subtitles and no speech-to-text is configured or working (set YTL_WHISPER_MODEL, GROQ_API_KEY or OPENAI_API_KEY; see `ytl doctor`)")

// Fetcher is the fetch use case: metadata, transcript and frames for one URL.
type Fetcher struct {
	Meta   MetadataSource
	Subs   SubtitleSource
	Media  MediaSource
	Frames FrameExtractor
	Audio  AudioChunker
	STT    []Transcriber
	Store  Store
	Log    func(format string, args ...any)
	Now    func() time.Time
}

// FetchRequest holds the options of one fetch.
type FetchRequest struct {
	URL       string
	Dir       string // explicit output folder; empty means Store.Locate
	Slug      string
	WorkDir   string // scratch space, removed by the caller
	Langs     []string
	MinFrames int
	MaxFrames int
	MaxHeight int
	NoFrames  bool
	Force     bool
}

// FetchResult is returned by Fetch.
type FetchResult struct {
	Dir      string
	Manifest Manifest
	Cached   bool
}

func (f *Fetcher) logf(format string, args ...any) {
	if f.Log != nil {
		f.Log(format, args...)
	}
}

// Fetch runs the pipeline. Transcript failure is fatal; frame failure is a warning.
func (f *Fetcher) Fetch(ctx context.Context, req FetchRequest) (FetchResult, error) {
	now := time.Now
	if f.Now != nil {
		now = f.Now
	}
	probe, err := f.Meta.Probe(ctx, req.URL)
	if err != nil {
		return FetchResult{}, fmt.Errorf("probe: %w", err)
	}
	v := probe.Video
	if v.URL == "" {
		v.URL = req.URL
	}
	f.logf("video: %s (%s, %s)", v.Title, v.Channel, FormatTS(v.Duration))

	dir := req.Dir
	if dir == "" {
		dir, err = f.Store.Locate(v.ID, FolderName(now(), req.Slug, v.Title, v.ID))
		if err != nil {
			return FetchResult{}, err
		}
	}
	if !req.Force {
		if m, ok, err := f.Store.LoadManifest(dir); err == nil && ok && m.Video.ID == v.ID {
			f.logf("cached: %s (use --force to fetch again)", dir)
			return FetchResult{Dir: dir, Manifest: m, Cached: true}, nil
		}
	}

	m := Manifest{SchemaVersion: SchemaVersion, Video: v, Chapters: probe.Chapters}
	var mu sync.Mutex
	warn := func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		f.logf("warning: %s", msg)
		mu.Lock()
		m.Warnings = append(m.Warnings, msg)
		mu.Unlock()
	}

	var wg sync.WaitGroup
	var segs []Segment
	var info TranscriptInfo
	var tErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		segs, info, tErr = f.transcript(ctx, req, probe, warn)
	}()
	var cands []FrameCandidate
	if !req.NoFrames {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			cands, err = f.candidates(ctx, req, v.Duration)
			if err != nil {
				warn("frames skipped: %v", err)
			}
		}()
	}
	wg.Wait()
	if tErr != nil {
		return FetchResult{}, tErr
	}
	m.Segments, m.Transcript = segs, info

	picked := SelectFrames(cands, req.MaxFrames)
	if m.Frames, err = f.Store.SaveFrames(dir, picked); err != nil {
		return FetchResult{}, err
	}
	if m.Frames == nil {
		m.Frames = []Frame{}
	}
	m.FetchedAt = now().UTC().Format(time.RFC3339)
	if err := f.Store.SaveManifest(dir, m); err != nil {
		return FetchResult{}, err
	}
	if err := f.Store.SaveTranscript(dir, RenderTranscript(m)); err != nil {
		return FetchResult{}, err
	}
	return FetchResult{Dir: dir, Manifest: m}, nil
}

func (f *Fetcher) transcript(ctx context.Context, req FetchRequest, p Probe, warn func(string, ...any)) ([]Segment, TranscriptInfo, error) {
	if tr, ok := ChooseSubtitle(p.Subtitles, p.Video.Language, req.Langs); ok {
		f.logf("subtitles: %s (auto=%v)", tr.Lang, tr.Auto)
		segs, err := f.Subs.FetchSubtitle(ctx, req.URL, tr, subdir(req.WorkDir, "subs"))
		if err == nil && len(segs) > 0 {
			src := "subtitles-manual"
			if tr.Auto {
				src = "subtitles-auto"
			}
			return segs, TranscriptInfo{Source: src, Language: tr.Lang}, nil
		}
		warn("subtitles %s unusable: %v", tr.Lang, err)
	}
	if len(f.STT) == 0 {
		return nil, TranscriptInfo{}, ErrNoTranscript
	}
	f.logf("downloading audio for speech-to-text")
	audio, err := f.Media.DownloadAudio(ctx, req.URL, subdir(req.WorkDir, "audio"))
	if err != nil {
		return nil, TranscriptInfo{}, fmt.Errorf("download audio: %w", err)
	}
	chunks, err := f.Audio.Chunk(ctx, audio, subdir(req.WorkDir, "chunks"), ChunkSec)
	if err != nil {
		return nil, TranscriptInfo{}, fmt.Errorf("chunk audio: %w", err)
	}
	for _, t := range f.STT {
		segs, err := transcribeChunks(ctx, t, chunks, p.Video.Language, f.logf)
		if err == nil && len(segs) > 0 {
			return segs, TranscriptInfo{Source: t.Name(), Language: p.Video.Language}, nil
		}
		warn("%s failed: %v", t.Name(), err)
	}
	return nil, TranscriptInfo{}, ErrNoTranscript
}

func transcribeChunks(ctx context.Context, t Transcriber, chunks []AudioChunk, lang string, logf func(string, ...any)) ([]Segment, error) {
	var all []Segment
	for i, c := range chunks {
		logf("%s: chunk %d/%d", t.Name(), i+1, len(chunks))
		segs, err := t.Transcribe(ctx, c.Path, lang)
		if err != nil {
			return nil, fmt.Errorf("chunk %d: %w", i+1, err)
		}
		for _, s := range segs {
			s.Start += c.Offset
			s.End += c.Offset
			all = append(all, s)
		}
	}
	return all, nil
}

func (f *Fetcher) candidates(ctx context.Context, req FetchRequest, duration float64) ([]FrameCandidate, error) {
	f.logf("downloading video (<= %dp) for frames", req.MaxHeight)
	video, err := f.Media.DownloadVideo(ctx, req.URL, subdir(req.WorkDir, "video"), req.MaxHeight)
	if err != nil {
		return nil, fmt.Errorf("download video: %w", err)
	}
	return f.Frames.Candidates(ctx, video, subdir(req.WorkDir, "frames"), FrameInterval(duration, req.MinFrames))
}

func subdir(work, name string) string {
	d := filepath.Join(work, name)
	_ = os.MkdirAll(d, 0o755)
	return d
}
