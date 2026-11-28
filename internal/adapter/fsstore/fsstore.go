// Package fsstore adapts the library folder on disk to core.Store.
package fsstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hayaenfj/yt-larn/internal/core"
)

// Store keeps one folder per video under Root.
type Store struct {
	Root string
}

// Locate implements core.Store: a video fetched before keeps its folder.
func (s *Store) Locate(videoID, folder string) (string, error) {
	manifests, _ := filepath.Glob(filepath.Join(s.Root, "*", "manifest.json"))
	for _, p := range manifests {
		var m struct {
			Video struct {
				ID string `json:"id"`
			} `json:"video"`
		}
		if data, err := os.ReadFile(p); err == nil && json.Unmarshal(data, &m) == nil && m.Video.ID == videoID {
			return filepath.Dir(p), nil
		}
	}
	dir := filepath.Join(s.Root, folder)
	return dir, os.MkdirAll(dir, 0o755)
}

// LoadManifest implements core.Store.
func (s *Store) LoadManifest(dir string) (core.Manifest, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if errors.Is(err, os.ErrNotExist) {
		return core.Manifest{}, false, nil
	}
	if err != nil {
		return core.Manifest{}, false, err
	}
	var m core.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return core.Manifest{}, false, fmt.Errorf("%s: %w", filepath.Join(dir, "manifest.json"), err)
	}
	return m, true, nil
}

// SaveFrames implements core.Store. Frames of an earlier fetch are replaced.
func (s *Store) SaveFrames(dir string, picked []core.FrameCandidate) ([]core.Frame, error) {
	fdir := filepath.Join(dir, "frames")
	if err := os.RemoveAll(fdir); err != nil {
		return nil, err
	}
	if len(picked) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(fdir, 0o755); err != nil {
		return nil, err
	}
	out := make([]core.Frame, 0, len(picked))
	used := map[string]bool{}
	for _, c := range picked {
		rel := "frames/" + core.FrameName(c.Time) + ".jpg"
		if used[rel] { // two stills in the same second: keep the first
			continue
		}
		used[rel] = true
		if err := copyFile(c.Path, filepath.Join(dir, rel)); err != nil {
			return nil, err
		}
		out = append(out, core.Frame{File: rel, Time: c.Time})
	}
	return out, nil
}

// SaveManifest implements core.Store.
func (s *Store) SaveManifest(dir string, m core.Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, "manifest.json"), append(data, '\n'))
}

// SaveTranscript implements core.Store.
func (s *Store) SaveTranscript(dir string, data []byte) error {
	return writeFile(filepath.Join(dir, "transcript.md"), data)
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
