package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func gzipTestHandler() http.Handler {
	big := strings.Repeat("const x = 1;\n", 500)
	files := fstest.MapFS{
		"index.html":       {Data: []byte("<html>app</html>")},
		"assets/app.js":    {Data: []byte(big)},
		"assets/small.js":  {Data: []byte("x")},
		"assets/image.png": {Data: []byte(strings.Repeat("\x89PNG", 1000))},
	}
	return withGzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, files, strings.TrimPrefix(r.URL.Path, "/"))
	}))
}

func get(t *testing.T, h http.Handler, path string, hdr map[string]string) *http.Response {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

func TestGzipCompressesBigText(t *testing.T) {
	res := get(t, gzipTestHandler(), "/assets/app.js", map[string]string{"Accept-Encoding": "br, gzip"})
	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("not compressed: %v", res.Header)
	}
	if res.Header.Get("Content-Length") != "" {
		t.Fatal("stale Content-Length left on a gzipped body")
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if string(body) != strings.Repeat("const x = 1;\n", 500) {
		t.Fatal("body changed by compression")
	}
}

func TestGzipSkips(t *testing.T) {
	h := gzipTestHandler()
	cases := []struct {
		name, path string
		hdr        map[string]string
	}{
		{"no accept", "/assets/app.js", nil},
		{"q=0", "/assets/app.js", map[string]string{"Accept-Encoding": "gzip;q=0"}},
		{"small", "/assets/small.js", map[string]string{"Accept-Encoding": "gzip"}},
		{"image", "/assets/image.png", map[string]string{"Accept-Encoding": "gzip"}},
		{"range", "/assets/app.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"}},
	}
	for _, c := range cases {
		res := get(t, h, c.path, c.hdr)
		if res.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s: compressed but shouldn't be", c.name)
		}
		if res.StatusCode >= 400 {
			t.Errorf("%s: status %d", c.name, res.StatusCode)
		}
	}
}

func TestGzipAPIJSON(t *testing.T) {
	ts := newTestServer(t)
	c := login(t, ts)
	req, _ := http.NewRequest("POST", ts.URL+"/api/fs/write", strings.NewReader(`{"path":"W/notes/a.md","content":"`+strings.Repeat("lorem ipsum ", 400)+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(c)
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode >= 300 {
		t.Fatalf("write: %v %v", err, res)
	}
	req, _ = http.NewRequest("POST", ts.URL+"/api/fs/read", strings.NewReader(`{"path":"W/notes/a.md"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(c)
	// The Go client asks for gzip and decodes it transparently.
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Uncompressed {
		t.Fatal("JSON response wasn't gzipped")
	}
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), "lorem ipsum") {
		t.Fatalf("unexpected body %.100s", body)
	}
}
