// Package core holds the domain model and use cases of ytl.
// It depends only on the standard library and on the ports defined in ports.go.
package core

// SchemaVersion is the version of manifest.json written by Fetch.
const SchemaVersion = 1

// Video is the metadata of one source video.
type Video struct {
	ID          string  `json:"id"`
	URL         string  `json:"url"`
	Title       string  `json:"title"`
	Channel     string  `json:"channel"`
	UploadDate  string  `json:"upload_date,omitempty"`
	Duration    float64 `json:"duration"`
	Language    string  `json:"language,omitempty"`
	Extractor   string  `json:"extractor,omitempty"`
	Description string  `json:"description,omitempty"`
}

// Chapter is a chapter marker published with the video.
type Chapter struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Title string  `json:"title"`
}

// Segment is one timed piece of transcript text. Times are in seconds.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// SubtitleTrack is a subtitle track the source offers.
type SubtitleTrack struct {
	Lang string
	Auto bool // automatic captions (speech recognition by the platform)
}

// Probe is what a MetadataSource learns about a URL without downloading media.
type Probe struct {
	Video     Video
	Chapters  []Chapter
	Subtitles []SubtitleTrack
}

// FrameCandidate is an extracted still image before selection.
type FrameCandidate struct {
	Path  string
	Time  float64
	Thumb Thumb
}

// Frame is a selected still image stored in the video folder.
type Frame struct {
	File string  `json:"file"` // relative to the video folder, e.g. frames/frame_04m09s.jpg
	Time float64 `json:"time"`
}

// AudioChunk is a piece of audio to transcribe, starting at Offset seconds.
type AudioChunk struct {
	Path   string
	Offset float64
}

// TranscriptInfo records where the transcript came from.
type TranscriptInfo struct {
	Source   string `json:"source"` // subtitles-manual, subtitles-auto, or a Transcriber name
	Language string `json:"language,omitempty"`
}

// Manifest is the machine-readable record of one fetched video (manifest.json).
type Manifest struct {
	SchemaVersion int            `json:"schema_version"`
	Video         Video          `json:"video"`
	Chapters      []Chapter      `json:"chapters,omitempty"`
	Transcript    TranscriptInfo `json:"transcript"`
	Segments      []Segment      `json:"segments"`
	Frames        []Frame        `json:"frames"`
	Warnings      []string       `json:"warnings,omitempty"`
	FetchedAt     string         `json:"fetched_at"`
}
