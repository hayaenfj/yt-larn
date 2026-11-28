// Package ytdlp adapts the yt-dlp CLI to the core MetadataSource,
// SubtitleSource and MediaSource ports.
package ytdlp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/hayaenfj/yt-larn/internal/adapter/cmdrun"
	"github.com/hayaenfj/yt-larn/internal/core"
)

// Client calls yt-dlp. ExtraArgs (e.g. --cookies-from-browser chrome) go before every URL.
type Client struct {
	Bin       string
	ExtraArgs []string
	Run       cmdrun.Runner
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	full := append([]string{"--no-playlist", "--no-warnings"}, c.ExtraArgs...)
	full = append(full, args...)
	out, _, err := c.Run(ctx, c.Bin, full...)
	return out, err
}

// Probe implements core.MetadataSource.
func (c *Client) Probe(ctx context.Context, url string) (core.Probe, error) {
	out, err := c.run(ctx, "-J", "--", url)
	if err != nil {
		return core.Probe{}, err
	}
	return ParseProbe(out)
}

type info struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Uploader    string  `json:"uploader"`
	Channel     string  `json:"channel"`
	Duration    float64 `json:"duration"`
	UploadDate  string  `json:"upload_date"`
	Language    string  `json:"language"`
	WebpageURL  string  `json:"webpage_url"`
	Extractor   string  `json:"extractor_key"`
	Description string  `json:"description"`
	Chapters    []struct {
		Start float64 `json:"start_time"`
		End   float64 `json:"end_time"`
		Title string  `json:"title"`
	} `json:"chapters"`
	Subtitles map[string]json.RawMessage `json:"subtitles"`
	Auto      map[string]json.RawMessage `json:"automatic_captions"`
}

// ParseProbe converts `yt-dlp -J` output.
func ParseProbe(data []byte) (core.Probe, error) {
	var in info
	if err := json.Unmarshal(data, &in); err != nil {
		return core.Probe{}, fmt.Errorf("parse yt-dlp json: %w", err)
	}
	if in.ID == "" {
		return core.Probe{}, fmt.Errorf("yt-dlp json has no id")
	}
	ch := in.Channel
	if ch == "" {
		ch = in.Uploader
	}
	p := core.Probe{Video: core.Video{
		ID: in.ID, URL: in.WebpageURL, Title: in.Title, Channel: ch, UploadDate: in.UploadDate,
		Duration: in.Duration, Language: in.Language, Extractor: in.Extractor, Description: in.Description,
	}}
	for _, c := range in.Chapters {
		p.Chapters = append(p.Chapters, core.Chapter{Start: c.Start, End: c.End, Title: c.Title})
	}
	p.Subtitles = append(tracks(in.Subtitles, false), tracks(in.Auto, true)...)
	return p, nil
}

func tracks(m map[string]json.RawMessage, auto bool) []core.SubtitleTrack {
	var langs []string
	for l := range m {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	var out []core.SubtitleTrack
	for _, l := range langs {
		out = append(out, core.SubtitleTrack{Lang: l, Auto: auto})
	}
	return out
}

// FetchSubtitle implements core.SubtitleSource.
func (c *Client) FetchSubtitle(ctx context.Context, url string, tr core.SubtitleTrack, dir string) ([]core.Segment, error) {
	write := "--write-subs"
	if tr.Auto {
		write = "--write-auto-subs"
	}
	_, err := c.run(ctx, "--skip-download", write,
		"--sub-langs", "^"+regexp.QuoteMeta(tr.Lang)+"$",
		"--sub-format", "vtt/best", "--convert-subs", "vtt",
		"-o", filepath.Join(dir, "sub.%(ext)s"), "--", url)
	if err != nil {
		return nil, err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "sub*.vtt"))
	if len(files) == 0 {
		return nil, fmt.Errorf("yt-dlp wrote no .vtt for %s", tr.Lang)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		return nil, err
	}
	return core.ParseVTT(string(data)), nil
}

// DownloadVideo implements core.MediaSource. Audio is not needed for frames.
func (c *Client) DownloadVideo(ctx context.Context, url, dir string, maxHeight int) (string, error) {
	f := fmt.Sprintf("bv*[height<=%d]/b[height<=%d]/wv*/w", maxHeight, maxHeight)
	return c.download(ctx, url, dir, "video", f)
}

// DownloadAudio implements core.MediaSource.
func (c *Client) DownloadAudio(ctx context.Context, url, dir string) (string, error) {
	return c.download(ctx, url, dir, "audio", "ba/b")
}

func (c *Client) download(ctx context.Context, url, dir, name, format string) (string, error) {
	if _, err := c.run(ctx, "-f", format, "-o", filepath.Join(dir, name+".%(ext)s"), "--", url); err != nil {
		return "", err
	}
	files, _ := filepath.Glob(filepath.Join(dir, name+".*"))
	for _, f := range files {
		if !strings.HasSuffix(f, ".part") && !strings.HasSuffix(f, ".ytdl") {
			return f, nil
		}
	}
	return "", fmt.Errorf("yt-dlp produced no %s file", name)
}
