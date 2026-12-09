package pages

import (
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oddomens/realm-lore/internal/worlds"
)

// makeDocx builds a minimal Word file. Paragraphs are "Style|text" (style
// optional); comments are attached as "paraIndex|text".
func makeDocx(t *testing.T, paras []string, comments map[int]string) []byte {
	t.Helper()
	var body strings.Builder
	for i, p := range paras {
		style, text, ok := strings.Cut(p, "|")
		if !ok {
			style, text = "", p
		}
		body.WriteString("<w:p>")
		if style != "" {
			fmt.Fprintf(&body, `<w:pPr><w:pStyle w:val="%s"/></w:pPr>`, style)
		}
		if c, ok := comments[i]; ok {
			_ = c
			fmt.Fprintf(&body, `<w:commentRangeStart w:id="%d"/>`, i)
		}
		fmt.Fprintf(&body, `<w:r><w:t xml:space="preserve">%s</w:t></w:r>`, html.EscapeString(text))
		body.WriteString("</w:p>")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		f, _ := zw.Create(name)
		f.Write([]byte(content))
	}
	add("word/document.xml", `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`+body.String()+`</w:body></w:document>`)
	add("word/styles.xml", `<?xml version="1.0"?><w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:styleId="Heading1"><w:name w:val="heading 1"/></w:style>
<w:style w:styleId="Title"><w:name w:val="Title"/></w:style></w:styles>`)
	if len(comments) > 0 {
		var cs strings.Builder
		for i, c := range comments {
			fmt.Fprintf(&cs, `<w:comment w:id="%d"><w:p><w:r><w:t>%s</w:t></w:r></w:p></w:comment>`, i, html.EscapeString(c))
		}
		add("word/comments.xml", `<?xml version="1.0"?><w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`+cs.String()+`</w:comments>`)
	}
	zw.Close()
	return buf.Bytes()
}

func TestSplitByWording(t *testing.T) {
	data := makeDocx(t, []string{
		"Title|Dungeon Walker", "by Someone",
		"CHAPTER ONE", "Awakening", "The ground was cold.", "He woke.",
		"Chapter 2: The Market", "Belkin sold moss.",
		"Chapter Twenty One", "Late text.",
		"Chapter one of my life was hard, he said.", // prose, not a heading
	}, nil)
	doc, err := ParseDocx(data)
	if err != nil {
		t.Fatal(err)
	}
	chs, front := Split(doc)
	if len(chs) != 3 {
		t.Fatalf("got %d chapters: %+v", len(chs), chs)
	}
	if front == 0 {
		t.Error("title page should count as dropped front matter")
	}
	if chs[0].Title != "Awakening" || chs[0].Text != "The ground was cold.\nHe woke." {
		t.Errorf("chapter 1 = %q / %q", chs[0].Title, chs[0].Text)
	}
	if chs[1].Title != "The Market" {
		t.Errorf("chapter 2 title %q", chs[1].Title)
	}
	if chs[2].Title != "Chapter Twenty One" || !strings.Contains(chs[2].Text, "of my life") {
		t.Errorf("chapter 3 = %q / %q", chs[2].Title, chs[2].Text)
	}
}

func TestSplitByStyleAndSingle(t *testing.T) {
	doc, _ := ParseDocx(makeDocx(t, []string{"Heading1|The Cave", "Dark.", "Heading1|The Light", "Bright."}, nil))
	chs, _ := Split(doc)
	if len(chs) != 2 || chs[1].Title != "The Light" || chs[1].Text != "Bright." {
		t.Fatalf("style split: %+v", chs)
	}
	doc = ParseText([]byte("Just some prose.\nMore prose."))
	chs, _ = Split(doc)
	if len(chs) != 1 || chs[0].Words != 5 {
		t.Fatalf("single: %+v", chs)
	}
}

func TestParseRejectsNonDocx(t *testing.T) {
	if _, err := ParseDocx([]byte("not a zip")); err == nil {
		t.Fatal("expected an error")
	}
}

func newStore(t *testing.T) *worlds.Store {
	t.Helper()
	st := &worlds.Store{DataDir: t.TempDir()}
	if _, err := st.CreateWorld("W"); err != nil {
		t.Fatal(err)
	}
	return st
}

func writeMD(t *testing.T, st *worlds.Store, rel string, kv map[string]any, body string) {
	t.Helper()
	md := NewMD()
	for _, k := range []string{"id", "name", "bookId", "chapterNumber", "status", "povId", "createdAt"} {
		if v, ok := kv[k]; ok {
			md.Set(k, v)
		}
	}
	md.Body = body
	if err := st.Write(rel, md.String()); err != nil {
		t.Fatal(err)
	}
}

func readMD(t *testing.T, st *worlds.Store, rel string) *MD {
	t.Helper()
	_, full, _ := st.Resolve(rel)
	b, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	return ParseMD(string(b))
}

func TestBookSyncLifecycle(t *testing.T) {
	st := newStore(t)
	writeMD(t, st, "W/books/b1.md", map[string]any{"id": "b1", "name": "Dungeon Walker"}, "")
	// Two chapters already written in the app; ch1 has a POV that must survive.
	writeMD(t, st, "W/stories/s1.md", map[string]any{"id": "s1", "name": "The Awaking", "bookId": "b1", "chapterNumber": 1, "povId": "c-belkin", "createdAt": 1}, "old text")
	writeMD(t, st, "W/stories/s2.md", map[string]any{"id": "s2", "name": "Market", "bookId": "b1", "chapterNumber": 2, "createdAt": 2}, "old 2")
	sy := &Syncer{Store: st}

	doc, _ := ParseDocx(makeDocx(t, []string{
		"CHAPTER ONE", "Awakening", "New text one.",
		"CHAPTER TWO", "Market", "New text two.",
		"CHAPTER THREE", "The Deep", "Brand new.",
	}, map[int]string{2: "thread: Who is the voice?", 8: "payoff: Who is the voice"}))

	link := Link{World: "W", Mode: ModeBook, BookID: "b1"}
	plan, _, err := sy.Run(link, doc, "Dungeon Walker", "dungeon walker", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 3 || plan.Items[0].StoryID != "s1" || plan.Items[1].StoryID != "s2" || plan.Items[2].Action != "create" {
		t.Fatalf("plan: %+v", plan.Items)
	}
	if _, err := os.Stat(filepath.Join(st.DataDir, "Worlds/W/threads")); err == nil {
		t.Fatal("dry run wrote files")
	}

	_, res, err := sy.Run(link, doc, "Dungeon Walker", "dungeon walker", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 2 || res.Created != 1 || res.Threads != 1 {
		t.Fatalf("result %+v", res)
	}
	s1 := readMD(t, st, "W/stories/s1.md")
	if s1.Body != "New text one." || s1.Str("name") != "Awakening" || s1.Str("povId") != "c-belkin" || s1.Str("pagesDoc") != "dungeon walker" {
		t.Fatalf("s1 after sync: %s", s1.String())
	}
	if l, _ := sy.FindLink("dungeon walker"); l == nil || l.BookID != "b1" {
		t.Fatalf("link not found: %+v", l)
	}

	// Second sync: a chapter inserted at the front must not shift the others.
	doc2, _ := ParseDocx(makeDocx(t, []string{
		"Prologue", "Before it all.",
		"CHAPTER ONE", "Awakening", "New text one, edited.",
		"CHAPTER TWO", "Market", "New text two.",
		"CHAPTER THREE", "The Deep", "Brand new.",
	}, nil))
	_, res, err = sy.Run(link, doc2, "Dungeon Walker", "dungeon walker", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || res.Updated != 3 {
		// Awakening (text), Market + The Deep (renumbered) updated; Prologue new.
		t.Fatalf("second sync %+v", res)
	}
	s1 = readMD(t, st, "W/stories/s1.md")
	if s1.Body != "New text one, edited." || s1.Num("chapterNumber") != 2 {
		t.Fatalf("s1 after insert: %s", s1.String())
	}

	// A third, unchanged sync touches nothing.
	_, res, _ = sy.Run(link, doc2, "Dungeon Walker", "dungeon walker", false, false)
	if res.Created+res.Updated != 0 || res.Same != 4 {
		t.Fatalf("unchanged sync %+v", res)
	}

	// Unlinking the book makes its chapters editable again.
	if err := sy.Unlink("W", "b1", ""); err != nil {
		t.Fatal(err)
	}
	if readMD(t, st, "W/stories/s1.md").Has("pagesDoc") || readMD(t, st, "W/books/b1.md").Has("pagesDoc") {
		t.Fatal("unlink left pagesDoc behind")
	}
}

func TestThreadOpenAndResolve(t *testing.T) {
	st := newStore(t)
	writeMD(t, st, "W/books/b1.md", map[string]any{"id": "b1", "name": "B"}, "")
	sy := &Syncer{Store: st}
	doc, _ := ParseDocx(makeDocx(t, []string{
		"Chapter 1", "Text.", "Chapter 2", "More.",
	}, map[int]string{1: "thread: The stolen ring", 3: "paid off: stolen ring"}))
	_, res, err := sy.Run(Link{World: "W", Mode: ModeBook, BookID: "b1"}, doc, "B", "b", true, false)
	if err != nil || res.Threads != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	files, _ := st.ListDir("W/threads", ".md", false)
	if len(files) != 1 {
		t.Fatalf("want 1 thread, got %d", len(files))
	}
	md := ParseMD(*files[0].Content)
	if md.Str("status") != "resolved" || md.Str("openedIn") == "" || md.Str("resolvedIn") == "" || md.Str("openedIn") == md.Str("resolvedIn") {
		t.Fatalf("thread: %s", md.String())
	}
}

func TestChapterModeAndNewBook(t *testing.T) {
	st := newStore(t)
	sy := &Syncer{Store: st}
	doc, _ := ParseDocx(makeDocx(t, []string{"Chapter 4", "The Fall", "He fell."}, nil))
	_, res, err := sy.Run(Link{World: "W", Mode: ModeBook, NewBook: "Fresh"}, doc, "Fresh", "fresh", true, false)
	if err != nil || res.Created != 1 || res.BookID == "" {
		t.Fatalf("%v %+v", err, res)
	}
	// The same document re-linked as one chapter of that book.
	_, res2, err := sy.Run(Link{World: "W", Mode: ModeChapter, BookID: res.BookID}, doc, "Fresh", "fresh", true, false)
	if err != nil || res2.Created != 1 {
		t.Fatalf("%v %+v", err, res2)
	}
	l, _ := sy.FindLink("fresh")
	if l == nil || l.Mode != ModeChapter {
		t.Fatalf("link should now be the chapter: %+v", l)
	}
	if readMD(t, st, "W/books/"+res.BookID+".md").Has("pagesDoc") {
		t.Fatal("book kept the link after the document became a chapter")
	}
}

func TestToken(t *testing.T) {
	tk := &Token{File: filepath.Join(t.TempDir(), "tok.json")}
	if tk.Valid("rlp_x") {
		t.Fatal("valid with no token")
	}
	tok, err := tk.New()
	if err != nil || !tk.Valid(tok) || tk.Valid(tok+"x") {
		t.Fatal("token check wrong")
	}
	tk.Revoke()
	if tk.Valid(tok) {
		t.Fatal("revoked token still valid")
	}
}

func TestMDRoundTrip(t *testing.T) {
	raw := "---\nid: \"a\"\ntags: []\nnote: \"<b> & x\"\n---\n\nBody text"
	md := ParseMD(raw)
	md.Set("note", "<b> & x")
	if md.String() != raw {
		t.Fatalf("round trip changed:\n%s", md.String())
	}
}
