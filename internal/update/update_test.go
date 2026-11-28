package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		tag, current string
		want         bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"v0.1.0", "0.1.0", false},
		{"v0.1.0", "0.2.0", false},
		{"v0.10.0", "0.9.0", true}, // numbers, not strings
		{"v1.0.0", "0.99.99", true},
		{"v0.1.1", "0.1.0", true},
		{"v0.1.0", "dev", true},     // dev build updates to any release
		{"nightly", "0.1.0", false}, // a tag that is not a version never wins
	}
	for _, c := range cases {
		if got := Newer(c.tag, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.tag, c.current, got, c.want)
		}
	}
}

type fake struct {
	rel   Release
	files map[string][]byte
}

func (f fake) Latest(context.Context) (Release, error) { return f.rel, nil }
func (f fake) Download(_ context.Context, url string) ([]byte, error) {
	b, ok := f.files[url]
	if !ok {
		return nil, errors.New("404 " + url)
	}
	return b, nil
}

func release(tag string, bin []byte, sumOf []byte) fake {
	name := AssetName("linux", "amd64")
	s := sha256.Sum256(sumOf)
	sums := hex.EncodeToString(s[:]) + "  " + name + "\n" + strings.Repeat("0", 64) + "  ytl_darwin_arm64\n"
	return fake{
		rel:   Release{Tag: tag, Assets: []Asset{{name, "u/bin"}, {ChecksumsFile, "u/sums"}}},
		files: map[string][]byte{"u/bin": bin, "u/sums": []byte(sums)},
	}
}

func exe(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "ytl")
	if err := os.WriteFile(p, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func content(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRunInstallsNewerRelease(t *testing.T) {
	p := exe(t)
	res, err := Run(context.Background(), release("v0.2.0", []byte("new"), []byte("new")), "0.1.0", "linux", "amd64", p)
	if err != nil || !res.Updated || res.To != "0.2.0" {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if got := content(t, p); got != "new" {
		t.Errorf("binary = %q, want new", got)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("binary not executable: %v", fi.Mode())
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".ytl-update-*"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestRunKeepsBinaryWhenUpToDate(t *testing.T) {
	p := exe(t)
	res, err := Run(context.Background(), release("v0.1.0", []byte("new"), []byte("new")), "0.1.0", "linux", "amd64", p)
	if err != nil || res.Updated {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if got := content(t, p); got != "old" {
		t.Errorf("binary replaced although up to date: %q", got)
	}
}

func TestRunRejectsChecksumMismatch(t *testing.T) {
	p := exe(t)
	_, err := Run(context.Background(), release("v0.2.0", []byte("tampered"), []byte("new")), "0.1.0", "linux", "amd64", p)
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("err = %v, want sha256 mismatch", err)
	}
	if got := content(t, p); got != "old" {
		t.Errorf("binary replaced by a download that failed the check: %q", got)
	}
}

func TestRunNeedsBinaryForThisPlatform(t *testing.T) {
	p := exe(t)
	_, err := Run(context.Background(), release("v0.2.0", []byte("new"), []byte("new")), "0.1.0", "freebsd", "riscv64", p)
	if err == nil || !strings.Contains(err.Error(), "freebsd/riscv64") {
		t.Fatalf("err = %v", err)
	}
	if got := content(t, p); got != "old" {
		t.Errorf("binary = %q", got)
	}
}

func TestChecksumMatchesWholeName(t *testing.T) {
	sums := []byte("aaa  ytl_linux_amd64.exe\nbbb  ytl_linux_amd64\n")
	if got, ok := Checksum(sums, "ytl_linux_amd64"); !ok || got != "bbb" {
		t.Errorf("Checksum = %q %v, want bbb", got, ok)
	}
	if _, ok := Checksum(sums, "ytl_linux"); ok {
		t.Error("prefix matched a longer name")
	}
}
