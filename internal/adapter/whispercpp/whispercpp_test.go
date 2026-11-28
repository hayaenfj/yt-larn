package whispercpp

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestTranscribeRunsCLIAndParses(t *testing.T) {
	dir := t.TempDir()
	wav := dir + "/chunk_000.wav"
	var args []string
	w := &Whisper{Bin: "whisper-cli", Model: "m.bin", Run: func(_ context.Context, _ string, a ...string) ([]byte, []byte, error) {
		args = a
		return nil, nil, os.WriteFile(dir+"/chunk_000.json", []byte(`{"transcription":[
			{"offsets":{"from":0,"to":1500},"text":" Hello."},
			{"offsets":{"from":1500,"to":2000},"text":"  "},
			{"offsets":{"from":2000,"to":4250},"text":" World"}]}`), 0o644)
	}}
	segs, err := w.Transcribe(context.Background(), wav, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(segs) != 2 || segs[1].Start != 2 || segs[1].End != 4.25 || segs[0].Text != "Hello." {
		t.Errorf("segs = %+v", segs)
	}
	if j := strings.Join(args, " "); !strings.Contains(j, "-l auto") || !strings.Contains(j, "-m m.bin") {
		t.Errorf("args = %s", j)
	}
}
