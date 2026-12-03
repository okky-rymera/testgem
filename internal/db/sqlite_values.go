package db

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// TimeFormat is how SQLite stores a time: UTC, with milliseconds, always the
// same length. So the text sorts as the time, and a compare of two texts is
// a compare of two times. The default of each time column in the schema
// (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')) gives the same format.
const TimeFormat = "2006-01-02T15:04:05.000Z"

func formatTime(t time.Time) string { return t.UTC().Format(TimeFormat) }

func parseTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Local(), nil
		}
	}
	return time.Time{}, fmt.Errorf("not a time: %q", s)
}

// toSQLite turns the arguments of a query into values that SQLite stores:
// a time is text (TimeFormat), a list, a map or a struct is JSON text (as
// pgx stores it in a jsonb column), a named string type is a string.
func toSQLite(args []any) ([]any, error) {
	out := make([]any, len(args))
	for i, a := range args {
		v, err := sqliteValue(a)
		if err != nil {
			return nil, fmt.Errorf("argument $%d: %w", i+1, err)
		}
		out[i] = v
	}
	return out, nil
}

func sqliteValue(a any) (any, error) {
	switch v := a.(type) {
	case nil:
		return nil, nil
	case string, int64, float64, bool:
		return v, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case time.Time:
		return formatTime(v), nil
	case *time.Time:
		if v == nil {
			return nil, nil
		}
		return formatTime(*v), nil
	case json.RawMessage:
		if v == nil {
			return nil, nil
		}
		return string(v), nil
	case []byte:
		// JSON text that the code made with json.Marshal goes in as text, so
		// that the JSON functions of SQLite read it. Other bytes (a hash, a
		// picture) stay bytes: they are never valid UTF-8 JSON in practice.
		if v != nil && utf8.Valid(v) && json.Valid(v) {
			return string(v), nil
		}
		return v, nil
	case driver.Valuer:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Pointer && rv.IsNil() {
			return nil, nil
		}
		dv, err := v.Value()
		if err != nil {
			return nil, err
		}
		return sqliteValue(dv)
	}
	rv := reflect.ValueOf(a)
	switch rv.Kind() {
	case reflect.Pointer:
		if rv.IsNil() {
			return nil, nil
		}
		return sqliteValue(rv.Elem().Interface())
	case reflect.String:
		return rv.String(), nil
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(rv.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return rv.Float(), nil
	case reflect.Slice, reflect.Array, reflect.Map, reflect.Struct:
		b, err := json.Marshal(a)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	}
	return nil, fmt.Errorf("cannot store a value of type %T", a)
}

// scanValue puts the value that SQLite gave (nil, int64, float64, string or
// []byte) into dest, as pgx does for the same column in PostgreSQL.
func scanValue(src, dest any) error {
	if dest == nil {
		return nil
	}
	if b, ok := src.([]byte); ok {
		// The driver reuses the bytes: keep a copy.
		src = append([]byte(nil), b...)
	}
	switch d := dest.(type) {
	case *any:
		*d = src
		return nil
	case *string:
		s, err := asString(src)
		*d = s
		return err
	case *[]byte:
		switch v := src.(type) {
		case nil:
			*d = nil
		case []byte:
			*d = v
		case string:
			*d = []byte(v)
		default:
			return fmt.Errorf("cannot scan %T into []byte", src)
		}
		return nil
	case *json.RawMessage:
		switch v := src.(type) {
		case nil:
			*d = nil
		case []byte:
			*d = v
		case string:
			*d = json.RawMessage(v)
		default:
			b, _ := json.Marshal(v)
			*d = b
		}
		return nil
	case *time.Time:
		switch v := src.(type) {
		case nil:
			*d = time.Time{}
		case string:
			t, err := parseTime(v)
			*d = t
			return err
		case time.Time:
			*d = v
		default:
			return fmt.Errorf("cannot scan %T into time.Time", src)
		}
		return nil
	case *bool:
		b, err := asBool(src)
		*d = b
		return err
	case sql.Scanner:
		return d.Scan(src)
	}

	rv := reflect.ValueOf(dest)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("cannot scan into %T", dest)
	}
	e := rv.Elem()
	if e.Kind() == reflect.Pointer {
		// A pointer to a pointer: nil for NULL, else a new value.
		if src == nil {
			e.Set(reflect.Zero(e.Type()))
			return nil
		}
		p := reflect.New(e.Type().Elem())
		if err := scanValue(src, p.Interface()); err != nil {
			return err
		}
		e.Set(p)
		return nil
	}
	if src == nil {
		e.Set(reflect.Zero(e.Type()))
		return nil
	}
	switch e.Kind() {
	case reflect.String:
		s, err := asString(src)
		e.SetString(s)
		return err
	case reflect.Bool:
		b, err := asBool(src)
		e.SetBool(b)
		return err
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := asInt(src)
		e.SetInt(n)
		return err
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := asInt(src)
		e.SetUint(uint64(n))
		return err
	case reflect.Float32, reflect.Float64:
		f, err := asFloat(src)
		e.SetFloat(f)
		return err
	case reflect.Slice, reflect.Array, reflect.Map, reflect.Struct, reflect.Interface:
		var text []byte
		switch v := src.(type) {
		case string:
			text = []byte(v)
		case []byte:
			text = v
		default:
			// A number or a bool in a JSON value.
			text, _ = json.Marshal(v)
		}
		// "{}" is the empty list of PostgreSQL (a default of text[]).
		if e.Kind() == reflect.Slice && strings.TrimSpace(string(text)) == "{}" {
			e.Set(reflect.MakeSlice(e.Type(), 0, 0))
			return nil
		}
		return json.Unmarshal(text, dest)
	}
	return fmt.Errorf("cannot scan %T into %T", src, dest)
}

func asString(src any) (string, error) {
	switch v := src.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	case bool:
		return strconv.FormatBool(v), nil
	case time.Time:
		return formatTime(v), nil
	}
	return "", fmt.Errorf("cannot scan %T into a string", src)
}

func asBool(src any) (bool, error) {
	switch v := src.(type) {
	case nil:
		return false, nil
	case bool:
		return v, nil
	case int64:
		return v != 0, nil
	case float64:
		return v != 0, nil
	case string:
		return strconv.ParseBool(v)
	}
	return false, fmt.Errorf("cannot scan %T into a bool", src)
}

func asInt(src any) (int64, error) {
	switch v := src.(type) {
	case int64:
		return v, nil
	case float64:
		return int64(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	case []byte:
		return strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
	}
	return 0, fmt.Errorf("cannot scan %T into an integer", src)
}

func asFloat(src any) (float64, error) {
	switch v := src.(type) {
	case int64:
		return float64(v), nil
	case float64:
		return v, nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	case []byte:
		return strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
	}
	return 0, fmt.Errorf("cannot scan %T into a number", src)
}
