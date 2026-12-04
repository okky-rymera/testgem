package db

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// translate rewrites a query for PostgreSQL into a query for SQLite. It
// knows these forms of PostgreSQL, and nothing more:
//
//	x::int, x::bigint             cast(x as integer)
//	x::float, x::numeric          cast(x as real)
//	x::text, x::citext            cast(x as text)
//	x::jsonb, x::bool, x::timestamptz, …   x (SQLite has no such types)
//	x = any($1), x = any($1::text[])     x in (select value from json_each($1))
//	x + interval '7 days'         tg_add(x, 604800)
//	x + make_interval(days => $1) tg_add(x, ($1) * 86400)
//	a ilike b                     tg_ilike(a, b) (a and b can be chains
//	                              of "||": it binds closer than ilike)
//	extract(epoch from t)         the seconds since 1970 of the time t
//	jsonb_array_elements(x) as e(value)   json_each(x) as e
//	                              (each item of a JSON list is e.value in both)
//	for update, for update skip locked   (nothing: a transaction of SQLite
//	                              holds the write lock of the whole file)
//	greatest(…), least(…)         max(…), min(…)
//	array_agg, jsonb_agg          json_group_array
//	jsonb_build_object            json_object
//	jsonb_array_length, jsonb_typeof   json_array_length, json_type
//	bool_or, bool_and             max, min
//	clock_timestamp()             now()
//	update t x set, delete from t x where    update t as x set, …
//
// now() is a function of the connection (sqlite_funcs.go). A query with a form
// that is not in this list fails with an error that names the form, so a test
// on SQLite finds it. Such a query needs a form that both databases accept.
func translate(q string) (string, error) {
	if v, ok := cache.Load(q); ok {
		t := v.(translated)
		return t.sql, t.err
	}
	s, err := translateNew(q)
	cache.Store(q, translated{s, err})
	return s, err
}

type translated struct {
	sql string
	err error
}

var cache sync.Map

var (
	lockTableRe  = regexp.MustCompile(`(?is)^\s*lock\s+table\s+[\w, ]+(\s+in\s+[\w ]+\s+mode)?\s*;?\s*$`)
	forUpdateRe  = regexp.MustCompile(`(?i)\s+for\s+(no\s+key\s+)?update(\s+of\s+[\w\s,]+?)?(\s+skip\s+locked|\s+nowait)?\b`)
	anyRe        = regexp.MustCompile(`(?i)=\s*any\s*\(`)
	intervalRe   = regexp.MustCompile(`(?i)([+-])\s*interval\s*'([^']*)'`)
	makeIntRe    = regexp.MustCompile(`(?i)([+-])\s*make_interval\s*\(\s*(days|hours|mins|secs)\s*=>\s*`)
	castRe       = regexp.MustCompile(`::\s*([a-z_][a-z0-9_]*)(\s*\[\s*\])?`)
	returningRe  = regexp.MustCompile(`(?i)\breturning\b`)
	updAliasRe   = regexp.MustCompile(`(?i)\b(update|delete\s+from)\s+(\w+)\s+(\w+)\s+(set|where|returning)\b`)
	elemsRe      = regexp.MustCompile(`(?i)\bjsonb_array_elements\s*\(`)
	elemsAliasRe = regexp.MustCompile(`(?i)^\s+(as\s+)?(\w+)\s*\(\s*value\s*\)`)
	epochRe      = regexp.MustCompile(`(?i)\bextract\s*\(\s*epoch\s+from\s+`)
	ilikeRe      = regexp.MustCompile(`(?i)\s+ilike\s+`)
	arrayCastRe  = regexp.MustCompile(`::\s*[a-z_]+\s*\[\s*\]\s*$`)
	unsupportRe  = regexp.MustCompile(`(?i)\b(distinct\s+on|lateral|unnest|with\s+ordinality|jsonb_array_elements|jsonb_set|cardinality|array_length|date_trunc|generate_series|pg_advisory\w*|hashtext|similar\s+to|interval|make_interval|string_to_array|regexp_replace|to_char|extract)\b|@>|<@|&&|\s~\*?\s`)
	writeRe      = regexp.MustCompile(`(?i)\b(insert|update|delete|replace|create|drop|alter)\b`)
	intervalPart = regexp.MustCompile(`(?i)^\s*(\d+)\s*(week|day|hour|minute|min|second|sec)s?\b`)
	renames      = []struct{ from, to string }{
		{"greatest", "max"}, {"least", "min"},
		{"array_agg", "json_group_array"}, {"jsonb_agg", "json_group_array"},
		{"jsonb_build_object", "json_object"}, {"jsonb_array_length", "json_array_length"},
		{"jsonb_typeof", "json_type"},
		// A condition of SQLite is 1 or 0: the largest is 1 when one is true.
		{"bool_or", "max"}, {"bool_and", "min"},
		{"clock_timestamp", "now"},
	}
	renameRe = func() []*regexp.Regexp {
		var out []*regexp.Regexp
		for _, r := range renames {
			out = append(out, regexp.MustCompile(`(?i)\b`+r.from+`\s*\(`))
		}
		return out
	}()
)

func translateNew(q string) (string, error) {
	// A write transaction of SQLite holds the write lock of the whole file,
	// so "lock table" has nothing to do.
	if lockTableRe.MatchString(q) {
		return "select 1", nil
	}
	s := q
	// Each rule finds its first place in the text with the string literals
	// hidden, changes it, and looks again, until no place is left.
	s = replaceAll(s, forUpdateRe, func(s string, m []int) (string, error) {
		return s[:m[0]] + s[m[1]:], nil
	})
	var err error
	if s, err = replaceAllErr(s, anyRe, ruleAny); err != nil {
		return "", err
	}
	// The casts go first: the operand of an interval can have a cast
	// ("$1::timestamptz + interval '1 day'"), and the rule of the interval
	// reads one operand.
	if s, err = replaceAllErr(s, castRe, ruleCast); err != nil {
		return "", err
	}
	if s, err = replaceAllErr(s, intervalRe, ruleInterval); err != nil {
		return "", err
	}
	if s, err = replaceAllErr(s, makeIntRe, ruleMakeInterval); err != nil {
		return "", err
	}
	if s, err = replaceAllErr(s, elemsRe, ruleElems); err != nil {
		return "", err
	}
	if s, err = replaceAllErr(s, epochRe, ruleEpoch); err != nil {
		return "", err
	}
	// SQLite needs "as" before the short name of the table of an update or
	// a delete: "update runs as x set …".
	s = replaceAll(s, updAliasRe, func(s string, m []int) (string, error) {
		if strings.EqualFold(s[m[6]:m[7]], "as") {
			return s, nil
		}
		table, alias := s[m[4]:m[5]], s[m[6]:m[7]]
		rest := s[m[8]:]
		// In RETURNING, SQLite knows the name of the table, not its short name.
		if r := returningRe.FindStringIndex(mask(rest)); r != nil {
			aliasDot := regexp.MustCompile(`\b` + regexp.QuoteMeta(alias) + `\.`)
			rest = rest[:r[1]] + aliasDot.ReplaceAllString(rest[r[1]:], table+".")
		}
		return s[:m[0]] + s[m[2]:m[3]] + " " + table + " as " + alias + " " + rest, nil
	})
	if s, err = replaceAllErr(s, ilikeRe, ruleIlike); err != nil {
		return "", err
	}
	for i, re := range renameRe {
		to := renames[i].to
		s = replaceAll(s, re, func(s string, m []int) (string, error) {
			return s[:m[0]] + to + "(" + s[m[1]:], nil
		})
	}
	if m := unsupportRe.FindStringIndex(mask(s)); m != nil {
		return "", fmt.Errorf("sqlite: the query uses %q, which this program does not translate for SQLite: %s", strings.TrimSpace(s[m[0]:m[1]]), q)
	}
	return s, nil
}

// writes says if the query changes data, so that it must run on the write
// connection.
func writes(q string) bool { return writeRe.MatchString(mask(q)) }

func replaceAll(s string, re *regexp.Regexp, fn func(string, []int) (string, error)) string {
	out, _ := replaceAllErr(s, re, fn)
	return out
}

func replaceAllErr(s string, re *regexp.Regexp, fn func(string, []int) (string, error)) (string, error) {
	for range 1000 {
		m := re.FindStringSubmatchIndex(mask(s))
		if m == nil {
			return s, nil
		}
		next, err := fn(s, m)
		if err != nil {
			return "", err
		}
		s = next
	}
	return "", fmt.Errorf("sqlite: the query is too long to translate: %s", s)
}

// mask gives the text with the content of each string literal, quoted name
// and comment changed to spaces, so that a rule never matches inside them.
// The quotes stay, and the length stays.
func mask(s string) string {
	b := []byte(s)
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '\'' || b[i] == '"':
			q := b[i]
			j := i + 1
			for j < len(b) {
				if b[j] == q {
					if j+1 < len(b) && b[j+1] == q { // '' inside a literal
						b[j], b[j+1] = ' ', ' '
						j += 2
						continue
					}
					break
				}
				b[j] = ' '
				j++
			}
			i = j
		case b[i] == '-' && i+1 < len(b) && b[i+1] == '-':
			for i < len(b) && b[i] != '\n' {
				b[i] = ' '
				i++
			}
		}
	}
	return string(b)
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '.' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// operandBefore gives the start of the operand that ends just before end:
// a name, a parameter, a number, a string literal, or a part in brackets
// with the name of its function.
func operandBefore(s string, end int) (int, error) {
	m := mask(s)
	i := end
	for i > 0 && (m[i-1] == ' ' || m[i-1] == '\t' || m[i-1] == '\n') {
		i--
	}
	if i == 0 {
		return 0, fmt.Errorf("sqlite: no operand before position %d: %s", end, s)
	}
	switch m[i-1] {
	case ')':
		depth := 0
		j := i - 1
		for ; j >= 0; j-- {
			if m[j] == ')' {
				depth++
			} else if m[j] == '(' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if j < 0 {
			return 0, fmt.Errorf("sqlite: brackets do not match: %s", s)
		}
		for j > 0 && isIdentByte(m[j-1]) {
			j--
		}
		return j, nil
	case '\'':
		j := i - 2
		for j >= 0 && m[j] != '\'' {
			j--
		}
		if j < 0 {
			return 0, fmt.Errorf("sqlite: a string literal does not close: %s", s)
		}
		return j, nil
	}
	j := i
	for j > 0 && isIdentByte(m[j-1]) {
		j--
	}
	if j == i {
		return 0, fmt.Errorf("sqlite: no operand before position %d: %s", end, s)
	}
	return j, nil
}

// operandAfter gives the end of the operand that starts at or after start.
func operandAfter(s string, start int) (int, error) {
	m := mask(s)
	i := start
	for i < len(m) && (m[i] == ' ' || m[i] == '\t' || m[i] == '\n') {
		i++
	}
	if i >= len(m) {
		return 0, fmt.Errorf("sqlite: no operand after position %d: %s", start, s)
	}
	if m[i] == '\'' {
		j := i + 1
		for j < len(m) && m[j] != '\'' {
			j++
		}
		return j + 1, nil
	}
	j := i
	for j < len(m) && isIdentByte(m[j]) {
		j++
	}
	if j < len(m) && m[j] == '(' {
		return closeParen(m, j)
	}
	if j == i {
		return 0, fmt.Errorf("sqlite: no operand after position %d: %s", start, s)
	}
	return j, nil
}

// closeParen gives the position after the bracket that closes the one at open.
func closeParen(m string, open int) (int, error) {
	depth := 0
	for j := open; j < len(m); j++ {
		switch m[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j + 1, nil
			}
		}
	}
	return 0, fmt.Errorf("sqlite: brackets do not match: %s", m)
}

func ruleAny(s string, m []int) (string, error) {
	open := m[1] - 1
	end, err := closeParen(mask(s), open)
	if err != nil {
		return "", err
	}
	inner := strings.TrimSpace(s[open+1 : end-1])
	if loc := arrayCastRe.FindStringIndex(inner); loc != nil {
		inner = strings.TrimSpace(inner[:loc[0]])
	}
	return s[:m[0]] + "in (select value from json_each(" + inner + "))" + s[end:], nil
}

func intervalSeconds(spec string) (int64, error) {
	var total int64
	rest := spec
	for strings.TrimSpace(rest) != "" {
		p := intervalPart.FindStringSubmatch(rest)
		if p == nil {
			return 0, fmt.Errorf("sqlite: interval %q is not known", spec)
		}
		n, _ := strconv.ParseInt(p[1], 10, 64)
		switch strings.ToLower(p[2]) {
		case "week":
			n *= 7 * 86400
		case "day":
			n *= 86400
		case "hour":
			n *= 3600
		case "minute", "min":
			n *= 60
		}
		total += n
		rest = rest[len(p[0]):]
	}
	return total, nil
}

func ruleInterval(s string, m []int) (string, error) {
	secs, err := intervalSeconds(s[m[4]:m[5]])
	if err != nil {
		return "", err
	}
	start, err := operandBefore(s, m[0])
	if err != nil {
		return "", err
	}
	sign := s[m[2]:m[3]]
	if sign == "+" {
		sign = ""
	}
	return s[:start] + "tg_add(" + strings.TrimSpace(s[start:m[0]]) + ", " + sign + strconv.FormatInt(secs, 10) + ")" + s[m[1]:], nil
}

func ruleMakeInterval(s string, m []int) (string, error) {
	// The bracket of make_interval( is just before the unit.
	open := strings.LastIndex(s[:m[4]], "(")
	end, err := closeParen(mask(s), open)
	if err != nil {
		return "", err
	}
	expr := strings.TrimSpace(s[m[1] : end-1])
	mult := map[string]string{"days": "86400", "hours": "3600", "mins": "60", "secs": "1"}[strings.ToLower(s[m[4]:m[5]])]
	start, err := operandBefore(s, m[0])
	if err != nil {
		return "", err
	}
	sign := s[m[2]:m[3]]
	if sign == "+" {
		sign = ""
	}
	return s[:start] + "tg_add(" + strings.TrimSpace(s[start:m[0]]) + ", " + sign + "(" + expr + ") * " + mult + ")" + s[end:], nil
}

func ruleCast(s string, m []int) (string, error) {
	start, err := operandBefore(s, m[0])
	if err != nil {
		return "", err
	}
	operand := strings.TrimSpace(s[start:m[0]])
	typ := strings.ToLower(s[m[2]:m[3]])
	if m[4] >= 0 {
		// An array type outside "= any(…)": the list is JSON text already.
		return s[:start] + operand + s[m[1]:], nil
	}
	var to string
	switch typ {
	case "int", "integer", "bigint", "smallint", "int4", "int8":
		to = "cast(" + operand + " as integer)"
	case "float", "real", "numeric", "double", "float8":
		to = "cast(" + operand + " as real)"
	case "text", "citext", "varchar":
		to = "cast(" + operand + " as text)"
	case "jsonb", "json", "bool", "boolean", "timestamptz", "timestamp", "uuid", "bytea":
		to = operand
	default:
		return "", fmt.Errorf("sqlite: the cast to %q is not known: %s", typ, s)
	}
	return s[:start] + to + s[m[1]:], nil
}

// arithmetic are the operators that bind closer than ilike, apart from
// "||" and "::". The rule of ilike does not read them: a query with one
// next to ilike fails, so that a test on SQLite finds it.
const arithmetic = "+-*/%^"

func ruleIlike(s string, m []int) (string, error) {
	ms := mask(s)
	start, err := operandBefore(s, m[0])
	if err != nil {
		return "", err
	}
	// The left side: operands joined with "||".
	for {
		i := start
		for i > 0 && (ms[i-1] == ' ' || ms[i-1] == '\t' || ms[i-1] == '\n') {
			i--
		}
		if i >= 2 && ms[i-2:i] == "||" {
			if start, err = operandBefore(s, i-2); err != nil {
				return "", err
			}
			continue
		}
		if i > 0 && strings.IndexByte(arithmetic, ms[i-1]) >= 0 {
			return "", fmt.Errorf("sqlite: put the left side of ilike in brackets: %s", s)
		}
		break
	}
	end, err := operandAfter(s, m[1])
	if err != nil {
		return "", err
	}
	// The right side: operands joined with "||".
	for {
		j := end
		for j < len(ms) && (ms[j] == ' ' || ms[j] == '\t' || ms[j] == '\n') {
			j++
		}
		if j+2 <= len(ms) && ms[j:j+2] == "||" {
			if end, err = operandAfter(s, j+2); err != nil {
				return "", err
			}
			continue
		}
		if j < len(ms) && strings.IndexByte(arithmetic, ms[j]) >= 0 {
			return "", fmt.Errorf("sqlite: put the right side of ilike in brackets: %s", s)
		}
		break
	}
	return s[:start] + "tg_ilike(" + strings.TrimSpace(s[start:m[0]]) + ", " + strings.TrimSpace(s[m[1]:end]) + ")" + s[end:], nil
}

func ruleEpoch(s string, m []int) (string, error) {
	open := strings.LastIndex(s[:m[1]], "(")
	end, err := closeParen(mask(s), open)
	if err != nil {
		return "", err
	}
	t := strings.TrimSpace(s[m[1] : end-1])
	return s[:m[0]] + "((julianday(" + t + ") - 2440587.5) * 86400.0)" + s[end:], nil
}

func ruleElems(s string, m []int) (string, error) {
	end, err := closeParen(mask(s), m[1]-1)
	if err != nil {
		return "", err
	}
	a := elemsAliasRe.FindStringSubmatchIndex(s[end:])
	if a == nil {
		return "", fmt.Errorf(`sqlite: write jsonb_array_elements(…) as e(value), and use e.value: %s`, s)
	}
	return s[:m[0]] + "json_each(" + s[m[1]:end-1] + ") as " + s[end+a[4]:end+a[5]] + s[end+a[1]:], nil
}
