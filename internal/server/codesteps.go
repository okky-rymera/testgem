package server

// The steps of a test in the code, and the compare with the steps of a case.
//
// A Playwright test gives its steps as test.step('name', …) calls. The name is
// the action of a step; the expected result is not compared.
//
// A Gherkin scenario gives its steps as lines. A Given or When line is the
// action of a new step. A Then line, and each And, But or * line after it, is
// a line of the expected result of the step before. A Then line with no step
// before it is a step with an empty action.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/testgem/testgem/internal/api"
)

// ---- A small reader of JavaScript and TypeScript ---------------------------

// skipString gives the index after the string literal that starts at i (a
// quote character). A template literal can hold ${…} with more code inside.
func skipString(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == '\\':
			j++
		case q == '`' && s[j] == '$' && j+1 < len(s) && s[j+1] == '{':
			j = skipCode(s, j+2, '}') - 1 // the loop adds 1: the character after "}" is read next
		case s[j] == q:
			return j + 1
		case s[j] == '\n' && q != '`':
			return j // a line ends a plain string: the code is broken, stop here
		}
	}
	return len(s)
}

// skipComment gives the index after a comment that starts at i, or i when no
// comment starts there.
func skipComment(s string, i int) int {
	if i+1 >= len(s) || s[i] != '/' {
		return i
	}
	switch s[i+1] {
	case '/':
		if end := strings.IndexByte(s[i:], '\n'); end >= 0 {
			return i + end
		}
		return len(s)
	case '*':
		if end := strings.Index(s[i+2:], "*/"); end >= 0 {
			return i + 2 + end + 2
		}
		return len(s)
	}
	return i
}

// regexAt says if a regex literal (for example /You're in/) starts at i. A
// "/" is a division after a name, a number or a ")" or "]"; at each other
// place it starts a regex.
func regexAt(s string, i int) bool {
	if s[i] != '/' || (i+1 < len(s) && (s[i+1] == '/' || s[i+1] == '*')) {
		return false
	}
	j := i - 1
	for j >= 0 && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
		j--
	}
	if j < 0 {
		return true
	}
	c := s[j]
	if c == ')' || c == ']' || c == '}' || c == '\'' || c == '"' || c == '`' {
		return false
	}
	if isIdent(c) && c != '.' {
		// After a name it is a division, except after a word such as "return".
		end := j + 1
		for j >= 0 && isIdent(s[j]) && s[j] != '.' {
			j--
		}
		switch s[j+1 : end] {
		case "return", "typeof", "case", "in", "of", "void", "delete", "throw", "new", "await", "yield":
			return true
		}
		return false
	}
	return true
}

// skipRegex gives the index after the regex literal that starts at i, with
// its flags. A "/" inside [...] does not end it. A line end stops it.
func skipRegex(s string, i int) int {
	inClass := false
	for j := i + 1; j < len(s); j++ {
		switch c := s[j]; {
		case c == '\\':
			j++
		case c == '\n':
			return i + 1 // not a regex after all: read on from the next character
		case c == '[':
			inClass = true
		case c == ']':
			inClass = false
		case c == '/' && !inClass:
			j++
			for j < len(s) && unicode.IsLetter(rune(s[j])) {
				j++
			}
			return j
		}
	}
	return i + 1
}

// skipCode reads code from i until the close character at the same level,
// and gives the index after it (or the end of the text).
func skipCode(s string, i int, close byte) int {
	open := map[byte]byte{')': '(', '}': '{', ']': '['}[close]
	depth := 0
	for i < len(s) {
		if j := skipComment(s, i); j != i {
			i = j
			continue
		}
		c := s[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			i = skipString(s, i)
			continue
		case c == '/' && regexAt(s, i):
			i = skipRegex(s, i)
			continue
		case c == open:
			depth++
		case c == close:
			if depth == 0 {
				return i + 1
			}
			depth--
		}
		i++
	}
	return len(s)
}

// stringAt reads the string literal that starts at i, after spaces. It gives
// the text with the escapes taken out, and false when no string starts there.
func stringAt(s string, i int) (string, bool) {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	if i >= len(s) || (s[i] != '\'' && s[i] != '"' && s[i] != '`') {
		return "", false
	}
	end := skipString(s, i)
	if end-1 <= i || s[end-1] != s[i] {
		return "", false
	}
	raw := s[i+1 : end-1]
	var b strings.Builder
	for j := 0; j < len(raw); j++ {
		if raw[j] == '\\' && j+1 < len(raw) {
			j++
		}
		b.WriteByte(raw[j])
	}
	return b.String(), true
}

// playwrightSteps gives the names of the test.step calls of one test, in
// their order. A step inside another step is part of that step and does not
// count.
func playwrightSteps(code string) []api.CodeStep {
	steps := []api.CodeStep{}
	i := 0
	for i < len(code) {
		if j := skipComment(code, i); j != i {
			i = j
			continue
		}
		c := code[i]
		if c == '\'' || c == '"' || c == '`' {
			i = skipString(code, i)
			continue
		}
		if c == '/' && regexAt(code, i) {
			i = skipRegex(code, i)
			continue
		}
		if c == 't' && (i == 0 || !isIdent(code[i-1])) && strings.HasPrefix(code[i:], "test.step") {
			open := i + len("test.step")
			for open < len(code) && (code[open] == ' ' || code[open] == '\t') {
				open++
			}
			if open < len(code) && code[open] == '(' {
				open++ // after the "("
				if name, ok := stringAt(code, open); ok {
					steps = append(steps, api.CodeStep{Action: name})
				}
				i = skipCode(code, open, ')') // the inner steps belong to this step
				continue
			}
		}
		i++
	}
	return steps
}

func isIdent(c byte) bool {
	return c == '_' || c == '$' || c == '.' || unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))
}

// testTitle gives the title of the test that starts at the line (1-based):
// the first string after "test(" or "it(", also when it is on the next line.
func testTitle(file string, line int) string {
	off := lineOffset(file, line)
	if off < 0 {
		return ""
	}
	open := strings.IndexByte(file[off:], '(')
	if open < 0 {
		return ""
	}
	t, _ := stringAt(file, off+open+1)
	return t
}

// lineOffset gives the index of the first character of the line (1-based),
// or -1.
func lineOffset(file string, line int) int {
	off := 0
	for n := 1; n < line; n++ {
		i := strings.IndexByte(file[off:], '\n')
		if i < 0 {
			return -1
		}
		off += i + 1
	}
	return off
}

// ---- The code that runs before a Playwright test ----------------------------

var (
	setupCallRe = regexp.MustCompile(`^(test\.)?before(All|Each)\s*\(`)
	groupCallRe = regexp.MustCompile(`^(test\.)?describe(\.(only|skip|fixme|serial|parallel))*\s*\(`)
)

// setupCode gives the code of each beforeAll and beforeEach of the file that
// runs for the test at the line (1-based), in the order in which Playwright
// runs them: beforeAll before beforeEach, and an outer group before the
// groups inside it. A hook of a group that does not hold the test does not
// run for it. A hook below the test does. Setup in another file (a fixture, a
// helper, a saved login) is not here.
func setupCode(file string, line int) []string {
	at := lineOffset(file, line)
	if at < 0 {
		return []string{}
	}
	type call struct {
		start, end int
		all        bool // beforeAll
		depth      int  // how many groups hold it
	}
	groups, hooks := []call{}, []call{}
	scanCode(file, func(i int) {
		head := file[i:min(len(file), i+80)]
		if m := setupCallRe.FindStringSubmatch(head); m != nil {
			hooks = append(hooks, call{start: i, end: skipCode(file, i+len(m[0]), ')'), all: m[2] == "All"})
		} else if g := groupCallRe.FindString(head); g != "" {
			groups = append(groups, call{start: i, end: skipCode(file, i+len(g), ')')})
		}
	})
	own := []call{}
	for _, h := range hooks {
		runs := true
		for _, g := range groups {
			if g.start < h.start && h.start < g.end {
				h.depth++
				runs = runs && g.start <= at && at < g.end
			}
		}
		if runs {
			own = append(own, h)
		}
	}
	slices.SortStableFunc(own, func(a, b call) int {
		if a.all != b.all {
			if a.all {
				return -1
			}
			return 1
		}
		return a.depth - b.depth
	})
	out := []string{}
	for _, h := range own {
		from := strings.LastIndexByte(file[:h.start], '\n') + 1
		if file[h.end-1] != ')' {
			// The call has no end that testgem can read: as for a test.
			out = append(out, testCode(file, strings.Count(file[:h.start], "\n")+1))
			continue
		}
		lines := strings.Split(file[from:h.end], "\n")
		if from < h.start { // dedent is for indented lines only
			lines = dedent(lines)
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return out
}

// setupMark starts the hash of a Playwright test whose setup code testgem
// read. A hash with no mark is of a Gherkin scenario, or from before
// 2026-12-23, when testgem read only the test itself (takeSetup).
const setupMark = "s"

// codeHash is the hash of the code of a test. For a Playwright test it holds
// the code that runs before it, so a change there is a change of the test.
// The text of a Gherkin scenario has its Background already.
func codeHash(kind, code string, setup []string) string {
	if kind != "playwright" {
		return hashOf(code)
	}
	return setupMark + hashOf(strings.Join(append(slices.Clone(setup), code), "\x00"))
}

func setupRead(hash string) bool { return strings.HasPrefix(hash, setupMark) }

// wholeTest is the code of a test with the code that runs before it, for a
// person and for the AI. hash says if the background is setup code: the lines
// of a Gherkin Background are in the code already.
func wholeTest(hash string, background []string, code string) string {
	if !setupRead(hash) || len(background) == 0 {
		return code
	}
	return "// Before the test\n" + strings.Join(background, "\n\n") + "\n\n// The test\n" + code
}

// ---- Gherkin ---------------------------------------------------------------

var (
	gherkinScenarioRe = regexp.MustCompile(`^\s*(Scenario Outline|Scenario Template|Scenario|Example)\s*:\s*(.*)$`)
	gherkinBlockRe    = regexp.MustCompile(`^\s*(Feature|Rule|Background|Examples|Scenarios)\s*:`)
	gherkinStepRe     = regexp.MustCompile(`^\s*(Given|When|Then|And|But|\*)\s+(.*)$`)
)

// gherkinScenario is one scenario of a .feature file.
type gherkinScenario struct {
	Line  int    // the line of the Scenario keyword (1-based)
	Title string // the text after "Scenario:"
	Tags  []string
	Code  string // the Background and the scenario, as the file has them
	// Background is the step lines of the Background (of the feature, then
	// of the Rule), with their words. They are compared with the
	// preconditions of the case, not with its steps.
	Background []string
	Steps      []api.CodeStep
}

// parseGherkin gives the scenarios of a .feature file. The tags of the Feature
// and of a Rule are tags of each scenario in them. The step lines of a
// Background are the Background of each scenario after it.
func parseGherkin(file string) []gherkinScenario {
	lines := strings.Split(strings.ReplaceAll(file, "\r\n", "\n"), "\n")
	var out []gherkinScenario
	var featureTags, ruleTags, pending []string
	var background []string // the Background lines that come before each scenario here
	var bgFeature []string  // the Background of the feature (before the first Rule)
	inRule := false         // a Rule with no tags has no ruleTags, so it needs its own flag

	// examplesTags says if the tag line at j belongs to an Examples block
	// (the next line that is not a tag, a comment or empty is "Examples:").
	examplesTags := func(j int) bool {
		for ; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "" || strings.HasPrefix(t, "@") || strings.HasPrefix(t, "#") {
				continue
			}
			m := gherkinBlockRe.FindStringSubmatch(lines[j])
			return m != nil && (m[1] == "Examples" || m[1] == "Scenarios")
		}
		return false
	}
	// blockEnd gives the index of the first line after the block that starts
	// at i: the next tag line, scenario, rule, background or feature.
	blockEnd := func(i int) int {
		inDoc := false
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if strings.HasPrefix(t, `"""`) || strings.HasPrefix(t, "```") {
				inDoc = !inDoc
				continue
			}
			if inDoc {
				continue
			}
			if strings.HasPrefix(t, "@") && examplesTags(j) {
				continue // the tags of an Examples block are part of the scenario
			}
			if strings.HasPrefix(t, "@") || gherkinScenarioRe.MatchString(lines[j]) {
				return j
			}
			if m := gherkinBlockRe.FindStringSubmatch(lines[j]); m != nil && m[1] != "Examples" && m[1] != "Scenarios" {
				return j
			}
		}
		return len(lines)
	}
	trim := func(block []string) []string {
		for len(block) > 0 && strings.TrimSpace(block[len(block)-1]) == "" {
			block = block[:len(block)-1]
		}
		return block
	}

	for i := 0; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
			continue
		case strings.HasPrefix(t, "@"):
			for _, f := range strings.Fields(t) {
				if strings.HasPrefix(f, "#") {
					break
				}
				pending = append(pending, f)
			}
			continue
		}
		if m := gherkinBlockRe.FindStringSubmatch(lines[i]); m != nil {
			switch m[1] {
			case "Feature":
				featureTags, pending = pending, nil
			case "Rule":
				ruleTags, pending = pending, nil
				inRule = true
				background = bgFeature // a Background of another Rule does not count here
			case "Background":
				end := blockEnd(i)
				block := trim(lines[i:end])
				if inRule {
					// The Background of the feature comes first, then the one of the Rule.
					background = append(append([]string{}, bgFeature...), block...)
				} else {
					bgFeature = block
					background = block
				}
				i = end - 1
			}
			continue
		}
		if m := gherkinScenarioRe.FindStringSubmatch(lines[i]); m != nil {
			end := blockEnd(i)
			body := trim(lines[i:end])
			tags := append(append(append([]string{}, featureTags...), ruleTags...), pending...)
			// The tag lines just above the scenario are part of its code.
			first := i
			for first > 0 && strings.HasPrefix(strings.TrimSpace(lines[first-1]), "@") {
				first--
			}
			var code []string
			if len(background) > 0 {
				code = append(append(code, background...), "")
			}
			code = append(code, lines[first:i]...)
			code = append(code, body...)
			out = append(out, gherkinScenario{
				Line: i + 1, Title: strings.TrimSpace(m[2]), Tags: tags,
				Code:       strings.Join(dedent(code), "\n"),
				Background: backgroundLines(background),
				Steps:      gherkinSteps(body),
			})
			pending = nil
			i = end - 1
		}
	}
	return out
}

// dedent takes away the indent that all lines have.
func dedent(lines []string) []string {
	least := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		in := len(l) - len(strings.TrimLeft(l, " \t"))
		if least < 0 || in < least {
			least = in
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if len(l) >= least && least > 0 {
			out[i] = l[least:]
		} else {
			out[i] = strings.TrimLeft(l, " \t")
		}
	}
	return out
}

// gherkinSteps maps the step lines of a scenario to testgem steps. Tables, doc
// strings, comments and the Examples of an outline are not steps.
func gherkinSteps(lines []string) []api.CodeStep {
	steps := []api.CodeStep{}
	inThen, inDoc := false, false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, `"""`) || strings.HasPrefix(t, "```") {
			inDoc = !inDoc
			continue
		}
		if inDoc {
			continue
		}
		if m := gherkinBlockRe.FindStringSubmatch(l); m != nil && (m[1] == "Examples" || m[1] == "Scenarios") {
			break
		}
		m := gherkinStepRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		word, text := m[1], strings.TrimSpace(m[2])
		addExpected := func() {
			last := &steps[len(steps)-1]
			if last.Expected != "" {
				last.Expected += "\n"
			}
			last.Expected += text
			last.Lines = append(last.Lines, t)
		}
		switch {
		case word == "Given" || word == "When":
			steps = append(steps, api.CodeStep{Action: text, Lines: []string{t}})
			inThen = false
		case word == "Then":
			// A Then with no step before it is a step with an empty action.
			if !inThen && len(steps) == 0 {
				steps = append(steps, api.CodeStep{Lines: []string{}})
			}
			addExpected()
			inThen = true
		default: // And, But, *
			if inThen {
				addExpected()
			} else {
				steps = append(steps, api.CodeStep{Action: text, Lines: []string{t}})
			}
		}
	}
	return steps
}

// backgroundLines gives the step lines of a Background, with their words.
// Tables, doc strings and comments are not step lines.
func backgroundLines(lines []string) []string {
	out := []string{}
	inDoc := false
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, `"""`) || strings.HasPrefix(t, "```") {
			inDoc = !inDoc
			continue
		}
		if !inDoc && gherkinStepRe.MatchString(l) {
			out = append(out, t)
		}
	}
	return out
}

// gherkinText gives a Gherkin step line without its word ("Given", "And" …).
func gherkinText(line string) string {
	if m := gherkinStepRe.FindStringSubmatch(line); m != nil {
		return strings.TrimSpace(m[2])
	}
	return strings.TrimSpace(line)
}

// ---- The compare -----------------------------------------------------------

var (
	gherkinParamRe  = regexp.MustCompile(`<([^<>\s]+)>`)
	templateParamRe = regexp.MustCompile(`\$\{\s*([^{}\s]+)\s*\}`)
	spacesRe        = regexp.MustCompile(`\s+`)
	quoteReplacer   = strings.NewReplacer(`"`, "'", "`", "'", "“", "'", "”", "'", "‘", "'", "’", "'")
)

// normCodeStep makes a step text ready for the compare. These differences do not
// count: upper and lower case, spaces, the kind of quote, the punctuation at
// the end, the form of a parameter (<name> in Gherkin, ${name} in a template
// string, {name} in testgem), the brackets of a mention of a definition
// ([[Simple product]] in testgem is "Simple product" in the test), and a colon
// before a space ([[Product: Simple product]] is "product Simple product").
func normCodeStep(s string) string {
	s = mentionRe.ReplaceAllString(s, "$1")
	s = gherkinParamRe.ReplaceAllString(s, "{$1}")
	s = templateParamRe.ReplaceAllString(s, "{$1}")
	s = quoteReplacer.Replace(strings.ToLower(s))
	s = strings.TrimSpace(spacesRe.ReplaceAllString(s, " "))
	s = strings.ReplaceAll(s, ": ", " ")
	return strings.TrimRight(s, ".!?:;, ")
}

// normLines makes each line of an expected result ready for the compare.
// Empty lines do not count.
func normLines(s string) []string {
	out := []string{}
	for _, l := range strings.Split(s, "\n") {
		if l = normCodeStep(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// compareSteps gives the steps of a case for the compare with its test. A
// shared step is one step, with its title as the action: a test calls it as
// one step (a helper in one test.step, one Gherkin line), and its lines can
// be many and detailed. The shared steps must be attached (attachShared).
func compareSteps(steps []api.Step) []api.CodeStep {
	out := []api.CodeStep{}
	for _, st := range steps {
		if st.Kind == api.StepShared {
			step := api.CodeStep{}
			if st.SharedNumber != nil {
				step.SharedNumber = *st.SharedNumber
			}
			if st.Shared != nil {
				step.Action = st.Shared.Title
			}
			out = append(out, step)
			continue
		}
		out = append(out, api.CodeStep{Action: st.Action, Expected: st.Expected})
	}
	return out
}

// flatSteps gives the steps of a case with each shared step written out, for
// the text of an embedding. The shared steps must be attached (attachShared).
func flatSteps(steps []api.Step) []api.CodeStep {
	out := []api.CodeStep{}
	for _, st := range steps {
		if st.Kind == api.StepShared && st.Shared != nil {
			for _, l := range st.Shared.Steps {
				out = append(out, api.CodeStep{Action: l.Action, Expected: l.Expected})
			}
			continue
		}
		out = append(out, api.CodeStep{Action: st.Action, Expected: st.Expected})
	}
	return out
}

// casePre is a precondition of a case for the compare: its text, and the
// name of its folder when it comes from a folder.
type casePre struct {
	Text   string
	Folder string
}

// sameStep says if a step of the case (a) and a step of the code (b) have
// the same words. A Gherkin step also compares the expected result, but not
// for a shared step: it has no one expected result, its lines hold the checks.
func sameStep(kind string, a, b api.CodeStep) bool {
	if normCodeStep(a.Action) != normCodeStep(b.Action) {
		return false
	}
	// A shared step always has a title: a step with no action is never one.
	return kind != "gherkin" || (a.SharedNumber != 0 && a.Action != "") || strings.Join(normLines(a.Expected), "\n") == strings.Join(normLines(b.Expected), "\n")
}

// alignSteps puts the steps of the case next to the steps of the code. The
// steps with the same words stay in their order (the longest common list).
// Between two such steps, the steps that differ are put together in order,
// and a step that one side has more shows alone. So one new step makes one
// row that differs, not a row for each step after it. All rows are the same
// only when the two lists are the same at each place.
func alignSteps(kind string, testgem, code []api.CodeStep) []api.CodeRow {
	n, m := len(testgem), len(code)
	// lcs[i][j]: the length of the common list of testgem[i:] and code[j:].
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if sameStep(kind, testgem[i], code[j]) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	rows := []api.CodeRow{}
	var onlyCase, onlyCode []*api.CodeStep
	flush := func() {
		for k := 0; k < max(len(onlyCase), len(onlyCode)); k++ {
			var row api.CodeRow
			if k < len(onlyCase) {
				row.Case = onlyCase[k]
			}
			if k < len(onlyCode) {
				row.Code = onlyCode[k]
			}
			rows = append(rows, row)
		}
		onlyCase, onlyCode = nil, nil
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && sameStep(kind, testgem[i], code[j]) && lcs[i][j] == lcs[i+1][j+1]+1:
			flush()
			rows = append(rows, api.CodeRow{Case: &testgem[i], Code: &code[j], Same: true})
			i, j = i+1, j+1
		case j >= m || (i < n && lcs[i+1][j] >= lcs[i][j+1]):
			onlyCase = append(onlyCase, &testgem[i])
			i++
		default:
			onlyCode = append(onlyCode, &code[j])
			j++
		}
	}
	flush()
	for k := range rows {
		rows[k].Place = k + 1
	}
	return rows
}

// comparePre puts the preconditions of the case next to the lines of the
// Background. The order does not count: each line must have the words of one
// precondition. The rows follow the order of the Background; a precondition
// that no line has comes last. A line matches a precondition of a folder
// before an own precondition of the case, as in preFromBackground: an own
// precondition with the words of a folder one repeats it, and "Update the case
// from the code" can take it out (it never changes a folder).
func comparePre(pre []casePre, background []string) []api.CodeRow {
	used := make([]bool, len(pre))
	rows := []api.CodeRow{}
	match := func(text string, fromFolder bool) int {
		for k, p := range pre {
			if !used[k] && (p.Folder != "") == fromFolder && normCodeStep(p.Text) == normCodeStep(text) {
				return k
			}
		}
		return -1
	}
	for _, l := range background {
		text := gherkinText(l)
		row := api.CodeRow{Code: &api.CodeStep{Action: text}}
		k := match(text, true)
		if k < 0 {
			k = match(text, false)
		}
		if k >= 0 {
			used[k] = true
			row.Case, row.Folder, row.Same = &api.CodeStep{Action: pre[k].Text}, pre[k].Folder, true
		}
		rows = append(rows, row)
	}
	for k, p := range pre {
		if !used[k] {
			rows = append(rows, api.CodeRow{Case: &api.CodeStep{Action: p.Text}, Folder: p.Folder})
		}
	}
	for k := range rows {
		rows[k].Place = k + 1
	}
	return rows
}

// codeDiff compares a case with its test. A Playwright test has no
// Background, so only its steps count.
func codeDiff(kind string, pre []casePre, testgem []api.CodeStep, background []string, code []api.CodeStep) (preRows, stepRows []api.CodeRow) {
	if kind == "gherkin" {
		preRows = comparePre(pre, background)
	} else {
		preRows = []api.CodeRow{}
	}
	return preRows, alignSteps(kind, testgem, code)
}

// ownPreDiffers says if the own preconditions of the case must change to
// follow the Background: a line with no precondition, or an own precondition
// with no line.
func ownPreDiffers(preRows []api.CodeRow) bool {
	for _, r := range preRows {
		if !r.Same && (r.Case == nil || r.Folder == "") {
			return true
		}
	}
	return false
}

// folderPreGaps names each precondition of a folder that has no line in the
// Background. "Update the case from the code" never changes a folder, so it
// cannot fix these.
func folderPreGaps(preRows []api.CodeRow) []string {
	out := []string{}
	for _, r := range preRows {
		if !r.Same && r.Case != nil && r.Folder != "" {
			out = append(out, fmt.Sprintf("%q of the folder %s", r.Case.Action, r.Folder))
		}
	}
	return out
}

// folderOnlyMessage says why an update from the code cannot help when the
// only differences are preconditions of folders.
func folderOnlyMessage(gaps []string) string {
	return fmt.Sprintf("The only difference is in the preconditions of a folder: the Background has no line for %s. "+
		"An update from the code never changes a folder. Change the preconditions of the folder, or add the line to the Background.",
		strings.Join(gaps, ", "))
}

func allSame(rows ...[]api.CodeRow) bool {
	for _, list := range rows {
		for _, r := range list {
			if !r.Same {
				return false
			}
		}
	}
	return true
}

// sameWords says if the test has the words of the case: each step of the
// code has the words of the step of the case at its place, and for a Gherkin
// scenario each line of the Background has a precondition. A test with no
// steps has no words to compare.
func sameWords(kind string, pre []casePre, testgem []api.CodeStep, background []string, code []api.CodeStep) bool {
	return len(code) > 0 && allSame(codeDiff(kind, pre, testgem, background, code))
}

// modelCode cuts the code of a test at 150 lines for the text for the model,
// so that one test cannot fill the request.
func modelCode(code string) string {
	lines := strings.Split(code, "\n")
	if len(lines) <= 150 {
		return code
	}
	return strings.Join(lines[:150], "\n") + "\n// (testgem cut the code here: the test is longer than 150 lines)"
}
