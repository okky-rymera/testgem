package server

// SetMaxPickCases changes how many cases the model gets in a pick, for a
// test. It gives the function that puts the old value back.
func SetMaxPickCases(n int) (restore func()) {
	old := maxPickCases
	maxPickCases = n
	return func() { maxPickCases = old }
}
