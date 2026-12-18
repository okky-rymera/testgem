package server

import (
	"context"

	"github.com/testgem/testgem/internal/api"
)

// Each data row has a number: its ID in the case or the data set, the 2 in
// CHK-TC12-2 and in the tag @CHK-TC12-2. A row keeps it when it moves, and no
// other row of the same case or data set gets it again, so a tag in a test
// points to the same row for good.

// maxRowNumber is the largest row number that a client can send for a row.
const maxRowNumber = 1_000_000_000

// numberRows gives each row its number. known holds the number of each row
// key that the case or data set had before: that row keeps its number. A row
// that the case did not have keeps the number that it brings (from a data set,
// "Use own rows" or a duplicate) when no other row had it before (used), and
// no row of the list has it. Each other row gets the next new number. top is
// the largest number given before. The answer is the new largest number.
func numberRows(rows []api.DataRow, known map[string]int, used func(int) bool, top int) int {
	// A number above maxRowNumber from a client is not kept: the next new row
	// (top + 1) must still fit the int column of the database.
	want := make([]int, len(rows))
	for i := range rows {
		want[i] = rows[i].Number
		rows[i].Number = 0
	}
	taken := map[int]bool{}
	for i, row := range rows {
		if n := known[row.RowKey]; n > 0 && !taken[n] {
			rows[i].Number = n
			taken[n] = true
		}
	}
	for i := range rows {
		if n := want[i]; rows[i].Number == 0 && n > 0 && n <= maxRowNumber && !taken[n] && !used(n) {
			rows[i].Number = n
			taken[n] = true
		}
	}
	for n := range taken {
		top = max(top, n)
	}
	for i := range rows {
		if rows[i].Number == 0 {
			top++
			rows[i].Number = top
		}
	}
	return top
}

// numberCaseRows gives the rows of a new version of the case their numbers.
// The numbers of all versions of the case count: a restore brings back a row
// with its old number, and a deleted number is not given again.
//
// The one exception is "Use own rows": when the version before used a data
// set, the rows come with the numbers of the data set, and they keep them,
// also a number that an own row of an older version had. The tests tag the
// rows of the data set now, so their IDs must stay.
func numberCaseRows(ctx context.Context, q querier, caseID int64, rows []api.DataRow) error {
	if len(rows) == 0 {
		return nil
	}
	var fromSet bool
	if err := q.QueryRow(ctx, `
		select coalesce((select v.data_set_id is not null from test_cases c join case_versions v on v.id = c.current_version_id
		where c.id = $1), false)`, caseID).Scan(&fromSet); err != nil {
		return err
	}
	res, err := q.Query(ctx, `
		select distinct r.row_key::text, r.number from case_version_rows r join case_versions v on v.id = r.version_id
		where v.case_id = $1`, caseID)
	if err != nil {
		return err
	}
	defer res.Close()
	known := map[string]int{}
	used := map[int]bool{}
	top := 0
	for res.Next() {
		var key string
		var n int
		if err := res.Scan(&key, &n); err != nil {
			return err
		}
		known[key] = n
		used[n] = true
		top = max(top, n)
	}
	if err := res.Err(); err != nil {
		return err
	}
	numberRows(rows, known, func(n int) bool { return used[n] && !fromSet }, top)
	return nil
}

// numberDataSetRows gives the rows of a data set their numbers. A data set
// has no versions: rowSeq is the largest number that it gave, and old holds
// its rows before the save. The answer is the new rowSeq.
func numberDataSetRows(rows, old []api.DataRow, rowSeq int) int {
	known := map[string]int{}
	for _, row := range old {
		known[row.RowKey] = row.Number
	}
	return numberRows(rows, known, func(n int) bool { return n <= rowSeq }, rowSeq)
}
