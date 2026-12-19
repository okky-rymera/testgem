package server

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// caseKey is the ID of a case that people see: CHK-TC128. "TC" (test case)
// tells a case apart from an issue key of the same look, such as the Jira
// issue CHK-128. Before 2026-12-07 the ID was CHK-128: the search and the
// links still read that form, but a tag in test code must have "TC".
func caseKey(key string, n int) string {
	return key + "-TC" + strconv.Itoa(n)
}

// caseTag is the tag of a case in test code: @CHK-TC128.
func caseTag(key string, n int) string {
	return "@" + caseKey(key, n)
}

// caseRowKey is the ID of a data row: CHK-TC128-2 is the row with the number
// 2 of CHK-TC128. Its tag is @CHK-TC128-2.
func caseRowKey(key string, n, row int) string {
	return caseKey(key, n) + "-" + strconv.Itoa(row)
}

// caseTags are the tags that point to a case: for the key and for each old
// key of the project.
func caseTags(key string, oldKeys []string, n int) []string {
	out := []string{}
	for _, k := range append([]string{key}, oldKeys...) {
		out = append(out, caseTag(k, n))
	}
	return out
}

// caseTagRe finds a tag of a case: @KEY-TCn for the case, @KEY-TCn-r for its data
// row with the number r, and @KEY-TCn-${…} for a row that the test code
// computes. It also finds the forms that testgem does not read any more,
// @KEY-n and @KEY-TCn:r (r was the place of the row), so that testgem can say
// so in place of dropping the test with no word. The letter case does not
// count. A tag starts the text or comes after a character that is not a
// letter, a digit or "_" (a space, a quote, a bracket), so an email address
// such as qa@shop-2.test is no tag.
var caseTagRe = regexp.MustCompile(`(?i)(?:^|[^A-Z0-9_])(@([A-Z][A-Z0-9]{1,15})-(TC)?(\d+)(?:([-:])(\d+|\$\{))?)`)

// caseTagHit is one tag of a case in a text.
type caseTagHit struct {
	Tag    string // as in the text
	Number int    // the case
	Row    int    // the number of the data row; 0 for the whole case, or for a row that the code computes
	AnyRow bool   // a row that the code computes: @KEY-TCn-${row}
	Old    bool   // a form that testgem does not read any more
}

// findCaseTags gives the tags of cases in the text, for the key and the old
// keys of the project (upper case).
func findCaseTags(text string, keys []string) []caseTagHit {
	out := []caseTagHit{}
	for _, m := range caseTagRe.FindAllStringSubmatchIndex(text, -1) {
		tag := text[m[2]:m[3]]
		// A letter or a digit right after the tag makes it another word.
		if m[3] < len(text) && isWordByte(text[m[3]]) && !strings.HasSuffix(tag, "${") {
			continue
		}
		if !slices.Contains(keys, strings.ToUpper(text[m[4]:m[5]])) {
			continue
		}
		n, err := strconv.Atoi(text[m[8]:m[9]])
		if err != nil {
			continue
		}
		h := caseTagHit{Tag: tag, Number: n, Old: m[6] < 0}
		if m[10] >= 0 {
			if text[m[10]:m[11]] == ":" {
				h.Old = true
			}
			if row := text[m[12]:m[13]]; row == "${" {
				h.AnyRow = true
			} else if h.Row, err = strconv.Atoi(row); err != nil {
				continue
			}
		}
		out = append(out, h)
	}
	return out
}

// oldTagReason is the reason of a tag in a form that testgem does not read
// any more, with the tag to write in its place. key is the key of the
// project. In @KEY-TCn:r, r was the place of the row, and the new tag needs
// its number: rows are the numbers of the rows of the case now, in their
// order, when known is true. With no rows known (the code map), the reason
// points to the column "ID".
func oldTagReason(key string, h caseTagHit, rows []int, known bool) string {
	fix := caseTag(key, h.Number)
	colon := strings.Contains(h.Tag, ":")
	switch {
	case h.AnyRow && colon:
		return fmt.Sprintf("Old tag form %s. Write %s-${…} with the number of the row ID (column \"ID\"), not the place of the row.", h.Tag, fix)
	case h.AnyRow:
		fix += "-${…}"
	case h.Row > 0 && colon && !known:
		return fmt.Sprintf("Old tag form %s. Write %s-m, with the row ID of the column \"ID\" of the test data.", h.Tag, fix)
	case h.Row > 0 && colon && h.Row > len(rows):
		return fmt.Sprintf("Old tag form %s. %s has no data row at place %d.", h.Tag, caseKey(key, h.Number), h.Row)
	case h.Row > 0 && colon:
		return fmt.Sprintf("Old tag form %s. Write %s, the ID of the row at place %d now.", h.Tag, fix+"-"+strconv.Itoa(rows[h.Row-1]), h.Row)
	case h.Row > 0:
		fix += "-" + strconv.Itoa(h.Row)
	}
	return fmt.Sprintf("Old tag form %s. Write %s.", h.Tag, fix)
}

// missingRowReason is the reason of a tag for a data row that the case does
// not have.
func missingRowReason(key string, n, row int) string {
	return fmt.Sprintf("The tag %s names a data row that %s does not have.", "@"+caseRowKey(key, n, row), caseKey(key, n))
}
