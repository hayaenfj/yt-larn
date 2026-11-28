package core

import "context"

// MetadataSource reads video metadata and the list of subtitle tracks.
type MetadataSource interface {
	Probe(ctx context.Context, url string) (Probe, error)
}

// SubtitleSource downloads one subtitle track and returns it as segments.
type SubtitleSource interface {
	FetchSubtitle(ctx context.Context, url string, track SubtitleTrack, workDir string) ([]Segment, error)
}

// MediaSource downloads media files into workDir and returns their paths.
type MediaSource interface {
	DownloadVideo(ctx context.Context, url, workDir string, maxHeight int) (string, error)
	DownloadAudio(ctx context.Context, url, workDir string) (string, error)
}

// FrameExtractor extracts candidate stills at scene changes, and at least
// one every interval seconds.
type FrameExtractor interface {
	Candidates(ctx context.Context, videoPath, workDir string, interval float64) ([]FrameCandidate, error)
}

// AudioChunker converts audio into 16 kHz mono WAV chunks of at most chunkSec seconds.
type AudioChunker interface {
	Chunk(ctx context.Context, audioPath, workDir string, chunkSec int) ([]AudioChunk, error)
}

// Transcriber turns one WAV chunk into segments timed from the chunk start.
type Transcriber interface {
	Name() string
	Transcribe(ctx context.Context, wavPath, lang string) ([]Segment, error)
}

// Store persists fetch results in the library.
type Store interface {
	// Locate returns the folder that already holds videoID, or creates root/folder.
	Locate(videoID, folder string) (string, error)
	LoadManifest(dir string) (Manifest, bool, error)
	SaveFrames(dir string, picked []FrameCandidate) ([]Frame, error)
	SaveManifest(dir string, m Manifest) error
	SaveTranscript(dir string, data []byte) error
}
