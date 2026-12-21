package server

// The case tags of a Playwright test that the code holds in a variable.
//
// A test in a loop often takes its tag from the row of a table:
//
//	const roles = [{ user: 'admin', caseTag: '@KEY-TC1-1' }, { user: 'shop', caseTag: '@KEY-TC1-5' }]
//	for (const { user, caseTag } of roles) {
//	  test(`${user} sees the price`, { tag: ['@smoke', caseTag] }, async () => {})
//	}
//
// testgem follows each name in the tag option of a test to the loop around
// the test that declares it, then to the table of that loop, and reads the
// tags in that field of each row. The table is in the loop itself
// ([…].forEach(…)) or in a const of the same file that does not change. A name that it cannot follow
// that way links nothing: a wrong link is worse than no link (a report still
// links the test). A const with a tag (const TAG = '@KEY-TC1') counts too.

import (
	"regexp"
	"slices"
	"strings"
)

// jsBrackets gives, for each bracket ( [ { of the code (not in a string, a
// comment or a regex), the index of the bracket that closes it.
func jsBrackets(s string) map[int]int {
	out := map[int]int{}
	stack := []int{}
	for i := 0; i < len(s); {
		if j := skipComment(s, i); j != i {
			i = j
			continue
		}
		switch c := s[i]; {
		case c == '\'' || c == '"' || c == '`':
			i = skipString(s, i)
			continue
		case c == '/' && regexAt(s, i):
			i = skipRegex(s, i)
			continue
		case c == '(' || c == '[' || c == '{':
			stack = append(stack, i)
		case c == ')' || c == ']' || c == '}':
			if n := len(stack); n > 0 {
				out[stack[n-1]] = i
				stack = stack[:n-1]
			}
		}
		i++
	}
	return out
}

// span is a part of the code: from start to end (not included).
type span struct{ start, end int }

// splitTop splits the code from start to end at each comma that is not inside
// a bracket, a string or a comment, and trims the spaces of each part. An
// empty part (after a last comma) is left out.
func splitTop(s string, start, end int, pairs map[int]int) []span {
	out := []span{}
	add := func(a, b int) {
		for a < b && isSpace(s[a]) {
			a++
		}
		for b > a && isSpace(s[b-1]) {
			b--
		}
		if a < b {
			out = append(out, span{a, b})
		}
	}
	from := start
	for i := start; i < end; {
		if j := skipComment(s, i); j != i {
			i = j
			continue
		}
		switch c := s[i]; {
		case c == '\'' || c == '"' || c == '`':
			i = skipString(s, i)
			continue
		case c == '/' && regexAt(s, i):
			i = skipRegex(s, i)
			continue
		case c == ',':
			add(from, i)
			from = i + 1
		default:
			if close, ok := pairs[i]; ok && close < end {
				i = close + 1
				continue
			}
		}
		i++
	}
	add(from, end)
	return out
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

var (
	identRe      = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	identAnyRe   = regexp.MustCompile(`[A-Za-z_$][\w$]*`)
	memberRe     = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\.([A-Za-z_$][\w$]*)$`)
	forOfRe      = regexp.MustCompile(`\bfor\s*\(\s*(?:const|let|var)\s`)
	eachCallRe   = regexp.MustCompile(`\.(?:forEach|map|flatMap)\s*\(`)
	arrowParamRe = regexp.MustCompile(`^(?:async\s*)?(?:function\s*[\w$]*\s*)?`)
	declRe       = regexp.MustCompile(`\b(const|let|var)\s+`)
	declValueRe  = regexp.MustCompile(`^\s*(?::[^=;,]+)?=\s*`)
	importRe     = regexp.MustCompile(`\bimport\s+([^;'"]*?)\s+from\s*['"]`)
	forDeclRe    = regexp.MustCompile(`^\s*(?:const|let|var)\s+`)
	forDeclEndRe = regexp.MustCompile(`\s(?:of|in)\s|=|;`)
)

// tagLoop is a loop around tests: the code of its body, the pattern of each
// row, the names that the pattern declares (the name, and the field of the row
// that it holds: "" for the whole row; nil: a pattern that testgem does not
// read), and the code of its table.
type tagLoop struct {
	body  span
	pat   span
	names map[string]string
	from  span
}

// jsDecl is a name that a const, let, var or import of the file declares:
// the bracket of the block that holds it (-1: the file), and the start of the
// value of a plain const NAME = … (else -1).
type jsDecl struct {
	name     string
	scope    int
	value    int
	exported bool
}

// jsCode is the code of a test file, with what testgem needs to follow a name
// to the place that declares it.
type jsCode struct {
	s     string
	pairs map[int]int
	opens map[int]int // the bracket that a closing bracket closes
	loops []tagLoop
	decls []jsDecl
}

func newJSCode(s string, pairs map[int]int) *jsCode {
	c := &jsCode{s: s, pairs: pairs, opens: make(map[int]int, len(pairs))}
	for o, cl := range pairs {
		c.opens[cl] = o
	}
	c.loops = tagLoops(s, pairs)
	for _, m := range declRe.FindAllStringSubmatchIndex(s, -1) {
		at := m[1]
		exported := strings.HasSuffix(strings.TrimRight(s[:m[0]], " \t"), "export")
		scope := c.blockOf(m[0])
		if cl, ok := pairs[at]; ok && (s[at] == '{' || s[at] == '[') {
			for _, n := range patternNames(s[at : cl+1]) {
				c.decls = append(c.decls, jsDecl{name: n, scope: scope, value: -1, exported: exported})
			}
			continue
		}
		end := at
		for end < len(s) && isIdent(s[end]) && s[end] != '.' {
			end++
		}
		if end == at {
			continue
		}
		d := jsDecl{name: s[at:end], scope: scope, value: -1, exported: exported}
		if v := declValueRe.FindStringIndex(s[end:]); v != nil && s[m[2]:m[3]] == "const" {
			d.value = end + v[1]
		}
		c.decls = append(c.decls, d)
	}
	for _, m := range importRe.FindAllStringSubmatchIndex(s, -1) {
		for _, n := range identAnyRe.FindAllString(s[m[2]:m[3]], -1) {
			c.decls = append(c.decls, jsDecl{name: n, scope: -1, value: -1})
		}
	}
	return c
}

// blockOf gives the innermost bracket around the index, or -1.
func (c *jsCode) blockOf(at int) int {
	best := -1
	for o, cl := range c.pairs {
		if o < at && at < cl && o > best {
			best = o
		}
	}
	return best
}

// patternNames gives the names that a pattern or a list of parameters
// declares: each name that is not a key (a: …) or a member (x.a).
func patternNames(text string) []string {
	out := []string{}
	for _, m := range identAnyRe.FindAllStringIndex(text, -1) {
		before := strings.TrimRight(text[:m[0]], " \t\r\n")
		after := strings.TrimLeft(text[m[1]:], " \t\r\n")
		if m[0] > 0 && (isIdent(text[m[0]-1]) && text[m[0]-1] != '.') {
			continue // a part of a longer word, for example a number
		}
		if strings.HasSuffix(before, ".") || strings.HasPrefix(after, ":") {
			continue
		}
		out = append(out, text[m[0]:m[1]])
	}
	return out
}

// head gives the code that declares names for the bracket o around the index
// u: the parameters of a function (its body, or a function in the arguments
// of a call), or the head of a for or catch. ok is false for other brackets.
func (c *jsCode) head(o, u int) (h span, isFor, ok bool) {
	s := c.s
	back := func(j int) int {
		for j >= 0 && isSpace(s[j]) {
			j--
		}
		return j
	}
	if s[o] == '{' {
		j := back(o - 1)
		if j >= 1 && s[j-1:j+1] == "=>" {
			j = back(j - 2)
			if j >= 0 && s[j] == ')' {
				if open, ok := c.opens[j]; ok {
					return span{open, j + 1}, false, true
				}
				return span{}, false, false
			}
			k := j
			for k >= 0 && isIdent(s[k]) && s[k] != '.' {
				k--
			}
			if k < j {
				return span{k + 1, j + 1}, false, true
			}
			return span{}, false, false
		}
		if j < 0 || s[j] != ')' {
			return span{}, false, false
		}
		open, ok := c.opens[j]
		if !ok {
			return span{}, false, false
		}
		k := back(open - 1)
		w := k
		for w >= 0 && isIdent(s[w]) && s[w] != '.' {
			w--
		}
		switch s[w+1 : k+1] {
		case "if", "while", "switch", "with":
			return span{}, false, false
		case "for":
			return span{open, j + 1}, true, true
		}
		return span{open, j + 1}, false, true
	}
	if s[o] != '(' {
		return span{}, false, false
	}
	for _, a := range splitTop(s, o+1, c.pairs[o], c.pairs) {
		if a.start > u || u >= a.end {
			continue
		}
		k := a.start
		if strings.HasPrefix(s[k:a.end], "async") {
			k += len("async")
			for k < a.end && isSpace(s[k]) {
				k++
			}
		}
		end := k
		if s[k] == '(' {
			cl, ok := c.pairs[k]
			if !ok {
				return span{}, false, false
			}
			end = cl + 1
		} else {
			for end < a.end && isIdent(s[end]) && s[end] != '.' {
				end++
			}
		}
		if end > k && strings.HasPrefix(strings.TrimLeft(s[end:a.end], " \t\r\n"), "=>") {
			return span{k, end}, false, true
		}
	}
	return span{}, false, false
}

// headNames gives the names that a head declares.
func (c *jsCode) headNames(h span, isFor bool) []string {
	text := c.s[h.start+1 : h.end-1]
	if c.s[h.start] != '(' {
		text = c.s[h.start:h.end] // the one parameter of an arrow function
	}
	if isFor {
		m := forDeclRe.FindStringIndex(text)
		if m == nil {
			return nil
		}
		text = text[m[1]:]
		if e := forDeclEndRe.FindStringIndex(text); e != nil {
			text = text[:e[0]]
		}
	}
	return patternNames(text)
}

// resolve finds what declares the name for the code at the index u: the
// closest of the loops, the functions, the heads of a for or catch, and the
// declarations around it. It gives the loop (an index of loops) or the
// declaration (an index of decls), or ok false: nothing declares the name, two
// things in the same block do, or the closest is a thing that testgem does not
// follow (a parameter, a pattern that it does not read).
func (c *jsCode) resolve(name string, u int) (loop, decl int, ok bool) {
	best, tie := -2, false
	loop, decl = -1, -1
	consider := func(scope, l, d int) {
		switch {
		case scope > best:
			best, tie, loop, decl = scope, false, l, d
		case scope == best:
			tie = true
		}
	}
	for i, lp := range c.loops {
		if lp.body.start > u || u >= lp.body.end {
			continue
		}
		if lp.names != nil {
			if _, has := lp.names[name]; has {
				consider(lp.body.start, i, -1)
			}
		} else if slices.Contains(patternNames(c.s[lp.pat.start:lp.pat.end]), name) {
			consider(lp.body.start, -1, -1)
		}
	}
	for o, cl := range c.pairs {
		if o >= u || u >= cl {
			continue
		}
		h, isFor, has := c.head(o, u)
		if !has {
			continue
		}
		if !c.ofLoop(h) && slices.Contains(c.headNames(h, isFor), name) {
			consider(o, -1, -1)
		}
	}
	// A function of one expression right before the call: tag => test(…).
	k := u
	for k > 0 && isIdent(c.s[k-1]) {
		k--
	}
	j := k - 1
	for j >= 0 && isSpace(c.s[j]) {
		j--
	}
	if k < u && j >= 1 && c.s[j-1:j+1] == "=>" {
		j -= 2
		for j >= 0 && isSpace(c.s[j]) {
			j--
		}
		h := span{j + 1, j + 1}
		if j >= 0 && c.s[j] == ')' {
			if open, ok := c.opens[j]; ok {
				h.start = open
			}
		} else {
			for h.start > 0 && isIdent(c.s[h.start-1]) && c.s[h.start-1] != '.' {
				h.start--
			}
		}
		if h.start < h.end && !c.ofLoop(h) && slices.Contains(c.headNames(h, false), name) {
			consider(h.start, -1, -1)
		}
	}
	n := 0
	for i, d := range c.decls {
		if d.name != name {
			continue
		}
		n++
		if d.scope == -1 || (d.scope < u && u < c.pairs[d.scope]) {
			consider(d.scope, -1, i)
		}
	}
	if best == -2 || tie || (loop < 0 && decl < 0) || (decl >= 0 && n != 1) {
		return -1, -1, false
	}
	return loop, decl, true
}

// ofLoop says if the head holds the pattern of a loop: the loop gives the
// names of it.
func (c *jsCode) ofLoop(h span) bool {
	for _, lp := range c.loops {
		if h.start <= lp.pat.start && lp.pat.end <= h.end {
			return true
		}
	}
	return false
}

// changed says if the code of the file can change the array of the name
// after it is declared: an element set, or a call that adds or removes one.
func (c *jsCode) changed(name string) bool {
	q := regexp.QuoteMeta(name)
	re := regexp.MustCompile(`\b` + q + `\s*(?:\.\s*(?:push|unshift|splice|pop|shift|fill|copyWithin)\s*\(|\.\s*length\s*=[^=]|\[[^\]]*\](?:\s*\.\s*[\w$]+)*\s*(?:=[^=]|\+\+|--|[-+*/]=))|\bObject\.assign\s*\(\s*` + q + `\b`)
	return re.MatchString(c.s)
}

// constArray gives the start of the array of a const declaration that does
// not change: the file does not export it and does not change it. Else -1.
func (c *jsCode) constArray(d int) int {
	dl := c.decls[d]
	if dl.value < 0 || c.s[dl.value] != '[' || dl.exported || c.changed(dl.name) {
		return -1
	}
	if _, ok := c.pairs[dl.value]; !ok {
		return -1
	}
	return dl.value
}

// loopNames reads the names of the pattern of a loop: a name (the whole row),
// or { a, b: c, d = 1 } (c holds the field b). Other forms give nil.
func loopNames(s string, p span, pairs map[int]int) map[string]string {
	text := s[p.start:p.end]
	if identRe.MatchString(text) {
		return map[string]string{text: ""}
	}
	if text == "" || s[p.start] != '{' || pairs[p.start] != p.end-1 {
		return nil
	}
	out := map[string]string{}
	for _, part := range splitTop(s, p.start+1, p.end-1, pairs) {
		el := s[part.start:part.end]
		if strings.HasPrefix(el, "...") {
			continue // the rest of the row: no field
		}
		if eq := strings.IndexByte(el, '='); eq >= 0 {
			el = strings.TrimSpace(el[:eq]) // a default value
		}
		field, name := el, el
		if colon := strings.IndexByte(el, ':'); colon >= 0 {
			field, name = strings.Trim(strings.TrimSpace(el[:colon]), `'"`), strings.TrimSpace(el[colon+1:])
		}
		if !identRe.MatchString(field) || !identRe.MatchString(name) {
			return nil
		}
		out[name] = field
	}
	return out
}

// tagLoops gives the loops of the code: for (… of …) and the calls forEach,
// map and flatMap with a function.
func tagLoops(s string, pairs map[int]int) []tagLoop {
	out := []tagLoop{}
	for _, m := range forOfRe.FindAllStringIndex(s, -1) {
		open := strings.IndexByte(s[m[0]:], '(') + m[0]
		close, ok := pairs[open]
		if !ok {
			continue
		}
		head := m[1]
		for head < close && isSpace(s[head]) {
			head++
		}
		// The pattern: a name, or { … } or [ … ] with its own brackets.
		pat := span{head, head}
		if s[head] == '{' || s[head] == '[' {
			end, ok := pairs[head]
			if !ok || end > close {
				continue
			}
			pat.end = end + 1
		} else {
			for pat.end < close && (isIdent(s[pat.end]) && s[pat.end] != '.') {
				pat.end++
			}
		}
		rest := strings.TrimLeft(s[pat.end:close], " \t\r\n")
		if !strings.HasPrefix(rest, "of") || len(rest) < 3 || !isSpace(rest[2]) {
			continue
		}
		from := close - len(rest) + 2
		for from < close && isSpace(s[from]) {
			from++
		}
		end := close
		for end > from && isSpace(s[end-1]) {
			end--
		}
		// The body: a block, or the one statement after it.
		b := close + 1
		for b < len(s) && isSpace(s[b]) {
			b++
		}
		body := span{b, b}
		if end, ok := pairs[b]; ok && s[b] == '{' {
			body.end = end
		} else if nl := strings.IndexByte(s[b:], '('); nl >= 0 {
			if end, ok := pairs[b+nl]; ok {
				body.end = end
			}
		}
		out = append(out, tagLoop{body: body, pat: pat, names: loopNames(s, pat, pairs), from: span{from, end}})
	}
	for _, m := range eachCallRe.FindAllStringIndex(s, -1) {
		open := m[1] - 1
		close, ok := pairs[open]
		if !ok {
			continue
		}
		// The receiver: an array right before the call, or a name.
		r := m[0]
		from := span{r, r}
		if r > 0 && s[r-1] == ']' {
			for o, c := range pairs {
				if c == r-1 && s[o] == '[' {
					from.start = o
					break
				}
			}
		} else {
			a := r
			for a > 0 && isIdent(s[a-1]) && s[a-1] != '.' {
				a--
			}
			if a == 0 || s[a-1] != '.' {
				from.start = a
			}
		}
		// The function: (pattern, …) => …, pattern => …, or function (pattern, …) { … }.
		fn := open + 1
		for fn < close && isSpace(s[fn]) {
			fn++
		}
		fn += len(arrowParamRe.FindString(s[fn:close]))
		var pat span
		if s[fn] == '(' {
			end, ok := pairs[fn]
			if !ok {
				continue
			}
			params := splitTop(s, fn+1, end, pairs)
			if len(params) == 0 {
				continue
			}
			pat = params[0]
		} else {
			pat = span{fn, fn}
			for pat.end < close && isIdent(s[pat.end]) && s[pat.end] != '.' {
				pat.end++
			}
			if !strings.HasPrefix(strings.TrimLeft(s[pat.end:close], " \t\r\n"), "=>") {
				continue
			}
		}
		out = append(out, tagLoop{body: span{open, close}, pat: pat, names: loopNames(s, pat, pairs), from: from})
	}
	return out
}

// tableOf gives the start of the array of the table of the loop: an array in
// the loop, or a const of the file that does not change (constArray). Else -1.
func (c *jsCode) tableOf(lp tagLoop) int {
	s := c.s
	if lp.from.start >= lp.from.end {
		return -1
	}
	if s[lp.from.start] == '[' && c.pairs[lp.from.start] == lp.from.end-1 {
		return lp.from.start
	}
	name := s[lp.from.start:lp.from.end]
	if !identRe.MatchString(name) {
		return -1 // a call or a part of another value: testgem does not follow it
	}
	_, d, ok := c.resolve(name, lp.from.start)
	if !ok || d < 0 {
		return -1
	}
	return c.constArray(d)
}

// fieldTags gives the tags in the field of each row of the array that starts
// at table, one list for each row: a string, or an array of strings. ok is
// false when a row can hold tags that testgem cannot read: a row that is no
// object, a spread, a computed key, or a field with another value.
func fieldTags(s string, table int, field string, pairs map[int]int) (rows [][]string, ok bool) {
	for _, row := range splitTop(s, table+1, pairs[table], pairs) {
		if s[row.start] != '{' || pairs[row.start] != row.end-1 {
			return nil, false
		}
		tags := []string{}
		for _, part := range splitTop(s, row.start+1, row.end-1, pairs) {
			text := s[part.start:part.end]
			if strings.HasPrefix(text, "...") || strings.HasPrefix(text, "[") || text == field {
				return nil, false
			}
			colon := -1
			for i := part.start; i < part.end; i++ {
				if c := s[i]; c == ':' {
					colon = i
					break
				} else if !isIdent(c) && c != '\'' && c != '"' && !isSpace(c) {
					break
				}
			}
			if colon < 0 || strings.Trim(strings.TrimSpace(s[part.start:colon]), `'"`) != field {
				continue
			}
			got, ok := stringsOf(s, span{colon + 1, part.end}, pairs)
			if !ok {
				return nil, false
			}
			tags = append(tags, got...)
		}
		rows = append(rows, tags)
	}
	return rows, true
}

// plainString gives the string that starts at i and ends at end, when it is
// one plain string: no ${…} part.
func plainString(s string, i, end int) (string, bool) {
	t, ok := stringAt(s, i)
	if !ok || skipString(s, i) != end || (s[i] == '`' && strings.Contains(s[i:end], "${")) {
		return "", false
	}
	return t, true
}

// stringsOf gives the value of the code when it is a string, or an array of
// strings (the strings of it). ok is false for any other value.
func stringsOf(s string, p span, pairs map[int]int) ([]string, bool) {
	for p.start < p.end && isSpace(s[p.start]) {
		p.start++
	}
	end := p.end
	for end > p.start && (isSpace(s[end-1]) || s[end-1] == ';') {
		end--
	}
	if p.start >= end {
		return nil, false
	}
	if s[p.start] == '[' {
		if pairs[p.start] != end-1 {
			return nil, false
		}
		out := []string{}
		for _, el := range splitTop(s, p.start+1, pairs[p.start], pairs) {
			t, ok := plainString(s, el.start, el.end)
			if !ok {
				return nil, false
			}
			out = append(out, t)
		}
		return out, true
	}
	if t, ok := plainString(s, p.start, end); ok {
		return []string{t}, true
	}
	return nil, false
}

// constTags gives the tags of a const declaration: a string, or an array of
// strings that does not change.
func (c *jsCode) constTags(d int) []string {
	dl := c.decls[d]
	if dl.value < 0 {
		return nil
	}
	at := dl.value
	end := at
	if c.s[at] == '[' {
		if c.constArray(d) < 0 {
			return nil
		}
		end = c.pairs[at] + 1
	} else if c.s[at] == '\'' || c.s[at] == '"' || c.s[at] == '`' {
		end = skipString(c.s, at)
	}
	if end == at {
		return nil
	}
	tags, _ := stringsOf(c.s, span{at, end}, c.pairs)
	return tags
}

// callHead gives the end of the head of a call (its title and options): the
// start of its first argument that is a function, or the closing bracket.
func callHead(s string, open int, pairs map[int]int) int {
	close := pairs[open]
	for _, a := range splitTop(s, open+1, close, pairs) {
		arg := s[a.start:a.end]
		if strings.HasPrefix(arg, "async") || strings.HasPrefix(arg, "function") || strings.Contains(arg, "=>") {
			return a.start
		}
	}
	return close
}

// tagOption gives the parts of the tag option of the call: each element of
// the array, or the one value.
func tagOption(s string, open int, pairs map[int]int) []span {
	close, ok := pairs[open]
	if !ok {
		return nil
	}
	args := splitTop(s, open+1, close, pairs)
	if len(args) < 2 || s[args[1].start] != '{' {
		return nil
	}
	opts := args[1]
	for _, part := range splitTop(s, opts.start+1, opts.end-1, pairs) {
		if s[part.start:part.end] == "tag" {
			return []span{part} // { tag }: the variable tag
		}
		key := part.start
		for key < part.end && s[key] != ':' {
			key++
		}
		if key == part.end || strings.Trim(strings.TrimSpace(s[part.start:key]), `'"`) != "tag" {
			continue
		}
		v := key + 1
		for v < part.end && isSpace(s[v]) {
			v++
		}
		if v < part.end && s[v] == '[' && pairs[v] == part.end-1 {
			return splitTop(s, v+1, part.end-1, pairs)
		}
		return []span{{v, part.end}}
	}
	return nil
}

// varTags gives, for the line of each test whose tag option names a variable
// (1-based, the line where the test starts), the tags of each test that the
// code makes there: one list for each row of the table of its loop (one list
// when no table gives a tag). A test whose table has a row that testgem
// cannot read gives nothing.
func varTags(s string, lines []string, pairs map[int]int) map[int][][]string {
	out := map[int][][]string{}
	var c *jsCode
	off := 0
	for i, l := range lines {
		lineStart := off
		off += len(l) + 1
		m := testStartRe.FindStringIndex(l)
		if m == nil {
			continue
		}
		open := lineStart + m[1] - 1
		fixed := []string{}
		byLoop := map[int][][]string{}
		order := []int{}
		bad, has := false, false
		for _, p := range tagOption(s, open, pairs) {
			el := strings.TrimPrefix(s[p.start:p.end], "...")
			name, field := el, ""
			if mm := memberRe.FindStringSubmatch(el); mm != nil {
				name, field = mm[1], mm[2]
			} else if !identRe.MatchString(el) {
				continue // a string (the line reader reads it), or code that testgem does not follow
			}
			if c == nil {
				c = newJSCode(s, pairs)
			}
			loop, decl, ok := c.resolve(name, open)
			switch {
			case !ok:
			case decl >= 0 && field == "":
				fixed = append(fixed, c.constTags(decl)...)
			case loop >= 0:
				lp := c.loops[loop]
				f := lp.names[name]
				if (field == "") == (f == "") {
					continue // the whole row, or a field of a field
				}
				if f == "" {
					f = field
				}
				table := c.tableOf(lp)
				if table < 0 {
					continue
				}
				rows, ok := fieldTags(s, table, f, pairs)
				if !ok {
					bad = true
					continue
				}
				if prev, seen := byLoop[loop]; seen {
					for r := range prev {
						prev[r] = append(prev[r], rows[r]...)
					}
				} else {
					byLoop[loop] = rows
					order = append(order, loop)
				}
			}
		}
		if bad {
			continue
		}
		// Each test that the loops make: the tags of all names, for one row of each table.
		tests := [][]string{fixed}
		for _, loop := range order {
			next := [][]string{}
			for _, t := range tests {
				for _, row := range byLoop[loop] {
					next = append(next, append(slices.Clone(t), row...))
				}
			}
			tests = next
		}
		for _, t := range tests {
			has = has || len(t) > 0
		}
		if has {
			out[i+1] = tests
		}
	}
	return out
}
