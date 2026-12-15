package server

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	mdHeading = regexp.MustCompile(`^#{1,6}(\s+|$)`)
	mdList    = regexp.MustCompile(`^([-*+]|\d{1,9}[.)])\s+`)
	mdRule    = regexp.MustCompile(`^([-*_=]\s*){3,}$`)
	mdLink    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdAuto    = regexp.MustCompile(`<((?:https?://|mailto:)[^>\s]+)>`)
	mdHTML    = regexp.MustCompile(`</?[A-Za-z][A-Za-z0-9-]*(\s[^>]*)?/?>`)
)

// markdownText gives the words of a Markdown text (a folder description)
// without its marks, as one line: the search matches it and shows it. The
// code of a code block stays; a link and a picture give their text.
// snake_case words keep their "_".
func markdownText(s string) string {
	var lines []string
	fence := ""
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			} else {
				lines = append(lines, t)
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		for strings.HasPrefix(t, ">") {
			t = strings.TrimSpace(t[1:])
		}
		if mdRule.MatchString(t) {
			continue
		}
		t = mdHeading.ReplaceAllString(t, "")
		t = mdList.ReplaceAllString(t, "")
		t = mdLink.ReplaceAllString(t, "$1")
		t = mdAuto.ReplaceAllString(t, "$1")
		t = mdHTML.ReplaceAllString(t, "")
		lines = append(lines, markdownInline(t))
	}
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}

// markdownInline drops the emphasis marks and the backticks of one line. An
// escaped mark (\*) stays as the mark, and the text of a code span stays as it is.
func markdownInline(t string) string {
	r := []rune(t)
	var b strings.Builder
	// A star with no other star on the line is no emphasis: "5*3" keeps it.
	stars := 0
	for i, c := range r {
		if c == '*' && (i == 0 || r[i-1] != '\\') {
			stars++
		}
	}
	word := func(i int) bool {
		return i >= 0 && i < len(r) && (unicode.IsLetter(r[i]) || unicode.IsDigit(r[i]))
	}
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '\\' && i+1 < len(r) && (unicode.IsPunct(r[i+1]) || unicode.IsSymbol(r[i+1])):
			i++
			b.WriteRune(r[i])
		case c == '`':
			end := slices.Index(r[i+1:], '`')
			if end < 0 {
				continue
			}
			b.WriteString(string(r[i+1 : i+1+end]))
			i += end + 1
		case c == '*':
			// "2 * 3" keeps its star.
			if stars == 1 || (i == 0 || unicode.IsSpace(r[i-1])) && (i+1 == len(r) || unicode.IsSpace(r[i+1])) {
				b.WriteRune(c)
			}
		case c == '_':
			// snake_case keeps its "_".
			if word(i-1) && word(i+1) {
				b.WriteRune(c)
			}
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}
