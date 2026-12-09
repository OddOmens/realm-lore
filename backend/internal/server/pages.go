package server

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/oddomens/realm-lore/internal/pages"
)

// Apple Pages sync: the Mac Shortcut (or the upload button) sends a Word copy
// of a Pages document; linked documents update their book or chapter at once,
// new ones wait in the inbox until the app says where they go.

const maxPagesUpload = 50 << 20

type pagesSync struct {
	syncer *pages.Syncer
	inbox  *pages.Inbox
	token  *pages.Token
}

func (s *Server) pagesRoutes(open, authed func(string, http.HandlerFunc)) {
	p := &pagesSync{
		syncer: &pages.Syncer{Store: s.Store},
		inbox:  &pages.Inbox{Dir: filepath.Join(s.Store.DataDir, "PagesInbox")},
		token:  &pages.Token{File: filepath.Join(s.Store.DataDir, "pages-token.json")},
	}
	open("POST /api/pages/sync", s.handlePagesSync(p))
	authed("GET /api/pages/status", func(w http.ResponseWriter, r *http.Request) {
		items, _ := p.inbox.List()
		var last int64
		if t := p.syncer.LastSync(); !t.IsZero() {
			last = t.UnixMilli()
		}
		writeJSON(w, http.StatusOK, map[string]any{"lastSync": last, "inbox": len(items)})
	})
	authed("GET /api/pages/inbox", func(w http.ResponseWriter, r *http.Request) {
		items, _ := p.inbox.List()
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	authed("DELETE /api/pages/inbox/{id}", func(w http.ResponseWriter, r *http.Request) {
		p.inbox.Remove(r.PathValue("id"))
		writeJSON(w, http.StatusOK, success)
	})
	authed("POST /api/pages/plan", s.handlePagesLink(p, true))
	authed("POST /api/pages/link", s.handlePagesLink(p, false))
	authed("POST /api/pages/unlink", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ World, BookID, StoryID string }
		if !readJSON(w, r, &body) {
			return
		}
		if !s.Store.WorldExists(body.World) {
			fail(w, pages.ErrNoTarget)
			return
		}
		if err := p.syncer.Unlink(body.World, body.BookID, body.StoryID); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, success)
	})
	authed("GET /api/pages/token", func(w http.ResponseWriter, r *http.Request) {
		ok, at := p.token.Info()
		writeJSON(w, http.StatusOK, map[string]any{"exists": ok, "createdAt": at})
	})
	authed("POST /api/pages/token", func(w http.ResponseWriter, r *http.Request) {
		tok, err := p.token.New()
		if err != nil {
			fail(w, err)
			return
		}
		log.Printf("pages: new Shortcut token made")
		writeJSON(w, http.StatusOK, map[string]any{"token": tok})
	})
	authed("DELETE /api/pages/token", func(w http.ResponseWriter, r *http.Request) {
		if err := p.token.Revoke(); err != nil {
			fail(w, err)
			return
		}
		log.Printf("pages: Shortcut token revoked")
		writeJSON(w, http.StatusOK, success)
	})
}

// The Shortcut asks for plain text (Accept: text/plain) so it can show the
// reply as a notification as-is.
func wantsText(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/plain")
}

func pagesReply(w http.ResponseWriter, r *http.Request, status int, msg string, payload map[string]any) {
	if wantsText(r) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		io.WriteString(w, msg+"\n")
		return
	}
	if payload == nil {
		writeError(w, status, msg)
		return
	}
	payload["message"] = msg
	writeJSON(w, status, payload)
}

// handlePagesSync takes a document from the Shortcut (token) or the app
// (session cookie).
func (s *Server) handlePagesSync(p *pagesSync) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.Auth.SignedIn(r) {
			tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if s.Auth.Limited(r) {
				pagesReply(w, r, http.StatusTooManyRequests, "Too many wrong tokens. Wait 15 minutes and try again.", nil)
				return
			}
			if !p.token.Valid(strings.TrimSpace(tok)) {
				s.Auth.Failed(r)
				log.Printf("pages: sync refused from %s (bad or missing token)", r.RemoteAddr)
				pagesReply(w, r, http.StatusUnauthorized, "The Shortcut's token isn't valid. Make a new one in Realm Lore → Settings → Apple Pages.", nil)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxPagesUpload)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			pagesReply(w, r, http.StatusBadRequest, "Send the document as a form upload named \"file\".", nil)
			return
		}
		defer r.MultipartForm.RemoveAll()
		f, hdr, err := r.FormFile("file")
		if err != nil {
			pagesReply(w, r, http.StatusBadRequest, "Send the document as a form upload named \"file\".", nil)
			return
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			pagesReply(w, r, http.StatusBadRequest, "The upload was cut short.", nil)
			return
		}
		ext := strings.ToLower(filepath.Ext(hdr.Filename))
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			name = pages.DocTitle(hdr.Filename)
		}
		key := pages.DocKey(name + ext)
		if key == "" {
			pagesReply(w, r, http.StatusBadRequest, "The document needs a name.", nil)
			return
		}
		doc, err := pages.ParseFile(ext, data)
		if err != nil {
			pagesReply(w, r, http.StatusBadRequest, err.Error(), nil)
			return
		}

		link, err := p.syncer.FindLink(key)
		if err != nil {
			fail(w, err)
			return
		}
		var plan *pages.Plan
		var res *pages.Result
		if link != nil {
			plan, res, err = p.syncer.Run(*link, doc, name, key, false, false)
			if errors.Is(err, pages.ErrNoTarget) {
				link = nil // its book or chapter was deleted: ask again
			} else if err != nil {
				fail(w, err)
				return
			}
		}
		if link == nil {
			it, err := p.inbox.Put(name, ext, data)
			if err != nil {
				fail(w, err)
				return
			}
			log.Printf("pages: %q is waiting to be linked", name)
			pagesReply(w, r, http.StatusOK, fmt.Sprintf("“%s” is new to Realm Lore. Open Realm Lore and choose which book or chapter it is.", name),
				map[string]any{"status": "waiting", "inboxId": it.ID, "name": name})
			return
		}
		log.Printf("pages: synced %q into %s (%s)", name, link.World, res)
		msg := fmt.Sprintf("Synced “%s”: ", name)
		if res.Created+res.Updated == 0 {
			msg += "nothing changed."
		} else {
			msg += fmt.Sprintf("%d updated, %d new.", res.Updated, res.Created)
		}
		if res.Threads > 0 {
			msg += fmt.Sprintf(" %d plot threads changed.", res.Threads)
		}
		pagesReply(w, r, http.StatusOK, msg, map[string]any{"status": "synced", "result": res, "plan": plan})
	}
}

// handlePagesLink previews (dry run) or applies linking a waiting document.
func (s *Server) handlePagesLink(p *pagesSync, dryRun bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			InboxID string     `json:"inboxId"`
			Link    pages.Link `json:"link"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		l := body.Link
		if l.Mode != pages.ModeBook && l.Mode != pages.ModeChapter {
			writeError(w, http.StatusBadRequest, "Choose whether the document is a book or a chapter.")
			return
		}
		it, data, err := p.inbox.Get(body.InboxID)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		doc, err := pages.ParseFile(it.Ext, data)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		plan, res, err := p.syncer.Run(l, doc, it.Name, it.Key, true, dryRun)
		if errors.Is(err, pages.ErrNoTarget) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		} else if err != nil {
			fail(w, err)
			return
		}
		if dryRun {
			writeJSON(w, http.StatusOK, map[string]any{"plan": plan})
			return
		}
		p.inbox.Remove(it.ID)
		log.Printf("pages: linked %q to %s %s in %s (%s)", it.Name, l.Mode, l.BookID+l.StoryID, l.World, res)
		writeJSON(w, http.StatusOK, map[string]any{"result": res})
	}
}
