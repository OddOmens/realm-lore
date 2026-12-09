package pages

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/oddomens/realm-lore/internal/worlds"
)

// A Pages document is linked to either a whole book (each chapter heading in
// the document is a chapter) or one chapter. The link lives in the entries
// themselves: the book (or chapter) carries pagesDoc = the document's key,
// and every synced chapter carries pagesDoc too, which makes it read-only in
// the app.

const (
	ModeBook    = "book"
	ModeChapter = "chapter"
)

var ErrNoTarget = errors.New("that book or chapter no longer exists")

type Link struct {
	World   string `json:"world"`
	Mode    string `json:"mode"`
	BookID  string `json:"bookId,omitempty"`
	StoryID string `json:"storyId,omitempty"` // chapter mode; "" = make a new chapter
	NewBook string `json:"newBook,omitempty"` // book mode with no BookID: create a book with this name
}

// PlanItem says what a sync does to one chapter.
type PlanItem struct {
	Title    string `json:"title"`
	Words    int    `json:"words"`
	Action   string `json:"action"` // "create", "update" or "same"
	StoryID  string `json:"storyId,omitempty"`
	OldName  string `json:"oldName,omitempty"`
	Number   int    `json:"number"`
	chapter  Chapter
	existing *entry
}

type ThreadChange struct {
	Name    string `json:"name"`
	Action  string `json:"action"` // "open" or "resolve"
	Chapter string `json:"chapter"`
}

type Plan struct {
	Link             Link           `json:"link"`
	BookName         string         `json:"bookName"`
	Items            []PlanItem     `json:"items"`
	Kept             []KeptChapter  `json:"kept"`
	Threads          []ThreadChange `json:"threads"`
	FrontMatterWords int            `json:"frontMatterWords"`
}

// KeptChapter is a chapter of the book that the document doesn't contain.
// It's left alone (and flagged if it came from Pages before).
type KeptChapter struct {
	StoryID string `json:"storyId"`
	Name    string `json:"name"`
}

type entry struct {
	rel string // World/stories/<id>.md
	md  *MD
}

func (e *entry) id() string { return e.md.Str("id") }

type Syncer struct {
	Store *worlds.Store
	mu    sync.Mutex
	last  time.Time
}

// LastSync is when a sync last changed anything (zero if never since start).
func (s *Syncer) LastSync() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

func (s *Syncer) list(world, folder string) ([]*entry, error) {
	files, err := s.Store.ListDir(world+"/"+folder, ".md", false)
	if err != nil {
		return nil, err
	}
	out := make([]*entry, 0, len(files))
	for _, f := range files {
		if f.Content == nil {
			continue
		}
		md := ParseMD(*f.Content)
		if md.Str("id") == "" {
			md.Set("id", strings.TrimSuffix(f.FileName, ".md"))
		}
		out = append(out, &entry{rel: world + "/" + folder + "/" + f.FileName, md: md})
	}
	return out, nil
}

// FindLink looks through every world for the book or chapter this document
// is linked to.
func (s *Syncer) FindLink(docKey string) (*Link, error) {
	names, err := s.Store.ListWorlds()
	if err != nil {
		return nil, err
	}
	for _, w := range names {
		books, _ := s.list(w, "books")
		for _, b := range books {
			if b.md.Str("pagesDoc") == docKey {
				return &Link{World: w, Mode: ModeBook, BookID: b.id()}, nil
			}
		}
		stories, _ := s.list(w, "stories")
		for _, st := range stories {
			if st.md.Str("pagesDoc") == docKey && st.md.Str("pagesMode") == ModeChapter {
				return &Link{World: w, Mode: ModeChapter, BookID: st.md.Str("bookId"), StoryID: st.id()}, nil
			}
		}
	}
	return nil, nil
}

func chapterOrder(list []*entry) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i].md, list[j].md
		ah, bh := a.IsSet("chapterNumber"), b.IsSet("chapterNumber")
		if ah && bh && a.Num("chapterNumber") != b.Num("chapterNumber") {
			return a.Num("chapterNumber") < b.Num("chapterNumber")
		}
		if ah != bh {
			return ah
		}
		return a.Num("createdAt") < b.Num("createdAt")
	})
}

// MakePlan works out what syncing the document would change. firstLink
// allows matching never-synced chapters by position (the person sees and
// confirms that plan before it's applied).
func (s *Syncer) MakePlan(link Link, doc *Doc, docName string, firstLink bool) (*Plan, error) {
	if !s.Store.WorldExists(link.World) {
		return nil, ErrNoTarget
	}
	plan := &Plan{Link: link}
	stories, err := s.list(link.World, "stories")
	if err != nil {
		return nil, err
	}

	if link.BookID != "" {
		books, _ := s.list(link.World, "books")
		found := false
		for _, b := range books {
			if b.id() == link.BookID {
				plan.BookName, found = b.md.Str("name"), true
			}
		}
		if !found {
			return nil, ErrNoTarget
		}
	} else if link.Mode == ModeBook {
		plan.BookName = strings.TrimSpace(link.NewBook)
		if plan.BookName == "" {
			plan.BookName = docName
		}
	}

	if link.Mode == ModeChapter {
		ch := wholeChapter(doc)
		var target *entry
		for _, st := range stories {
			if link.StoryID != "" && st.id() == link.StoryID {
				target = st
			}
		}
		if link.StoryID != "" && target == nil {
			return nil, ErrNoTarget
		}
		if ch.Title == "" {
			if target != nil {
				ch.Title = target.md.Str("name")
			} else {
				ch.Title = docName
			}
		}
		item := PlanItem{Title: ch.Title, Words: ch.Words, Action: "create", chapter: ch}
		if target != nil {
			item.Action, item.StoryID, item.OldName, item.existing = "update", target.id(), target.md.Str("name"), target
			if target.md.Body == ch.Text && target.md.Str("name") == ch.Title {
				item.Action = "same"
			}
			item.Number = int(target.md.Num("chapterNumber"))
		} else if link.BookID != "" {
			n := 0
			for _, st := range stories {
				if st.md.Str("bookId") == link.BookID && int(st.md.Num("chapterNumber")) > n {
					n = int(st.md.Num("chapterNumber"))
				}
			}
			item.Number = n + 1
		}
		plan.Items = []PlanItem{item}
		plan.Threads = threadChanges([]PlanItem{item})
		return plan, nil
	}

	chapters, front := Split(doc)
	plan.FrontMatterWords = front
	var existing []*entry
	if link.BookID != "" {
		for _, st := range stories {
			if st.md.Str("bookId") == link.BookID {
				existing = append(existing, st)
			}
		}
	}
	chapterOrder(existing)

	used := map[*entry]bool{}
	match := make([]*entry, len(chapters))
	try := func(same func(e *entry, c Chapter) bool) {
		for i, c := range chapters {
			if match[i] != nil {
				continue
			}
			for _, e := range existing {
				if !used[e] && same(e, c) {
					match[i], used[e] = e, true
					break
				}
			}
		}
	}
	try(func(e *entry, c Chapter) bool {
		h := e.md.Str("pagesHeading")
		return h != "" && Normalize(h) == Normalize(c.Heading)
	})
	try(func(e *entry, c Chapter) bool {
		n := Normalize(e.md.Str("name"))
		return n != "" && (n == Normalize(c.Title) || n == Normalize(c.Heading))
	})
	if firstLink {
		// Pair the rest in order, but only with chapters that never came from Pages.
		var free []*entry
		for _, e := range existing {
			if !used[e] && e.md.Str("pagesDoc") == "" {
				free = append(free, e)
			}
		}
		k := 0
		for i := range chapters {
			if match[i] == nil && k < len(free) {
				match[i], used[free[k]] = free[k], true
				k++
			}
		}
	}

	for i, c := range chapters {
		item := PlanItem{Title: c.Title, Words: c.Words, Action: "create", Number: i + 1, chapter: c}
		if e := match[i]; e != nil {
			item.existing, item.StoryID, item.OldName = e, e.id(), e.md.Str("name")
			item.Action = "update"
			if e.md.Body == c.Text && e.md.Str("name") == c.Title && int(e.md.Num("chapterNumber")) == i+1 && e.md.Str("pagesHeading") == c.Heading {
				item.Action = "same"
			}
		}
		plan.Items = append(plan.Items, item)
	}
	for _, e := range existing {
		if !used[e] {
			plan.Kept = append(plan.Kept, KeptChapter{StoryID: e.id(), Name: e.md.Str("name")})
		}
	}
	plan.Threads = threadChanges(plan.Items)
	return plan, nil
}

// wholeChapter reads a one-chapter document: a heading at the top (if any)
// names it, the rest is the text, every comment belongs to it.
func wholeChapter(doc *Doc) Chapter {
	first := 0
	for first < len(doc.Paras) && strings.TrimSpace(doc.Paras[first].Text) == "" {
		first++
	}
	commentsAt := map[int][]string{}
	for _, c := range doc.Comments {
		commentsAt[0] = append(commentsAt[0], c.Text)
	}
	headed := false
	if first < len(doc.Paras) {
		ok, _ := chapterHeading(doc.Paras[first].Text)
		headed = ok || isChapterStyle(doc.Paras[first].Style)
	}
	if !headed {
		ch := buildChapter(doc.Paras, 0, len(doc.Paras), commentsAt, false)
		return ch
	}
	return buildChapter(doc.Paras, first, len(doc.Paras), map[int][]string{first: commentsAt[0]}, true)
}

var (
	openThread  = regexp.MustCompile(`(?i)^\s*(thread|plot thread|open|setup|set up)\s*:\s*(.+)$`)
	closeThread = regexp.MustCompile(`(?i)^\s*(payoff|pay off|paid off|resolved?|closed?|done)\s*:\s*(.+)$`)
)

func threadChanges(items []PlanItem) []ThreadChange {
	var out []ThreadChange
	for _, it := range items {
		for _, c := range it.chapter.Comments {
			for _, line := range strings.Split(c, "\n") {
				if m := openThread.FindStringSubmatch(line); m != nil {
					out = append(out, ThreadChange{Name: strings.TrimSpace(m[2]), Action: "open", Chapter: it.Title})
				} else if m := closeThread.FindStringSubmatch(line); m != nil {
					out = append(out, ThreadChange{Name: strings.TrimSpace(m[2]), Action: "resolve", Chapter: it.Title})
				}
			}
		}
	}
	return out
}

// Result is what an applied sync changed.
type Result struct {
	World   string `json:"world"`
	BookID  string `json:"bookId,omitempty"`
	Created int    `json:"created"`
	Updated int    `json:"updated"`
	Same    int    `json:"same"`
	Threads int    `json:"threads"`
}

// Run plans a sync and, unless dryRun, applies it.
func (s *Syncer) Run(link Link, doc *Doc, docName, docKey string, firstLink, dryRun bool) (*Plan, *Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	plan, err := s.MakePlan(link, doc, docName, firstLink)
	if err != nil || dryRun {
		return plan, nil, err
	}
	res, err := s.apply(plan, docKey, docName)
	return plan, res, err
}

// apply writes a plan made by MakePlan. The caller holds s.mu.
func (s *Syncer) apply(plan *Plan, docKey, docName string) (*Result, error) {

	link := plan.Link
	world := link.World
	now := time.Now().UnixMilli()
	res := &Result{World: world, BookID: link.BookID}
	var writes []worlds.WriteItem

	// The book.
	if link.Mode == ModeBook {
		var book *entry
		if link.BookID != "" {
			books, _ := s.list(world, "books")
			for _, b := range books {
				if b.id() == link.BookID {
					book = b
				}
			}
			if book == nil {
				return nil, ErrNoTarget
			}
		} else {
			md := NewMD()
			id := newID()
			for _, kv := range [][2]any{{"id", id}, {"name", plan.BookName}, {"subtitle", ""}, {"author", ""}, {"genre", ""},
				{"type", "book"}, {"coverColor", "#3a3b3b"}, {"spineColor", "#1c1c1c"}, {"description", ""}, {"status", "Draft"}, {"createdAt", now}} {
				md.Set(kv[0].(string), kv[1])
			}
			book = &entry{rel: world + "/books/" + id + ".md", md: md}
			link.BookID, res.BookID = id, id
		}
		// Any other book linked to this document lets go of it.
		books, _ := s.list(world, "books")
		for _, b := range books {
			if b.id() != link.BookID && b.md.Str("pagesDoc") == docKey {
				b.md.Del("pagesDoc")
				writes = append(writes, worlds.WriteItem{Path: b.rel, Content: b.md.String()})
			}
		}
		book.md.Set("pagesDoc", docKey)
		book.md.Set("pagesDocName", docName) // as the person named it, for display
		book.md.Set("pagesSyncedAt", now)
		book.md.Set("updatedAt", now)
		writes = append(writes, worlds.WriteItem{Path: book.rel, Content: book.md.String()})
	}

	// The chapters.
	chapterIDs := map[string]string{} // chapter title → story id, for threads
	for _, it := range plan.Items {
		c := it.chapter
		var md *MD
		rel := ""
		if it.existing != nil {
			md, rel = it.existing.md, it.existing.rel
		} else {
			md = NewMD()
			id := newID()
			md.Set("id", id)
			md.Set("name", c.Title)
			md.Set("status", "In Progress")
			md.Set("createdAt", now)
			rel = world + "/stories/" + id + ".md"
		}
		chapterIDs[it.Title] = md.Str("id")
		if it.Action == "same" && md.Str("pagesDoc") == docKey {
			res.Same++
			continue
		}
		if link.BookID != "" {
			md.Set("bookId", link.BookID)
		}
		if it.Number > 0 {
			md.Set("chapterNumber", it.Number)
		}
		md.Set("name", c.Title)
		md.Body = c.Text
		words, preview := storyStats(c.Text)
		md.Set("wordCount", words)
		md.Set("preview", preview)
		md.Set("pagesDoc", docKey)
		md.Set("pagesDocName", docName)
		md.Set("pagesMode", link.Mode)
		md.Set("pagesHeading", c.Heading)
		md.Set("pagesSyncedAt", now)
		md.Del("pagesMissing")
		md.Set("updatedAt", now)
		writes = append(writes, worlds.WriteItem{Path: rel, Content: md.String()})
		if it.existing != nil {
			res.Updated++
		} else {
			res.Created++
		}
	}

	// Chapters the document no longer has: flag the ones Pages wrote, and
	// number every kept chapter after the document's.
	if link.Mode == ModeBook && len(plan.Kept) > 0 {
		stories, _ := s.list(world, "stories")
		n := len(plan.Items)
		for _, k := range plan.Kept {
			for _, st := range stories {
				if st.id() != k.StoryID {
					continue
				}
				n++
				changed := false
				if int(st.md.Num("chapterNumber")) != n {
					st.md.Set("chapterNumber", n)
					changed = true
				}
				if st.md.Str("pagesDoc") == docKey && !st.md.Has("pagesMissing") {
					st.md.Set("pagesMissing", true)
					changed = true
				}
				if changed {
					writes = append(writes, worlds.WriteItem{Path: st.rel, Content: st.md.String()})
				}
			}
		}
	}

	// Chapters elsewhere that this document used to fill become editable again.
	targets := map[string]bool{}
	for _, id := range chapterIDs {
		targets[id] = true
	}
	if all, err := s.list(world, "stories"); err == nil {
		for _, st := range all {
			if st.md.Str("pagesDoc") != docKey || targets[st.id()] {
				continue
			}
			if link.Mode == ModeBook && st.md.Str("bookId") == link.BookID {
				continue // kept chapter of this book, handled above
			}
			for _, k := range []string{"pagesDoc", "pagesDocName", "pagesMode", "pagesHeading", "pagesSyncedAt", "pagesMissing"} {
				st.md.Del(k)
			}
			writes = append(writes, worlds.WriteItem{Path: st.rel, Content: st.md.String()})
		}
	}
	if link.Mode == ModeChapter {
		books, _ := s.list(world, "books")
		for _, b := range books {
			if b.md.Str("pagesDoc") == docKey {
				b.md.Del("pagesDoc")
				writes = append(writes, worlds.WriteItem{Path: b.rel, Content: b.md.String()})
			}
		}
	}

	// Threads from "thread:" / "payoff:" comments.
	if len(plan.Threads) > 0 {
		tw, n := s.threadWrites(world, link.BookID, plan.Threads, chapterIDs, now)
		writes = append(writes, tw...)
		res.Threads = n
	}

	if len(writes) > 0 {
		if err := s.Store.WriteBatch(writes); err != nil {
			return nil, err
		}
		s.last = time.Now()
	}
	return res, nil
}

func (s *Syncer) threadWrites(world, bookID string, changes []ThreadChange, chapterIDs map[string]string, now int64) ([]worlds.WriteItem, int) {
	threads, _ := s.list(world, "threads")
	var mine []*entry
	for _, t := range threads {
		if t.md.Str("bookId") == bookID {
			mine = append(mine, t)
		}
	}
	// Names are compared without a leading "the/a/an"; "payoff: stolen ring"
	// finds "The stolen ring" as long as only one thread fits.
	key := func(name string) string {
		n := Normalize(name)
		for _, a := range []string{"the ", "a ", "an "} {
			n = strings.TrimPrefix(n, a)
		}
		return n
	}
	find := func(name string) *entry {
		n := key(name)
		if n == "" {
			return nil
		}
		for _, t := range mine {
			if key(t.md.Str("name")) == n {
				return t
			}
		}
		var hit *entry
		for _, t := range mine {
			if tn := key(t.md.Str("name")); tn != "" && (strings.Contains(tn, n) || strings.Contains(n, tn)) {
				if hit != nil {
					return nil // more than one fits
				}
				hit = t
			}
		}
		return hit
	}
	changed := map[*entry]bool{}
	for _, c := range changes {
		storyID := chapterIDs[c.Chapter]
		t := find(c.Name)
		if t == nil {
			md := NewMD()
			id := newID()
			md.Set("id", id)
			md.Set("name", c.Name)
			md.Set("bookId", bookID)
			md.Set("status", "open")
			md.Set("openedIn", storyID)
			md.Set("source", "pages")
			md.Set("createdAt", now)
			t = &entry{rel: world + "/threads/" + id + ".md", md: md}
			mine = append(mine, t)
			changed[t] = true
		}
		if c.Action == "resolve" && t.md.Str("status") != "resolved" {
			t.md.Set("status", "resolved")
			t.md.Set("resolvedIn", storyID)
			changed[t] = true
		}
	}
	var out []worlds.WriteItem
	for t := range changed {
		t.md.Set("updatedAt", now)
		out = append(out, worlds.WriteItem{Path: t.rel, Content: t.md.String()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, len(out)
}

// Unlink stops syncing a chapter (or every chapter of a book) so it can be
// edited in the app again.
func (s *Syncer) Unlink(world, bookID, storyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var writes []worlds.WriteItem
	stories, err := s.list(world, "stories")
	if err != nil {
		return err
	}
	for _, st := range stories {
		if (storyID != "" && st.id() == storyID) || (storyID == "" && bookID != "" && st.md.Str("bookId") == bookID && st.md.Has("pagesDoc")) {
			for _, k := range []string{"pagesDoc", "pagesDocName", "pagesMode", "pagesHeading", "pagesSyncedAt", "pagesMissing"} {
				st.md.Del(k)
			}
			writes = append(writes, worlds.WriteItem{Path: st.rel, Content: st.md.String()})
		}
	}
	if storyID == "" && bookID != "" {
		books, _ := s.list(world, "books")
		for _, b := range books {
			if b.id() == bookID {
				b.md.Del("pagesDoc")
				b.md.Del("pagesDocName")
				b.md.Del("pagesSyncedAt")
				writes = append(writes, worlds.WriteItem{Path: b.rel, Content: b.md.String()})
			}
		}
	}
	if len(writes) == 0 {
		return nil
	}
	s.last = time.Now()
	return s.Store.WriteBatch(writes)
}

// DocKey names a document by its file name: "Dungeon Walker.docx" → "dungeon walker".
func DocKey(filename string) string {
	base := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	base = strings.TrimSuffix(base, path.Ext(base))
	return Normalize(base)
}

// DocTitle is the document's name as written, for showing to the person.
func DocTitle(filename string) string {
	base := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	return strings.TrimSpace(strings.TrimSuffix(base, path.Ext(base)))
}

func (r *Result) String() string {
	return fmt.Sprintf("%d new, %d updated, %d unchanged, %d threads", r.Created, r.Updated, r.Same, r.Threads)
}
