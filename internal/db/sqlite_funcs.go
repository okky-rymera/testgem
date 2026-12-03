package db

import (
	"database/sql/driver"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"modernc.org/sqlite"
)

var registerOnce sync.Once

// registerFunctions adds the functions that make SQLite answer as
// PostgreSQL. They apply to each connection that opens after this call.
//
//	now()               the time now, as TimeFormat
//	tg_add(t, seconds)  the time t plus a number of seconds, as TimeFormat
//	tg_ilike(a, b)      a ILIKE b of PostgreSQL: case-insensitive for each
//	                    letter (also é and Ж), with \ as the escape
//	like(b, a[, esc])   a LIKE b of PostgreSQL: case-sensitive, \ as the
//	                    escape. It replaces the LIKE of SQLite, which ignores
//	                    the case of ASCII letters.
//	regexp(re, s)       s REGEXP re, for the checks of the schema
//	gen_random_uuid()   a random UUID
//	tg_sleep(seconds)   waits, as pg_sleep does (the tests use it in a trigger)
func registerFunctions() {
	registerOnce.Do(func() {
		sqlite.MustRegisterScalarFunction("tg_sleep", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			secs, err := asFloat(args[0])
			if err != nil {
				return nil, err
			}
			time.Sleep(time.Duration(min(secs, 10) * float64(time.Second)))
			return nil, nil
		})
		sqlite.MustRegisterScalarFunction("now", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			return formatTime(time.Now()), nil
		})
		sqlite.MustRegisterScalarFunction("gen_random_uuid", 0, func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			return uuid.NewString(), nil
		})
		sqlite.MustRegisterDeterministicScalarFunction("tg_add", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if args[0] == nil || args[1] == nil {
				return nil, nil
			}
			s, err := asString(args[0])
			if err != nil {
				return nil, err
			}
			t, err := parseTime(s)
			if err != nil {
				return nil, err
			}
			secs, err := asFloat(args[1])
			if err != nil {
				return nil, err
			}
			return formatTime(t.Add(time.Duration(secs * float64(time.Second)))), nil
		})
		sqlite.MustRegisterDeterministicScalarFunction("tg_ilike", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			return likeFunc(args[0], args[1], `\`, true)
		})
		// LIKE calls like(pattern, value), or like(pattern, value, escape) with
		// an ESCAPE part. The driver takes one function for each name.
		sqlite.MustRegisterFunction("like", &sqlite.FunctionImpl{NArgs: -1, Deterministic: true,
			Scalar: func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				esc := `\`
				switch len(args) {
				case 2:
				case 3:
					esc, _ = asString(args[2])
				default:
					return nil, fmt.Errorf("like() takes 2 or 3 arguments")
				}
				return likeFunc(args[1], args[0], esc, false)
			}})
		var res sync.Map
		sqlite.MustRegisterDeterministicScalarFunction("regexp", 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			if args[0] == nil || args[1] == nil {
				return nil, nil
			}
			pattern, _ := asString(args[0])
			re, ok := res.Load(pattern)
			if !ok {
				c, err := regexp.Compile(pattern)
				if err != nil {
					return nil, err
				}
				re, _ = res.LoadOrStore(pattern, c)
			}
			s, _ := asString(args[1])
			return re.(*regexp.Regexp).MatchString(s), nil
		})
	})
}

func likeFunc(value, pattern driver.Value, esc string, fold bool) (driver.Value, error) {
	if value == nil || pattern == nil {
		return nil, nil
	}
	v, err := asString(value)
	if err != nil {
		return nil, err
	}
	p, err := asString(pattern)
	if err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(esc) > 1 {
		return nil, fmt.Errorf("the escape of LIKE must be one character")
	}
	if fold {
		v, p = strings.ToLower(v), strings.ToLower(p)
	}
	e, _ := utf8.DecodeRuneInString(esc)
	if esc == "" {
		e = -1
	}
	return likeMatch([]rune(v), []rune(p), e), nil
}

// likeMatch is the LIKE of PostgreSQL: % is any text, _ is one character,
// and the escape character makes the next character plain.
func likeMatch(v, p []rune, esc rune) bool {
	for len(p) > 0 {
		switch c := p[0]; {
		case c == esc && len(p) > 1:
			if len(v) == 0 || v[0] != p[1] {
				return false
			}
			v, p = v[1:], p[2:]
		case c == '%':
			for len(p) > 0 && p[0] == '%' {
				p = p[1:]
			}
			if len(p) == 0 {
				return true
			}
			for i := 0; i <= len(v); i++ {
				if likeMatch(v[i:], p, esc) {
					return true
				}
			}
			return false
		case c == '_':
			if len(v) == 0 {
				return false
			}
			v, p = v[1:], p[1:]
		default:
			if len(v) == 0 || v[0] != c {
				return false
			}
			v, p = v[1:], p[1:]
		}
	}
	return len(v) == 0
}
