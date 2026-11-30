package server

import (
	"slices"
	"strings"
)

// caseSearch is the text of the case search box, split into its parts.
// "priority:high automated:no saved card" gives two filters and the text
// "saved card".
type caseSearch struct {
	// Text is what stays for the search in the title and the ID.
	Text        string
	Priority    string // high | medium | low
	Automation  string // manual | automated
	ReviewState string // draft
	SyncState   string // drifted
	Flaky       bool
	Quarantined bool
	Tags        []string
	// Owner is "me", "none", or a part of the name of a member.
	Owner string
}

// searchWords splits the search text at spaces. A value in double quotes
// keeps its spaces: owner:"Maya Reyes".
func searchWords(text string) []string {
	var words []string
	var cur strings.Builder
	quoted := false
	for _, r := range text {
		switch {
		case r == '"':
			quoted = !quoted
		case (r == ' ' || r == '\t' || r == '\n') && !quoted:
			if cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		words = append(words, cur.String())
	}
	return words
}

// parseCaseSearch reads the filters from the search text. A word that is not
// a known filter with a valid value stays a part of the text, so a title with
// a colon can still be found.
func parseCaseSearch(text string) caseSearch {
	var out caseSearch
	var rest []string
	for _, word := range searchWords(text) {
		name, value, ok := strings.Cut(word, ":")
		name, low := strings.ToLower(name), strings.ToLower(strings.TrimSpace(value))
		used := false
		if ok && low != "" {
			switch name {
			case "priority":
				if used = slices.Contains([]string{"high", "medium", "low"}, low); used {
					out.Priority = low
				}
			case "automated":
				switch low {
				case "yes", "true":
					out.Automation, used = "automated", true
				case "no", "false":
					out.Automation, used = "manual", true
				}
			case "status", "is":
				used = true
				switch low {
				case "manual", "automated":
					out.Automation = low
				case "draft":
					out.ReviewState = "draft"
				case "drifted":
					out.SyncState = "drifted"
				case "flaky":
					out.Flaky = true
				case "quarantined":
					out.Quarantined = true
				default:
					used = false
				}
			case "tag":
				out.Tags, used = append(out.Tags, low), true
			case "owner":
				out.Owner, used = strings.TrimSpace(value), true
				if low == "me" || low == "none" {
					out.Owner = low
				}
			}
		}
		if !used {
			rest = append(rest, word)
		}
	}
	out.Text = strings.Join(rest, " ")
	return out
}
