package server

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"testing"
)

func pagesUpload(t *testing.T, url, token, name, body string) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write([]byte(body))
	mw.Close()
	req, _ := http.NewRequest("POST", url+"/api/pages/sync", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestPagesSyncNeedsToken(t *testing.T) {
	ts := newTestServer(t)
	if res := pagesUpload(t, ts.URL, "", "Draft.txt", "Chapter 1\nHello."); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res := pagesUpload(t, ts.URL, "rlp_wrong", "Draft.txt", "Chapter 1\nHello."); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", res.StatusCode)
	}
	c := login(t, ts)
	res := do(t, "POST", ts.URL+"/api/pages/token", "", c)
	var tok struct{ Token string }
	json.NewDecoder(res.Body).Decode(&tok)
	if tok.Token == "" {
		t.Fatal("no token returned")
	}
	res = pagesUpload(t, ts.URL, tok.Token, "Draft.txt", "Chapter 1\nHello.")
	var out struct{ Status, InboxID string }
	json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != 200 || out.Status != "waiting" || out.InboxID == "" {
		t.Fatalf("upload: %d %+v", res.StatusCode, out)
	}
	// Link it as a new book, then a second send applies straight away.
	res = do(t, "POST", ts.URL+"/api/pages/link", `{"inboxId":"`+out.InboxID+`","link":{"world":"W","mode":"book","newBook":"Draft"}}`, c)
	if res.StatusCode != 200 {
		t.Fatalf("link: %d", res.StatusCode)
	}
	res = pagesUpload(t, ts.URL, tok.Token, "Draft.txt", "Chapter 1\nHello again.")
	json.NewDecoder(res.Body).Decode(&out)
	if out.Status != "synced" {
		t.Fatalf("second send: %+v", out)
	}
	// The token doesn't open anything else.
	req, _ := http.NewRequest("GET", ts.URL+"/api/worlds", nil)
	req.Header.Set("Authorization", "Bearer "+tok.Token)
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token opened /api/worlds: %d", r.StatusCode)
	}
}
