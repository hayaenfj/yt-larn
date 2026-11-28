package openaistt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wav(t *testing.T) string {
	p := filepath.Join(t.TempDir(), "chunk_000.wav")
	os.WriteFile(p, []byte("RIFF"), 0o644)
	return p
}

func TestTranscribeSendsRequestAndRetries(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("path=%s auth=%s", r.URL.Path, r.Header.Get("Authorization"))
		}
		if r.FormValue("model") != "m" || r.FormValue("response_format") != "verbose_json" || r.FormValue("language") != "ja" {
			t.Errorf("form model=%q fmt=%q lang=%q", r.FormValue("model"), r.FormValue("response_format"), r.FormValue("language"))
		}
		if calls == 1 {
			http.Error(w, "busy", http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"text":"a b","segments":[{"start":0,"end":1.5,"text":" a"},{"start":1.5,"end":3,"text":" b"}]}`))
	}))
	defer srv.Close()
	c := &Client{Label: "api:test", BaseURL: srv.URL + "/v1/", APIKey: "k", Model: "m"}
	segs, err := c.Transcribe(context.Background(), wav(t), "ja-JP")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(segs) != 2 || segs[1].Start != 1.5 || segs[0].Text != "a" {
		t.Errorf("calls=%d segs=%+v", calls, segs)
	}
}

func TestTranscribeDoesNotRetryClientErrors(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := &Client{Label: "api:test", BaseURL: srv.URL, APIKey: "k", Model: "m"}
	_, err := c.Transcribe(context.Background(), wav(t), "")
	if err == nil || calls != 1 || !strings.Contains(err.Error(), "401") {
		t.Errorf("calls=%d err=%v", calls, err)
	}
}

func TestParseVerboseJSONRejectsPlainText(t *testing.T) {
	if _, err := ParseVerboseJSON([]byte(`{"text":"no timings"}`)); err == nil {
		t.Error("response without segments accepted")
	}
}
