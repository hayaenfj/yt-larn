// Package whispercpp adapts the whisper.cpp CLI (whisper-cli) to core.Transcriber.
package whispercpp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/hayaenfj/yt-larn/internal/adapter/cmdrun"
	"github.com/hayaenfj/yt-larn/internal/core"
)

// Whisper runs whisper-cli locally; nothing leaves the machine.
type Whisper struct {
	Bin   string
	Model string // path to a ggml model, e.g. ggml-large-v3-turbo.bin
	Run   cmdrun.Runner
}

func (w *Whisper) Name() string { return "whisper.cpp" }

// Transcribe implements core.Transcriber.
func (w *Whisper) Transcribe(ctx context.Context, wav, lang string) ([]core.Segment, error) {
	if lang == "" {
		lang = "auto"
	}
	base := strings.TrimSuffix(wav, ".wav")
	if _, _, err := w.Run(ctx, w.Bin, "-m", w.Model, "-f", wav, "-l", lang, "-oj", "-of", base, "-np"); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(base + ".json")
	if err != nil {
		return nil, err
	}
	return ParseJSON(data)
}

// ParseJSON reads whisper-cli -oj output.
func ParseJSON(data []byte) ([]core.Segment, error) {
	var out struct {
		Transcription []struct {
			Offsets struct {
				From int `json:"from"`
				To   int `json:"to"`
			} `json:"offsets"`
			Text string `json:"text"`
		} `json:"transcription"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse whisper json: %w", err)
	}
	var segs []core.Segment
	for _, t := range out.Transcription {
		if txt := strings.TrimSpace(t.Text); txt != "" {
			segs = append(segs, core.Segment{Start: float64(t.Offsets.From) / 1000, End: float64(t.Offsets.To) / 1000, Text: txt})
		}
	}
	return segs, nil
}
