// Command ytl fetches videos, verifies the skills written from them, installs
// those skills and builds the library index. It is the composition root: adapters are wired to the
// core use cases here and nowhere else.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/hayaenfj/yt-larn/internal/adapter/cmdrun"
	"github.com/hayaenfj/yt-larn/internal/adapter/ffmpeg"
	"github.com/hayaenfj/yt-larn/internal/adapter/fsstore"
	"github.com/hayaenfj/yt-larn/internal/adapter/github"
	"github.com/hayaenfj/yt-larn/internal/adapter/openaistt"
	"github.com/hayaenfj/yt-larn/internal/adapter/whispercpp"
	"github.com/hayaenfj/yt-larn/internal/adapter/ytdlp"
	"github.com/hayaenfj/yt-larn/internal/core"
	"github.com/hayaenfj/yt-larn/internal/library"
	"github.com/hayaenfj/yt-larn/internal/update"
	"github.com/hayaenfj/yt-larn/skill"
)

var version = "0.1.1"

const usage = `ytl: learn from videos with an AI agent

Usage:
  ytl doctor                         check tools and settings (JSON)
  ytl fetch <url> [flags]            fetch metadata, transcript and frames
  ytl transcript <video-dir> [--page N] [--chars N]
                                     print one page of transcript.md
  ytl index [root]                   regenerate <root>/_INDEX.md
  ytl verify <video-dir|root>        check skill/SKILL.md files; exit 1 on FAIL
  ytl skill install [--claude] [--codex] [--dir DIR]
                                     install the yt-learn skill itself
  ytl skill install <video-dir> [--claude] [--codex] [--dir DIR] [--force]
                                     install the skill made from a video (verified first,
                                     citations removed)
  ytl skill show <video-dir>         print that skill as it would be installed (no verify)
  ytl update                         install the latest release and refresh the skill
  ytl version

Environment:
  YTL_ROOT            library folder (default ~/yt-learn)
  YTL_LANGS           preferred subtitle languages (default ja,en)
  YTL_YTDLP_ARGS      extra yt-dlp arguments, e.g. "--cookies-from-browser chrome"
  YTL_WHISPER_MODEL   whisper.cpp ggml model path (enables local speech-to-text)
  YTL_WHISPER_BIN     whisper.cpp binary (default whisper-cli)
  GROQ_API_KEY / OPENAI_API_KEY, or YTL_STT_BASE_URL + YTL_STT_API_KEY + YTL_STT_MODEL
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var err error
	switch args[0] {
	case "fetch":
		err = cmdFetch(ctx, args[1:], stdout, stderr)
	case "transcript":
		err = cmdTranscript(args[1:], stdout)
	case "verify":
		err = cmdVerify(args[1:], stdout)
	case "index":
		err = cmdIndex(args[1:], stdout)
	case "doctor":
		err = cmdDoctor(stdout)
	case "skill":
		err = cmdSkill(args[1:], stdout)
	case "update":
		err = cmdUpdate(ctx, stdout, stderr)
	case "version", "--version":
		fmt.Fprintln(stdout, "ytl", version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
	if errors.Is(err, errFailed) {
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, "ytl:", err)
		return 1
	}
	return 0
}

var errFailed = errors.New("checks failed")

// parse allows flags before and after positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func libraryRoot() string {
	if v := os.Getenv("YTL_ROOT"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "yt-learn")
}

func cmdFetch(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", libraryRoot(), "library folder")
	dir := fs.String("dir", "", "output folder (default: <root>/YYYY-MM-DD_<slug>)")
	slug := fs.String("slug", "", "folder slug in English kebab-case (default: from the title)")
	langs := fs.String("langs", env("YTL_LANGS", "ja,en"), "preferred subtitle languages")
	minFrames := fs.Int("min-frames", 8, "frames for a video with no scene changes")
	maxFrames := fs.Int("max-frames", 30, "most frames kept")
	maxHeight := fs.Int("max-height", 720, "video height used for frames")
	noFrames := fs.Bool("no-frames", false, "skip video download and frames")
	force := fs.Bool("force", false, "fetch again even if the folder has a manifest")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("fetch needs exactly one URL")
	}
	work, err := os.MkdirTemp("", "ytl-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	run := cmdrun.Runner(cmdrun.Exec)
	yt := &ytdlp.Client{Bin: env("YTL_YTDLP_BIN", "yt-dlp"), ExtraArgs: strings.Fields(os.Getenv("YTL_YTDLP_ARGS")), Run: run}
	ff := &ffmpeg.FFmpeg{Bin: env("YTL_FFMPEG_BIN", "ffmpeg"), Run: run}
	f := &core.Fetcher{
		Meta: yt, Subs: yt, Media: yt, Frames: ff, Audio: ff,
		STT:   transcribers(run),
		Store: &fsstore.Store{Root: *root},
		Log:   func(format string, a ...any) { fmt.Fprintf(stderr, "ytl: "+format+"\n", a...) },
	}
	res, err := f.Fetch(ctx, core.FetchRequest{
		URL: pos[0], Dir: *dir, Slug: *slug, WorkDir: work,
		Langs: splitList(*langs, ","), MinFrames: *minFrames, MaxFrames: *maxFrames,
		MaxHeight: *maxHeight, NoFrames: *noFrames, Force: *force,
	})
	if err != nil {
		return err
	}
	m := res.Manifest
	if m.Warnings == nil {
		m.Warnings = []string{}
	}
	out := map[string]any{
		"dir":               res.Dir,
		"cached":            res.Cached,
		"title":             m.Video.Title,
		"channel":           m.Video.Channel,
		"duration":          core.FormatTS(m.Video.Duration),
		"transcript":        filepath.Join(res.Dir, "transcript.md"),
		"transcript_pages":  len(core.Paginate(string(core.RenderTranscript(m)), core.PageChars)),
		"read_transcript":   fmt.Sprintf("ytl transcript %q --page 1", res.Dir),
		"transcript_source": m.Transcript.Source,
		"segments":          len(m.Segments),
		"frames":            len(m.Frames),
		"chapters":          len(m.Chapters),
		"warnings":          m.Warnings,
	}
	return writeJSON(stdout, out)
}

type sttConfig struct {
	Name, BaseURL, Key, Model string
}

// sttAPI picks the speech-to-text API from the environment.
func sttAPI() (sttConfig, bool) {
	if u := os.Getenv("YTL_STT_BASE_URL"); u != "" {
		return sttConfig{"api:custom", u, os.Getenv("YTL_STT_API_KEY"), env("YTL_STT_MODEL", "whisper-1")}, true
	}
	if k := os.Getenv("GROQ_API_KEY"); k != "" {
		return sttConfig{"api:groq", "https://api.groq.com/openai/v1", k, env("YTL_STT_MODEL", "whisper-large-v3-turbo")}, true
	}
	if k := os.Getenv("OPENAI_API_KEY"); k != "" {
		return sttConfig{"api:openai", "https://api.openai.com/v1", k, env("YTL_STT_MODEL", "whisper-1")}, true
	}
	return sttConfig{}, false
}

// transcribers returns local whisper.cpp first, then an API: audio leaves the
// machine only when local transcription is unavailable or fails.
func transcribers(run cmdrun.Runner) []core.Transcriber {
	var out []core.Transcriber
	if model := os.Getenv("YTL_WHISPER_MODEL"); model != "" {
		if bin, err := exec.LookPath(env("YTL_WHISPER_BIN", "whisper-cli")); err == nil {
			out = append(out, &whispercpp.Whisper{Bin: bin, Model: model, Run: run})
		}
	}
	if c, ok := sttAPI(); ok {
		out = append(out, &openaistt.Client{Label: c.Name, BaseURL: c.BaseURL, APIKey: c.Key, Model: c.Model, Backoff: 2 * time.Second})
	}
	return out
}

// cmdTranscript prints one page of transcript.md, so an agent can read a
// multi-hour transcript in pieces that fit its context.
func cmdTranscript(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("transcript", flag.ContinueOnError)
	page := fs.Int("page", 1, "page number, from 1")
	chars := fs.Int("chars", core.PageChars, "characters per page")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("transcript needs one video folder")
	}
	data, err := os.ReadFile(filepath.Join(pos[0], "transcript.md"))
	if err != nil {
		return err
	}
	pages := core.Paginate(string(data), max(*chars, 1000))
	if *page < 1 || *page > len(pages) {
		return fmt.Errorf("page %d out of range 1..%d", *page, len(pages))
	}
	fmt.Fprintf(stdout, "<!-- page %d/%d -->\n\n%s", *page, len(pages), pages[*page-1])
	if *page < len(pages) {
		fmt.Fprintf(stdout, "<!-- continued: ytl transcript %q --page %d -->\n", pos[0], *page+1)
	} else {
		fmt.Fprintln(stdout, "<!-- end of transcript -->")
	}
	return nil
}

func cmdVerify(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("verify needs one video folder or the library root")
	}
	target, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	var root string
	var folders []string
	if _, err := os.Stat(filepath.Join(target, "manifest.json")); err == nil {
		root, folders = filepath.Dir(target), []string{filepath.Base(target)}
	} else {
		root = target
		entries, err := os.ReadDir(root)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() && core.FolderPattern.MatchString(e.Name()) {
				folders = append(folders, e.Name())
			}
		}
		if len(folders) == 0 {
			return fmt.Errorf("%s holds no manifest.json and no video folders", target)
		}
	}
	failed := 0
	for _, f := range folders {
		findings := library.Verify(os.DirFS(root), f)
		for _, x := range findings {
			fmt.Fprintln(stdout, x)
		}
		if len(findings) == 0 {
			fmt.Fprintf(stdout, "PASS %s\n", f)
		}
		gaps, _ := library.Coverage(os.DirFS(root), f)
		for _, g := range gaps {
			fmt.Fprintf(stdout, "NOTE [coverage] %s: skill cites nothing from %s\n", f, g)
		}
		failed += len(findings)
	}
	if failed > 0 {
		fmt.Fprintf(stdout, "\n%d FAIL. Fix each line above, run `ytl index`, then verify again.\n", failed)
		return errFailed
	}
	return nil
}

func cmdIndex(args []string, stdout io.Writer) error {
	root := libraryRoot()
	if len(args) > 0 {
		root = args[0]
	}
	data, err := library.BuildIndex(os.DirFS(root))
	if err != nil {
		return err
	}
	p := filepath.Join(root, library.IndexFile)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "wrote", p)
	return nil
}

type tool struct {
	OK      bool   `json:"ok"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

func lookTool(bin string, versionArgs ...string) tool {
	p, err := exec.LookPath(bin)
	if err != nil {
		return tool{}
	}
	t := tool{OK: true, Path: p}
	if len(versionArgs) > 0 {
		if out, err := exec.Command(p, versionArgs...).Output(); err == nil {
			t.Version = strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
		}
	}
	return t
}

func cmdDoctor(stdout io.Writer) error {
	var stt []string
	for _, t := range transcribers(cmdrun.Exec) {
		stt = append(stt, t.Name())
	}
	out := map[string]any{
		"version": version,
		"ytdlp":   lookTool(env("YTL_YTDLP_BIN", "yt-dlp"), "--version"),
		"ffmpeg":  lookTool(env("YTL_FFMPEG_BIN", "ffmpeg"), "-version"),
		"stt":     stt,
		"root":    libraryRoot(),
	}
	if os.Getenv("YTL_WHISPER_MODEL") != "" && len(stt) == 0 {
		out["whisper_problem"] = "YTL_WHISPER_MODEL is set but " + env("YTL_WHISPER_BIN", "whisper-cli") + " is not on PATH"
	}
	if len(stt) == 0 {
		out["hint"] = "Videos without subtitles need speech-to-text: install whisper.cpp (brew install whisper-cpp) and set YTL_WHISPER_MODEL, or set GROQ_API_KEY / OPENAI_API_KEY."
	}
	return writeJSON(stdout, out)
}

func cmdSkill(args []string, stdout io.Writer) error {
	if len(args) == 2 && args[0] == "show" {
		// no verify gate: the audit and the evals read the skill before it passes
		data, err := os.ReadFile(filepath.Join(args[1], filepath.FromSlash(library.SkillFile)))
		if err != nil {
			return err
		}
		_, err = stdout.Write(library.Strip(data))
		return err
	}
	if len(args) == 0 || args[0] != "install" {
		return fmt.Errorf("usage: ytl skill install [<video-dir>] [--claude] [--codex] [--dir DIR] [--force]")
	}
	fs := flag.NewFlagSet("skill install", flag.ContinueOnError)
	claude := fs.Bool("claude", false, "install for Claude Code")
	codex := fs.Bool("codex", false, "install for Codex")
	dir := fs.String("dir", "", "install into DIR/<skill name>")
	force := fs.Bool("force", false, "replace a skill of the same name that was not made from this video")
	pos, err := parse(fs, args[1:])
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return fmt.Errorf("skill install takes at most one video folder")
	}
	var generated []byte
	if len(pos) == 1 {
		if generated, err = verifiedSkill(pos[0], stdout); err != nil {
			return err
		}
	}
	home, _ := os.UserHomeDir()
	claudeHome := env("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	codexHome := env("CODEX_HOME", filepath.Join(home, ".codex"))
	var targets []string // folders that hold skills
	if *dir != "" {
		targets = append(targets, *dir)
	}
	if !*claude && !*codex && *dir == "" {
		// default: every agent that is installed
		*claude, *codex = exists(claudeHome), exists(codexHome)
		if !*claude && !*codex {
			return fmt.Errorf("neither %s nor %s exists; pass --claude, --codex or --dir", claudeHome, codexHome)
		}
	}
	if *claude {
		targets = append(targets, filepath.Join(claudeHome, "skills"))
	}
	if *codex {
		targets = append(targets, filepath.Join(codexHome, "skills"))
	}
	for _, t := range targets {
		dst := filepath.Join(t, skill.Name)
		if generated != nil {
			if dst, err = skill.InstallGenerated(generated, t, *force); err != nil {
				return err
			}
		} else if err := skill.Install(dst); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "installed", dst)
	}
	return nil
}

// verifiedSkill returns <video-dir>/skill/SKILL.md as it is installed
// (citations stripped), once the folder passes verify, so only skills backed
// by the video are installed.
func verifiedSkill(videoDir string, stdout io.Writer) ([]byte, error) {
	dir, err := filepath.Abs(videoDir)
	if err != nil {
		return nil, err
	}
	findings := library.Verify(os.DirFS(filepath.Dir(dir)), filepath.Base(dir))
	for _, f := range findings {
		fmt.Fprintln(stdout, f)
	}
	if len(findings) > 0 {
		return nil, fmt.Errorf("%s does not pass verify; fix it before installing", videoDir)
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(library.SkillFile)))
	if err != nil {
		return nil, err
	}
	return library.Strip(data), nil
}

const releaseRepo = "hayaenfj/yt-larn"

func cmdUpdate(ctx context.Context, stdout, stderr io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	src := &github.Client{Repo: releaseRepo, Token: os.Getenv("GITHUB_TOKEN")}
	res, err := update.Run(ctx, src, version, runtime.GOOS, runtime.GOARCH, exe)
	if err != nil {
		return err
	}
	if !res.Updated {
		fmt.Fprintf(stdout, "ytl %s is up to date (latest release %s)\n", version, res.To)
		return nil
	}
	fmt.Fprintf(stdout, "updated ytl %s -> %s (%s)\n", res.From, res.To, exe)
	// The skill text is embedded in the binary: refresh the copies already
	// installed, using the new binary, and add none that were not there.
	home, _ := os.UserHomeDir()
	for _, agentHome := range []string{
		env("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")),
		env("CODEX_HOME", filepath.Join(home, ".codex")),
	} {
		skills := filepath.Join(agentHome, "skills")
		if !exists(filepath.Join(skills, skill.Name)) {
			continue
		}
		cmd := exec.CommandContext(ctx, exe, "skill", "install", "--dir", skills)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("refresh skill in %s: %w", skills, err)
		}
	}
	return nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func splitList(s, sep string) []string {
	out := []string{}
	for _, x := range strings.Split(s, sep) {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
