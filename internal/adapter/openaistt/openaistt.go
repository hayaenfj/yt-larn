// Package openaistt adapts any OpenAI-compatible /audio/transcriptions
// endpoint (OpenAI, Groq, a local server) to core.Transcriber.
package openaistt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hayaenfj/yt-larn/internal/adapter/cmdrun"
	"github.com/hayaenfj/yt-larn/internal/core"
)

// Client posts WAV chunks and asks for verbose_json to get segment timings.
type Client struct {
	Label   string // shown in manifest.json, e.g. api:groq
	BaseURL string // e.g. https://api.groq.com/openai/v1
	APIKey  string
	Model   string
	HTTP    *http.Client
	Backoff time.Duration // first retry wait; doubled each retry
}

func (c *Client) Name() string { return c.Label }

// Transcribe implements core.Transcriber. 429 and 5xx are retried twice.
func (c *Client) Transcribe(ctx context.Context, wav, lang string) ([]core.Segment, error) {
	audio, err := os.ReadFile(wav)
	if err != nil {
		return nil, err
	}
	wait := c.Backoff
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
		}
		segs, retry, err := c.post(ctx, filepath.Base(wav), audio, lang)
		if err == nil {
			return segs, nil
		}
		lastErr = err
		if !retry {
			break
		}
	}
	return nil, lastErr
}

func (c *Client) post(ctx context.Context, name string, audio []byte, lang string) ([]core.Segment, bool, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err != nil {
		return nil, false, err
	}
	fw.Write(audio)
	mw.WriteField("model", c.Model)
	mw.WriteField("response_format", "verbose_json")
	if lang != "" {
		mw.WriteField("language", strings.SplitN(lang, "-", 2)[0])
	}
	mw.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/audio/transcriptions", &body)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Minute}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode != http.StatusOK {
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retry, fmt.Errorf("%s: HTTP %d: %s", c.Label, resp.StatusCode, cmdrun.Tail(string(data), 300))
	}
	segs, err := ParseVerboseJSON(data)
	return segs, false, err
}

// ParseVerboseJSON reads a verbose_json transcription response.
func ParseVerboseJSON(data []byte) ([]core.Segment, error) {
	var out struct {
		Text     string `json:"text"`
		Segments []struct {
			Start float64 `json:"start"`
			End   float64 `json:"end"`
			Text  string  `json:"text"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse transcription: %w", err)
	}
	var segs []core.Segment
	for _, s := range out.Segments {
		if t := strings.TrimSpace(s.Text); t != "" {
			segs = append(segs, core.Segment{Start: s.Start, End: s.End, Text: t})
		}
	}
	if len(segs) == 0 && strings.TrimSpace(out.Text) != "" {
		return nil, fmt.Errorf("response has text but no segments; the endpoint must support response_format=verbose_json")
	}
	return segs, nil
}
