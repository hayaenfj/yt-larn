package ytdlp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hayaenfj/yt-larn/internal/core"
)

const probeJSON = `{
 "id": "example0001", "title": "Talk", "uploader": "Up", "channel": "Chan",
 "duration": 754.2, "upload_date": "20260101", "language": "en",
 "webpage_url": "https://example.com/videos/example0001", "extractor_key": "Youtube",
 "chapters": [{"start_time": 0, "end_time": 60, "title": "Intro"}],
 "subtitles": {"en": [{"ext": "vtt"}], "live_chat": [{"ext": "json"}]},
 "automatic_captions": {"en-orig": [{"ext": "vtt"}], "ja": [{"ext": "vtt"}]}
}`

func TestParseProbe(t *testing.T) {
	p, err := ParseProbe([]byte(probeJSON))
	if err != nil {
		t.Fatal(err)
	}
	if p.Video.Channel != "Chan" || p.Video.Duration != 754.2 || p.Video.Language != "en" || len(p.Chapters) != 1 {
		t.Errorf("probe = %+v", p)
	}
	want := []core.SubtitleTrack{{Lang: "en"}, {Lang: "live_chat"}, {Lang: "en-orig", Auto: true}, {Lang: "ja", Auto: true}}
	if len(p.Subtitles) != len(want) {
		t.Fatalf("tracks = %+v", p.Subtitles)
	}
	for i := range want {
		if p.Subtitles[i] != want[i] {
			t.Errorf("track %d = %+v want %+v", i, p.Subtitles[i], want[i])
		}
	}
	if _, err := ParseProbe([]byte(`{}`)); err == nil {
		t.Error("json without id accepted")
	}
}

func TestFetchSubtitleArgsAndParse(t *testing.T) {
	dir := t.TempDir()
	var got []string
	c := &Client{Bin: "yt-dlp", ExtraArgs: []string{"--cookies-from-browser", "chrome"},
		Run: func(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
			got = args
			os.WriteFile(filepath.Join(dir, "sub.en-orig.vtt"), []byte("WEBVTT\n\n00:00.000 --> 00:01.000\nhi\n"), 0o644)
			return nil, nil, nil
		}}
	segs, err := c.FetchSubtitle(context.Background(), "-u", core.SubtitleTrack{Lang: "en-orig", Auto: true}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 1 || segs[0].Text != "hi" {
		t.Errorf("segs = %+v", segs)
	}
	joined := strings.Join(got, " ")
	for _, want := range []string{"--cookies-from-browser chrome", "--write-auto-subs", `--sub-langs ^en-orig$`, "-- -u"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q missing %q", joined, want)
		}
	}
}
