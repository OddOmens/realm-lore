package pages

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The inbox holds documents that arrived before they were linked to a book
// or chapter. The app shows them and asks where they go.

type InboxItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"` // the document's name, e.g. "Dungeon Walker"
	Key        string `json:"key"`
	Ext        string `json:"ext"` // ".docx" or ".txt"
	ReceivedAt int64  `json:"receivedAt"`
}

type Inbox struct{ Dir string }

var inboxID = regexp.MustCompile(`^[0-9a-f]{16}$`)

var ErrNoInboxItem = errors.New("that document is no longer waiting; send it from Pages again")

func (b *Inbox) Put(name, ext string, data []byte) (*InboxItem, error) {
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		return nil, err
	}
	key := DocKey(name + ext)
	// One waiting copy per document: a newer send replaces the older one.
	items, _ := b.List()
	for _, it := range items {
		if it.Key == key {
			b.Remove(it.ID)
		}
	}
	var raw [8]byte
	rand.Read(raw[:])
	it := &InboxItem{ID: hex.EncodeToString(raw[:]), Name: name, Key: key, Ext: ext, ReceivedAt: time.Now().UnixMilli()}
	if err := os.WriteFile(filepath.Join(b.Dir, it.ID+".doc"), data, 0o600); err != nil {
		return nil, err
	}
	meta, _ := json.Marshal(it)
	if err := os.WriteFile(filepath.Join(b.Dir, it.ID+".json"), meta, 0o600); err != nil {
		return nil, err
	}
	return it, nil
}

func (b *Inbox) List() ([]InboxItem, error) {
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return []InboxItem{}, nil
	}
	out := []InboxItem{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(b.Dir, e.Name()))
		if err != nil {
			continue
		}
		var it InboxItem
		if json.Unmarshal(raw, &it) == nil && inboxID.MatchString(it.ID) {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ReceivedAt > out[j].ReceivedAt })
	return out, nil
}

func (b *Inbox) Get(id string) (*InboxItem, []byte, error) {
	if !inboxID.MatchString(id) {
		return nil, nil, ErrNoInboxItem
	}
	raw, err := os.ReadFile(filepath.Join(b.Dir, id+".json"))
	if err != nil {
		return nil, nil, ErrNoInboxItem
	}
	var it InboxItem
	if err := json.Unmarshal(raw, &it); err != nil {
		return nil, nil, ErrNoInboxItem
	}
	data, err := os.ReadFile(filepath.Join(b.Dir, id+".doc"))
	if err != nil {
		return nil, nil, ErrNoInboxItem
	}
	return &it, data, nil
}

func (b *Inbox) Remove(id string) {
	if !inboxID.MatchString(id) {
		return
	}
	os.Remove(filepath.Join(b.Dir, id+".doc"))
	os.Remove(filepath.Join(b.Dir, id+".json"))
}

// ParseFile reads an uploaded document by its extension.
func ParseFile(ext string, data []byte) (*Doc, error) {
	switch strings.ToLower(ext) {
	case ".docx":
		return ParseDocx(data)
	case ".txt", ".text", ".md":
		return ParseText(data), nil
	}
	return nil, errors.New("send a Word (.docx) or plain-text copy; in Pages use Share → Send a Copy → Word")
}

// ── Shortcut token ──────────────────────────────────────────────────────────
//
// The Mac Shortcut can't sign in with the password, so it sends a token.
// Only its hash is stored, and it only opens the sync endpoint.

type Token struct{ File string }

type tokenFile struct {
	Hash      string `json:"hash"`
	CreatedAt int64  `json:"createdAt"`
}

func (t *Token) read() (*tokenFile, bool) {
	raw, err := os.ReadFile(t.File)
	if err != nil {
		return nil, false
	}
	var f tokenFile
	if json.Unmarshal(raw, &f) != nil || f.Hash == "" {
		return nil, false
	}
	return &f, true
}

// Info reports whether a token exists and when it was made.
func (t *Token) Info() (bool, int64) {
	f, ok := t.read()
	if !ok {
		return false, 0
	}
	return true, f.CreatedAt
}

// New replaces any token with a fresh one and returns it (shown once).
func (t *Token) New() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	tok := "rlp_" + base64.RawURLEncoding.EncodeToString(raw[:])
	sum := sha256.Sum256([]byte(tok))
	data, _ := json.Marshal(tokenFile{Hash: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UnixMilli()})
	if err := os.WriteFile(t.File, data, 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

func (t *Token) Revoke() error {
	err := os.Remove(t.File)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (t *Token) Valid(tok string) bool {
	f, ok := t.read()
	if !ok || !strings.HasPrefix(tok, "rlp_") {
		return false
	}
	sum := sha256.Sum256([]byte(tok))
	want, err := hex.DecodeString(f.Hash)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(sum[:], want) == 1
}
