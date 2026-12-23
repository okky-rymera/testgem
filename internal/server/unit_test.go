package server

// Unit tests of the small functions with no database and no HTTP. The other
// test files of this folder test the server through its API.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/api"
)

func TestCut(t *testing.T) {
	if got := cut("short", 60); got != "short" {
		t.Errorf("a short text must stay: %q", got)
	}
	if got := cut("exactly", 7); got != "exactly" {
		t.Errorf("a text of the limit must stay: %q", got)
	}
	if got := cut("abcdefgh", 3); got != "abc…" {
		t.Errorf("cut: %q, want %q", got, "abc…")
	}
	// "я" has 2 bytes, "›" has 3. No limit may cut inside a character.
	for _, text := range []string{strings.Repeat("я", 10), strings.Repeat("›", 10), "a›я›a›я"} {
		for n := 0; n <= len(text); n++ {
			got := cutBytes(text, n)
			if !utf8.ValidString(got) || len(got) > n || !strings.HasPrefix(text, got) {
				t.Errorf("cutBytes(%q, %d) = %q", text, n, got)
			}
			if n-len(got) >= utf8.UTFMax {
				t.Errorf("cutBytes(%q, %d) removed more than one character: %q", text, n, got)
			}
		}
	}
}

func TestCaseNumbers(t *testing.T) {
	keys := []string{"PAY", "CHK"} // the key now, and an old key
	for name, tc := range map[string]struct {
		test api.PlaywrightTest
		want map[int][]int
		old  []string
	}{
		"no tag":                    {api.PlaywrightTest{Title: "pays"}, map[int][]int{}, nil},
		"tag in the tags":           {api.PlaywrightTest{Tags: []string{"@PAY-TC12"}}, map[int][]int{12: {0}}, nil},
		"tag in the title":          {api.PlaywrightTest{Title: "pays @PAY-TC12"}, map[int][]int{12: {0}}, nil},
		"lower case":                {api.PlaywrightTest{Tags: []string{"@pay-tc12"}}, map[int][]int{12: {0}}, nil},
		"mixed case":                {api.PlaywrightTest{Tags: []string{"@Pay-Tc12"}}, map[int][]int{12: {0}}, nil},
		"old key":                   {api.PlaywrightTest{Tags: []string{"@CHK-TC3"}}, map[int][]int{3: {0}}, nil},
		"key of another project":    {api.PlaywrightTest{Tags: []string{"@WEB-TC3"}}, map[int][]int{}, nil},
		"data row":                  {api.PlaywrightTest{Tags: []string{"@PAY-TC5-2"}}, map[int][]int{5: {2}}, nil},
		"data row in the title":     {api.PlaywrightTest{Title: "pays @pay-tc5-12 now"}, map[int][]int{5: {12}}, nil},
		"two data rows":             {api.PlaywrightTest{Tags: []string{"@PAY-TC5-1", "@PAY-TC5-3"}}, map[int][]int{5: {1, 3}}, nil},
		"same tag two times":        {api.PlaywrightTest{Title: "pays @PAY-TC5-1", Tags: []string{"@PAY-TC5-1"}}, map[int][]int{5: {1}}, nil},
		"a row wins over no row":    {api.PlaywrightTest{Tags: []string{"@PAY-TC5", "@PAY-TC5-2"}}, map[int][]int{5: {2}}, nil},
		"a row wins, either order":  {api.PlaywrightTest{Tags: []string{"@PAY-TC5-2", "@PAY-TC5"}}, map[int][]int{5: {2}}, nil},
		"row 0 is the whole case":   {api.PlaywrightTest{Tags: []string{"@PAY-TC5-0"}}, map[int][]int{5: {0}}, nil},
		"two tags in one text":      {api.PlaywrightTest{Title: "@PAY-TC1 and @PAY-TC2-3"}, map[int][]int{1: {0}, 2: {3}}, nil},
		"a word after the dash":     {api.PlaywrightTest{Title: "@PAY-TC5-checkout"}, map[int][]int{5: {0}}, nil},
		"TC with no number":         {api.PlaywrightTest{Tags: []string{"@PAY-TC"}}, map[int][]int{}, nil},
		"a letter after the number": {api.PlaywrightTest{Title: "@PAY-TC70x"}, map[int][]int{}, nil},
		"email in the title":        {api.PlaywrightTest{Title: "signs in as admin@pay-tc3.test"}, map[int][]int{}, nil},
		"email upper case":          {api.PlaywrightTest{Title: "signs in as QA@PAY-TC3"}, map[int][]int{}, nil},
		"tag after a bracket":       {api.PlaywrightTest{Title: "pays (@PAY-TC3)"}, map[int][]int{3: {0}}, nil},
		"tag after _":               {api.PlaywrightTest{Title: "x_@PAY-TC3"}, map[int][]int{}, nil},
		"two tags, one space":       {api.PlaywrightTest{Title: "@PAY-TC1 @PAY-TC2"}, map[int][]int{1: {0}, 2: {0}}, nil},
		"a colon and a word":        {api.PlaywrightTest{Title: "@PAY-TC5: pays"}, map[int][]int{5: {0}}, nil},
		// The old forms link nothing, and say what to write.
		"old form":       {api.PlaywrightTest{Tags: []string{"@PAY-12"}}, map[int][]int{}, []string{"Old tag form @PAY-12. Write @PAY-TC12."}},
		"old form lower": {api.PlaywrightTest{Tags: []string{"@pay-3"}}, map[int][]int{}, []string{"Old tag form @pay-3. Write @PAY-TC3."}},
		// The rows of PAY-TC5 moved: the row at place 2 has the number 1.
		"old row form":      {api.PlaywrightTest{Tags: []string{"@PAY-TC5:2"}}, map[int][]int{}, []string{"Old tag form @PAY-TC5:2. Write @PAY-TC5-1, the ID of the row at place 2 now."}},
		"old row, no row":   {api.PlaywrightTest{Tags: []string{"@PAY-TC5:4"}}, map[int][]int{}, []string{"Old tag form @PAY-TC5:4. PAY-TC5 has no data row at place 4."}},
		"old key, old form": {api.PlaywrightTest{Tags: []string{"@CHK-5:2"}}, map[int][]int{}, []string{"Old tag form @CHK-5:2. Write @PAY-TC5-1, the ID of the row at place 2 now."}},
		"old and new":       {api.PlaywrightTest{Tags: []string{"@PAY-TC5", "@PAY-TC5:2"}}, map[int][]int{5: {0}}, []string{"Old tag form @PAY-TC5:2. Write @PAY-TC5-1, the ID of the row at place 2 now."}},
		"old form, a row":   {api.PlaywrightTest{Tags: []string{"@PAY-5-3"}}, map[int][]int{}, []string{"Old tag form @PAY-5-3. Write @PAY-TC5-3."}},
		"old form two times": {api.PlaywrightTest{Title: "@PAY-5", Tags: []string{"@PAY-5"}}, map[int][]int{},
			[]string{"Old tag form @PAY-5. Write @PAY-TC5."}},
	} {
		got, hits := caseNumbers(tc.test, keys)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
		old := []string{}
		for _, h := range hits {
			old = append(old, oldTagReason("PAY", h, map[int][]int{5: {3, 1, 2}}[h.Number], true))
		}
		if tc.old == nil {
			tc.old = []string{}
		}
		if !reflect.DeepEqual(old, tc.old) {
			t.Errorf("%s: old forms %q, want %q", name, old, tc.old)
		}
	}
}

func TestFindCaseTags(t *testing.T) {
	keys := []string{"PAY"}
	// A row that the code computes: a template string in a loop.
	got := findCaseTags("{ tag: [`@PAY-TC5-${row.id}`] }", keys)
	if len(got) != 1 || got[0].Number != 5 || !got[0].AnyRow || got[0].Row != 0 || got[0].Old {
		t.Errorf("a computed row: %+v", got)
	}
	got = findCaseTags("`@PAY-TC5:${row}`", keys)
	if len(got) != 1 || !got[0].Old || !got[0].AnyRow {
		t.Errorf("a computed row in the old form: %+v", got)
	}
	if r := oldTagReason("PAY", got[0], []int{1}, true); r != `Old tag form @PAY-TC5:${. Write @PAY-TC5-${…} with the number of the row ID (column "ID"), not the place of the row.` {
		t.Errorf("the reason of a computed old row: %q", r)
	}
	// With no rows known (the code map), the reason points to the column "ID".
	got = findCaseTags("@PAY-TC5:2", keys)
	if r := oldTagReason("PAY", got[0], nil, false); r != `Old tag form @PAY-TC5:2. Write @PAY-TC5-m, with the row ID of the column "ID" of the test data.` {
		t.Errorf("the reason of an old row with no rows known: %q", r)
	}
	if r := missingRowReason("PAY", 5, 7); r != "The tag @PAY-TC5-7 names a data row that PAY-TC5 does not have." {
		t.Errorf("missingRowReason = %q", r)
	}
	if got := caseRowKey("PAY", 5, 7); got != "PAY-TC5-7" {
		t.Errorf("caseRowKey = %q", got)
	}
	// A key of 16 characters, the most: the tag of the case and of a row.
	long := []string{"WCVBOOKINGSYSTEM"}
	got = findCaseTags("{ tag: ['@WCVBOOKINGSYSTEM-TC12', '@wcvbookingsystem-tc12-3'] }", long)
	if len(got) != 2 || got[0].Number != 12 || got[0].Row != 0 || got[1].Number != 12 || got[1].Row != 3 || got[0].Old || got[1].Old {
		t.Errorf("the tags of a key of 16 characters: %+v", got)
	}
	// The code map reads a case ID with a key of 16 characters too.
	if !caseRefRe.MatchString("WCVBOOKINGSYSTEM-TC12") || caseRefRe.MatchString("WCVBOOKINGSYSTEMS-TC12") {
		t.Errorf("the code map reads a case ID with a key of 16 characters, and no longer key")
	}
	// A key of 17 characters is no key: its tag names no case.
	if got := findCaseTags("@WCVBOOKINGSYSTEMS-TC12", []string{"WCVBOOKINGSYSTEMS"}); len(got) != 0 {
		t.Errorf("the tag of a key of 17 characters: %+v", got)
	}
}

func TestNumberRows(t *testing.T) {
	row := func(key string, n int) api.DataRow { return api.DataRow{RowKey: key, Number: n} }
	numbers := func(rows []api.DataRow) []int {
		out := []int{}
		for _, r := range rows {
			out = append(out, r.Number)
		}
		return out
	}
	none := func(int) bool { return false }
	for name, tc := range map[string]struct {
		rows    []api.DataRow
		known   map[string]int
		used    func(int) bool
		top     int
		want    []int
		wantTop int
	}{
		"new rows of a new case": {[]api.DataRow{row("a", 0), row("b", 0)}, nil, none, 0, []int{1, 2}, 2},
		// A moved row keeps its number; the number that the screen sends does not count.
		"known rows keep their number": {[]api.DataRow{row("b", 1), row("a", 2)}, map[string]int{"a": 1, "b": 2}, func(n int) bool { return n <= 2 }, 2, []int{2, 1}, 2},
		// Row c (number 3) was deleted: a new row gets 4, not 3.
		"a deleted number is not given again": {[]api.DataRow{row("a", 1), row("d", 0)}, map[string]int{"a": 1}, func(n int) bool { return n <= 3 }, 3, []int{1, 4}, 4},
		// A row that a new case gets from a copy keeps its number.
		"a copy keeps its numbers": {[]api.DataRow{row("x", 3), row("y", 5)}, nil, none, 0, []int{3, 5}, 5},
		// A number that another row had before is not taken from a copy.
		"a used number is not taken": {[]api.DataRow{row("x", 1)}, map[string]int{"a": 1}, func(n int) bool { return n == 1 }, 1, []int{2}, 2},
		// Two rows with the same number: the first keeps it.
		"the same number two times": {[]api.DataRow{row("x", 2), row("y", 2)}, nil, none, 0, []int{2, 3}, 3},
		// A known row wins over a copy that brings its number.
		"a known row wins": {[]api.DataRow{row("x", 1), row("a", 0)}, map[string]int{"a": 1}, func(n int) bool { return n == 1 }, 1, []int{2, 1}, 2},
		"a number below 0": {[]api.DataRow{row("x", -4)}, nil, none, 0, []int{1}, 1},
		// A number above the limit is not kept: the next new row must fit the database.
		"a number above the limit": {[]api.DataRow{row("x", 2147483647), row("y", 1_000_000_000)}, nil, none, 0, []int{1_000_000_001, 1_000_000_000}, 1_000_000_001},
	} {
		rows := slices.Clone(tc.rows)
		top := numberRows(rows, tc.known, tc.used, tc.top)
		if got := numbers(rows); !reflect.DeepEqual(got, tc.want) || top != tc.wantTop {
			t.Errorf("%s: numbers %v, top %d; want %v, top %d", name, got, top, tc.want, tc.wantTop)
		}
	}
	// A data set: its row_seq stands for the numbers that it gave.
	rows := []api.DataRow{row("a", 9), row("n", 0)}
	if seq := numberDataSetRows(rows, []api.DataRow{row("a", 1)}, 4); seq != 5 || rows[0].Number != 1 || rows[1].Number != 5 {
		t.Errorf("data set rows: %+v, row_seq %d", rows, seq)
	}
}

func TestWorst(t *testing.T) {
	tests := func(statuses ...string) []api.PlaywrightTest {
		out := []api.PlaywrightTest{}
		for _, s := range statuses {
			out = append(out, api.PlaywrightTest{Status: s})
		}
		return out
	}
	for name, tc := range map[string]struct {
		in     []api.PlaywrightTest
		status string
		flaky  bool
	}{
		"no tests":                 {tests(), "skipped", false},
		"all skipped":              {tests("skipped", "skipped"), "skipped", false},
		"passed and skipped":       {tests("skipped", "passed"), "passed", false},
		"one failed":               {tests("passed", "failed", "passed"), "failed", false},
		"failed first":             {tests("failed", "passed"), "failed", false},
		"flaky counts as passed":   {tests("flaky"), "passed", true},
		"flaky and failed":         {tests("flaky", "failed"), "failed", true},
		"failed, then flaky":       {tests("failed", "flaky"), "failed", true},
		"flaky in another browser": {tests("passed", "flaky"), "passed", true},
	} {
		if status, flaky := worst(tc.in); status != tc.status || flaky != tc.flaky {
			t.Errorf("%s: %s, flaky %v; want %s, flaky %v", name, status, flaky, tc.status, tc.flaky)
		}
	}
}

func TestCleanTests(t *testing.T) {
	long := strings.Repeat("a", 7999) + strings.Repeat("›", 100)
	got := cleanTests([]api.PlaywrightTest{
		{Status: "passed"}, {Status: "skipped"}, {Status: "flaky"},
		{Status: "timedOut"}, {Status: "interrupted"}, {Status: ""}, {Status: "failed", Error: long, Tags: []string{"@PAY-1"}},
	})
	want := []string{"passed", "skipped", "flaky", "failed", "failed", "failed", "failed"}
	for i, t2 := range got {
		if t2.Status != want[i] {
			t.Errorf("test %d: status %q, want %q", i, t2.Status, want[i])
		}
		if t2.Tags == nil {
			t.Errorf("test %d: the tags must be an empty list, not null (the screens read them)", i)
		}
	}
	e := got[6].Error
	if !utf8.ValidString(e) || !strings.HasSuffix(e, "\n… (cut)") || len(e) > 8000+len("\n… (cut)") {
		t.Errorf("a long error must be cut at 8,000 bytes and stay valid text: %d bytes", len(e))
	}
	if got[0].Error != "" || len(got[6].Tags) != 1 {
		t.Errorf("the other fields must stay: %+v", got[6].Tags)
	}
}

func TestSameTest(t *testing.T) {
	a := api.PlaywrightTest{File: "a.spec.ts", Title: "pays", Browser: "chromium", Status: "failed", Line: 3}
	b := a
	b.Status, b.Line = "passed", 9 // a retry: another result, and the test moved
	if !sameTest(a, b) {
		t.Error("the same file, title and browser is the same test")
	}
	for name, change := range map[string]func(*api.PlaywrightTest){
		"browser": func(x *api.PlaywrightTest) { x.Browser = "webkit" },
		"title":   func(x *api.PlaywrightTest) { x.Title = "refunds" },
		"file":    func(x *api.PlaywrightTest) { x.File = "b.spec.ts" },
	} {
		c := a
		change(&c)
		if sameTest(a, c) {
			t.Errorf("another %s is another test", name)
		}
	}
}

func TestHashOf(t *testing.T) {
	if hashOf("a") != hashOf("a") || hashOf("a") == hashOf("b") || len(hashOf("")) != 16 {
		t.Errorf("hashOf: %q, %q, %q", hashOf("a"), hashOf("b"), hashOf(""))
	}
}

const spec = `import { test, expect } from '@playwright/test'

test.describe('checkout', () => {
  test('pays with a saved card', { tag: '@CHK-1' }, async ({ page }) => {
    await page.goto('/checkout')

    await page.getByRole('button', { name: 'Pay now' }).click()
  })

  test.skip('refunds an order',
    { tag: ['@CHK-12', '@slow'] },
    async ({ page }) => {
      await page.goto('/orders')
    })
})

test("shows the cart", async () => {})
`

func TestTestCode(t *testing.T) {
	got := testCode(spec, 4)
	if !strings.HasPrefix(got, "  test('pays with a saved card'") || !strings.HasSuffix(got, "  })") || strings.Contains(got, "refunds") {
		t.Errorf("the code of the test at line 4:\n%s", got)
	}
	// The blank line inside the test does not end it.
	if !strings.Contains(got, "Pay now") {
		t.Errorf("the code stops at the blank line:\n%s", got)
	}
	// A test with its options on the next lines.
	got = testCode(spec, 10)
	if !strings.Contains(got, "@CHK-12") || !strings.Contains(got, "/orders") {
		t.Errorf("the code of the test at line 10:\n%s", got)
	}
	// The last test goes to the end of the file, with no empty lines at the end.
	if got := testCode(spec, 17); got != `test("shows the cart", async () => {})` {
		t.Errorf("the last test: %q", got)
	}
	// A group holds its tests: the next test is deeper, so it does not end the group.
	if got := testCode(spec, 3); !strings.Contains(got, "refunds an order") || strings.Contains(got, "shows the cart") {
		t.Errorf("the code of the group at line 3:\n%s", got)
	}
	for _, line := range []int{0, -1, 999} {
		if got := testCode(spec, line); got != "" {
			t.Errorf("line %d is not in the file, got %q", line, got)
		}
	}
	// A long test is kept to its end, so that no step is lost for the compare.
	big := "test('big', () => {\n" + strings.Repeat("  step()\n", 400) + "})\n"
	if n := strings.Count(testCode(big, 1), "\n") + 1; n != 402 {
		t.Errorf("a long test gives %d lines, want 402", n)
	}
	// The text for the model is cut at 150 lines, so that one test cannot fill the request.
	if n := strings.Count(modelCode(testCode(big, 1)), "\n") + 1; n != 151 {
		t.Errorf("the code for the model has %d lines, want 150 and a note", n)
	}
	// A ")" or a "}" in a string or a comment does not end the test.
	tricky := "test('a', async () => {\n  // a ) in a comment\n  log(')')\n  log(`${x}}`)\n})\ntest('b', () => {})\n"
	if got := testCode(tricky, 1); !strings.HasSuffix(got, "})") || strings.Contains(got, "'b'") || strings.Count(got, "\n") != 4 {
		t.Errorf("the test with a ) in a string:\n%s", got)
	}
}

func TestFindTest(t *testing.T) {
	for name, tc := range map[string]struct {
		tags  []string
		title string
		line  int
		want  int // 0: not found
	}{
		"by tag on the same line":           {[]string{"@CHK-1"}, "", 0, 4},
		"by tag in the options below":       {[]string{"@CHK-12"}, "", 0, 10},
		"@CHK-1 is not @CHK-12":             {[]string{"@CHK-1"}, "another title", 0, 4},
		"by an old key":                     {[]string{"@PAY-12", "@CHK-12"}, "", 0, 10},
		"the tag wins over the title":       {[]string{"@CHK-12"}, "pays with a saved card", 0, 10},
		"by title in single quotes":         {[]string{"@CHK-99"}, "pays with a saved card", 0, 4},
		"by title in double quotes":         {[]string{"@CHK-99"}, "shows the cart", 0, 17},
		"title not there, line is not used": {[]string{"@CHK-99"}, "deleted test", 17, 0},
		"old data: no title, a good line":   {[]string{"@CHK-99"}, "", 17, 17},
		"old data: the line is not a test":  {[]string{"@CHK-99"}, "", 5, 0},
		"old data: the line is not there":   {[]string{"@CHK-99"}, "", 999, 0},
	} {
		got, ok := findTest(spec, tc.tags, tc.title, tc.line)
		if got != tc.want || ok != (tc.want != 0) {
			t.Errorf("%s: line %d, found %v; want line %d", name, got, ok, tc.want)
		}
	}
	// A file that has only the test of CHK-12: the tag @CHK-1 is not in it.
	only12 := "test('refunds an order', { tag: '@CHK-12' }, async () => {})\n"
	if line, ok := findTest(only12, []string{"@CHK-1"}, "", 0); ok {
		t.Errorf("@CHK-1 must not match the tag @CHK-12 (found line %d)", line)
	}
	if line, ok := findTest(only12, []string{"@CHK-12"}, "", 0); !ok || line != 1 {
		t.Errorf("@CHK-12 at the end of the tag text must be found: line %d, %v", line, ok)
	}
	// A tag that is only in a comment far from a test is not a test.
	if _, ok := findTest("// see @CHK-1\n\n\n\n\n\n\n\nconst x = 1\n", []string{"@CHK-1"}, "", 0); ok {
		t.Error("a tag with no test near it must not be found")
	}
}

func TestLastTitle(t *testing.T) {
	for in, want := range map[string]string{
		"checkout.spec.ts › checkout › pays with a saved card": "pays with a saved card",
		"pays with a saved card":                               "pays with a saved card",
		"a › b ":                                               "b",
		"":                                                     "",
	} {
		if got := lastTitle(in); got != want {
			t.Errorf("lastTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestScrub(t *testing.T) {
	// The caller gives the longest value first (secretValues sorts them).
	secrets := []string{"hunter2-long", "hunter2"}
	got := scrub("The login with hunter2-long failed. hunter2 worked. HUNTER2 is another text.", secrets)
	if got != "The login with [secret] failed. [secret] worked. HUNTER2 is another text." {
		t.Errorf("scrub: %q", got)
	}
	if got := scrub("nothing secret here", secrets); got != "nothing secret here" {
		t.Errorf("a text with no secret must stay: %q", got)
	}
	if got := scrub("hunter2", nil); got != "hunter2" {
		t.Errorf("with no secrets the text must stay: %q", got)
	}
	// A value of 1 to 3 characters goes out as a whole word only. An empty
	// value changes nothing.
	for _, c := range []struct{ text, want string }{
		{"PIN 042.", "PIN [secret]."},
		{"042", "[secret]"},
		{"pin=042, again (042)", "pin=[secret], again ([secret])"},
		{"Order 10420 and 0421 and x042 stay.", "Order 10420 and 0421 and x042 stay."},
		{"042042 stays, 042 042 goes", "042042 stays, [secret] [secret] goes"},
		{"Use #1#1 or #1.", "Use [secret][secret] or [secret]."},
		{"Größe é1 and é", "Größe é1 and [secret]"},
	} {
		if got := scrub(c.text, []string{"042", "#1", "é", ""}); got != c.want {
			t.Errorf("scrub(%q) = %q, want %q", c.text, got, c.want)
		}
	}
	// A long value is taken out of each place, also inside a word.
	if got := scrub("key=abcd1234x", []string{"abcd"}); got != "key=[secret]1234x" {
		t.Errorf("a value of 4 characters: %q", got)
	}
}

func TestPluralAndNormStep(t *testing.T) {
	if plural(1, "test", "tests") != "test" || plural(0, "test", "tests") != "tests" || plural(2, "test", "tests") != "tests" {
		t.Error("plural: only 1 gives the form for one")
	}
	// Two steps are the same when only spaces and letter case differ.
	if normStep("  Open the   login page. ", "The FORM is shown.") != normStep("open the login page.", "the form is shown.") {
		t.Error("normStep must ignore spaces and letter case")
	}
	// The action and the expected result stay apart.
	if normStep("a b", "") == normStep("a", "b") {
		t.Error("normStep must keep the action and the expected result apart")
	}
}

// The rule name decides who may accept a proposal and which auto-accept
// rule applies. It follows what the accept does.
func TestRuleKind(t *testing.T) {
	for name, tc := range map[string]struct {
		p    sugPayload
		want string
	}{
		"a new case":                 {sugPayload{Type: "case"}, "draft"},
		"failure labels":             {sugPayload{Type: "label"}, "label"},
		"a shared step":              {sugPayload{Type: "shared"}, "dup"},
		"update for changed code":    {sugPayload{Type: "update", VerSource: "code_drift"}, ""}, // it approves the test: a person always decides
		"a changed test":             {sugPayload{Type: "review"}, ""},
		"update for a changed issue": {sugPayload{Type: "update", VerSource: "story_change"}, "stale"},
		"the test is gone":           {sugPayload{Type: "deleted"}, ""}, // a person always decides
		"an unknown type":            {sugPayload{Type: "something"}, ""},
	} {
		if got := ruleKind(tc.p); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestMasks(t *testing.T) {
	c := api.CaseContent{
		Params: []api.Param{{Key: "user", Type: api.ParamText}, {Key: "password", Type: api.ParamSecret}},
		Rows: []api.DataRow{
			{Values: map[string]string{"user": "maya", "password": "hunter2"}},
			{Values: map[string]string{"user": "lena", "password": ""}},
		},
	}
	maskSecrets(&c)
	if c.Rows[0].Values["password"] != secretMask || c.Rows[0].Values["user"] != "maya" {
		t.Errorf("row 1: %v", c.Rows[0].Values)
	}
	// An empty secret stays empty: the screen shows "no value", not a mask.
	if c.Rows[1].Values["password"] != "" {
		t.Errorf("row 2: an empty secret got a mask: %v", c.Rows[1].Values)
	}

	params := []api.SharedParam{
		{Key: "base_url", Type: api.ParamText, Default: "https://staging.acme.dev"},
		{Key: "password", Type: api.ParamSecret, Default: "hunter2"},
		{Key: "token", Type: api.ParamSecret, Default: ""},
	}
	maskSharedParams(params)
	if params[0].Default != "https://staging.acme.dev" || params[1].Default != secretMask || params[2].Default != "" {
		t.Errorf("shared step defaults: %+v", params)
	}
}

func TestParseCaseSearch(t *testing.T) {
	for text, want := range map[string]caseSearch{
		"":                              {},
		"saved card":                    {Text: "saved card"},
		"priority:high automated:no":    {Priority: "high", Automation: "manual"},
		"Priority:HIGH pay":             {Priority: "high", Text: "pay"},
		"automated:yes":                 {Automation: "automated"},
		"status:draft":                  {ReviewState: "draft"},
		"status:drifted is:flaky":       {SyncState: "drifted", Flaky: true},
		"tag:smoke tag:Payment":         {Tags: []string{"smoke", "payment"}},
		`owner:"Maya Reyes" card`:       {Owner: "Maya Reyes", Text: "card"},
		"owner:ME":                      {Owner: "me"},
		"owner:none":                    {Owner: "none"},
		"priority:urgent":               {Text: "priority:urgent"},
		"note: priority: high":          {Text: "note: priority: high"},
		"color:red":                     {Text: "color:red"},
		`"saved card"`:                  {Text: "saved card"},
		"pay  priority:low   with card": {Priority: "low", Text: "pay with card"},
	} {
		if got := parseCaseSearch(text); !reflect.DeepEqual(got, want) {
			t.Errorf("parseCaseSearch(%q) = %+v, want %+v", text, got, want)
		}
	}
}

func TestDropRetypedSecrets(t *testing.T) {
	old := api.CaseContent{
		Params: []api.Param{{Key: "cvc", Type: api.ParamSecret}, {Key: "card", Type: api.ParamText}, {Key: "pin", Type: api.ParamSecret}},
		Rows: []api.DataRow{
			{RowKey: "a", Values: map[string]string{"cvc": "123", "card": "Visa", "pin": "0000"}},
			{RowKey: "b", Values: map[string]string{"cvc": "456", "card": "Amex", "pin": "1111"}},
		},
	}
	cur := api.CaseContent{
		// "cvc" is a text now. "pin" stays a secret.
		Params: []api.Param{{Key: "cvc", Type: api.ParamText}, {Key: "card", Type: api.ParamText}, {Key: "pin", Type: api.ParamSecret}},
		Rows: []api.DataRow{
			{RowKey: "a", Values: map[string]string{"cvc": "123", "card": "Visa", "pin": "0000"}},
			{RowKey: "b", Values: map[string]string{"cvc": "typed again", "card": "Amex", "pin": "1111"}},
			{RowKey: "", Values: map[string]string{"cvc": "new row", "card": "JCB"}},
		},
	}
	dropRetypedSecrets(&cur, old)
	want := []map[string]string{
		{"card": "Visa", "pin": "0000"},
		{"cvc": "typed again", "card": "Amex", "pin": "1111"},
		{"cvc": "new row", "card": "JCB"},
	}
	for i, row := range cur.Rows {
		if !reflect.DeepEqual(row.Values, want[i]) {
			t.Errorf("row %d: %v, want %v", i+1, row.Values, want[i])
		}
	}
}

func TestGithubFileURL(t *testing.T) {
	line := 42
	for _, tc := range []struct {
		repo, branch, file string
		line               *int
		want               string
	}{
		{"https://github.com/acme/shop", "", "tests/pay.spec.ts", &line, "https://github.com/acme/shop/blob/HEAD/tests/pay.spec.ts#L42"},
		{"github.com/acme/shop.git", "", "/tests/pay.spec.ts", nil, "https://github.com/acme/shop/blob/HEAD/tests/pay.spec.ts"},
		{"", "", "tests/pay.spec.ts", &line, ""},
		{"https://github.com/acme/shop", "", "", nil, ""},
		// The branch of the project settings, and a file name with a space, "&" and "#".
		{"acme/shop", "release/2.0", "tests/Open the Import & Export #1.feature", &line,
			"https://github.com/acme/shop/blob/release/2.0/tests/Open%20the%20Import%20&%20Export%20%231.feature#L42"},
	} {
		if got := githubFileURL(tc.repo, tc.branch, tc.file, tc.line); got != tc.want {
			t.Errorf("githubFileURL(%q, %q) = %q, want %q", tc.repo, tc.file, got, tc.want)
		}
	}
}

func TestUseDataSet(t *testing.T) {
	set := api.DataSet{
		Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "cvc", Type: api.ParamSecret}},
		Rows:   []api.DataRow{{RowKey: "a", Values: map[string]string{"card": "Visa", "cvc": "111"}}, {RowKey: "b", Values: map[string]string{"card": "Amex"}}},
	}
	own := []api.DataRow{{RowKey: "x", Values: map[string]string{"cvc": "9"}}}

	// The parameter of the case is in the data set: its rows, with the type of the data set.
	params, rows := useDataSet([]api.Param{{Key: "cvc", Type: api.ParamText}}, own, set, false)
	if len(params) != 1 || params[0].Type != api.ParamSecret {
		t.Errorf("the secret of the data set must stay a secret: %+v", params)
	}
	if want := []api.DataRow{{RowKey: "a", Values: map[string]string{"cvc": "111"}}, {RowKey: "b", Values: map[string]string{}}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("rows: %+v, want %+v", rows, want)
	}
	// The rows of a data set of the run have no row ID of the case, so a row tag
	// does not report for another row. A case that uses that data set keeps them.
	numbered := set
	numbered.Rows = []api.DataRow{{RowKey: "a", Number: 4, Values: map[string]string{"cvc": "111"}}}
	if _, rows := useDataSet([]api.Param{{Key: "cvc"}}, own, numbered, false); rows[0].Number != 0 {
		t.Errorf("a row of a data set of the run has a row ID of the case: %+v", rows)
	}
	if _, rows := useDataSet([]api.Param{{Key: "cvc"}}, own, numbered, true); rows[0].Number != 4 {
		t.Errorf("a case that uses the data set must keep its row IDs: %+v", rows)
	}
	// A parameter that the data set does not have, no parameters, or a data set with no rows: the own rows stay.
	for name, tc := range map[string]struct {
		params []api.Param
		set    api.DataSet
	}{
		"other parameter": {[]api.Param{{Key: "cvc"}, {Key: "country"}}, set},
		"no parameters":   {nil, set},
		"empty data set":  {[]api.Param{{Key: "cvc"}}, api.DataSet{Params: set.Params}},
	} {
		if _, rows := useDataSet(tc.params, own, tc.set, false); !reflect.DeepEqual(rows, own) {
			t.Errorf("%s: the case must keep its own rows: %+v", name, rows)
		}
	}
}

func TestProjectHealth(t *testing.T) {
	met, notMet := &api.ProjectLastRun{RuleMet: true}, &api.ProjectLastRun{RuleMet: false}
	for _, tc := range []struct {
		last    *api.ProjectLastRun
		noCause int
		want    string
	}{
		{nil, 0, ""},
		{met, 0, "healthy"},
		{notMet, 0, "failing"},
		{notMet, 2, "needs_triage"},
		{met, 1, "needs_triage"}, // the rule is met with a failure that nobody looked at
	} {
		if got := projectHealth(tc.last, tc.noCause); got != tc.want {
			t.Errorf("projectHealth(%+v, %d) = %q, want %q", tc.last, tc.noCause, got, tc.want)
		}
	}
}

func TestWriteOut(t *testing.T) {
	x := api.SharedStep{SharedContent: api.SharedContent{
		Steps: []api.SharedLine{{Action: "Open {url} as {user}.", Expected: "{user} sees {url}."}, {Action: "Type {pin}."}},
		Params: []api.SharedParam{
			{Key: "url", Type: api.ParamText, Default: "https://shop.test"},
			{Key: "user", Type: api.ParamText, Default: "anna"},
			{Key: "pin", Type: api.ParamSecret, Default: "0420"},
			{Key: "empty", Type: api.ParamText},
		},
	}}
	got := writeOut(x, []api.Param{{Key: "user", Type: api.ParamText}})
	want := []api.Step{
		{Kind: api.StepInline, Action: "Open https://shop.test as {user}.", Expected: "{user} sees https://shop.test."},
		{Kind: api.StepInline, Action: "Type {pin}."}, // a secret default never goes into the text
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("writeOut: %+v, want %+v", got, want)
	}
}

func TestCSVSafe(t *testing.T) {
	for text, want := range map[string]string{
		"":                  "",
		"Closed RUN-1":      "Closed RUN-1",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1":                "'+1",
		"-1":                "'-1",
		"@name":             "'@name",
		"a = b":             "a = b",
	} {
		if got := csvSafe(text); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestPickShots(t *testing.T) {
	png := func(size int) []byte {
		data := make([]byte, size)
		copy(data, "\x89PNG\r\n\x1a\n")
		return data
	}
	files := map[string][]byte{
		"a1": png(100), "a2": png(100), "a3": png(100),
		"html": []byte("<html><script>alert(1)</script></html>"), // the upload said "image/png"
		"gone": nil,
		"b1":   png(300), "b2": png(300),
		"c1": []byte("\xff\xd8\xff\xe0 a JPEG that the upload called a PNG"),
	}
	read := func(id string) []byte { return files[id] }
	shots := []shot{
		{ID: "a1", Name: "a1.png", Type: "image/png", Result: 1}, {ID: "a2", Name: "a2.png", Type: "image/png", Result: 1},
		{ID: "a3", Name: "a3.png", Type: "image/png", Result: 1}, // the third of one failure
		{ID: "html", Name: "page.png", Type: "image/png", Result: 2}, {ID: "gone", Name: "gone.png", Type: "image/png", Result: 2},
		{ID: "b1", Name: "b1.png", Type: "image/png", Result: 3}, {ID: "b2", Name: "b2.png", Type: "image/png", Result: 3},
		{ID: "c1", Name: "c1.png", Type: "image/png", Result: 4},
	}
	names := func(images []ai.Image) string {
		out := []string{}
		for _, img := range images {
			out = append(out, strings.TrimSuffix(strings.SplitN(img.Caption, "(", 2)[1], "):")+" "+img.MediaType)
		}
		return strings.Join(out, ", ")
	}
	// Two for each failure. A file that is not a picture and a file that is gone do not go.
	// A picture goes with the type that its bytes have.
	got := pickShots(shots, read, shotLimits{perFailure: 2, perRun: 8, bytes: 10_000})
	if want := "a1.png image/png, a2.png image/png, b1.png image/png, b2.png image/png, c1.png image/jpeg"; names(got) != want {
		t.Errorf("pictures: %s, want %s", names(got), want)
	}
	// The limit for one run.
	if got := pickShots(shots, read, shotLimits{perFailure: 2, perRun: 3, bytes: 10_000}); len(got) != 3 {
		t.Errorf("3 pictures for one run at most: %s", names(got))
	}
	// The limit for the data of one request: 100 + 100 + 300 fit in 600, the second 300 does not. A small file after it still fits.
	got = pickShots(shots, read, shotLimits{perFailure: 2, perRun: 8, bytes: 600})
	if want := "a1.png image/png, a2.png image/png, b1.png image/png, c1.png image/jpeg"; names(got) != want {
		t.Errorf("with a limit of 600 bytes: %s, want %s", names(got), want)
	}
	// The real limits keep one request below the 32 MB of the provider, also after base64.
	if most := maxShotBytesPerRun * 4 / 3; most > 28_000_000 || maxShotsPerRun*ai.MaxImageBytes <= maxShotBytesPerRun {
		t.Errorf("the limits do not protect the request: %d bytes after base64", most)
	}
}

func TestMergePicks(t *testing.T) {
	cases := []pickCase{{Number: 1, Tags: []string{"smoke"}}, {Number: 2}, {Number: 3, Tags: []string{"smoke", "slow"}}}
	got := mergePicks(cases, []casePick{{Number: 3, Why: "  x  "}, {Number: 7, Why: "no such case"}, {Number: 3, Why: "again"}, {Number: 2, Why: strings.Repeat("a", 400)}},
		[]string{"slow", "smoke"})
	if len(got) != 3 || got[0] != (casePick{3, "x"}) || got[1].Number != 2 || len(got[1].Why) > 303 || got[2].Number != 1 ||
		!strings.Contains(got[2].Why, `"smoke"`) {
		t.Fatalf("%+v", got)
	}
	if got := mergePicks(cases, nil, nil); len(got) != 0 {
		t.Fatalf("no picks and no tags: %+v", got)
	}
	// The model can only choose a case that it got: CHK-3 is past the limit.
	if got := onlyShown([]casePick{{Number: 3, Why: "a guess"}, {Number: 2, Why: "x"}}, cases[:2]); len(got) != 1 || got[0].Number != 2 {
		t.Fatalf("only the shown cases: %+v", got)
	}
}

func TestKeepSecrets(t *testing.T) {
	old := api.CaseContent{
		Params: []api.Param{{Key: "pin", Type: api.ParamSecret}, {Key: "card", Type: api.ParamText}},
		Rows:   []api.DataRow{{RowKey: "a", Values: map[string]string{"pin": "0420", "card": "Visa"}}},
	}
	// The mask comes back: the stored value takes its place. A typed value stays.
	cur := api.CaseContent{Params: old.Params, Rows: []api.DataRow{
		{RowKey: "a", Values: map[string]string{"pin": secretMask, "card": "Amex"}},
	}}
	if err := keepSecrets(&cur, old); err != nil || cur.Rows[0].Values["pin"] != "0420" {
		t.Fatalf("mask on a stored value: got %v, %v; want the stored pin", cur.Rows[0].Values, err)
	}
	cur.Rows[0].Values["pin"] = "1111"
	if err := keepSecrets(&cur, old); err != nil || cur.Rows[0].Values["pin"] != "1111" {
		t.Fatalf("a typed value: got %v, %v; want the typed pin", cur.Rows[0].Values, err)
	}
	// No stored value to keep: a new row, a new name, a parameter that was a text.
	for name, c := range map[string]api.CaseContent{
		"new row":  {Params: old.Params, Rows: []api.DataRow{{RowKey: "", Values: map[string]string{"pin": secretMask}}}},
		"new name": {Params: []api.Param{{Key: "code", Type: api.ParamSecret}}, Rows: []api.DataRow{{RowKey: "a", Values: map[string]string{"code": secretMask}}}},
		"was text": {Params: []api.Param{{Key: "card", Type: api.ParamSecret}}, Rows: []api.DataRow{{RowKey: "a", Values: map[string]string{"card": secretMask}}}},
	} {
		if err := keepSecrets(&c, old); err == nil {
			t.Errorf("%s: the mask with no stored value is not refused", name)
		}
	}
	// A case that uses a data set keeps the rows of the data set; its own rows do not count.
	ds := int64(1)
	c := api.CaseContent{DataSetID: &ds, Params: old.Params, Rows: []api.DataRow{{Values: map[string]string{"pin": secretMask}}}}
	if err := keepSecrets(&c, api.CaseContent{}); err != nil {
		t.Fatalf("a case with a data set: %v", err)
	}
}

func TestKeepSharedSecrets(t *testing.T) {
	old := []api.SharedParam{{Key: "token", Type: api.ParamSecret, Default: "tok-1"}, {Key: "user", Type: api.ParamText, Default: "ana"}}
	cur := []api.SharedParam{{Key: "token", Type: api.ParamSecret, Default: secretMask}, {Key: "user", Type: api.ParamText, Default: "bo"}}
	if err := keepSharedSecrets(cur, old); err != nil || cur[0].Default != "tok-1" || cur[1].Default != "bo" {
		t.Fatalf("got %+v, %v; want the stored token and the typed user", cur, err)
	}
	for name, p := range map[string]api.SharedParam{
		"new name": {Key: "key", Type: api.ParamSecret, Default: secretMask},
		"was text": {Key: "user", Type: api.ParamSecret, Default: secretMask},
	} {
		if err := keepSharedSecrets([]api.SharedParam{p}, old); err == nil {
			t.Errorf("%s: the mask with no stored value is not refused", name)
		}
	}
}

// A tool whose input schema cannot be made gives an error, not a crash of the
// MCP server. The real tools all have a schema.
func TestToolSchemas(t *testing.T) {
	if mcpSchemaErr != nil {
		t.Fatalf("the tools of the MCP server: %v", mcpSchemaErr)
	}
	if _, err := toolSchemas([]mcpTool{{name: "broken", method: "POST", path: "/x", body: make(chan int)}}); err == nil {
		t.Fatal("a body type with no schema gives no error")
	}
}

// scrubJSON hides the secret values in free text. Plain fields (IDs, keys,
// dates, commits, links) stay. A map with keys that a person chose (the
// values of a data row) is free text, also for a key such as "email".
func TestScrubJSON(t *testing.T) {
	in := `{"id":"admin-1","title":"Sign in as admin","head_sha":"9fcafe12","repo_url":"https://github.com/cafe/shop",` +
		`"updated_at":"2026-12-01T10:00:00Z","note":"2026-12-01T10:00:00Z","n":12.50,` +
		`"rows":[{"row_key":"admin","values":{"email":"admin@shop.test","status":"admin","id":"admin"}}],` +
		`"defaults":{"key":"cafe"},"step_marks":{"1":"passed"},"tags":["admin","<b>"]}`
	got, err := scrubJSON([]byte(in), []string{"admin", "cafe", "2026"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"defaults":{"key":"[secret]"},"head_sha":"9fcafe12","id":"admin-1","n":12.50,"note":"2026-12-01T10:00:00Z",` +
		`"repo_url":"https://github.com/cafe/shop","rows":[{"row_key":"admin","values":{"email":"[secret]@shop.test","id":"[secret]","status":"[secret]"}}],` +
		`"step_marks":{"1":"passed"},"tags":["[secret]","<b>"],"title":"Sign in as [secret]","updated_at":"2026-12-01T10:00:00Z"}`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if _, err := scrubJSON([]byte("not json"), nil); err == nil {
		t.Fatal("a text that is not JSON gives no error")
	}
}

func TestPlainField(t *testing.T) {
	for field, want := range map[string]bool{
		"id": true, "row_key": true, "case_id": true, "created_at": true, "head_sha": true, "issue_url": true, "last_run": true,
		"repo": true, "refused_at": true, "state": true,
		"title": false, "action": false, "notes": false, "": false, "identity": false,
	} {
		if got := plainField(field); got != want {
			t.Errorf("plainField(%q) = %v, want %v", field, got, want)
		}
	}
}

func TestHasSecretWord(t *testing.T) {
	for body, want := range map[string]bool{
		`{"title":"Sign in"}`:                         false,
		`{"title":"Sign in as [secret]"}`:             true,
		`{"title":"Sign in as \u005bsecret]"}`:        true, // the escaped form
		`{"tags":["a",["[secret]"]]}`:                 true,
		`{"values":{"[secret]":"x"}}`:                 true, // in a key
		`{"n":12,"ok":true,"none":null}`:              false,
		`not json [secret]`:                           true,
		`{"title":"[Secret] is not the secret word"}`: false,
	} {
		if got := hasSecretWord([]byte(body)); got != want {
			t.Errorf("hasSecretWord(%s) = %v, want %v", body, got, want)
		}
	}
}

func TestWholeNumber(t *testing.T) {
	for in, want := range map[string]int64{`12`: 12, `12.0`: 12, `"12"`: 12, `" 7 "`: 7, `-3`: -3} {
		if got, ok := wholeNumber(json.RawMessage(in)); !ok || got != want {
			t.Errorf("wholeNumber(%s) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []string{`12.5`, `"12.5"`, `"twelve"`, `true`, `null`, `1e300`, `{}`} {
		if _, ok := wholeNumber(json.RawMessage(in)); ok {
			t.Errorf("wholeNumber(%s) is accepted, want a refusal", in)
		}
	}
}

func TestArgText(t *testing.T) {
	for in, want := range map[string]string{`"CHK"`: "CHK", `12`: "12", ` true `: "true", `"a/b"`: "a/b"} {
		if got := argText(json.RawMessage(in)); got != want {
			t.Errorf("argText(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestDropIgnored(t *testing.T) {
	in := `{"title":"T","n":12.50,"steps":[{"kind":"shared","shared_number":1,"shared":{"title":"Open the [secret] page"}},` +
		`{"kind":"inline","action":"<a>"}],"rows":[{"values":{"shared":"keep"}}]}`
	got := string(dropIgnored(json.RawMessage(in)))
	want := `{"n":12.50,"rows":[{"values":{"shared":"keep"}}],"steps":[{"kind":"shared","shared_number":1},{"action":"<a>","kind":"inline"}],"title":"T"}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// A screenshot keeps only its ID: its name can hold "[secret]".
	in = `{"steps":[{"kind":"inline","action":"A","image":{"id":"7f1c","name":"[secret]-login.png","content_type":"image/png","size":5}}],` +
		`"preconditions":[{"text":"P","steps":[{"kind":"inline","action":"B","image":{"id":"8a2d","name":"x.png"}}]}],"image":{"name":"keep"}}`
	got = string(dropIgnored(json.RawMessage(in)))
	want = `{"image":{"name":"keep"},"preconditions":[{"steps":[{"action":"B","image":{"id":"8a2d"},"kind":"inline"}],"text":"P"}],"steps":[{"action":"A","image":{"id":"7f1c"},"kind":"inline"}]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	// No shared content and no screenshot details, or no valid JSON: the body stays byte for byte.
	for _, body := range []string{`{"title":"T",  "steps":[]}`, `{"steps":[{"image":{"id":"7f1c"}}]}`, `not json`} {
		if got := string(dropIgnored(json.RawMessage(body))); got != body {
			t.Errorf("dropIgnored(%s) = %s, want no change", body, got)
		}
	}
}

func TestUnscrub(t *testing.T) {
	secrets := []string{"admin"}
	if got := unscrub("Sign in as [secret]", "Sign in as admin", secrets); got != "Sign in as admin" {
		t.Errorf("an unchanged text: got %q", got)
	}
	if got := unscrub("Sign in as [secret]!", "Sign in as admin", secrets); got != "Sign in as [secret]!" {
		t.Errorf("a changed text: got %q, want it as it came", got)
	}
	if got := unscrub("Sign in", "Sign in as admin", secrets); got != "Sign in" {
		t.Errorf("a text with no secret word: got %q", got)
	}
}

func TestUnscrubList(t *testing.T) {
	secrets := []string{"admin", "root"}
	old := []string{"admin", "smoke", "root"}
	for name, c := range map[string]struct{ in, want []string }{
		"all came back":       {[]string{"[secret]", "smoke", "[secret]"}, []string{"admin", "smoke", "root"}},
		"in another order":    {[]string{"smoke", "[secret]", "[secret]", "new"}, []string{"smoke", "admin", "root", "new"}},
		"one of two is gone":  {[]string{"[secret]", "smoke"}, []string{"[secret]", "smoke"}},
		"both are gone":       {[]string{"smoke"}, []string{"smoke"}},
		"one more than there": {[]string{"[secret]", "[secret]", "[secret]"}, []string{"[secret]", "[secret]", "[secret]"}},
	} {
		in := slices.Clone(c.in)
		unscrubList(in, old, secrets)
		if !slices.Equal(in, c.want) {
			t.Errorf("%s: got %v, want %v", name, in, c.want)
		}
	}
	// One stored value: each copy that came back gets it.
	in := []string{"x-[secret]", "x-[secret]"}
	unscrubList(in, []string{"x-admin"}, secrets)
	if !slices.Equal(in, []string{"x-admin", "x-admin"}) {
		t.Errorf("one stored value: got %v", in)
	}
}

func TestIsTime(t *testing.T) {
	for s, want := range map[string]bool{
		"2026-12-01T10:00:00Z": true, "2026-12-01T10:00:00.123456+07:00": true,
		"2026-12-01": false, "2026": false, "Sign in at 2026-12-01T10:00:00Z": false, "": false,
	} {
		if got := isTime(s); got != want {
			t.Errorf("isTime(%q) = %v, want %v", s, got, want)
		}
	}
}

// A Playwright test as the example repository writes it: test( on its own
// line, the title and the tag on the next lines, quotes inside a step name,
// and a step inside a step.
const stepSpec = `test.describe('Coupons', () => {
  test(
    'Wholesale customer does not see the coupon section',
    { tag: ['@smoke-test', '@WWP-7'] },
    async ({ page }) => {
      await test.step('Enable the "Disable Coupons" setting', async () => {
        await settings.set({ x: 'yes' })
      });
      // await test.step('Not a step: a comment', async () => {})
      await test.step("Log in as a wholesale customer", async () => {
        await test.step('An inner step is part of the step', async () => {})
      });
      await test.step(` + "`Open the ${page} page`" + `, async () => {
        log('test.step("not a step: a string")')
      });
    },
  );
});
`

func TestPlaywrightSteps(t *testing.T) {
	line, ok := findTest(stepSpec, []string{"@WWP-7"}, "", 0)
	if !ok || line != 2 {
		t.Fatalf("the test of @WWP-7 starts at line 2, got %d %v", line, ok)
	}
	code := testCode(stepSpec, line)
	if !strings.HasSuffix(code, "  );") {
		t.Errorf("the test must end at the line that closes it:\n%s", code)
	}
	got := playwrightSteps(code)
	want := []api.CodeStep{
		{Action: `Enable the "Disable Coupons" setting`},
		{Action: "Log in as a wholesale customer"},
		{Action: "Open the ${page} page"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps:\n got %+v\nwant %+v", got, want)
	}
	if got := playwrightSteps("test('no steps', async () => { await page.click() })"); len(got) != 0 {
		t.Errorf("a test with no test.step has no steps: %+v", got)
	}
	// The title is on the line after "test(".
	if got := testTitle(stepSpec, 2); got != "Wholesale customer does not see the coupon section" {
		t.Errorf("title: %q", got)
	}
	if line, ok := findTest(stepSpec, []string{"@WWP-99"}, "Wholesale customer does not see the coupon section", 0); !ok || line != 2 {
		t.Errorf("by a title on the next line: %d %v", line, ok)
	}
}

func TestHasTag(t *testing.T) {
	// In any letter case.
	for text, want := range map[string]bool{
		"@WWP-TC1":            true,
		"@wwp-tc1":            true,
		"{ tag: '@Wwp-Tc1' }": true,
		"@WWP-TC12":           false,
		"@WWP-TC1-2":          true,
		"`@WWP-TC1-${row}`":   true,
		"@WWP-TC1:2":          false, // an old form links nothing
		"`@WWP-TC1:${row}`":   false,
		"@WWP-TC1: pays":      true,
		"@WWP-TC1x":           false,
		"@WWP-1":              false,
		"я @wwp-tc1":          true,
		"qa@wwp-tc1.test":     false,
		"QA@WWP-TC1":          false,
		"x_@WWP-TC1":          false,
		"(@WWP-TC1)":          true,
		"qa@WWP-TC1 @WWP-TC1": true,
	} {
		if got := hasTag(text, "@WWP-TC1"); got != want {
			t.Errorf("hasTag(%q, @WWP-TC1) = %v", text, got)
		}
	}
}

func TestCaseKey(t *testing.T) {
	if got := caseKey("WWP", 12); got != "WWP-TC12" {
		t.Errorf("caseKey = %q", got)
	}
	if got := caseTag("WWP", 12); got != "@WWP-TC12" {
		t.Errorf("caseTag = %q", got)
	}
	want := []string{"@PAY-TC3", "@CHK-TC3"}
	if got := caseTags("PAY", []string{"CHK"}, 3); !reflect.DeepEqual(got, want) {
		t.Errorf("caseTags = %v, want %v", got, want)
	}
}

func TestKeyCandidates(t *testing.T) {
	// A name with no letter A to Z gives no suggestion, and the screen asks for a key.
	for _, name := range []string{"", "日本", "'", "2024", "!!!"} {
		if got := keyCandidates(name); got != nil {
			t.Errorf("keyCandidates(%q) = %v, want none", name, got)
		}
	}
	for name, want := range map[string][]string{
		"woocommerce wholesale price":  {"WWP", "WWP2"},
		"WooCommerce Wholesale Prices": {"WWP", "WWP2"},
		"Checkout Mobile":              {"CM", "CM2"},
		"Point-of-sale":                {"POS", "POS2"},
		"iOS App 2":                    {"IA2", "IA22"},
		"2024 Mobile App":              {"MA", "MA2"},
		"A B C D E F G H":              {"ABCDEF", "ABCDE2"},
		"Checkout":                     {"CHK", "CHK2"},
		"Ai":                           {"AI", "AI2"},
		"X":                            {"XX", "XX2"},
		"Café Web":                     {"CW", "CW2"},
		"Bob's Shop":                   {"BS", "BS2"},
		"Bob’s Shop":                   {"BS", "BS2"},
		"Résumé Builder":               {"RB", "RB2"},
		"École Web":                    {"EW", "EW2"},
		"日本 Shop Web":                  {"SW", "SW2"},
		"Résumé":                       {"RSM", "RSM2"},
	} {
		got := keyCandidates(name)
		if len(got) != 9 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("keyCandidates(%q) = %v, want %v first", name, got, want)
		}
		for _, k := range got {
			if !keyRe.MatchString(k) {
				t.Errorf("keyCandidates(%q) gives the key %q, which is not a valid key", name, k)
			}
		}
	}
	for _, name := range []string{"", "  ", "2024", "—"} {
		if got := keyCandidates(name); got != nil {
			t.Errorf("keyCandidates(%q) = %v, want none", name, got)
		}
	}
}

// A feature file as the example repository writes it.
const featureFile = `@feature:export @area:wp-admin
Feature: Export wholesale customers

  As a store owner
  I want to download my wholesale customers

  Background:
    Given the "admin" user logs in

  @user:admin @WWP-3
  Scenario: Exporting every wholesale customer
    When the user navigates to the "Import & Export" page
    And the user opens the "Export customers" tab
    And the user exports "All wholesale customers"
    Then the export download should ask for every wholesale role
    And the export download should return a CSV file
      | name | role |
      | Ann  | wc   |

  @WWP-4
  Scenario Outline: The order type shows
    Given a "<orderType>" order is created
    When the user opens the orders page
    Then the order type should show "<orderStatus>"
    But no error shows
    When the user opens the order
    Then the type shows again
    """
    a doc string with Then inside
    """

    @examples-tag
    Examples:
      | orderType | orderStatus |
      | wholesale | Wholesale   |

  Scenario: No tag of its own
    Then the page shows
    And it has a title
`

func TestParseGherkin(t *testing.T) {
	sc := parseGherkin(featureFile)
	if len(sc) != 3 {
		t.Fatalf("3 scenarios, got %d: %+v", len(sc), sc)
	}
	first := sc[0]
	if first.Line != 11 || first.Title != "Exporting every wholesale customer" {
		t.Errorf("first scenario: line %d title %q", first.Line, first.Title)
	}
	// The tags of the feature are tags of each scenario.
	if !slices.Contains(first.Tags, "@WWP-3") || !slices.Contains(first.Tags, "@feature:export") || slices.Contains(first.Tags, "@WWP-4") {
		t.Errorf("tags: %v", first.Tags)
	}
	if !slices.Contains(sc[2].Tags, "@area:wp-admin") || slices.Contains(sc[2].Tags, "@WWP-4") {
		t.Errorf("the tags of the third scenario: %v", sc[2].Tags)
	}
	// The code has the Background, the tag line and the scenario, with no indent.
	if !strings.HasPrefix(first.Code, "Background:\n  Given the \"admin\" user logs in\n\n@user:admin @WWP-3\nScenario: Exporting") ||
		strings.Contains(first.Code, "Scenario Outline") {
		t.Errorf("code of the first scenario:\n%s", first.Code)
	}
	// The lines of the Background are not steps: the compare puts them next
	// to the preconditions of the case.
	if want := []string{`Given the "admin" user logs in`}; !reflect.DeepEqual(first.Background, want) || !reflect.DeepEqual(sc[1].Background, want) {
		t.Errorf("the Background: %q and %q", first.Background, sc[1].Background)
	}
	// Then and the And lines after it are the expected result of the step
	// before. The table is not a step.
	want := []api.CodeStep{
		{Action: `the user navigates to the "Import & Export" page`},
		{Action: `the user opens the "Export customers" tab`},
		{Action: `the user exports "All wholesale customers"`, Expected: "the export download should ask for every wholesale role\nthe export download should return a CSV file"},
	}
	if !reflect.DeepEqual(noLines(first.Steps), want) {
		t.Errorf("steps of the first scenario:\n got %+v\nwant %+v", first.Steps, want)
	}
	// Each step keeps its lines as the code has them, with their words.
	if got := first.Steps[2].Lines; !reflect.DeepEqual(got, []string{`And the user exports "All wholesale customers"`,
		"Then the export download should ask for every wholesale role", "And the export download should return a CSV file"}) {
		t.Errorf("the lines of step 3: %q", got)
	}
	// A When after a Then starts a new step. The doc string and the Examples
	// are not steps.
	want = []api.CodeStep{
		{Action: `a "<orderType>" order is created`},
		{Action: "the user opens the orders page", Expected: `the order type should show "<orderStatus>"` + "\nno error shows"},
		{Action: "the user opens the order", Expected: "the type shows again"},
	}
	if !reflect.DeepEqual(noLines(sc[1].Steps), want) {
		t.Errorf("steps of the outline:\n got %+v\nwant %+v", sc[1].Steps, want)
	}
	if !strings.Contains(sc[1].Code, "Examples:") || !strings.Contains(sc[1].Code, "| wholesale |") {
		t.Errorf("the code of an outline keeps its examples:\n%s", sc[1].Code)
	}
	// The tag of an Examples block is not a tag of the next scenario.
	if slices.Contains(sc[2].Tags, "@examples-tag") {
		t.Errorf("the tag of the examples went to the next scenario: %v", sc[2].Tags)
	}
	// A Then with no step before it is a step with an empty action.
	if got := noLines(gherkinSteps([]string{"Then the page shows", "And it has a title", "When I click", "Then it goes"})); !reflect.DeepEqual(got, []api.CodeStep{
		{Expected: "the page shows\nit has a title"}, {Action: "I click", Expected: "it goes"},
	}) {
		t.Errorf("a Then at the start: %+v", got)
	}
}

func TestNormCodeStep(t *testing.T) {
	for a, b := range map[string]string{
		"Log in as a wholesale customer.": "log in as a wholesale customer",
		`Open the "Cart"  page`:           "open the 'cart' page",
		"Open the “Cart” page":            "open the 'cart' page",
		"Type <email> in the field":       "type {email} in the field",
		"Type ${ email } in the field":    "type {email} in the field",
		"Type {email} in the field":       "type {email} in the field",
		"  Click   Save!  ":               "click save",
		"Find [[Simple product]].":        "find simple product",
		// The category of a mention reads as a word before the name.
		"Find the [[Product: Blue mug]].": "find the product blue mug",
	} {
		if got := normCodeStep(a); got != b {
			t.Errorf("normCodeStep(%q) = %q, want %q", a, got, b)
		}
	}
}

func TestCompareSteps(t *testing.T) {
	testgem := []api.CodeStep{{Action: "Log in as a wholesale customer", Expected: "The shop shows"}, {Action: "Open the cart", Expected: "2 items"}}
	// Playwright: the names follow the actions. The expected result is not compared.
	if !sameWords("playwright", nil, testgem, nil, []api.CodeStep{{Action: "log in as a Wholesale customer."}, {Action: "OPEN the cart"}}) {
		t.Error("playwright same")
	}
	if sameWords("playwright", nil, testgem, nil, []api.CodeStep{{Action: "Log in as a wholesale customer"}}) {
		t.Error("one step less")
	}
	rows := alignSteps("playwright", testgem, []api.CodeStep{{Action: "Log in as an admin"}, {Action: "Open the cart"}, {Action: "Pay"}})
	if allSame(rows) || len(rows) != 3 || rows[0].Same || !rows[1].Same || rows[2].Same || rows[2].Case != nil || rows[2].Code == nil || rows[2].Place != 3 {
		t.Errorf("rows: %+v", rows)
	}
	// Gherkin compares the expected result too, line by line.
	code := []api.CodeStep{{Action: "log in as a wholesale customer", Expected: "the shop shows"}, {Action: "open the cart", Expected: "2 items"}}
	if !sameWords("gherkin", nil, testgem, nil, code) {
		t.Error("gherkin same")
	}
	code[1].Expected = "3 items"
	if sameWords("gherkin", nil, testgem, nil, code) {
		t.Error("gherkin with another result")
	}
	// A test with no steps has no words to compare: the AI reads its code.
	if sameWords("playwright", nil, testgem, nil, nil) {
		t.Error("no steps in the code must not count as the same words")
	}
	// The compare counts a shared step as one step with its title. The text
	// of an embedding still writes its lines out.
	four := 4
	steps := []api.Step{
		{Kind: api.StepInline, Action: "Open the shop"},
		{Kind: api.StepShared, SharedNumber: &four, Shared: &api.SharedStepRef{Title: "Log in",
			Steps: []api.SharedLine{{Action: "Open the sign-in page"}, {Action: "Type the password", Expected: "The account page shows."}}}},
	}
	got := compareSteps(steps)
	if len(got) != 2 || got[1].Action != "Log in" || got[1].SharedNumber != 4 || got[1].Expected != "" || got[0].SharedNumber != 0 {
		t.Errorf("compareSteps: %+v", got)
	}
	if got := flatSteps(steps); len(got) != 3 || got[1].Action != "Open the sign-in page" || got[2].Action != "Type the password" {
		t.Errorf("flatSteps: %+v", got)
	}
	// Gherkin: the Then lines after the step of a shared step do not count.
	gcode := []api.CodeStep{{Action: "Open the shop"}, {Action: "log in", Expected: "the account page shows"}}
	if !sameWords("gherkin", nil, compareSteps(steps), nil, gcode) {
		t.Error("gherkin with a shared step")
	}
	if sameWords("playwright", nil, compareSteps(steps), nil, []api.CodeStep{{Action: "Open the shop"}, {Action: "Open the sign-in page"}, {Action: "Type the password"}}) {
		t.Error("the lines of a shared step are not its step")
	}
	// A shared step with no title (its content is not attached) is no
	// shared step for the Then lines: a Then with no step before it still
	// compares its expected result.
	noTitle := []api.CodeStep{{SharedNumber: 4}}
	if sameWords("gherkin", nil, noTitle, nil, []api.CodeStep{{Expected: "the cart is empty"}}) {
		t.Error("a shared step with no title must not hide the Then lines")
	}
}

// noLines gives the steps with no code lines, for a short compare in a test.
func noLines(steps []api.CodeStep) []api.CodeStep {
	out := make([]api.CodeStep, len(steps))
	for i, st := range steps {
		out[i] = api.CodeStep{Action: st.Action, Expected: st.Expected}
	}
	return out
}

// One step more in the middle of the code makes one row that differs, not a
// row for each step after it. A step with other words is one row.
func TestAlignSteps(t *testing.T) {
	steps := func(names ...string) []api.CodeStep {
		out := []api.CodeStep{}
		for _, n := range names {
			out = append(out, api.CodeStep{Action: n})
		}
		return out
	}
	rows := alignSteps("playwright", steps("Open", "Pay", "Check"), steps("Open", "Wait", "Pay", "Check"))
	if len(rows) != 4 || !rows[0].Same || rows[1].Same || rows[1].Case != nil || rows[1].Code.Action != "Wait" || !rows[2].Same || !rows[3].Same {
		t.Errorf("one step more: %+v", rows)
	}
	rows = alignSteps("playwright", steps("Open", "Pay now", "Check"), steps("Open", "Pay", "Check"))
	if len(rows) != 3 || rows[1].Same || rows[1].Case.Action != "Pay now" || rows[1].Code.Action != "Pay" || rows[1].Place != 2 {
		t.Errorf("other words: %+v", rows)
	}
	// The same lists in another order are not the same.
	if allSame(alignSteps("playwright", steps("A", "B"), steps("B", "A"))) {
		t.Error("another order must differ")
	}
	if rows := alignSteps("playwright", nil, nil); len(rows) != 0 {
		t.Errorf("no steps: %+v", rows)
	}
}

// The lines of the Background match the preconditions of the case in any
// order, with the ones of the folders.
func TestComparePre(t *testing.T) {
	pre := []casePre{{Text: "The customer has a saved card."}, {Text: "The shop is open", Folder: "Checkout"}}
	rows := comparePre(pre, []string{"Given the shop is open", "And the customer has a saved card"})
	if !allSame(rows) || len(rows) != 2 || rows[0].Folder != "Checkout" || rows[1].Folder != "" {
		t.Errorf("the same in another order: %+v", rows)
	}
	rows = comparePre(pre, []string{"Given the shop is open", "And the customer is signed in"})
	if allSame(rows) || len(rows) != 3 || !rows[0].Same || rows[1].Case != nil || rows[1].Code.Action != "the customer is signed in" ||
		rows[2].Code != nil || rows[2].Case.Action != "The customer has a saved card." || rows[2].Place != 3 {
		t.Errorf("a line with no precondition, and a precondition with no line: %+v", rows)
	}
	// An own precondition with the words of a folder one: the line matches the
	// folder one, as in preFromBackground, so the own one is the difference and
	// "Update the case from the code" takes it out.
	twice := []casePre{{Text: "The shop is open."}, {Text: "The shop is open.", Folder: "Checkout"}}
	rows = comparePre(twice, []string{"Given the shop is open"})
	if len(rows) != 2 || rows[0].Folder != "Checkout" || !rows[0].Same || rows[1].Folder != "" || rows[1].Same || !ownPreDiffers(rows) {
		t.Errorf("a line that an own and a folder precondition both have: %+v", rows)
	}
	if got := preFromBackground([]api.Precondition{{Text: "The shop is open."}}, twice, []string{"Given the shop is open"}); len(got) != 0 {
		t.Errorf("the update must take out the own precondition that repeats the folder one: %+v", got)
	}
	// One precondition matches one line only.
	if allSame(comparePre(pre[:1], []string{"Given the customer has a saved card", "And the customer has a saved card"})) {
		t.Error("a line two times needs two preconditions")
	}
	// Gherkin: the preconditions count. Playwright has no Background, so they do not.
	code := []api.CodeStep{{Action: "pay"}}
	if sameWords("gherkin", pre, code, nil, code) {
		t.Error("preconditions and no Background")
	}
	if !sameWords("gherkin", pre, code, []string{"Given the shop is open", "* the customer has a saved card"}, code) {
		t.Error("preconditions that the Background has")
	}
	if !sameWords("playwright", pre, code, nil, code) {
		t.Error("playwright with preconditions")
	}
}

// "Update the case from the code" takes the own preconditions from the
// Background: with no line of a folder precondition, with the setup steps of a
// precondition that the case has, and with new lines as sentences.
func TestPreFromBackground(t *testing.T) {
	own := []api.Precondition{
		{Text: "The customer has a saved card.", Steps: []api.Step{{Kind: api.StepInline, Action: "Add a card."}}},
		{Text: "The cart is empty."},
	}
	pres := []casePre{{Text: own[0].Text}, {Text: own[1].Text}, {Text: "The shop is open.", Folder: "Checkout"}}
	got := preFromBackground(own, pres, []string{"Given the shop is open", "And ünder test mode", "And the customer has a saved card"})
	if len(got) != 2 || got[0].Text != "Ünder test mode." || len(got[0].Steps) != 0 || got[1].Text != own[0].Text || len(got[1].Steps) != 1 {
		t.Errorf("preconditions from the Background: %+v", got)
	}
}

// The Background of a Rule counts for the scenarios of that Rule only, after
// the Background of the feature. A Rule with no tags too.
func TestParseGherkinRules(t *testing.T) {
	sc := parseGherkin(`Feature: Cart
  Background:
    Given the shop is open

  Rule: A
    Background:
      Given I am logged in

    Scenario: s1
      When I open the cart

  Rule: B
    Scenario: s2
      Given the cart is empty
`)
	if len(sc) != 2 {
		t.Fatalf("2 scenarios, got %d", len(sc))
	}
	if want := []string{"Given the shop is open", "Given I am logged in"}; !reflect.DeepEqual(sc[0].Background, want) {
		t.Errorf("the Background of s1: %q", sc[0].Background)
	}
	if want := []api.CodeStep{{Action: "I open the cart"}}; !reflect.DeepEqual(noLines(sc[0].Steps), want) {
		t.Errorf("s1: %+v", sc[0].Steps)
	}
	if want := []string{"Given the shop is open"}; !reflect.DeepEqual(sc[1].Background, want) {
		t.Errorf("s2 must not get the Background of Rule A: %q", sc[1].Background)
	}
	if want := []api.CodeStep{{Action: "the cart is empty"}}; !reflect.DeepEqual(noLines(sc[1].Steps), want) {
		t.Errorf("s2: %+v", sc[1].Steps)
	}
}

// A regex literal with a quote or a ")" inside does not hide the steps after it.
func TestPlaywrightStepsWithRegex(t *testing.T) {
	code := `test('sign in', async ({ page }) => {
  await test.step('Sign in', async () => {
    await expect(page.getByText(/You're signed in (now)/i)).toBeVisible()
    const half = total / 2 / count
    if (/[/"]x/.test(name)) return
  })
  await test.step('Open the cart', async () => {
    const ok = a.match(/it's ok/) && b / c > 1
  })
  await test.step("Pay", async () => {})
})`
	got := playwrightSteps(code)
	want := []api.CodeStep{{Action: "Sign in"}, {Action: "Open the cart"}, {Action: "Pay"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps: %+v", got)
	}
	if got := testCode(code+"\ntest('next', () => {})", 1); strings.Contains(got, "'next'") {
		t.Errorf("the test must end before the next test:\n%s", got)
	}
	for text, want := range map[string]bool{"x = /a/": true, "f(/a/)": true, "a / b": false, "x) / 2": false, "return /a/": true, "n.total / 2": false} {
		// The first "/" of each text: the start of a regex, or a division.
		if got := regexAt(text, strings.Index(text, "/")); got != want {
			t.Errorf("regexAt(%q) = %v", text, got)
		}
	}
}

// A tag on a test.describe line links the first test inside the group, not
// the whole group.
func TestTagOnAGroup(t *testing.T) {
	file := `import { test } from '@playwright/test'

test.describe('Checkout @CHK-TC1', () => {
  test.beforeEach(async () => {})
  test('a', async () => {
    await test.step('Step A', async () => {})
  })
  test('b', async () => {
    await test.step('Step B', async () => {})
  })
})
`
	line, ok := findTest(file, []string{"@CHK-TC1"}, "", 0)
	if !ok || line != 5 {
		t.Fatalf("the first test of the group is at line 5, got %d %v", line, ok)
	}
	if got := playwrightSteps(testCode(file, line)); !reflect.DeepEqual(got, []api.CodeStep{{Action: "Step A"}}) {
		t.Errorf("steps of the linked test: %+v", got)
	}
	hits := findHits("playwright", "x.spec.ts", file, []string{"CHK"})
	if len(hits[1]) != 1 || hits[1][0].Line != 5 || hits[1][0].Title != "a" {
		t.Errorf("the hit of the tag on the group: %+v", hits[1])
	}
	// In any letter case, for the key and an old key. An email address is no tag; tags with one space between are
	// all tags; @CHK-TC12 is not @CHK-TC1; a letter right after the number makes another word.
	tagged := "test('a @chk-tc4', async () => {})\ntest('b', { tag: '@OLD-TC5-2' }, async () => {})\ntest('c @CHK-6', async () => {})\ntest('d @CHK-TC70x', async () => {})\n" +
		"test('e', async ({ page }) => {\n  await page.fill('#email', 'qa@chk-tc9.test')\n})\ntest('f @CHK-TC7 @CHK-TC8 @CHK-TC12', async () => {})\n" +
		"test('g', { tag: ['@CHK-TC13', '@CHK-TC13-2'] }, async () => {})\ntest('h', { tag: `@CHK-TC14-${row}` }, async () => {})\ntest('i @CHK-TC15:2', async () => {})\n"
	hits = findHits("playwright", "y.spec.ts", tagged, []string{"CHK", "OLD"})
	if len(hits[4]) != 1 || hits[4][0].Line != 1 || !hits[4][0].Valid || hits[4][0].Row || len(hits[7]) != 1 || len(hits[8]) != 1 || len(hits[12]) != 1 {
		t.Errorf("hits of the tags of a case: %+v", hits)
	}
	if h := hits[5]; len(h) != 1 || !h[0].Row || !reflect.DeepEqual(h[0].Rows, []int{2}) {
		t.Errorf("a row tag with an old key: %+v", h)
	}
	if len(hits[70]) != 0 || len(hits[9]) != 0 {
		t.Errorf("no tag in @CHK-TC70x or in an email address: %+v %+v", hits[70], hits[9])
	}
	// A row tag wins over the tag of the case in the same test; a computed row is a row tag.
	if h := hits[13]; len(h) != 1 || !h[0].Row || !reflect.DeepEqual(h[0].Rows, []int{2}) {
		t.Errorf("a row tag and the tag of the case in one test: %+v", h)
	}
	if h := hits[14]; len(h) != 1 || !h[0].Valid || !h[0].Row || len(h[0].Rows) != 0 {
		t.Errorf("a computed row: %+v", h)
	}
	// An old form links nothing, and gives a warning.
	for _, n := range []int{6, 15} {
		if h := hits[n]; len(h) != 1 || h[0].Valid || len(h[0].Old) != 1 {
			t.Errorf("the old form of case %d: %+v", n, h)
		}
	}
	// The old form named the row at place 2: the warning gives the ID of the row at that place now.
	if got := tagWarnings("CHK", 15, hits[15], []int{4, 1}); !reflect.DeepEqual(got, []string{"Old tag form @CHK-TC15:2. Write @CHK-TC15-1, the ID of the row at place 2 now. (y.spec.ts:11)"}) {
		t.Errorf("the warning of an old form: %q", got)
	}
	if got := tagWarnings("CHK", 15, hits[15], nil); !reflect.DeepEqual(got, []string{"Old tag form @CHK-TC15:2. CHK-TC15 has no data row at place 2. (y.spec.ts:11)"}) {
		t.Errorf("the warning of an old form, for a case with no rows: %q", got)
	}
	if got := tagWarnings("CHK", 13, hits[13], []int{1, 3}); !reflect.DeepEqual(got, []string{"The tag @CHK-TC13-2 names a data row that CHK-TC13 does not have. (y.spec.ts:9)"}) {
		t.Errorf("the warning of a row that is not there: %q", got)
	}
	if got := tagWarnings("CHK", 13, hits[13], []int{2}); len(got) != 0 {
		t.Errorf("a row that is there gives no warning: %q", got)
	}
	// A plain test stays where it is.
	if got := firstTestIn(file, 8); got != 8 {
		t.Errorf("a test is its own first test: %d", got)
	}
}

// A test in a loop that takes its tag from the rows of a table: testgem
// follows the name to the loop, and the loop to its table in the same file.
func TestTagsFromATable(t *testing.T) {
	hitsOf := func(file string) map[int][]codeHit {
		t.Helper()
		return findHits("playwright", "x.spec.js", file, []string{"CHK"})
	}
	one := func(hits map[int][]codeHit, n int) codeHit {
		t.Helper()
		if len(hits[n]) != 1 {
			t.Fatalf("CHK-TC%d: %d tests, want 1: %+v", n, len(hits[n]), hits)
		}
		return hits[n][0]
	}

	// A const table and a for … of loop with { … } (WWP): one test with the rows of each row of the table, known now.
	// A short test right above the table does not take its tags.
	roles := `test('before', async () => {})
const roles = [
  { user: 'admin', caseTag: '@CHK-TC1-1' },
  { user: 'shop', caseTag: '@CHK-TC1-5' },
]

for (const { user, caseTag } of roles) {
  test(` + "`${user} sees the price`" + `, {
    tag: ['@smoke', caseTag],
  }, async () => {})
}
`
	hits := hitsOf(roles)
	if h := one(hits, 1); h.Line != 8 || !h.Valid || !h.Row || h.AnyRow || !reflect.DeepEqual(h.Rows, []int{1, 5}) || h.Title != "${user} sees the price" {
		t.Errorf("the test of the table: %+v", h)
	}
	if got := tagWarnings("CHK", 1, hits[1], []int{1, 2, 3}); !reflect.DeepEqual(got, []string{"The tag @CHK-TC1-5 names a data row that CHK-TC1 does not have. (x.spec.js:8)"}) {
		t.Errorf("a row of the table that the case does not have: %q", got)
	}

	// A table in the loop ([…].forEach), a spread of an array field, and a row with no tag (WWP-TC176).
	inline := `[
  { label: 'Wholesale', caseTags: ['@CHK-TC2', '@CHK-TC3'] },
  { label: 'Regular', caseTags: [] },
].forEach(({ label, caseTags }) => {
  test(
    ` + "`${label} sees the coupon`" + `,
    { tag: ['@user', ...caseTags] },
    async () => {},
  )
})
`
	hits = hitsOf(inline)
	if h := one(hits, 2); h.Line != 5 || h.Row {
		t.Errorf("an array field with a spread: %+v", h)
	}
	if h := one(hits, 3); h.Line != 5 {
		t.Errorf("the second tag of the array: %+v", h)
	}

	// Rows over many lines, with functions and arrays in them; a field that names a case for each row; the whole row
	// as a name (row.caseTag); and a renamed field.
	long := `const products = [
  {
    type: 'simple',
    caseTag: '@CHK-TC4',
    create: (make) => make({ name: 'a', tags: ['@CHK-TC90'] }),
  },
  {
    type: 'variable',
    caseTag: '@CHK-TC5',
    variations: [{ caseTag: '@CHK-TC91' }],
  },
]
for (const p of products) {
  test(` + "`a ${p.type} product`" + `, { tag: [p.caseTag] }, async () => {})
}
products.forEach(({ caseTag: tag }) => {
  test('again', { tag }, async () => {})
})
products.map(function ({ type, caseTag }) {
  test('once more', { tag: caseTag }, async () => {})
})
`
	hits = hitsOf(long)
	lines := func(hs []codeHit) []int {
		out := []int{}
		for _, h := range hs {
			out = append(out, h.Line)
		}
		return out
	}
	if !reflect.DeepEqual(lines(hits[4]), []int{14, 17, 20}) || !reflect.DeepEqual(lines(hits[5]), []int{14, 17, 20}) {
		t.Errorf("the field of each row, with row.field and a function: %+v", hits)
	}
	if len(hits[90]) != 0 || len(hits[91]) != 0 {
		t.Errorf("a tag inside another value of a row is not the field: %+v %+v", hits[90], hits[91])
	}

	// A const with a tag, and two tables with the same field: each loop takes the rows of its own table.
	two := `const TAG = '@CHK-TC6'
test('const', { tag: TAG }, async () => {})
const first = [{ caseTag: '@CHK-TC7' }]
const second = [{ caseTag: '@CHK-TC8' }]
for (const { caseTag } of second) {
  test('second', { tag: caseTag }, async () => {})
}
for (const { caseTag } of first) {
  test('first', { tag: caseTag }, async () => {})
}
`
	hits = hitsOf(two)
	if h := one(hits, 6); h.Line != 2 {
		t.Errorf("a const: %+v", h)
	}
	if h7, h8 := one(hits, 7), one(hits, 8); h7.Line != 9 || h8.Line != 6 {
		t.Errorf("each loop takes its own table: %+v %+v", h7, h8)
	}

	// A table in the body of a group, right below its start: the first test of the group does not take it.
	group := `test.describe('cards', () => {
  const cards = [{ caseTag: '@CHK-TC9' }]
  test('no table', async () => {})
})
`
	if hits := hitsOf(group); len(hits[9]) != 0 {
		t.Errorf("a table in a group: %+v", hits[9])
	}

	// Names that testgem does not follow link nothing: an import, a call, a table that the file declares twice, a
	// table that a call makes, and a name that no loop declares.
	unknown := `import { importedTag } from './tags'
const twice = [{ caseTag: '@CHK-TC10' }]
test('import', { tag: importedTag }, async () => {})
for (const { caseTag } of tagsFor('x')) {
  test('call', { tag: caseTag }, async () => {})
}
for (const { caseTag } of twice) {
  test('twice', { tag: caseTag }, async () => {})
}
for (const { caseTag } of twice.filter(Boolean)) {
  test('filter', { tag: caseTag }, async () => {})
}
test('other', { tag: [caseTagOutside] }, async () => {})
function again() { const twice = [{ caseTag: '@CHK-TC11' }] }
`
	if hits := hitsOf(unknown); len(hits) != 0 {
		t.Errorf("names that testgem does not follow: %+v", hits)
	}

	// The name of a const that something closer to the test declares again (a parameter of a function, of a catch,
	// of a function of one expression) is that other value: only the tests outside of them take the const.
	params := `const caseTag = '@CHK-TC20'
const tag = '@CHK-TC21'
function suite(caseTag) {
  test('param', { tag: caseTag }, async () => {})
}
const each = (tag) => {
  test('arrow param', { tag }, async () => {})
}
const one = tag =>
  test('expression arrow', { tag }, async () => {})
try {} catch (caseTag) {
  test('catch', { tag: caseTag }, async () => {})
}
test('the const', { tag: caseTag }, async () => {})
test('the other const', { tag }, async () => {})
`
	hits = hitsOf(params)
	if !reflect.DeepEqual(lines(hits[20]), []int{14}) || !reflect.DeepEqual(lines(hits[21]), []int{15}) {
		t.Errorf("a const that a parameter hides: %+v", hits)
	}

	// A loop with a pattern that testgem does not read hides the const too. A const in a block that is not around
	// the test is not its value. A const in the group around the test is.
	scopes := `const loopTag = '@CHK-TC22'
for (const [user, loopTag] of pairs) {
  test('array pattern', { tag: loopTag }, async () => {})
}
function setup() {
  const otherTag = '@CHK-TC23'
}
test('out of scope', { tag: otherTag }, async () => {})
test.describe('group', () => {
  const groupTag = '@CHK-TC24'
  test('in scope', { tag: groupTag }, async () => {})
})
`
	hits = hitsOf(scopes)
	if len(hits[22]) != 0 || len(hits[23]) != 0 || !reflect.DeepEqual(lines(hits[24]), []int{11}) {
		t.Errorf("the scope of a const: %+v", hits)
	}

	// A table that the code can change links nothing: a let, an export, a push, a set of a row, and a const list
	// of tags with a push.
	changed := `let lets = [{ caseTag: '@CHK-TC30-1' }]
for (const { caseTag } of lets) {
  test('let', { tag: caseTag }, async () => {})
}
const pushed = [{ caseTag: '@CHK-TC31-1' }]
pushed.push({ caseTag: '@CHK-TC31-3' })
for (const { caseTag } of pushed) {
  test('push', { tag: caseTag }, async () => {})
}
export const shared = [{ caseTag: '@CHK-TC32-1' }]
for (const { caseTag } of shared) {
  test('export', { tag: caseTag }, async () => {})
}
const set = [{ caseTag: '@CHK-TC33-1' }]
set[0] = { caseTag: '@CHK-TC33-2' }
for (const { caseTag } of set) {
  test('set', { tag: caseTag }, async () => {})
}
const TAGS = ['@CHK-TC34']
TAGS.push('@CHK-TC35')
test('const list', { tag: TAGS }, async () => {})
`
	if hits := hitsOf(changed); len(hits) != 0 {
		t.Errorf("a table that the code changes: %+v", hits)
	}

	// A table with a row whose tag testgem cannot read links nothing (the rows that it reads would look complete): a
	// const, a spread, a row that is a name, a template with ${…}, and a list with a name in it.
	unread := `const ADMIN_TAG = '@CHK-TC40-2'
const base = { user: 'b' }
const named = [{ caseTag: '@CHK-TC40-1' }, { caseTag: ADMIN_TAG }]
for (const { caseTag } of named) {
  test('a const in a row', { tag: caseTag }, async () => {})
}
const spread = [{ caseTag: '@CHK-TC41-1' }, { ...base }]
for (const { caseTag } of spread) {
  test('a spread row', { tag: caseTag }, async () => {})
}
const byName = [{ caseTag: '@CHK-TC42-1' }, base]
for (const { caseTag } of byName) {
  test('a row that is a name', { tag: caseTag }, async () => {})
}
const tpl = [{ caseTag: '@CHK-TC43-1' }, { caseTag: ` + "`@CHK-TC43-${n}`" + ` }]
for (const { caseTag } of tpl) {
  test('a template', { tag: caseTag }, async () => {})
}
const lists = [{ caseTags: ['@CHK-TC44-1', ADMIN_TAG] }]
for (const { caseTags } of lists) {
  test('a list with a name', { tag: [...caseTags] }, async () => {})
}
`
	if hits := hitsOf(unread); len(hits) != 0 {
		t.Errorf("a table with a row that testgem cannot read: %+v", hits)
	}

	// Each row of a table makes its own test, so a row with the tag of the whole case covers all rows. A row tag in
	// the test itself wins in each test of the loop, as in a report.
	mixed := `const both = [{ user: 'admin', caseTag: '@CHK-TC50' }, { user: 'shop', caseTag: '@CHK-TC50-2' }]
for (const { caseTag } of both) {
  test('mixed', { tag: caseTag }, async () => {})
}
const rowsOnly = [{ caseTag: '@CHK-TC51-1' }, { caseTag: '@CHK-TC51-2' }]
for (const { caseTag } of rowsOnly) {
  test('a row tag of its own', { tag: ['@CHK-TC51-3', caseTag] }, async () => {})
}
const wholeFirst = [{ caseTag: '@CHK-TC52' }, { caseTag: '@CHK-TC52-2' }]
for (const { caseTag } of wholeFirst) {
  test('a row tag of its own and a whole row', { tag: ['@CHK-TC52-3', caseTag] }, async () => {})
}
`
	hits = hitsOf(mixed)
	if h := one(hits, 50); h.Row || len(h.Rows) != 0 {
		t.Errorf("a row of the table with the tag of the whole case: %+v", h)
	}
	if h := one(hits, 51); !h.Row || !reflect.DeepEqual(h.Rows, []int{3, 1, 2}) {
		t.Errorf("a row tag of the test and the rows of the table: %+v", h)
	}
	if h := one(hits, 52); !h.Row || !reflect.DeepEqual(h.Rows, []int{3, 2}) {
		t.Errorf("a row tag of the test wins over a whole row of the table: %+v", h)
	}
}

func TestWithTexts(t *testing.T) {
	setup := []api.Step{{Kind: api.StepInline, Action: "Add the card."}}
	old := []api.Precondition{{Text: "A card is saved.", Steps: setup}, {Text: "The cart is empty.", Steps: []api.Step{}}}
	got := withTexts(old, []string{"One item is in the cart.", "a card  is SAVED."})
	if len(got) != 2 || got[0].Text != "One item is in the cart." || len(got[0].Steps) != 0 || got[0].Steps == nil {
		t.Fatalf("a new text has no setup steps (and an empty list, not null): %+v", got)
	}
	// The same text (case and spaces do not count) keeps its setup steps, at its new place.
	if got[1].Text != "a card  is SAVED." || len(got[1].Steps) != 1 || got[1].Steps[0].Action != "Add the card." {
		t.Errorf("a known text must keep its setup steps: %+v", got[1])
	}
	// Two equal new texts: only the first gets the setup steps.
	got = withTexts(old, []string{"A card is saved.", "A card is saved."})
	if len(got[0].Steps) != 1 || len(got[1].Steps) != 0 {
		t.Errorf("the setup steps must go to one precondition only: %+v", got)
	}
	if got := withTexts(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("no texts give an empty list: %#v", got)
	}
}

func TestPrecondsForModel(t *testing.T) {
	if got := precondsForModel(nil, nil); got != "(none)\n" {
		t.Errorf("no preconditions: %q", got)
	}
	n := 3
	own := []api.Precondition{{Text: "A card is saved.", Steps: []api.Step{
		{Kind: api.StepInline, Action: "Add the card.", Expected: "It shows."},
		{Kind: api.StepShared, SharedNumber: &n, Shared: &api.SharedStepRef{Title: "Sign in"}},
	}}}
	folder := []api.FolderPrecondition{{Precondition: api.Precondition{Text: "The shop is open.", Steps: []api.Step{}}, FolderName: "Checkout"}}
	want := "- A card is saved.\n    setup 1. Add the card. -> It shows.\n    setup 2. the shared step Sign in\n" +
		"- The shop is open. (from the folder Checkout, not a part of the case)\n"
	if got := precondsForModel(own, folder); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPrecondSummaryAndEqual(t *testing.T) {
	a := []api.Precondition{{Text: "A.", Steps: []api.Step{}}, {Text: "B.", Steps: []api.Step{}}}
	b := []api.Precondition{{Text: "A.", Steps: []api.Step{}}, {Text: "C.", Steps: []api.Step{}}, {Text: "D.", Steps: []api.Step{}}}
	if got := precondSummary(a, b); got != "added 1, changed 1" {
		t.Errorf("summary: %q", got)
	}
	if got := precondSummary(b, a[:1]); got != "removed 2" {
		t.Errorf("summary of a removal: %q", got)
	}
	// One new line at the top is one added line, not a change of each line.
	top := append([]api.Precondition{{Text: "X.", Steps: []api.Step{}}}, a...)
	if got := precondSummary(a, top); got != "added 1" {
		t.Errorf("summary of a new first line: %q", got)
	}
	if got := precondSummary(top, a); got != "removed 1" {
		t.Errorf("summary of a removed first line: %q", got)
	}
	// A new order is a move, not a removed and an added line.
	if got := precondSummary(a, []api.Precondition{a[1], a[0]}); got != "moved 1" {
		t.Errorf("summary of a swap: %q", got)
	}
	abc := []api.Precondition{{Text: "A.", Steps: []api.Step{}}, {Text: "B.", Steps: []api.Step{}}, {Text: "C.", Steps: []api.Step{}}}
	if got := precondSummary(abc, []api.Precondition{abc[2], abc[1], abc[0]}); got != "moved 2" {
		t.Errorf("summary of a reversed list: %q", got)
	}
	abcd := append(abc, api.Precondition{Text: "D.", Steps: []api.Step{}})
	if got := precondSummary(abcd, []api.Precondition{abcd[1], abcd[0], abcd[2], {Text: "X.", Steps: []api.Step{}}}); got != "changed 1, moved 1" {
		t.Errorf("summary of a move and a changed line: %q", got)
	}
	words := func(old, cur []string) []lineDiff {
		return diffLines(len(old), len(cur), func(i, j int) bool { return old[i] == cur[j] })
	}
	if got := words([]string{"A", "B", "C"}, []string{"A", "X", "C", "D"}); len(got) != 2 || got[0] != (lineDiff{1, 1}) || got[1] != (lineDiff{-1, 3}) {
		t.Errorf("a changed line and a new last line: %+v", got)
	}
	if got := words([]string{"A", "B"}, []string{"A", "B"}); len(got) != 0 {
		t.Errorf("the same lines: %+v", got)
	}
	if !precondsEqual(a, a) || precondsEqual(a, b) {
		t.Error("precondsEqual compares the texts")
	}
	n1, n2 := 1, 2
	x := []api.Precondition{{Text: "A.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &n1}}}}
	y := []api.Precondition{{Text: "A.", Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &n2}}}}
	if precondsEqual(x, y) {
		t.Error("precondsEqual must compare the shared step of a setup step")
	}
}

// A precondition that is a shared step is one line for the model and for the
// history, keeps its mark through an edit of the texts, and its mark counts as a change.
func TestSharedStepPrecondHelpers(t *testing.T) {
	n := 4
	sh := api.Precondition{Text: "Sign in", SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &n, Shared: &api.SharedStepRef{Title: "Sign in"}}}}
	if got, want := precondsForModel([]api.Precondition{sh}, nil), "- Sign in (a shared step)\n"; got != want {
		t.Errorf("for the model: %q, want %q", got, want)
	}
	if got, want := precondText("CHK", sh), "Sign in (shared step CHK-S4)"; got != want {
		t.Errorf("for the history: %q, want %q", got, want)
	}
	if got := precondChangeTexts("CHK", []api.Precondition{sh}); len(got) != 1 || got[0] != "Sign in (shared step CHK-S4)" {
		t.Errorf("for the folder history: %q", got)
	}
	plain := sh
	plain.SharedStep = false
	if precondsEqual([]api.Precondition{sh}, []api.Precondition{plain}) {
		t.Error("precondsEqual must compare the shared step mark")
	}
	out := withTexts([]api.Precondition{sh}, []string{"sign in", "New."})
	if len(out) != 2 || !out[0].SharedStep || len(out[0].Steps) != 1 || out[1].SharedStep || len(out[1].Steps) != 0 {
		t.Errorf("withTexts must keep the mark of a kept line only: %+v", out)
	}
	// The same shared step two times: each line keeps its mark and its shared step.
	m := 5
	sh2 := api.Precondition{Text: "Sign in", SharedStep: true, Steps: []api.Step{{Kind: api.StepShared, SharedNumber: &m}}}
	out = withTexts([]api.Precondition{sh, sh2}, []string{"Sign in", "Sign in", "Sign in"})
	if len(out) != 3 || !out[0].SharedStep || *out[0].Steps[0].SharedNumber != 4 || !out[1].SharedStep || *out[1].Steps[0].SharedNumber != 5 ||
		out[2].SharedStep || len(out[2].Steps) != 0 {
		t.Errorf("each old line must go to one new line, in order: %+v", out)
	}
}

func TestUnscrubPreconds(t *testing.T) {
	old := []api.Precondition{{Text: "The PIN is 9731.", Steps: []api.Step{{Kind: api.StepInline, Action: "Type 9731.", Expected: "9731 works."}}}}
	in := []api.Precondition{
		{Text: "The PIN is [secret].", Steps: []api.Step{{Kind: api.StepInline, Action: "Type [secret].", Expected: "It works."}}},
		{Text: "New [secret].", Steps: []api.Step{}},
	}
	unscrubPreconds(in, old, []string{"9731"})
	if in[0].Text != "The PIN is 9731." || in[0].Steps[0].Action != "Type 9731." || in[0].Steps[0].Expected != "It works." {
		t.Errorf("an unchanged text must get the stored text back, a changed one stays: %+v", in[0])
	}
	if in[1].Text != "New [secret]." {
		t.Errorf("a new precondition has no stored text: %+v", in[1])
	}
}

// A rewrite of the steps that does not know the screenshots keeps the
// screenshot of a step with the same action, once.
func TestKeepImages(t *testing.T) {
	a, b := &api.StepImage{ID: "a"}, &api.StepImage{ID: "b"}
	old := []api.Step{
		{Kind: api.StepInline, Action: "Open the cart.", Image: a},
		{Kind: api.StepInline, Action: "Pay.", Image: b},
	}
	cur := []api.Step{
		{Kind: api.StepInline, Action: "Sign in."},
		{Kind: api.StepInline, Action: "open  the CART.", Expected: "Another result."},
		{Kind: api.StepInline, Action: "Open the cart."}, // the picture went to the step before
		{Kind: api.StepShared},
		{Kind: api.StepInline, Action: "Pay.", Image: a}, // a step with a picture keeps it
	}
	got := keepImages(old, cur)
	ids := []string{}
	for _, st := range got {
		id := ""
		if st.Image != nil {
			id = st.Image.ID
		}
		ids = append(ids, id)
	}
	if want := []string{"", "", "", "", "a"}; !slices.Equal(ids, want) {
		// "a" is in use at step 5, so step 2 does not get it a second time.
		t.Errorf("with the picture in use: %q, want %q", ids, want)
	}
	cur[4].Image = nil
	ids = ids[:0]
	for _, st := range keepImages(old, cur) {
		id := ""
		if st.Image != nil {
			id = st.Image.ID
		}
		ids = append(ids, id)
	}
	if want := []string{"", "a", "", "", "b"}; !slices.Equal(ids, want) {
		t.Errorf("keepImages: %q, want %q", ids, want)
	}
	if cur[1].Image != nil {
		t.Errorf("keepImages must not change its input")
	}

	pre := keepPrecondImages([]api.Precondition{{Text: "A card is saved.", Steps: old}},
		[]api.Precondition{{Text: "a card is  saved.", Steps: []api.Step{{Kind: api.StepInline, Action: "Pay."}}}, {Text: "Other.", Steps: []api.Step{{Kind: api.StepInline, Action: "Pay."}}}})
	if pre[0].Steps[0].Image != b || pre[1].Steps[0].Image != nil {
		t.Errorf("keepPrecondImages: %+v", pre)
	}
	lines := keepLineImages([]api.SharedLine{{Action: "Pay.", Image: b}}, []api.SharedLine{{Action: "Pay.", Expected: "Paid."}})
	if lines[0].Image != b || lines[0].Expected != "Paid." {
		t.Errorf("keepLineImages: %+v", lines)
	}
}

func TestPlainWords(t *testing.T) {
	for in, want := range map[string]string{
		"Sign in":                 "sign in",
		"the sign-in form":        "the sign in form",
		"Enter {password}, then.": "enter password then",
		"  --  ":                  "",
		"Résumé  Ünïcode":         "résumé ünïcode",
	} {
		if got := plainWords(in); got != want {
			t.Errorf("plainWords(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSharedNumberIn(t *testing.T) {
	keys := []string{"CHK", "SHOP"}
	for in, want := range map[string]int{
		"CHK-S4": 4, "chk-s4": 4, " S4 ": 4, "s12": 12, "4": 4, "SHOP-S7": 7,
		"OTHER-S4": 0, "CHK-TC4": 0, "S": 0, "0": 0, "-3": 0, "sign in": 0, "": 0,
		// "CHK-4" is the old form of a case ID, not a shared step.
		"CHK-4": 0, "+4": 0, "S+4": 0, "S-4": 0, "chk-s+4": 0, "4 4": 0,
	} {
		if got := sharedNumberIn(in, keys); got != want {
			t.Errorf("sharedNumberIn(%q) = %d, want %d", in, got, want)
		}
	}
}

// The AI writes an expected result only for a step that the person must
// check, not for each step: a step that only goes to a page needs none. A task
// that changes a case keeps the expected results that it does not change, and
// a Gherkin step takes its Then lines before each other rule.
func TestExpectedResultRule(t *testing.T) {
	if !strings.Contains(writerRules, "Give an expected result only when the person must check something") ||
		!strings.Contains(writerRules, "The last step always has an expected result.") ||
		strings.Contains(writerRules, "Keep the expected result") {
		t.Fatalf("the rules for new steps:\n%s", writerRules)
	}
	if !strings.Contains(updateRules, "Keep the expected result of each step that you do not change") ||
		strings.Contains(updateRules, "Leave it empty") || strings.Contains(updateRules, "The last step always") {
		t.Fatalf("the rules for an update:\n%s", updateRules)
	}
	step := []api.CodeStep{{Action: "Open the cart"}}
	if pw := codeStepRules("playwright", step); !strings.Contains(pw, "When the code of a step has no check, keep the expected result of the case step.") ||
		strings.Contains(pw, "has an empty expected result") {
		t.Fatalf("the rules for a Playwright test:\n%s", pw)
	}
	if gk := codeStepRules("gherkin", step); !strings.Contains(gk, "This rule comes before each other rule about the expected result.") {
		t.Fatalf("the rules for a Gherkin test:\n%s", gk)
	}
}

func TestLoginGuard(t *testing.T) {
	// The waits: none for 4 tries, then 1 minute that doubles, 15 at most.
	for tries, want := range map[int]time.Duration{1: 0, 4: 0, 5: time.Minute, 6: 2 * time.Minute, 8: 8 * time.Minute, 9: 15 * time.Minute, 500: 15 * time.Minute} {
		if got := loginWait(tries); got != want {
			t.Errorf("wait after try %d: %v, want %v", tries, got, want)
		}
	}
	// An email has no letter case, and a very long text keeps a fixed size.
	if loginKey("  Lena@Example.TEST ") != "lena@example.test" || len(loginKey(strings.Repeat("a", 5000))) != 64 {
		t.Error("loginKey")
	}

	g := newLoginGuard()
	now := time.Now()
	g.now = func() time.Time { return now }
	try := func(g *loginGuard, email string) (time.Duration, bool) {
		t.Helper()
		return g.start(email)
	}
	// The guard keeps a largest size. A flood of other emails drops its own
	// entries, never the entry of an account that used its free tries: the
	// account keeps its wait, and the next wait is longer.
	for i := range loginFreeTries {
		if wait, full := try(g, "target@example.test"); wait != 0 || full {
			t.Fatalf("try %d was refused", i+1)
		}
	}
	for range loginFreeTries - 1 { // an account with 4 wrong passwords and no wait
		try(g, "four@example.test")
	}
	for i := range loginMaxEntries + 50 {
		now = now.Add(time.Millisecond)
		if _, full := try(g, strings.Repeat("x", i%7+1)+strconv.Itoa(i)+"@example.test"); full {
			t.Fatalf("no room for email %d, while the guard has entries with one try", i)
		}
	}
	if len(g.tries) > loginMaxEntries {
		t.Fatalf("entries: %d, limit %d", len(g.tries), loginMaxEntries)
	}
	if wait, _ := try(g, "target@example.test"); wait <= 0 {
		t.Fatal("a flood of other emails took the wait of a locked account away")
	}
	now = now.Add(loginFirstWait)
	if wait, _ := try(g, "target@example.test"); wait != 0 {
		t.Fatalf("after the first wait: still %v", wait)
	}
	if wait, _ := try(g, "target@example.test"); wait < 2*time.Minute-time.Second {
		t.Fatalf("the second wait is %v, want 2 minutes: the flood must not reset the count", wait)
	}
	if e := g.tries["four@example.test"]; e == nil || e.tries != loginFreeTries-1 {
		t.Fatalf("the flood dropped an account with %d wrong passwords before its own entries: %+v", loginFreeTries-1, e)
	}
	// An entry that is old enough to forget goes first.
	g = newLoginGuard()
	g.now = func() time.Time { return now }
	try(g, "old@example.test")
	now = now.Add(loginForget)
	for i := range loginMaxEntries - 1 {
		try(g, strconv.Itoa(i)+"@example.test")
	}
	try(g, "new@example.test")
	if _, ok := g.tries["old@example.test"]; ok || len(g.tries) != loginMaxEntries {
		t.Fatalf("old entry stays: %v, entries %d", ok, len(g.tries))
	}
	// A guard that is full of accounts that used their free tries refuses a
	// try for one more account: to count nothing would give it tries with no
	// limit. An account that the guard knows still gets its answer.
	g = newLoginGuard()
	g.now = func() time.Time { return now }
	for i := range loginMaxEntries {
		g.tries[strconv.Itoa(i)+"@example.test"] = &loginTry{tries: loginFreeTries, last: now, until: now.Add(loginFirstWait)}
	}
	if _, full := try(g, "one-more@example.test"); !full || len(g.tries) != loginMaxEntries {
		t.Fatalf("a full guard took one more account: full %v, entries %d", full, len(g.tries))
	}
	if wait, full := try(g, "7@example.test"); wait <= 0 || full {
		t.Fatalf("a locked account in a full guard: wait %v, full %v", wait, full)
	}
	now = now.Add(loginForget)
	if _, full := try(g, "one-more@example.test"); full {
		t.Fatal("no room after the entries were old enough to forget")
	}

	// A turn to check a password: no more than the size of the line at the
	// same time, and a caller that goes away does not wait.
	g = newLoginGuard()
	var releases []func()
	for range cap(g.hashing) {
		release, ok := g.hashSlot(context.Background())
		if !ok {
			t.Fatal("no turn while the line has room")
		}
		releases = append(releases, release)
	}
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := g.hashSlot(gone); ok {
		t.Fatal("a turn with no room")
	}
	releases[0]()
	if _, ok := g.hashSlot(context.Background()); !ok {
		t.Fatal("no turn after a release")
	}
}

func TestParseRanges(t *testing.T) {
	for _, c := range []struct {
		in, want string
		count    int
	}{
		{"120-148", "120-148", 29},
		{"7", "7", 1},
		{" 3-5 , 9 ", "3-5,9", 4},
		{"1-2,3-4", "1-4", 4}, // ranges that touch become one
		{"5-5", "5", 1},
	} {
		_, got, n, err := parseRanges(c.in)
		if err != nil || got != c.want || n != c.count {
			t.Errorf("parseRanges(%q) = %q, %d, %v; want %q, %d", c.in, got, n, err, c.want, c.count)
		}
	}
	for _, bad := range []string{"", "0", "-3", "10-2", "a", "1,1", "5-9,7", "3-", "1.5", "1-20000000"} {
		if _, _, _, err := parseRanges(bad); err == nil {
			t.Errorf("parseRanges(%q) must fail", bad)
		}
	}
}

func TestGitHubLinesURL(t *testing.T) {
	commit := strings.Repeat("c", 40)
	for _, c := range []struct{ repo, file, lines, want string }{
		{"github.com/acme/shop", "src/lead.php", "10-20", "https://github.com/acme/shop/blob/" + commit + "/src/lead.php#L10-L20"},
		{"https://github.com/acme/shop", "src/a b.php", "7", "https://github.com/acme/shop/blob/" + commit + "/src/a%20b.php#L7"},
		{"github.com/acme/shop", "x.go", "3-5,9-12", "https://github.com/acme/shop/blob/" + commit + "/x.go#L3-L12"},
		{"", "x.go", "1", ""},
	} {
		if got := githubLinesURL(c.repo, commit, c.file, c.lines); got != c.want {
			t.Errorf("githubLinesURL(%q, %q, %q) = %q, want %q", c.repo, c.file, c.lines, got, c.want)
		}
	}
}

func TestCleanPath(t *testing.T) {
	for _, ok := range []string{"src/lead.php", "a", "e2e/pay & go.feature"} {
		if _, good := cleanPath(ok); !good {
			t.Errorf("cleanPath(%q) must pass", ok)
		}
	}
	for _, bad := range []string{"", "/etc/passwd", "../x", "a/./b", "a//b", `a\b`, "a/"} {
		if _, good := cleanPath(bad); good {
			t.Errorf("cleanPath(%q) must fail", bad)
		}
	}
}

// A folder has its own tags and the tags of the folders above it.
func TestFolderTagsOfTree(t *testing.T) {
	id := func(n int64) *int64 { return &n }
	// 1 Checkout (checkout) > 2 Payment (cards) > 3 Saved; 4 Search with no tags.
	tree := newCaseFolders([]api.SearchFolder{
		{ID: 1, Name: "Checkout"}, {ID: 2, ParentID: id(1), Name: "Payment"},
		{ID: 3, ParentID: id(2), Name: "Saved"}, {ID: 4, Name: "Search"},
	}, map[int64][]string{1: {"checkout"}, 2: {"cards", "checkout"}})
	for _, c := range []struct {
		tags []string
		want []int64
	}{
		{[]string{"checkout"}, []int64{1, 2, 3}},
		{[]string{"cards"}, []int64{2, 3}},
		{[]string{"cards", "none"}, []int64{2, 3}},
		{[]string{"none"}, []int64{}},
	} {
		if got := tree.withTags(c.tags); !reflect.DeepEqual(got, c.want) {
			t.Errorf("withTags(%v) = %v, want %v", c.tags, got, c.want)
		}
	}
	want := []api.FolderTag{{Tag: "checkout", FolderID: 1, FolderName: "Checkout"}, {Tag: "cards", FolderID: 2, FolderName: "Payment"}}
	if got := tree.tagsFrom(id(3)); !reflect.DeepEqual(got, want) {
		t.Errorf("tagsFrom(3) = %+v", got)
	}
	if got := tree.caseTags([]string{"smoke", "cards"}, id(3)); !reflect.DeepEqual(got, []string{"smoke", "cards", "checkout"}) {
		t.Errorf("caseTags = %v", got)
	}
	if got := tree.caseTags([]string{"smoke"}, nil); !reflect.DeepEqual(got, []string{"smoke"}) {
		t.Errorf("caseTags with no folder = %v", got)
	}
	// A broken loop of parents stops.
	loop := newCaseFolders([]api.SearchFolder{{ID: 1, ParentID: id(2)}, {ID: 2, ParentID: id(1)}}, map[int64][]string{1: {"a"}})
	if got := loop.withTags([]string{"a"}); !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Errorf("withTags in a loop = %v", got)
	}
}

func TestCleanTags(t *testing.T) {
	got := cleanTags([]string{" Smoke ", "smoke", "UI test", "--", "a/b", ""})
	if want := []string{"smoke", "ui-test", "a-b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("cleanTags = %v, want %v", got, want)
	}
	// A colon stays inside a tag; at the start or end it goes, as "-" does.
	got = cleanTags([]string{"Area:Checkout", ":smoke:", "env: staging", ":", "a::b"})
	if want := []string{"area:checkout", "smoke", "env-staging", "a::b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("cleanTags with a colon = %v, want %v", got, want)
	}
}

func TestDefinitionNames(t *testing.T) {
	if defKey("  Simple   PRODUCT ") != "simple product" {
		t.Errorf("defKey: %q", defKey("  Simple   PRODUCT "))
	}
	for in, want := range map[string]string{" Simple  product ": "Simple product", "Variable – all wholesale": "Variable – all wholesale"} {
		if got, err := cleanDefName(in); err != nil || got != want {
			t.Errorf("cleanDefName(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "  ", "A [box]", "a]", strings.Repeat("x", 121)} {
		if _, err := cleanDefName(bad); err == nil {
			t.Errorf("cleanDefName(%q) must fail", bad)
		}
	}
	if got, _ := cleanDefText("\r\nType: simple  \r\n  Price: $10\n\n"); got != "Type: simple\n  Price: $10" {
		t.Errorf("cleanDefText: %q", got)
	}
	if folderKey("CHK", 12) != "CHK-F12" {
		t.Errorf("folderKey: %q", folderKey("CHK", 12))
	}
}

func TestRenameMention(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Find [[Simple product]].", "Find [[Plain item]]."},
		{"[[simple  PRODUCT]] and [[Simple product]]", "[[Plain item]] and [[Plain item]]"},
		{"[[Simple products]] [[Other]] [Simple product]", "[[Simple products]] [[Other]] [Simple product]"},
		{"No mention", "No mention"},
		// A mention of a key of the JSON keeps its path, as it is written.
		{"[[simple product.Price]] and [[Simple product.items.0.sku]]", "[[Plain item.Price]] and [[Plain item.items.0.sku]]"},
		// "Simple product.note" is the name of another definition that the text mentions: it stays.
		{"[[Simple product.note]] [[Simple product.title]]", "[[Simple product.note]] [[Plain item.title]]"},
		// "Simple product.note.x" is the key x of that other definition: it stays too.
		{"[[Simple product.note.x]]", "[[Simple product.note.x]]"},
	} {
		if got := renameMention(c.in, "Simple product", "Plain item", map[string]bool{"simple product.note": true}); got != c.want {
			t.Errorf("renameMention(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSplitMention(t *testing.T) {
	names := map[string]bool{"order": true, "v2.0 plan": true, "order.total": true, "a.b": true, "a": true}
	has := func(n string) bool { return names[defKey(n)] }
	for _, c := range []struct{ in, name, path string }{
		{"Order", "Order", ""},
		{"Order.items.0.price", "Order", ".items.0.price"},
		{"order.Total", "order.Total", ""}, // a whole name wins over a path
		{"Order.totals", "Order", ".totals"},
		{"v2.0 plan", "v2.0 plan", ""},
		{"v2.0 plan.x", "v2.0 plan", ".x"},
		{"a.b.c", "a.b", ".c"}, // the longest name
		{"v2.x", "", ""},
		{".x", "", ""},
	} {
		name, path, ok := splitMention(c.in, has)
		if name != c.name || path != c.path || ok != (c.name != "") {
			t.Errorf("splitMention(%q) = %q %q %v, want %q %q", c.in, name, path, ok, c.name, c.path)
		}
	}
}

func TestMentionScope(t *testing.T) {
	m := newScope()
	m.add(3, "", "Simple product") // a case definition: the nearest
	m.add(1, "", "Simple product") // the project
	m.add(2, "", "Other")
	m.addOld(2, "", "Former")
	ids := map[int64]bool{}
	text := "[[simple product]], [[Former]], [[Unknown]]"
	m.link(&text, ids)
	if text != "[[Simple product]], [[Other]], [[Unknown]]" || !ids[3] || !ids[2] || ids[1] || len(ids) != 2 {
		t.Errorf("link: %q %v", text, ids)
	}
	// A current name with a key comes before a former name: "Other.x" was the name of definition 4.
	m.add(4, "", "Renamed")
	m.addOld(4, "", "Other.x")
	ids = map[int64]bool{}
	text = "[[other.x]] [[Former.y]]"
	m.link(&text, ids)
	if text != "[[Other.x]] [[Other.y]]" || !ids[2] || ids[4] {
		t.Errorf("link with keys: %q %v", text, ids)
	}
}

// A name alone does not find a definition whose label is the one of a nearer
// definition: the next save would move the link to that one.
func TestMentionScopeHiddenLabel(t *testing.T) {
	m := newScope()
	m.add(1, "", "Product: Mug")
	m.add(2, "Product", "Mug")
	m.add(3, "Gift", "Mug")
	ids, text := map[int64]bool{}, "[[Mug]] [[Product: Mug]]"
	m.link(&text, ids)
	if text != "[[Gift: Mug]] [[Product: Mug]]" || !ids[3] || !ids[1] || ids[2] {
		t.Errorf("link: %q %v", text, ids)
	}
}

// A definition with a category has the label "Category: name" in a text. The
// name alone finds it too, after all labels.
func TestMentionScopeWithCategories(t *testing.T) {
	for in, want := range map[string]struct {
		text string
		id   int64
	}{
		"[[product:  SIMPLE]]":  {"[[Product: Simple]]", 2},
		"[[save10]]":            {"[[Coupon: save10]]", 3},
		"[[save10.code]]":       {"[[Coupon: save10.code]]", 3},
		"[[Simple]]":            {"[[Simple]]", 1}, // the label of the nearer one
		"[[Mug]]":               {"[[Mug]]", 5},    // a label wins over a nearer name with a category
		"[[Item: Simple]]":      {"[[Product: Simple]]", 2},
		"[[Voucher: save10.x]]": {"[[Coupon: save10.x]]", 3},
		"[[Page: save10]]":      {"[[Page: save10]]", 0},
	} {
		m := newScope()
		m.add(1, "", "Simple")
		m.add(4, "Gift", "Mug")
		m.add(2, "Product", "Simple")
		m.add(3, "Coupon", "save10")
		m.add(5, "", "Mug")
		m.addOld(2, "Item", "Simple")
		m.addOld(3, "Voucher", "save10")
		ids, text := map[int64]bool{}, in
		m.link(&text, ids)
		if text != want.text || (want.id == 0) != (len(ids) == 0) || (want.id != 0 && !ids[want.id]) {
			t.Errorf("link %q: %q %v, want %q %d", in, text, ids, want.text, want.id)
		}
	}
}

func TestFolderIDOf(t *testing.T) {
	p := api.Project{Key: "CHK", OldKeys: []string{"WAS"}}
	for in, want := range map[string]int64{"CHK-F12": 12, "chk-f12": 12, "F7": 7, " f7 ": 7, "F": 0, "CHK-12": 0, "Fun": 0, "WAS-F3": 3, "was-f3": 3, "OTHER-F3": 0, "F0": 0} {
		got, ok := folderIDOf(in, p)
		if got != want || ok != (want > 0) {
			t.Errorf("folderIDOf(%q) = %d %v, want %d", in, got, ok, want)
		}
	}
}

func TestMarkdownText(t *testing.T) {
	for in, want := range map[string]string{
		"Pay with a card":                         "Pay with a card",
		"# Scope\nPay with a card":                "Scope Pay with a card",
		"###### Small":                            "Small",
		"#hashtag":                                "#hashtag",
		"**bold** and _italic_ and *it* __b__":    "bold and italic and it b",
		"See [Docs](https://x.com/a_b).":          "See Docs.",
		"![The cart](https://x.com/c.png)":        "The cart",
		"<https://x.com>":                         "https://x.com",
		"Use `snake_case` and `**x**`":            "Use snake_case and **x**",
		"```js\nconst a = 1\n```\nAfter":          "const a = 1 After",
		"~~~\n# not a heading\n~~~":               "# not a heading",
		"- one\n* two\n+ three\n1. four\n2) five": "one two three four five",
		"> quoted\n>> twice":                      "quoted twice",
		"An escaped \\* star and 2 * 3":           "An escaped * star and 2 * 3",
		"snake_case_name stays":                   "snake_case_name stays",
		"Above\n\n---\n\nBelow":                   "Above Below",
		"5*3 items":                               "5*3 items",
		"a Map<K,V> and a<b":                      "a Map<K,V> and a<b",
		"<br/> and <a href=\"x\">y</a>":           "and y",
		"<b>raw</b> html":                         "raw html",
	} {
		if got := markdownText(in); got != want {
			t.Errorf("markdownText(%q) = %q, want %q", in, got, want)
		}
	}
}

// A short description keeps whole words, and says if it is cut.
func TestShortDescription(t *testing.T) {
	fits := strings.Repeat("ü", 200)
	for _, c := range []struct {
		in, want string
		cut      bool
	}{
		{"", "", false},
		{fits, fits, false},
		{fits + "x", fits + "…", true},
		{strings.Repeat("a", 190) + " payments and more", strings.Repeat("a", 190) + " payments…", true},
		{strings.Repeat("a", 195) + " payments and more", strings.Repeat("a", 195) + "…", true},
	} {
		if got, cut := shortDescription(c.in); got != c.want || cut != c.cut {
			t.Errorf("shortDescription(%q) = %q %v, want %q %v", c.in, got, cut, c.want, c.cut)
		}
	}
}

// The lines of a change of a description, in the order of the text.
func TestTextDiff(t *testing.T) {
	short := func(lines []api.TextLine) string {
		var b strings.Builder
		for _, l := range lines {
			b.WriteString(map[string]string{api.LineSame: " ", api.LineAdded: "+", api.LineRemoved: "-"}[l.Op] + l.Text + "|")
		}
		return b.String()
	}
	for _, c := range []struct{ before, after, want string }{
		{"", "", ""},
		{"", "a\nb", "+a|+b|"},
		{"a\nb", "", "-a|-b|"},
		{"a\nb\nc", "a\nc", " a|-b| c|"},
		{"a\nb\nc", "a\nx\nc", " a|-b|+x| c|"},
		{"a\na", "a", " a|-a|"},
		{"a\nb\nc\nd", "x\nb\nc\ny\nz", "-a|+x| b| c|-d|+y|+z|"},
		{"a\n\nb", "a\n\nnew\n\nb", " a| |+new|+| b|"},
	} {
		if got := short(textDiff(c.before, c.after)); got != c.want {
			t.Errorf("textDiff(%q, %q) = %q, want %q", c.before, c.after, got, c.want)
		}
	}
	// Two texts with very many different lines do not go through the compare of each pair of lines.
	a, b := strings.TrimSuffix(strings.Repeat("a\n", 4999), "\n"), strings.TrimSuffix(strings.Repeat("b\n", 4999), "\n")
	lines := textDiff("same\n"+a, "same\n"+b)
	if len(lines) != 1+2*4999 || lines[0].Op != api.LineSame || lines[1].Op != api.LineRemoved || lines[len(lines)-1].Op != api.LineAdded {
		t.Errorf("a large change: %d lines", len(lines))
	}
	if allocated := testing.AllocsPerRun(1, func() { textDiff(a, b) }); allocated > 1000 {
		t.Errorf("a large change made %v allocations: it compared each pair of lines", allocated)
	}
}

// The search shows the part of a long description that has the words.
func TestTextAround(t *testing.T) {
	if got := textAround("Pay with a Saved Card", "saved card"); got != "Pay with a Saved Card" {
		t.Errorf("a short text: %q", got)
	}
	before, after := strings.Repeat("über ", 100), strings.Repeat("after ", 100)
	for name, in := range map[string]string{"start": "Saved Card " + after, "middle": before + "Saved Card " + after, "end": before + "Saved Card"} {
		got := textAround(in, "saved card")
		if !strings.Contains(got, "Saved Card") || len([]rune(got)) > searchTextLength+2 {
			t.Errorf("%s: %q", name, got)
		}
		if strings.HasPrefix(got, "…") != (name != "start") || strings.HasSuffix(got, "…") != (name != "end") {
			t.Errorf("%s: the cut marks of %q", name, got)
		}
		for _, w := range strings.Fields(strings.Trim(got, "…")) {
			if !slices.Contains([]string{"über", "after", "Saved", "Card"}, w) {
				t.Errorf("%s: the cut is inside the word %q", name, w)
			}
		}
	}
	// No match (the name of the folder matched): the start.
	if got := textAround(after, "checkout"); !strings.HasPrefix(got, "after after") || !strings.HasSuffix(got, "after…") {
		t.Errorf("no match: %q", got)
	}
}

func TestCaseListOrder(t *testing.T) {
	for _, c := range []struct{ sort, dir, want string }{
		{"", "", "c.number"},
		{"id", "asc", "c.number"},
		{"", "desc", "c.number desc"},
		{"title", "", "lower(v.title), c.number"},
		{"title", "desc", "lower(v.title) desc, c.number"},
		{"priority", "", "case v.priority when 'high' then 0 when 'medium' then 1 else 2 end, c.number"},
		{"owner", "desc", "case when u.id is null then 1 else 0 end, lower(u.name) desc, c.number"},
	} {
		if got, problem := caseListOrder(c.sort, c.dir); got != c.want || problem != "" {
			t.Errorf("%q %q: got %q (%q), want %q", c.sort, c.dir, got, problem, c.want)
		}
	}
	// The order of caseStatus (helpers.ts): AI draft, Drifted, Not checked, Partly automated, Follows steps, Automated, Manual.
	if got, _ := caseListOrder("status", ""); !strings.Contains(got, "c.sync_state = 'drifted' then 1") || !strings.Contains(got, "= 'waiting' then 2") ||
		!strings.Contains(got, "c.untested_rows > 0 then 3") || !strings.Contains(got, "c.code_compare = 'same' then 4") || !strings.Contains(got, "then 5 else 6 end") {
		t.Errorf("status: %q", got)
	}
	if got, _ := caseListOrder("status", "desc"); !strings.HasPrefix(got, "case when c.review_state = 'draft' then 0") || !strings.HasSuffix(got, "end desc, c.number") {
		t.Errorf("status desc: %q", got)
	}
	for _, c := range [][2]string{{"bogus", ""}, {"title", "up"}, {"c.number; drop table x", ""}, {"ID", ""}} {
		if got, problem := caseListOrder(c[0], c[1]); got != "" || problem == "" {
			t.Errorf("%q %q: got %q with no message", c[0], c[1], got)
		}
	}
}

// The folders sort by name at each level of the tree, with no letter case and
// with numbers as numbers. A folder with a missing parent or in a loop of
// parents still comes once.
func TestSortFolderTree(t *testing.T) {
	type f struct {
		id     int64
		parent *int64
		name   string
	}
	p := func(id int64) *int64 { return &id }
	list := []f{
		{1, nil, "step 10"}, {2, nil, "Step 2"}, {3, p(1), "b"}, {4, p(1), "A"},
		{5, nil, "Same"}, {6, nil, "Same"}, {7, p(99), "lost"},
		{8, p(9), "loop b"}, {9, p(8), "loop a"}, {10, p(9), "in loop"},
	}
	got := sortFolderTree(list, func(x f) (int64, *int64, string) { return x.id, x.parent, x.name })
	var ids []int64
	for _, x := range got {
		ids = append(ids, x.id)
	}
	if want := []int64{7, 5, 6, 2, 1, 4, 3, 10, 9, 8}; !reflect.DeepEqual(ids, want) {
		t.Errorf("got %v, want %v", ids, want)
	}
}

// A move of data rows or of columns, and nothing else, is a change, so the
// save makes a version (before 2026-12-18 such a move was lost).
func TestDiffContentMoves(t *testing.T) {
	params := []api.Param{{Key: "card", Type: api.ParamText}, {Key: "country", Type: api.ParamText}}
	rows := []api.DataRow{{RowKey: "a", Number: 1, Values: map[string]string{"card": "Visa"}}, {RowKey: "b", Number: 2, Values: map[string]string{"card": "Amex"}}}
	old := api.CaseContent{Title: "Pay", Params: params, Rows: rows}
	cur := old
	cur.Rows = []api.DataRow{rows[1], rows[0]}
	cur.Rows[0].Number = 9 // the number that the screen sends does not count
	got := diffContent("CHK", old, cur, func(*int64) string { return "" })
	if len(got) != 1 || got[0].Field != "Row order" || got[0].Old != "1, 2" || got[0].New != "2, 1" {
		t.Errorf("a move of rows: %+v", got)
	}
	if s := summarize(got); s != "Changed test data" {
		t.Errorf("the summary of a move of rows: %q", s)
	}
	cur = old
	cur.Params = []api.Param{params[1], params[0]}
	got = diffContent("CHK", old, cur, func(*int64) string { return "" })
	if len(got) != 1 || got[0].Field != "Parameter order" || got[0].Old != "card, country" || got[0].New != "country, card" {
		t.Errorf("a move of columns: %+v", got)
	}
	// A new row at the end is no move.
	cur = old
	cur.Rows = append(slices.Clone(rows), api.DataRow{RowKey: "c", Values: map[string]string{"card": "JCB"}})
	if got := diffContent("CHK", old, cur, func(*int64) string { return "" }); len(got) != 1 || got[0].Field != "New row 3" {
		t.Errorf("a new row: %+v", got)
	}
	if o, n, moved := keptOrder([]string{"a", "b", "c"}, []string{"c", "a"}); !moved || !slices.Equal(o, []string{"a", "c"}) || !slices.Equal(n, []string{"c", "a"}) {
		t.Errorf("keptOrder: %v %v %v", o, n, moved)
	}
}

// The checks and the skips of a test, as the rules of the check count them:
// only calls in the code, never a word in a comment, a text or a regex.
func TestCodeChecksAndSkips(t *testing.T) {
	code := "test('pays', async ({ page }) => {\n" +
		"  // await expect(page).toHaveURL('/old')\n" +
		"  const note = 'expect(1) and test.skip()' + `test.fixme()` + /expect\\(/.source\n" +
		"  await expect(page.getByText('Cart')).toBeVisible()\n" +
		"  await expect.soft(total).toHaveText('$20')\n" +
		"  await expect\n    .poll(() => count()).toBe(2)\n" +
		"  await myexpect(page)\n" +
		"  page.expect(1)\n" +
		"  /* test.fail() */\n" +
		"})"
	got := codeChecks("playwright", code, nil)
	want := []string{"await expect(page.getByText('Cart')).toBeVisible()", "await expect.soft(total).toHaveText('$20')", "await expect"}
	if !slices.Equal(got, want) {
		t.Errorf("checks of a Playwright test: %q, want %q", got, want)
	}
	if got := codeSkips("playwright", code); len(got) != 0 {
		t.Errorf("a skip in a comment or a text is no skip: %q", got)
	}
	skips := "test('pays', async ({ page, browserName }) => {\n  test.skip(browserName === 'firefox', 'later')\n  test.fixme()\n  test.fail ()\n  it.skip()\n  test.slow()\n  contest.skip()\n})"
	if got, want := codeSkips("playwright", skips), []string{"test.skip", "test.fixme", "test.fail", "it.skip"}; !slices.Equal(got, want) {
		t.Errorf("skips of a Playwright test: %q, want %q", got, want)
	}

	// A Gherkin scenario: the Then lines (with And and But) are the checks, as the parser gives them.
	steps := []api.CodeStep{{Action: "the shopper pays", Expected: "the order is confirmed\nthe balance shows"}, {Action: "the shopper leaves"}, {Expected: "the mail is sent"}}
	if got, want := codeChecks("gherkin", "", steps), []string{"the order is confirmed", "the balance shows", "the mail is sent"}; !slices.Equal(got, want) {
		t.Errorf("checks of a scenario: %q, want %q", got, want)
	}
	feature := "@CHK-TC3 @Skip @slow\n@wip @fixme # @ignore in a comment\nScenario: Pay\n  When the user types \"@skip\"\n  Then @fail is no tag here"
	if got, want := codeSkips("gherkin", feature), []string{"@Skip", "@fixme"}; !slices.Equal(got, want) {
		t.Errorf("skips of a scenario: %q, want %q", got, want)
	}
}

// The rules that send a changed test to a person: fewer checks, fewer steps,
// a new skip. Each compares the test with its approved copy.
func TestRuleFindings(t *testing.T) {
	step := func(names ...string) []api.CodeStep {
		out := []api.CodeStep{}
		for _, n := range names {
			out = append(out, api.CodeStep{Action: n})
		}
		return out
	}
	ok := "test('pays', async () => {\n  await expect(a).toBe(1)\n  await expect(b).toBe(2)\n})"
	kinds := func(found []api.CodeFinding) string {
		out := []string{}
		for _, f := range found {
			out = append(out, f.Kind)
		}
		return strings.Join(out, ",")
	}
	for name, tc := range map[string]struct {
		text      string
		okSteps   []api.CodeStep
		steps     []api.CodeStep
		want      string
		wantWords string
	}{
		"the same code":             {ok, step("Open", "Pay"), step("Open", "Pay"), "", ""},
		"another check, same count": {strings.Replace(ok, "toBe(2)", "toBeTruthy()", 1), nil, nil, "", ""}, // the AI judges a weaker check
		"one more check":            {strings.Replace(ok, "})", "  await expect(c).toBe(3)\n})", 1), nil, nil, "", ""},
		"one check less":            {strings.Replace(ok, "  await expect(b).toBe(2)\n", "", 1), nil, nil, "check_gone", `1 check is gone: the approved test had 2, the test has 1 now. Not in the test any more: "await expect(b).toBe(2)".`},
		"a check in a comment now":  {strings.Replace(ok, "  await expect(b)", "  // await expect(b)", 1), nil, nil, "check_gone", "1 check is gone"},
		"no checks":                 {"test('pays', async () => {})", nil, nil, "check_gone", "2 checks are gone: the approved test had 2, the test has 0 now."},
		"one step less":             {ok, step("Open", "Pay", "Leave"), step("Open", "Leave"), "step_gone", `1 step is gone: the approved test had 3, the test has 2 now. Not in the test any more: "Pay".`},
		"another step, same count":  {ok, step("Open", "Pay"), step("Open", "Buy"), "", ""},
		"a skip":                    {strings.Replace(ok, "{\n", "{\n  test.skip()\n", 1), nil, nil, "skip", "(test.skip)"},
		"all three":                 {"test('pays', async () => {\n  test.fixme()\n})", step("Open"), step(), "skip,check_gone,step_gone", "(test.fixme)"},
	} {
		got := ruleFindings("playwright", ok, tc.okSteps, tc.text, tc.steps)
		if kinds(got) != tc.want {
			t.Errorf("%s: %q, want %q (%+v)", name, kinds(got), tc.want, got)
			continue
		}
		if tc.wantWords != "" && !strings.Contains(got[0].Text, tc.wantWords) {
			t.Errorf("%s: the text %q has no %q", name, got[0].Text, tc.wantWords)
		}
	}
	// A skip that the approved copy had already is not new.
	skipped := strings.Replace(ok, "{\n", "{\n  test.skip()\n", 1)
	if got := ruleFindings("playwright", skipped, nil, skipped+"\n// later", nil); len(got) != 0 {
		t.Errorf("a skip of the approved copy is not new: %+v", got)
	}
}

// A template string ends at its backtick also when "${...}" is just before it.
func TestTemplateStringEnd(t *testing.T) {
	code := "test(`pays, row ${row}`, { tag: `@CHK-TC2-${row}` }, async () => {})"
	if got := testTitle(code, 1); got != "pays, row ${row}" {
		t.Errorf("the title: %q", got)
	}
	if got := skipString(code, 5); code[got-1:got+1] != "`," {
		t.Errorf("the end of the string: %q", code[got:])
	}
}

// The rows that the tests of a case cover together.
func TestCoverOf(t *testing.T) {
	cases := []struct {
		name  string
		tests []testCover
		want  rowCover
	}{
		{"no test", nil, rowCover{Rows: []int{}}},
		{"a tag of the whole case", []testCover{{TagRows: []int{2}}, {All: true}}, rowCover{All: true, Rows: []int{}}},
		{"row tags of two tests", []testCover{{TagRows: []int{3, 1}}, {TagRows: []int{1}}}, rowCover{Rows: []int{1, 3}}},
		{"a computed tag before a report", []testCover{{Any: true}, {TagRows: []int{2}}}, rowCover{Rows: []int{2}, Unknown: true}},
		{"a computed tag after a report", []testCover{{Any: true, ReportRows: []int{4, 2}}}, rowCover{Rows: []int{2, 4}}},
		{"a report for the whole case", []testCover{{Any: true, ReportRows: []int{0}}}, rowCover{All: true, Rows: []int{}}},
		{"a gone test covers nothing", []testCover{{All: true, Gone: true}, {TagRows: []int{1}}}, rowCover{Rows: []int{1}}},
	}
	for _, c := range cases {
		if got := coverOf(c.tests); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	cover := rowCover{Rows: []int{1, 3}}
	if got := cover.untested([]int{3, 2, 1, 5}); !slices.Equal(got, []int{2, 5}) {
		t.Errorf("untested: %v", got)
	}
	if got := (testCover{TagRows: []int{3}, ReportRows: []int{1, 3}}).rows(); !slices.Equal(got, []int{1, 3}) {
		t.Errorf("rows of one test: %v", got)
	}
	if got := (testCover{Any: true, ReportRows: []int{0}}).rows(); got != nil {
		t.Errorf("rows of a test for the whole case: %v", got)
	}
}

// One data row has one test (owner decision of 2026-12-23).
func TestRowClashes(t *testing.T) {
	tag := func(id int64, c testCover) caseTest { return caseTest{ID: id, FoundBy: "tag", Cover: c} }
	all := testCover{All: true}
	row := func(n ...int) testCover { return testCover{TagRows: n} }
	report := func(read bool) caseTest {
		return caseTest{ID: 9, FoundBy: "report", Read: read, Cover: testCover{ReportRows: []int{1}}}
	}
	cases := []struct {
		name  string
		tests []caseTest
		rows  []int
		want  string // the rows and the tests of each clash
	}{
		{"one test for each row", []caseTest{tag(1, row(1)), tag(2, row(2))}, []int{1, 2}, ""},
		{"one test for all rows", []caseTest{tag(1, all)}, []int{1, 2}, ""},
		{"two tests on one row", []caseTest{tag(1, row(1)), tag(2, row(1)), tag(3, row(2))}, []int{1, 2}, "[1]:1,2 "},
		{"two rows with the same tests", []caseTest{tag(1, row(1, 3)), tag(2, all)}, []int{3, 2, 1}, "[3 1]:1,2 "},
		{"two rows with other tests", []caseTest{tag(1, row(1)), tag(2, row(1, 2)), tag(3, row(2))}, []int{1, 2}, "[1]:1,2 [2]:2,3 "},
		{"a row that the case does not have", []caseTest{tag(1, row(7)), tag(2, row(7))}, []int{1}, ""},
		{"no rows, two tests", []caseTest{tag(1, all), tag(2, all)}, nil, "[]:1,2 "},
		{"no rows, one test", []caseTest{tag(1, all)}, nil, ""},
		{"a gone test", []caseTest{tag(1, row(1)), tag(2, testCover{TagRows: []int{1}, Gone: true})}, []int{1}, ""},
		{"a computed row before a report", []caseTest{tag(1, row(1)), tag(2, testCover{Any: true})}, []int{1}, ""},
		{"a reported test that testgem did not read", []caseTest{tag(1, row(1)), report(false)}, []int{1}, ""},
		{"a reported test that testgem read", []caseTest{tag(1, row(1)), report(true)}, []int{1}, "[1]:1,9 "},
	}
	for _, c := range cases {
		got := ""
		for _, x := range rowClashes(c.tests, c.rows) {
			ids := []string{}
			for _, y := range x.Tests {
				ids = append(ids, fmt.Sprint(y.ID))
			}
			got += fmt.Sprintf("%v:%s ", x.Rows, strings.Join(ids, ","))
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// A stored test keeps its place (and its approved copy) when it moves.
func TestMatchTests(t *testing.T) {
	ln := func(n int) *int { return &n }
	stored := []caseTest{
		{File: "a.spec.ts", Line: ln(3), Title: "pays", FoundBy: "tag"},
		{File: "a.spec.ts", Line: ln(9), Title: "refunds", FoundBy: "tag"},
		{File: "b.spec.ts", Line: ln(1), Title: "computed", FoundBy: "report"},
	}
	cases := []struct {
		name string
		hits []codeHit
		want []int
	}{
		{"the same lines", []codeHit{{Path: "a.spec.ts", Line: 9}, {Path: "a.spec.ts", Line: 3}}, []int{1, 0}},
		{"a line changed: the title", []codeHit{{Path: "a.spec.ts", Line: 5, Title: "refunds"}, {Path: "a.spec.ts", Line: 3, Title: "pays"}}, []int{1, 0}},
		{"two tests swap places: the titles", []codeHit{{Path: "a.spec.ts", Line: 4, Title: "refunds"}, {Path: "a.spec.ts", Line: 10, Title: "pays"}}, []int{1, 0}},
		{"a title changed: the line", []codeHit{{Path: "a.spec.ts", Line: 3, Title: "pays now"}}, []int{0}},
		{"both changed: the order in the file", []codeHit{{Path: "a.spec.ts", Line: 4, Title: "x"}, {Path: "a.spec.ts", Line: 12, Title: "y"}}, []int{0, 1}},
		{"another file", []codeHit{{Path: "c.spec.ts", Line: 1, Title: "x"}}, []int{0}},
		{"a test that a report found pairs by line", []codeHit{{Path: "b.spec.ts", Line: 1, Title: "z"}}, []int{2}},
		{"a test that a report found is no guess", []codeHit{{Path: "a.spec.ts", Line: 3}, {Path: "a.spec.ts", Line: 9}, {Path: "b.spec.ts", Line: 7, Title: "z"}}, []int{0, 1, -1}},
		{"a new test", []codeHit{{Path: "a.spec.ts", Line: 3}, {Path: "a.spec.ts", Line: 9}, {Path: "a.spec.ts", Line: 20}}, []int{0, 1, -1}},
	}
	for _, c := range cases {
		if got := matchTests(stored, c.hits); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// matchReported finds the stored test of a reported test: line, title, a
// test whose tags name the row, a test with unknown tags above it, else none.
// A test whose known tags name other rows is never the reported test.
func TestMatchReported(t *testing.T) {
	ln := func(n int) *int { return &n }
	stored := []caseTest{
		{File: "a.spec.ts", Line: ln(10), Title: "pays with Visa", FoundBy: "tag", Cover: testCover{TagRows: []int{1}}},
		{File: "a.spec.ts", Line: ln(20), Title: "pays, row ${row}", FoundBy: "tag", Cover: testCover{Any: true}},
		{File: "b.spec.ts", Line: ln(5), Title: "refunds", FoundBy: "report", Cover: testCover{ReportRows: []int{2}}},
		{File: "c.spec.ts", Line: ln(5), Title: "pays", FoundBy: "tag", Cover: testCover{All: true}},
	}
	cases := []struct {
		name string
		rep  api.PlaywrightTest
		rows []int
		want int
	}{
		{"the same line", api.PlaywrightTest{File: "a.spec.ts", Line: 10}, []int{3}, 0},
		{"the same title on another line", api.PlaywrightTest{File: "a.spec.ts", Line: 4, Title: "pays with Visa"}, []int{1}, 0},
		{"a known row tag on another line", api.PlaywrightTest{File: "a.spec.ts", Line: 12, Title: "pays"}, []int{1}, 0},
		{"a computed tag takes the other rows", api.PlaywrightTest{File: "a.spec.ts", Line: 25, Title: "pays, row 2"}, []int{2}, 1},
		{"the last part of a full title", api.PlaywrightTest{File: "a.spec.ts", Line: 25, Title: "a.spec.ts › checkout › pays with Visa"}, []int{1}, 0},
		{"a test of a report, by the rows of its reports", api.PlaywrightTest{File: "b.spec.ts", Line: 1}, []int{2}, 2},
		{"a test of a report, above the line", api.PlaywrightTest{File: "b.spec.ts", Line: 9}, []int{4}, 2},
		{"not a test of a report below the line", api.PlaywrightTest{File: "b.spec.ts", Line: 2}, []int{4}, -1},
		{"not a test with the tag of the whole case for a row", api.PlaywrightTest{File: "c.spec.ts", Line: 9}, []int{2}, -1},
		{"a test with the tag of the whole case", api.PlaywrightTest{File: "c.spec.ts", Line: 9}, []int{0}, 3},
		{"another file", api.PlaywrightTest{File: "d.spec.ts", Line: 10, Title: "pays with Visa"}, []int{1}, -1},
	}
	for _, c := range cases {
		if got := matchReported(stored, c.rep, c.rows); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// No step of the guide counts as done with no answer for it.
func TestCheckAnswerFindings(t *testing.T) {
	read := func(text string) string {
		t.Helper()
		var a checkAnswer
		if err := json.Unmarshal([]byte(text), &a); err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, f := range a.findings(3) {
			out = append(out, findingLine(f))
		}
		return strings.Join(out, " | ")
	}
	for in, want := range map[string]string{
		`{"guide_steps":[{"step":1,"ok":true},{"step":2,"ok":true},{"step":3,"ok":true}],"other":[" "]}`:                                                                                       "",
		`{"guide_steps":[{"step":3,"ok":false,"problem":"Never checked"},{"step":1,"ok":true},{"step":2,"ok":false}]}`:                                                                         "Step 2: The test does not do this step. | Step 3: Never checked",
		`{"guide_steps":[{"step":1,"ok":true},{"step":3,"ok":true}]}`:                                                                                                                          "Step 2: The AI gave no answer for this step.",
		`{"guide_steps":[{"step":1,"ok":true},{"step":1,"ok":false,"problem":"No"},{"step":2,"ok":true},{"step":3,"ok":true},{"step":9,"ok":false,"problem":"Far"}],"other":["Another page"]}`: "Step 1: No | Far | Another page",
	} {
		if got := read(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestGuideRows(t *testing.T) {
	c := api.CaseContent{Params: []api.Param{{Key: "card", Type: api.ParamText}, {Key: "pin", Type: api.ParamSecret}}}
	if got := guideRows(c, testCover{All: true}); got != "" {
		t.Errorf("no rows: %q", got)
	}
	for i := 1; i <= 40; i++ {
		c.Rows = append(c.Rows, api.DataRow{Number: i, Values: map[string]string{"card": fmt.Sprintf("card%d", i), "pin": "4321"}})
	}
	all, loop := guideRows(c, testCover{All: true}), guideRows(c, testCover{Any: true})
	if !strings.Contains(all, "for each of these") || !strings.Contains(all, "- and 10 more rows") || strings.Contains(all, "card31") || strings.Contains(all, "4321") {
		t.Errorf("all rows: %s", all)
	}
	// The rows of the reports of a loop do not count, or each new report starts a check.
	if loop != guideRows(c, testCover{Any: true, ReportRows: []int{1, 2}}) || !strings.Contains(loop, "can cover any") {
		t.Errorf("a loop: %s", loop)
	}
	if own := guideRows(c, testCover{TagRows: []int{35}}); own != "The test covers only these data rows. Other tests cover the other rows:\n- Row 35: {card} = card35; {pin} = (secret)\n" {
		t.Errorf("one row: %q", own)
	}
	if gone := guideRows(c, testCover{TagRows: []int{99}}); !strings.Contains(gone, "no such row") {
		t.Errorf("a row that is not there: %q", gone)
	}
}

// The code that runs before a test: only the hooks of its file and of the
// groups that hold it, in the order in which Playwright runs them.
func TestSetupCode(t *testing.T) {
	file := `import { test } from './lib'
// test.beforeEach(() => comment())
const note = 'test.beforeEach(() => text())'

test.describe('Cart', { tag: '@cart' }, () => {
  for (const label of ['a', 'b']) {
    test.describe.serial(label, () => {
      test.beforeEach('log in', async ({ loginAs }) => {
        await test.step('Log in', async () => {
          await loginAs('admin') // a ")" here
        })
      })
      test(label + ' first', async () => {})
      test.beforeAll(async () => { await seed() })
    })
  }
  test.describe('Other', () => {
    test.beforeEach(async () => { await other() })
    test('second', async () => {})
  })
  test.afterEach(async () => { await clean() })
})
test('third', async () => {})
test.beforeEach(async () => {
  await file()
})
`
	line := func(text string) int {
		return strings.Count(file[:strings.Index(file, text)], "\n") + 1
	}
	login := "test.beforeEach('log in', async ({ loginAs }) => {\n  await test.step('Log in', async () => {\n    await loginAs('admin') // a \")\" here\n  })\n})"
	all, each, other := "test.beforeAll(async () => { await seed() })", "test.beforeEach(async () => {\n  await file()\n})", "test.beforeEach(async () => { await other() })"
	for at, want := range map[string][]string{
		"test(label": {all, each, login}, "test('second'": {each, other}, "test('third'": {each},
	} {
		if got := setupCode(file, line(at)); !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", at, got, want)
		}
	}
	if got := setupCode(file, 9999); len(got) != 0 {
		t.Errorf("a line that is not in the file: %q", got)
	}
	// A hook that never ends must not stop the sync.
	if got := setupCode("test.beforeEach(async () => {\n  await go()\n", 1); len(got) != 1 {
		t.Errorf("a hook with no end: %q", got)
	}
}

// The rules count the code before a test with the test.
func TestRuleFindingsWithSetup(t *testing.T) {
	make := func(setup, text string) codeCase {
		c := codeCase{Kind: "playwright", Text: text, Background: []string{setup}, Steps: playwrightSteps(text)}
		c.Hash = codeHash(c.Kind, c.Text, c.Background)
		return c
	}
	login := "  await test.step('Log in', async () => { await expect(name).toBeVisible() })\n"
	hook := func(body string) string { return "test.beforeEach(async () => {\n" + body + "})" }
	pay := "test('pays', async () => {\n  await test.step('Pay', async () => { await expect(ok).toBeVisible() })\n})"
	kinds := func(old, now codeCase) string {
		now.OkHash, now.OkText, now.OkBackground, now.OkSteps = old.Hash, old.Text, old.Background, old.Steps
		out := []string{}
		for _, f := range now.ruleFindings() {
			out = append(out, f.Kind)
		}
		return strings.Join(out, ",")
	}
	inTest := make(hook(""), strings.Replace(pay, "{\n", "{\n"+login, 1))
	inHook := make(hook(login), pay)
	if got := kinds(inTest, inHook); got != "" {
		t.Errorf("a login that moves into the hook is not gone: %s", got)
	}
	if got := kinds(inHook, make(hook(""), pay)); got != "check_gone,step_gone" {
		t.Errorf("a login that goes away from the hook: %q", got)
	}
	if got := kinds(inHook, make(hook(login+"  test.skip()\n"), pay)); got != "skip" {
		t.Errorf("a new skip in the hook: %q", got)
	}
	// The approved copy is from before testgem read the hooks.
	old := inHook
	old.Hash, old.Background = hashOf(old.Text), nil
	if got := kinds(old, make(hook(login+"  test.skip()\n"), pay+" // new")); got != "" {
		t.Errorf("a hook that testgem did not read before is not new: %q", got)
	}
}
