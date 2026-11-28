// Package skill embeds the yt-learn agent skill (SKILL.md and its references)
// so the ytl binary can install it for Claude Code and Codex, and installs
// the skills that yt-learn generates from videos.
package skill

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hayaenfj/yt-larn/internal/library"
)

// Name is the skill folder name.
const Name = "yt-learn"

//go:embed SKILL.md references/*.md
var Files embed.FS

// Install writes the skill into dir (e.g. ~/.claude/skills/yt-learn),
// replacing an earlier install and removing files that no longer ship.
func Install(dir string) error {
	keep := map[string]bool{}
	err := fs.WalkDir(Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(p))
		keep[dst] = true
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := Files.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		return err
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || keep[p] {
			return err
		}
		return os.Remove(p)
	})
}

// InstallGenerated installs a SKILL.md made from a video into
// skillsDir/<name>/SKILL.md and returns that folder. It refuses to replace a
// skill that did not come from the same video (one the user wrote, say)
// unless force is set.
func InstallGenerated(skillMD []byte, skillsDir string, force bool) (string, error) {
	d, err := library.ParseSkill(skillMD)
	if err != nil {
		return "", err
	}
	name := d.Meta.Name
	if name == "" || library.ReservedSkillNames[name] || filepath.Base(name) != name {
		return "", fmt.Errorf("skill name %q cannot be installed", name)
	}
	dir := filepath.Join(skillsDir, name)
	dst := filepath.Join(dir, "SKILL.md")
	if old, err := os.ReadFile(dst); err == nil && !force {
		prev, _ := library.ParseSkill(old)
		if prev.Meta.Metadata.VideoID != d.Meta.Metadata.VideoID {
			return "", fmt.Errorf("%s already holds a skill that was not made from this video; pass --force to replace it", dir)
		}
	} else if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 && !force {
		return "", fmt.Errorf("%s already exists and is not a yt-learn skill; pass --force to replace it", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, skillMD, 0o644); err != nil {
		return "", err
	}
	return dir, os.Rename(tmp, dst)
}
