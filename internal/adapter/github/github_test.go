package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatestAndDownload(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/latest":
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("token not sent: %q", r.Header.Get("Authorization"))
			}
			w.Write([]byte(`{"tag_name":"v0.2.0","assets":[{"name":"ytl_linux_amd64","browser_download_url":"` + srv.URL + `/dl/bin"}]}`))
		case "/dl/bin":
			w.Write([]byte("BIN"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Repo: "o/r", Token: "tok"}
	rel, err := c.Latest(context.Background())
	if err != nil || rel.Tag != "v0.2.0" || len(rel.Assets) != 1 || rel.Assets[0].Name != "ytl_linux_amd64" {
		t.Fatalf("Latest = %+v, %v", rel, err)
	}
	b, err := c.Download(context.Background(), rel.Assets[0].URL)
	if err != nil || string(b) != "BIN" {
		t.Fatalf("Download = %q, %v", b, err)
	}
	if _, err := c.Download(context.Background(), srv.URL+"/missing"); err == nil {
		t.Error("404 accepted as a download")
	}
}
