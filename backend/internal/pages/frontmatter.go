package pages

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// MD is an entry file: "key: <json>" front matter lines and a body, exactly
// as the web app writes them (store/db.js). Unknown keys are kept as they are.
type MD struct {
	keys []string
	vals map[string]string // raw JSON (or raw text the app couldn't parse)
	Body string
}

var mdRe = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n(.*)$`)

func ParseMD(raw string) *MD {
	m := &MD{vals: map[string]string{}}
	g := mdRe.FindStringSubmatch(raw)
	if g == nil {
		m.Body = raw
		return m
	}
	for _, line := range strings.Split(g[1], "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		if _, dup := m.vals[k]; !dup {
			m.keys = append(m.keys, k)
		}
		m.vals[k] = strings.TrimSpace(line[i+1:])
	}
	m.Body = strings.TrimSpace(g[2])
	return m
}

func NewMD() *MD { return &MD{vals: map[string]string{}} }

func (m *MD) Has(k string) bool { _, ok := m.vals[k]; return ok }

// IsSet reports whether the field is present and not null.
func (m *MD) IsSet(k string) bool { v, ok := m.vals[k]; return ok && v != "null" && v != "" }

// Str returns a string field ("" when missing or not a string).
func (m *MD) Str(k string) string {
	raw, ok := m.vals[k]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal([]byte(raw), &s) == nil {
		return s
	}
	return raw
}

// Num returns a numeric field (0 when missing).
func (m *MD) Num(k string) float64 {
	var f float64
	json.Unmarshal([]byte(m.vals[k]), &f)
	return f
}

func (m *MD) Set(k string, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // match JSON.stringify
	enc.Encode(v)
	if _, ok := m.vals[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.vals[k] = strings.TrimSpace(buf.String())
}

func (m *MD) Del(k string) {
	if _, ok := m.vals[k]; !ok {
		return
	}
	delete(m.vals, k)
	for i, key := range m.keys {
		if key == k {
			m.keys = append(m.keys[:i], m.keys[i+1:]...)
			break
		}
	}
}

func (m *MD) String() string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, k := range m.keys {
		fmt.Fprintf(&b, "%s: %s\n", k, m.vals[k])
	}
	b.WriteString("---\n\n")
	b.WriteString(m.Body)
	return b.String()
}

func newID() string {
	var u [16]byte
	rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// storyStats matches what store/db.js computes on save.
func storyStats(content string) (int, string) {
	flat := strings.ReplaceAll(content, "\f", " ")
	words := len(strings.Fields(flat))
	preview := strings.Join(strings.Fields(flat), " ")
	if r := []rune(preview); len(r) > 220 {
		preview = string(r[:220])
	}
	return words, preview
}
