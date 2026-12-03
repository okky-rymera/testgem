package db

import (
	"strconv"
	"strings"
)

// The vector SQL of the two databases. A vector goes to a query as a
// parameter that holds JSON text, as VectorText gives it.
//
//	PostgreSQL (pgvector): $1::vector, and a <=> b is the cosine distance
//	SQLite (sqlite-vec):   vec_f32($1), and vec_distance_cosine(a, b)
//
// The cosine distance is 0 for the same meaning and 2 for the opposite one.

// VectorParam gives the SQL that makes a vector of the parameter $n. A
// NULL parameter gives NULL (vec_f32 of sqlite-vec refuses NULL).
func (k Kind) VectorParam(n int) string {
	if k == SQLite {
		p := "$" + strconv.Itoa(n)
		return "case when " + p + " is null then null else vec_f32(" + p + ") end"
	}
	return "$" + strconv.Itoa(n) + "::vector"
}

// CosineDistance gives the SQL of the cosine distance between a and b.
func (k Kind) CosineDistance(a, b string) string {
	if k == SQLite {
		return "vec_distance_cosine(" + a + ", " + b + ")"
	}
	return "(" + a + " <=> " + b + ")"
}

// VectorText writes a vector as JSON text: [0.1,-0.2,…]. Both databases read it.
func VectorText(v []float32) string {
	var b strings.Builder
	b.Grow(len(v) * 10)
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}
