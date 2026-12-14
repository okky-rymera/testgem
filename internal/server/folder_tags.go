package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/testgem/testgem/internal/api"
)

// The tags of a folder of cases. Each case in the folder and in the folders
// inside it counts as having them: the run types, the search, the tag filter
// of the case list and the tag suggestions read them (caseFolders.withTags,
// caseFolders.caseTags). A folder has no versions: a save replaces the list,
// and the activity log keeps the change.

// The most tags of a folder, and the longest tag.
const (
	maxFolderTags   = 50
	maxFolderTagLen = 100
)

// folderTags cleans the tags of a folder (cleanTags) and checks the limits.
func folderTags(in []string) ([]string, error) {
	tags := cleanTags(in)
	if len(tags) > maxFolderTags {
		return nil, errField("tags", fmt.Sprintf("Write %d tags or fewer.", maxFolderTags))
	}
	for _, t := range tags {
		if utf8.RuneCountInString(t) > maxFolderTagLen {
			return nil, errField("tags", fmt.Sprintf("Write each tag in %d characters or fewer.", maxFolderTagLen))
		}
	}
	return tags, nil
}

// setFolderTags stores the tags of a folder and logs the change. The same
// list again changes nothing.
func setFolderTags(ctx context.Context, tx pgx.Tx, p api.Project, folderID int64, folderName string, old, tags []string, author int64) error {
	var added, removed []string
	for _, t := range tags {
		if !slices.Contains(old, t) {
			added = append(added, t)
		}
	}
	for _, t := range old {
		if !slices.Contains(tags, t) {
			removed = append(removed, t)
		}
	}
	if len(added) == 0 && len(removed) == 0 && slices.Equal(old, tags) {
		return nil
	}
	if _, err := tx.Exec(ctx, `update folders set tags = $3 where id = $1 and project_id = $2`, folderID, p.ID, tags); err != nil {
		return err
	}
	var parts []string
	if len(added) > 0 {
		parts = append(parts, "added "+strings.Join(added, ", "))
	}
	if len(removed) > 0 {
		parts = append(parts, "removed "+strings.Join(removed, ", "))
	}
	if len(parts) == 0 {
		parts = append(parts, "new order")
	}
	logActivity(ctx, tx, &p.ID, &author, fmt.Sprintf("Changed the tags of the folder %s: %s", folderName, strings.Join(parts, "; ")))
	return nil
}

// loadFolderTags gives the tags that a case in the folder gets from the
// folder and the folders above it, the top folder first, each tag one time.
// A tag in own (the tags of the case itself) is left out.
func loadFolderTags(ctx context.Context, q querier, folderID *int64, own []string) ([]api.FolderTag, error) {
	out := []api.FolderTag{}
	path, err := folderPath(ctx, q, folderID)
	if err != nil {
		return nil, err
	}
	for _, f := range path {
		for _, t := range f.Tags {
			if !slices.Contains(own, t) && !slices.ContainsFunc(out, func(x api.FolderTag) bool { return x.Tag == t }) {
				out = append(out, api.FolderTag{Tag: t, FolderID: f.ID, FolderName: f.Name})
			}
		}
	}
	return out, nil
}
