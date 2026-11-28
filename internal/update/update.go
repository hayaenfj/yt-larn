// Package update replaces the running ytl binary with the latest release.
// It knows nothing about GitHub; releases come through the Releases port.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ChecksumsFile is the release asset that lists "sha256  name" for every binary.
const ChecksumsFile = "checksums.txt"

type Asset struct{ Name, URL string }

type Release struct {
	Tag    string
	Assets []Asset
}

// Releases is the port to wherever releases are published.
type Releases interface {
	Latest(ctx context.Context) (Release, error)
	Download(ctx context.Context, url string) ([]byte, error)
}

// AssetName is the binary published for one platform.
func AssetName(goos, goarch string) string {
	n := "ytl_" + goos + "_" + goarch
	if goos == "windows" {
		n += ".exe"
	}
	return n
}

// parse reads "v1.2.3" or "1.2.3". ok is false for anything else (a dev build).
func parse(v string) (n [3]int, ok bool) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
	if len(parts) != 3 {
		return n, false
	}
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return n, false
		}
		n[i] = x
	}
	return n, true
}

// Newer reports whether release tag is newer than the current version.
// A current version that is not x.y.z (a dev build) is older than any release.
func Newer(tag, current string) bool {
	t, ok := parse(tag)
	if !ok {
		return false
	}
	c, ok := parse(current)
	if !ok {
		return true
	}
	for i := range t {
		if t[i] != c[i] {
			return t[i] > c[i]
		}
	}
	return false
}

// Checksum finds the sha256 of name in a sha256sum-style listing.
func Checksum(sums []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), true
		}
	}
	return "", false
}

type Result struct {
	From, To string
	Updated  bool
}

// Run replaces exe with the latest release when that release is newer.
// The download must match the release's checksums.txt, or exe is left as is.
func Run(ctx context.Context, src Releases, current, goos, goarch, exe string) (Result, error) {
	rel, err := src.Latest(ctx)
	if err != nil {
		return Result{}, err
	}
	res := Result{From: current, To: strings.TrimPrefix(rel.Tag, "v")}
	if !Newer(rel.Tag, current) {
		return res, nil
	}
	urls := map[string]string{}
	for _, a := range rel.Assets {
		urls[a.Name] = a.URL
	}
	name := AssetName(goos, goarch)
	if urls[name] == "" {
		return res, fmt.Errorf("release %s has no binary for %s/%s", rel.Tag, goos, goarch)
	}
	if urls[ChecksumsFile] == "" {
		return res, fmt.Errorf("release %s has no %s", rel.Tag, ChecksumsFile)
	}
	sums, err := src.Download(ctx, urls[ChecksumsFile])
	if err != nil {
		return res, err
	}
	want, ok := Checksum(sums, name)
	if !ok {
		return res, fmt.Errorf("%s does not list %s", ChecksumsFile, name)
	}
	bin, err := src.Download(ctx, urls[name])
	if err != nil {
		return res, err
	}
	sum := sha256.Sum256(bin)
	if got := hex.EncodeToString(sum[:]); got != want {
		return res, fmt.Errorf("%s: sha256 %s, want %s; not installed", name, got, want)
	}
	if err := Replace(exe, bin); err != nil {
		return res, err
	}
	res.Updated = true
	return res, nil
}

// Replace swaps exe for data through a temporary file in the same folder,
// so a failed update never leaves a half-written binary.
func Replace(exe string, data []byte) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".ytl-update-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s: %w", exe, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// a running .exe cannot be overwritten, but it can be renamed
		old := exe + ".old"
		os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), exe)
}
