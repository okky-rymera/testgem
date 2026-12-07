package server

import "strconv"

// caseKey is the ID of a case that people see: CHK-TC128. "TC" (test case)
// tells a case apart from an issue key of the same look, such as the Jira
// issue CHK-128. Before 2026-12-07 the ID was CHK-128: testgem still reads
// that form in tags and in the search, so old tests and links keep working.
func caseKey(key string, n int) string {
	return key + "-TC" + strconv.Itoa(n)
}

// caseTag is the tag of a case in test code: @CHK-TC128.
func caseTag(key string, n int) string {
	return "@" + caseKey(key, n)
}

// caseTags are all the tags that point to a case: the new form and the old
// form (@CHK-128), for the key and for each old key of the project.
func caseTags(key string, oldKeys []string, n int) []string {
	out := []string{}
	for _, k := range append([]string{key}, oldKeys...) {
		out = append(out, caseTag(k, n), "@"+k+"-"+strconv.Itoa(n))
	}
	return out
}
