package pages

import (
	"regexp"
	"strings"
	"unicode"
)

// Chapter is one chapter found in a Pages document.
type Chapter struct {
	Heading  string   `json:"heading"`  // the heading line(s) as written, used to match on later syncs
	Title    string   `json:"title"`    // the chapter's name in Realm Lore
	Text     string   `json:"-"`        // the chapter body, one paragraph per line
	Words    int      `json:"words"`
	Comments []string `json:"comments,omitempty"`
}

var (
	// "Chapter 3", "CHAPTER ONE", "Ch. 12: The Fall", "Prologue", "Epilogue – After"
	chapterLine = regexp.MustCompile(`(?i)^\s*(chapter|ch\.)\s+([0-9]+|[a-z]+(?:-[a-z]+)?)\b[\s:.\-–—]*(.*)$`)
	romanNumber = regexp.MustCompile(`(?i)^[ivxlc]+$`)
	namedPart   = regexp.MustCompile(`(?i)^\s*(prologue|epilogue|interlude|afterword|foreword)\b[\s:.\-–—]*(.*)$`)
	numberWords = map[string]bool{
		"one": true, "two": true, "three": true, "four": true, "five": true, "six": true, "seven": true,
		"eight": true, "nine": true, "ten": true, "eleven": true, "twelve": true, "thirteen": true,
		"fourteen": true, "fifteen": true, "sixteen": true, "seventeen": true, "eighteen": true,
		"nineteen": true, "twenty": true, "thirty": true, "forty": true, "fifty": true,
	}
)

func normStyle(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, " ", ""))
}

func isChapterStyle(style string) bool {
	s := normStyle(style)
	return s == "title" || s == "heading" || s == "heading1" || strings.HasPrefix(s, "chapter")
}

func isSubtitleStyle(style string) bool {
	s := normStyle(style)
	return s == "subtitle" || s == "heading2" || strings.HasPrefix(s, "chaptertitle") || strings.HasPrefix(s, "chaptersubtitle")
}

// chapterHeading reports whether the line opens a chapter by its wording and
// returns any title written on the same line ("Chapter 3: The Fall" → "The Fall").
func chapterHeading(text string) (bool, string) {
	t := strings.TrimSpace(text)
	if t == "" || len([]rune(t)) > 90 {
		return false, ""
	}
	// "Chapter one of my life was hard." is prose, not a heading.
	if wordCount(t) > 6 && strings.ContainsRune(".!?,", []rune(t)[len([]rune(t))-1]) {
		return false, ""
	}
	if m := chapterLine.FindStringSubmatch(t); m != nil {
		num := strings.ToLower(m[2])
		first := strings.Split(num, "-")[0]
		if !(unicode.IsDigit(rune(num[0])) || numberWords[first] || romanNumber.MatchString(num)) {
			return false, ""
		}
		title := strings.TrimSpace(m[3])
		// "Chapter Twenty One": the second number word isn't a title.
		if f := strings.Fields(title); len(f) > 0 && numberWords[strings.ToLower(f[0])] && numberWords[first] {
			title = strings.TrimSpace(strings.TrimLeft(strings.TrimPrefix(title, f[0]), " :.-–—"))
		}
		return true, title
	}
	if m := namedPart.FindStringSubmatch(t); m != nil {
		return true, strings.TrimSpace(m[2])
	}
	return false, ""
}

func wordCount(s string) int { return len(strings.Fields(s)) }

// looksLikeTitle: a short line without sentence punctuation, e.g. "Awakening".
func looksLikeTitle(p Para) bool {
	t := strings.TrimSpace(p.Text)
	if t == "" || wordCount(t) > 9 || len([]rune(t)) > 70 {
		return false
	}
	if isSubtitleStyle(p.Style) || isChapterStyle(p.Style) {
		return true
	}
	last := []rune(t)[len([]rune(t))-1]
	return !strings.ContainsRune(".!?,;\"”’'…", last)
}

// Split cuts a document into chapters. Chapter starts are found from their
// wording ("Chapter 3", "Prologue"); if there are none, from heading styles
// (Title / Heading 1 / Chapter). A document with neither is one chapter.
// Short front matter before the first chapter (a title page) is dropped.
func Split(doc *Doc) (chapters []Chapter, frontMatterWords int) {
	paras := doc.Paras
	starts := []int{}
	for i, p := range paras {
		if ok, _ := chapterHeading(p.Text); ok {
			starts = append(starts, i)
		}
	}
	byWording := len(starts) > 0
	if !byWording {
		for i, p := range paras {
			if isChapterStyle(p.Style) && strings.TrimSpace(p.Text) != "" {
				starts = append(starts, i)
			}
		}
	}

	commentsAt := map[int][]string{}
	for _, c := range doc.Comments {
		commentsAt[c.Para] = append(commentsAt[c.Para], c.Text)
	}

	if len(starts) == 0 {
		ch := buildChapter(paras, 0, len(paras), commentsAt, false)
		for _, c := range doc.Comments {
			if c.Para < 0 {
				ch.Comments = append(ch.Comments, c.Text)
			}
		}
		return []Chapter{ch}, 0
	}

	front := joinParas(paras[:starts[0]])
	frontMatterWords = wordCount(front)
	if frontMatterWords >= 150 {
		// A real opening before the first heading: keep it as its own chapter.
		ch := buildChapter(paras, 0, starts[0], commentsAt, false)
		ch.Title, ch.Heading = "Opening", "Opening"
		chapters = append(chapters, ch)
		frontMatterWords = 0
	}
	for k, s := range starts {
		end := len(paras)
		if k+1 < len(starts) {
			end = starts[k+1]
		}
		chapters = append(chapters, buildChapter(paras, s, end, commentsAt, true))
	}
	// Comments Pages couldn't anchor go on the first chapter.
	for _, c := range doc.Comments {
		if c.Para < 0 && len(chapters) > 0 {
			chapters[0].Comments = append(chapters[0].Comments, c.Text)
		}
	}
	return chapters, frontMatterWords
}

func buildChapter(paras []Para, from, to int, commentsAt map[int][]string, headed bool) Chapter {
	var ch Chapter
	body := from
	for i := from; i < to; i++ {
		ch.Comments = append(ch.Comments, commentsAt[i]...)
	}
	if headed {
		head := strings.TrimSpace(paras[from].Text)
		_, sameLineTitle := chapterHeading(head)
		ch.Heading, ch.Title = head, head
		body = from + 1
		if sameLineTitle != "" {
			ch.Title = sameLineTitle
		} else if ok, _ := chapterHeading(head); ok {
			// "CHAPTER ONE" then "Awakening" on the next line: use that as the name.
			next := body
			for next < to && strings.TrimSpace(paras[next].Text) == "" {
				next++
			}
			if next < to && next+1 < to && looksLikeTitle(paras[next]) {
				if nh, _ := chapterHeading(paras[next].Text); !nh {
					ch.Title = strings.TrimSpace(paras[next].Text)
					ch.Heading = head + " " + ch.Title
					body = next + 1
				}
			}
		}
		ch.Title = tidyTitle(ch.Title)
	}
	ch.Text = joinParas(paras[body:to])
	ch.Words = wordCount(ch.Text)
	return ch
}

// tidyTitle turns an all-caps heading into title case ("THE FALL" → "The Fall").
func tidyTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if strings.ToUpper(t) != t || strings.ToLower(t) == t {
		return t
	}
	words := strings.Fields(strings.ToLower(t))
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// joinParas writes paragraphs one per line and squeezes runs of blank lines.
func joinParas(paras []Para) string {
	var lines []string
	blank := false
	for _, p := range paras {
		t := strings.TrimRight(p.Text, " \t")
		if strings.TrimSpace(t) == "" {
			if len(lines) > 0 && !blank {
				lines = append(lines, "")
			}
			blank = true
			continue
		}
		blank = false
		lines = append(lines, t)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// Normalize makes headings and names comparable: lower case, letters and
// digits only, single spaces.
func Normalize(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		} else {
			space = true
		}
	}
	return b.String()
}
