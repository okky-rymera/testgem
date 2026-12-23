// Package api holds the JSON shapes that the server and the screens share.
// The TypeScript copy in web/src/api/types.ts is generated from this file
// with `make types`. Do not edit the TypeScript copy by hand.
package api

import "time"

type Error struct {
	Error string `json:"error"`
	// Field is the form field the error is about, when there is one.
	Field string `json:"field,omitempty"`
}

// ---- People ----------------------------------------------------------------

type Role string

const (
	RoleAdmin  Role = "admin"
	RoleLead   Role = "lead"
	RoleTester Role = "tester"
	RoleViewer Role = "viewer"
)

type User struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     Role   `json:"role"`
	Disabled bool   `json:"disabled"`
	// Photo is the address of the photo of the member. Empty: no photo, the screens show the initials.
	Photo string `json:"photo"`
}

// UserRef is the short form of a user, for owner and author fields.
type UserRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Session struct {
	// SetupNeeded is true when no account exists yet. The first person makes the admin account.
	SetupNeeded   bool  `json:"setup_needed"`
	User          *User `json:"user"`
	GitHubEnabled bool  `json:"github_enabled"`
	// Prefs are what the signed-in member chose in "Your settings". Null with no sign-in.
	Prefs *Prefs `json:"prefs"`
	// InstallName is the name that an admin gave the install, or empty.
	InstallName string `json:"install_name"`
	// MinPassword is the shortest password that the install allows.
	MinPassword int `json:"min_password"`
}

// Prefs are the choices of one member for the screens.
type Prefs struct {
	// TimeZone is an IANA name such as "Asia/Makassar". Empty: the time zone of the browser.
	TimeZone string `json:"time_zone"`
	Theme    string `json:"theme"` // system | light | dark
}

// InstallSettings are the name of the install and its rules for sign-in.
type InstallSettings struct {
	Name        string `json:"name"`
	MinPassword int    `json:"min_password"`
	SessionDays int    `json:"session_days"` // how long a sign-in lasts
}

type InstallUpdate struct {
	Name        *string `json:"name,omitempty"`
	MinPassword *int    `json:"min_password,omitempty"`
	SessionDays *int    `json:"session_days,omitempty"`
}

// SignedOut says how many sign-ins of a member ended.
type SignedOut struct {
	Sessions int `json:"sessions"`
}

// MemberToken is an API token in the list of all tokens, for an admin.
type MemberToken struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Hint           string     `json:"hint"`
	LastUsedAt     *time.Time `json:"last_used_at"`
	CreatedAt      time.Time  `json:"created_at"`
	Member         UserRef    `json:"member"`
	MemberDisabled bool       `json:"member_disabled"`
}

type SetupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type UserCreate struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     Role   `json:"role"`
	Password string `json:"password"`
}

type UserUpdate struct {
	Name     *string `json:"name,omitempty"`
	Role     *Role   `json:"role,omitempty"`
	Password *string `json:"password,omitempty"`
	Disabled *bool   `json:"disabled,omitempty"`
}

// ---- Projects --------------------------------------------------------------

type Group struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type GroupInput struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Project struct {
	ID       int64  `json:"id"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	GroupID  *int64 `json:"group_id"`
	RepoURL  string `json:"repo_url"`
	Archived bool   `json:"archived"`
	// StoryLabel is the GitHub label that marks an issue as a story. testgem
	// drafts cases for open issues with this label that have no case.
	StoryLabel string     `json:"story_label"`
	SyncedAt   *time.Time `json:"synced_at"` // last sync with GitHub
	InboxCount int        `json:"inbox_count"`
	OldKeys    []string   `json:"old_keys"`
	// Environments are the names that the "New run" dialog offers.
	Environments []string `json:"environments"`
	// Visibility says who can open the project: "all" (each member of the
	// install) or "members" (the members of the project, and the admins).
	Visibility string `json:"visibility"`
	// AutoQuarantine: testgem quarantines a case when it becomes flaky.
	AutoQuarantine bool `json:"auto_quarantine"`
	// CodeBranch is the branch that testgem reads the test code from. Empty:
	// the default branch of the repository.
	CodeBranch string `json:"code_branch"`
	// PlaywrightDirs and GherkinDirs are the folders of the repository with
	// Playwright tests and with Gherkin .feature files. testgem finds the
	// @KEY-n tags in them.
	PlaywrightDirs []string `json:"playwright_dirs"`
	GherkinDirs    []string `json:"gherkin_dirs"`
	// ComparePlaywright and CompareGherkin say if testgem compares the steps
	// of the code with the steps of the case, for each kind of test.
	ComparePlaywright bool `json:"compare_playwright"`
	CompareGherkin    bool `json:"compare_gherkin"`
	// MyRole is the role of the member who asks, in this project.
	MyRole Role `json:"my_role"`
	// Card is for the list of projects only. It is null in other answers.
	Card *ProjectCard `json:"card"`
	// RepoAccess says if testgem can read the repository with the GitHub
	// token. It is in the answers about one project (get, create, update),
	// and null in other answers and for a project with no repository.
	RepoAccess *RepoAccess `json:"repo_access"`
	CaseCount  int         `json:"case_count"`
	CreatedAt  time.Time   `json:"created_at"`
}

// ProjectCard holds what the card of a project shows in the list of
// projects, for the member who asks.
type ProjectCard struct {
	// Starred: this member gave the project a star.
	Starred bool `json:"starred"`
	// Mine: this member made the project, owns a case of it, or has a case in
	// one of its open runs.
	Mine bool `json:"mine"`
	// Health is "healthy", "needs_triage", "failing", or "" with no closed run.
	Health string `json:"health"`
	// LastRun is the last closed run, or null.
	LastRun *ProjectLastRun `json:"last_run"`
	// Automated is the share of the cases that are automated, 0 to 100.
	Automated int `json:"automated"`
	Flaky     int `json:"flaky"`
}

type ProjectLastRun struct {
	Number   int       `json:"number"`
	Name     string    `json:"name"`
	ClosedAt time.Time `json:"closed_at"`
	PassRate float64   `json:"pass_rate"` // 0 to 100
	RuleMet  bool      `json:"rule_met"`
}

// ProjectMember is a member with a role in one project.
type ProjectMember struct {
	UserID   int64  `json:"user_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     Role   `json:"role"` // lead | tester | viewer
	Disabled bool   `json:"disabled"`
}

// ProjectAccess says who can open a project, and with which role.
type ProjectAccess struct {
	Visibility string          `json:"visibility"` // all | members
	Members    []ProjectMember `json:"members"`
}

type ProjectAccessUpdate struct {
	Visibility string             `json:"visibility"`
	Members    []ProjectMemberSet `json:"members"`
}

type ProjectMemberSet struct {
	UserID int64 `json:"user_id"`
	Role   Role  `json:"role"`
}

type ProjectCreate struct {
	Name    string `json:"name"`
	Key     string `json:"key"`
	GroupID *int64 `json:"group_id"`
	RepoURL string `json:"repo_url"`
}

type ProjectUpdate struct {
	Name       *string `json:"name,omitempty"`
	Key        *string `json:"key,omitempty"`
	GroupID    *int64  `json:"group_id,omitempty"`
	NoGroup    bool    `json:"no_group,omitempty"`
	RepoURL    *string `json:"repo_url,omitempty"`
	StoryLabel *string `json:"story_label,omitempty"`
	Archived   *bool   `json:"archived,omitempty"`
	// Environments replaces the list of environment names.
	Environments   *[]string `json:"environments,omitempty"`
	AutoQuarantine *bool     `json:"auto_quarantine,omitempty"`
	SetupHidden    *bool     `json:"setup_hidden,omitempty"`
	// The place of the test code. A lead or an admin of the install changes
	// them, as the repository.
	CodeBranch        *string   `json:"code_branch,omitempty"`
	PlaywrightDirs    *[]string `json:"playwright_dirs,omitempty"`
	GherkinDirs       *[]string `json:"gherkin_dirs,omitempty"`
	ComparePlaywright *bool     `json:"compare_playwright,omitempty"`
	CompareGherkin    *bool     `json:"compare_gherkin,omitempty"`
}

// KeyCheck is the answer to "can I use this project key?".
type KeyCheck struct {
	Key        string `json:"key"`
	Valid      bool   `json:"valid"`
	Available  bool   `json:"available"`
	UsedBy     string `json:"used_by"`    // name of the project that has the key
	Suggestion string `json:"suggestion"` // a free key made from the project name
}

type FolderKind string

const (
	FolderCase   FolderKind = "case"
	FolderShared FolderKind = "shared"
)

type Folder struct {
	ID          int64  `json:"id"`
	ParentID    *int64 `json:"parent_id"`
	Name        string `json:"name"`
	Description string `json:"description"` // Markdown, shown formatted; "" when the folder has none
	// DescriptionRev is the code of the full description. A save of the description over MCP or
	// with an API token sends it, as the proof that the program read all of the text that it replaces.
	DescriptionRev string `json:"description_rev"`
	Count          int    `json:"count"` // items directly in this folder
	// Preconditions are for each case in the folder and in the folders inside
	// it. Only folders of cases have them.
	Preconditions []Precondition `json:"preconditions"`
	// PreconditionsRev counts the changes of the preconditions. An update of
	// the preconditions sends the count that it read.
	PreconditionsRev int `json:"preconditions_rev"`
	// Tags are the own tags of the folder. Each case in the folder and in the
	// folders inside it counts as having them. Only folders of cases have them.
	Tags []string `json:"tags"`
}

type FolderInput struct {
	Name     string     `json:"name"`
	ParentID *int64     `json:"parent_id"`
	Kind     FolderKind `json:"kind"`
	// Description is Markdown, shown formatted, 10000 characters at most. On an update, no
	// value keeps the description; "" removes it.
	Description *string `json:"description,omitempty"`
}

// ShortFolder is a folder in the list with ?description=short, the list of an AI tool. A long
// description is not in it: DescriptionStart has the start of it, under its own name, so that a
// program does not take it for the full text.
type ShortFolder struct {
	ID               int64          `json:"id"`
	ParentID         *int64         `json:"parent_id"`
	Name             string         `json:"name"`
	Description      *string        `json:"description,omitempty"`
	DescriptionStart string         `json:"description_start,omitempty"`
	Count            int            `json:"count"`
	Preconditions    []Precondition `json:"preconditions"`
	PreconditionsRev int            `json:"preconditions_rev"`
	Tags             []string       `json:"tags"`
}

// FolderUpdate changes the name, the description or the place of a folder. No value keeps
// the stored one, so a save of one field cannot undo a change of the other by
// another member. An empty name is refused; "" removes the description.
type FolderUpdate struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	// DescriptionRev is the description_rev of the text that this description replaces. Over MCP and
	// with an API token it is needed with Description, except for a folder with no description.
	DescriptionRev *string `json:"description_rev,omitempty"`
	// Preconditions replace the list of the folder. No value keeps it.
	Preconditions *[]Precondition `json:"preconditions,omitempty"`
	// PreconditionsRev is the count that the screen read. It is needed with
	// Preconditions: a save on top of a newer change is refused.
	PreconditionsRev *int `json:"preconditions_rev,omitempty"`
	// Tags replace the tags of the folder. No value keeps them; [] removes all.
	Tags *[]string `json:"tags,omitempty"`
	// ParentID moves the folder into another folder of the same kind. NoParent moves it to the top
	// level. With neither, the folder stays where it is. A folder cannot move into itself or into a
	// folder inside it.
	ParentID *int64 `json:"parent_id,omitempty"`
	NoParent bool   `json:"no_parent,omitempty"`
}

// ---- Test cases ------------------------------------------------------------

type StepKind string

const (
	StepInline StepKind = "inline"
	StepShared StepKind = "shared"
)

type Step struct {
	Kind     StepKind `json:"kind"`
	Action   string   `json:"action"`
	Expected string   `json:"expected"`
	// For kind = shared: the number of the shared step (the n in KEY-Sn).
	SharedNumber *int `json:"shared_number,omitempty"`
	// Filled by the server for kind = shared, so the screen can show the content.
	Shared *SharedStepRef `json:"shared,omitempty"`
	// Image is the screenshot of the step: what the tester must see. Only an
	// inline step has one. A save reads only its ID.
	Image *StepImage `json:"image,omitempty"`
}

// StepImage is the screenshot of a step of a case or of a shared step. Its
// file is at GET /api/projects/{key}/step-images/{id}. A file never changes:
// a new picture gets a new ID.
type StepImage struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

// StepImageLink is a one-time address that takes one step screenshot with no
// sign-in, for an AI tool that connects over MCP. A POST of a form with the
// field "file" to URL gives the StepImage. The link works one time, until
// ExpiresAt, for the member and the project that asked for it.
type StepImageLink struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
	MaxBytes  int64     `json:"max_bytes"`
	// Command is a curl command that sends a picture to URL.
	Command string `json:"command"`
}

// Precondition is a state that must be true before step 1, in one line. Steps
// are optional setup steps: how a tester makes it true.
//
// With SharedStep, the precondition is a shared step: Steps is that one
// shared step, and Text is its current title. A save ignores the Text of such
// a precondition and stores the title.
type Precondition struct {
	Text       string `json:"text"`
	Steps      []Step `json:"steps"`
	SharedStep bool   `json:"shared_step"`
}

// FolderPrecondition is a precondition that a case gets from one of its folders.
type FolderPrecondition struct {
	Precondition `tstype:",extends"`
	FolderID     int64  `json:"folder_id"`
	FolderName   string `json:"folder_name"`
}

// FolderTag is a tag that a case gets from one of its folders.
type FolderTag struct {
	Tag        string `json:"tag"`
	FolderID   int64  `json:"folder_id"`
	FolderName string `json:"folder_name"`
}

type SharedStepRef struct {
	Number  int           `json:"number"`
	Title   string        `json:"title"`
	Version int           `json:"version"`
	Steps   []SharedLine  `json:"steps"`
	Params  []SharedParam `json:"params"`
}

type ParamType string

const (
	ParamText   ParamType = "text"
	ParamList   ParamType = "list"
	ParamSecret ParamType = "secret"
)

type Param struct {
	Key     string    `json:"key"`
	Type    ParamType `json:"type"`
	Options []string  `json:"options"`
}

type DataRow struct {
	// RowKey stays the same when the row is saved again. Empty for a new row.
	RowKey string `json:"row_key"`
	// Number is the ID of the row in its case or data set: the 2 in
	// CHK-TC12-2 and in the tag @CHK-TC12-2. It does not change when the row
	// moves, and no other row gets it again. The server gives it: 0 for a new
	// row. A row that comes from a copy (a data set, "Use own rows", a
	// duplicate) keeps its number when the case did not use it before.
	Number int               `json:"number"`
	Values map[string]string `json:"values"`
}

// CaseContent is the part of a case that is versioned. Each save stores all of it.
type CaseContent struct {
	Title         string         `json:"title"`
	Preconditions []Precondition `json:"preconditions"`
	Priority      string         `json:"priority"` // high | medium | low
	OwnerID       *int64         `json:"owner_id"`
	Tags          []string       `json:"tags"`
	Steps         []Step         `json:"steps"`
	Params        []Param        `json:"params"`
	Rows          []DataRow      `json:"rows"`
	// DataSetID is the data set that the case uses for its test data. Then
	// Params and Rows are the ones of the data set, and a save ignores them.
	DataSetID *int64 `json:"data_set_id"`
	// DataSetName is for the screen. A save ignores it.
	DataSetName string `json:"data_set_name"`
	// Definitions are the own definitions of the case: objects that its text
	// mentions with [[name]]. A save with no value (null) keeps the stored
	// list; [] removes them all. A save keeps the ID of each definition that
	// it sends with its ID, so its mentions stay linked to it.
	Definitions []Definition `json:"definitions"`
}

// DataSet is test data with a name, that more than one case can use.
type DataSet struct {
	ID     int64     `json:"id"`
	Name   string    `json:"name"`
	Params []Param   `json:"params"`
	Rows   []DataRow `json:"rows"`
	// UsedIn is how many cases use the data set now. Archived cases count.
	UsedIn    int       `json:"used_in"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DataSetInput struct {
	Name   string    `json:"name"`
	Params []Param   `json:"params"`
	Rows   []DataRow `json:"rows"`
}

type Case struct {
	Number      int    `json:"number"`
	ProjectKey  string `json:"project_key"`
	FolderID    *int64 `json:"folder_id"`
	Automation  string `json:"automation"`   // manual | automated
	ReviewState string `json:"review_state"` // draft | accepted
	SyncState   string `json:"sync_state"`   // none | in_sync | drifted
	// CodeCompare says if the test follows the case: "" (no test read yet),
	// waiting (the check waits for the AI), off, same, differs, gone.
	CodeCompare string `json:"code_compare"`
	CodeFile    string `json:"code_file"`
	CodeLine    *int   `json:"code_line"`
	// UntestedRows is the number of data rows that no linked test covers.
	// An automated case with such rows is "Partly automated".
	UntestedRows int  `json:"untested_rows"`
	Archived     bool `json:"archived"`
	// Quarantined: the case does not count for the pass rule of a run.
	Quarantined bool      `json:"quarantined"`
	Version     int       `json:"version"`
	Versions    int       `json:"versions"` // how many versions exist
	Owner       *UserRef  `json:"owner"`
	UpdatedAt   time.Time `json:"updated_at"`
	// FolderPreconditions come from the folders of the case, the top folder
	// first. A save ignores them.
	FolderPreconditions []FolderPrecondition `json:"folder_preconditions"`
	// FolderTags are the tags that the case gets from its folders, the top
	// folder first, each tag one time. A tag that the case has itself is not
	// in the list. A save ignores them.
	FolderTags  []FolderTag `json:"folder_tags"`
	CaseContent `tstype:",extends"`
}

// CaseSummary is one line of the case list.
type CaseSummary struct {
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	FolderID    *int64   `json:"folder_id"`
	Priority    string   `json:"priority"`
	Tags        []string `json:"tags"`
	Automation  string   `json:"automation"`
	ReviewState string   `json:"review_state"`
	SyncState   string   `json:"sync_state"`
	CodeCompare string   `json:"code_compare"` // as Case.CodeCompare
	// UntestedRows as Case.UntestedRows.
	UntestedRows int       `json:"untested_rows"`
	Owner        *UserRef  `json:"owner"`
	StepCount    int       `json:"step_count"`
	RowCount     int       `json:"row_count"`
	UpdatedAt    time.Time `json:"updated_at"`
	Quarantined  bool      `json:"quarantined"`
	// LastRuns are the results of the case in its last 5 runs, oldest first.
	LastRuns []string `json:"last_runs"`
}

// SearchResult is one page of the search of a project: folders and cases in
// one list, with the count of each filter option.
type SearchResult struct {
	Items []SearchItem `json:"items"`
	// Folders and Cases count all results of each kind, not only this page.
	Folders int           `json:"folders"`
	Cases   int           `json:"cases"`
	Facets  []SearchFacet `json:"facets"`
}

// SearchItem is a folder or a case: Kind says which field is set.
type SearchItem struct {
	Kind   string        `json:"kind"` // folder | case
	Folder *SearchFolder `json:"folder"`
	Case   *SearchCase   `json:"case"`
}

type SearchFolder struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
	// DescriptionExcerpt is the text of the Markdown description without its marks: only the part with the words when it is long.
	DescriptionExcerpt string `json:"description_excerpt"`
	// DescriptionMatch is true when the words are in the description, not in the name.
	DescriptionMatch bool `json:"description_match"`
	CaseCount        int  `json:"case_count"`   // with the cases of the folders inside
	FolderCount      int  `json:"folder_count"` // the folders directly inside
}

type SearchCase struct {
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	FolderID    *int64   `json:"folder_id"`
	Priority    string   `json:"priority"`
	Tags        []string `json:"tags"`
	Automation  string   `json:"automation"`
	ReviewState string   `json:"review_state"`
	SyncState   string   `json:"sync_state"`
	CodeCompare string   `json:"code_compare"`
	// UntestedRows as Case.UntestedRows.
	UntestedRows int       `json:"untested_rows"`
	Quarantined  bool      `json:"quarantined"`
	Owner        *UserRef  `json:"owner"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// SearchFacet is a filter of the search page (status, priority, owner, tag)
// with its options. The count of an option is the number of cases that the
// search gives with that option, and with the other filters as they are.
type SearchFacet struct {
	Name    string         `json:"name"`
	Options []SearchOption `json:"options"`
}

type SearchOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// CaseCounts are the numbers of drafts, drifted, manual and flaky cases.
type CaseCounts struct {
	Drafts  int `json:"drafts"`
	Drifted int `json:"drifted"`
	Manual  int `json:"manual"`
	Flaky   int `json:"flaky"`
}

// ProfileSaved is the answer of a save of "Your settings".
type ProfileSaved struct {
	User `tstype:",extends"`
	// TokensRemoved is how many API tokens the save removed: a new password
	// removes each API token of the member. The screen says the number.
	TokensRemoved int `json:"tokens_removed"`
}

// ProfileUpdate changes the name or the password of the signed-in member.
type ProfileUpdate struct {
	Name            *string `json:"name,omitempty"`
	CurrentPassword string  `json:"current_password,omitempty"`
	NewPassword     string  `json:"new_password,omitempty"`
	TimeZone        *string `json:"time_zone,omitempty"` // empty text: the time zone of the browser
	Theme           *string `json:"theme,omitempty"`
}

type CaseList struct {
	Cases []CaseSummary `json:"cases"`
	Total int           `json:"total"`
}

type CaseCreate struct {
	FolderID    *int64 `json:"folder_id"`
	CaseContent `tstype:",extends"`
}

// CaseSave makes a new version of a case.
type CaseSave struct {
	// BaseVersion is the version the person started to edit. The save is
	// refused when a newer version exists.
	BaseVersion int `json:"base_version"`
	CaseContent `tstype:",extends"`
}

// CasePreviewInput is the draft of the case editor for "Preview run". Number
// is the case that the editor shows, null for a new case. FolderID is the
// folder of the draft. The answer is a RunItem with one result for each data
// row, as a run would copy the case now. Nothing is saved.
type CasePreviewInput struct {
	Number      *int   `json:"number"`
	FolderID    *int64 `json:"folder_id"`
	CaseContent `tstype:",extends"`
}

// CaseMove changes things that are not part of a version.
type CaseMove struct {
	FolderID *int64 `json:"folder_id,omitempty"`
	NoFolder bool   `json:"no_folder,omitempty"`
	Archived *bool  `json:"archived,omitempty"`
}

// RowSuggestions are the data rows that the AI suggests for a case.
type RowSuggestions struct {
	// Waiting: the AI still works on a request for this case.
	Waiting bool            `json:"waiting"`
	Rows    []RowSuggestion `json:"rows"`
}

type RowSuggestion struct {
	ID     int64             `json:"id"`
	Values map[string]string `json:"values"`
	Why    string            `json:"why"`
}

type RowSuggestionDecide struct {
	Status string `json:"status"` // added | dismissed
}

// StepSuggestions are the steps that the AI wrote for a case after a request.
type StepSuggestions struct {
	// Waiting: the AI still works on a request for this case.
	Waiting bool             `json:"waiting"`
	Items   []StepSuggestion `json:"items"`
}

type StepSuggestion struct {
	ID      int64        `json:"id"`
	Request string       `json:"request"` // what the member asked for
	Steps   []SharedLine `json:"steps"`
}

// StepRequest says what the new steps must do.
type StepRequest struct {
	Text string `json:"text"`
}

// CaseBulk makes one change to many cases. Each field that is set is one
// change; the others stay.
type CaseBulk struct {
	Numbers    []int    `json:"numbers"`
	FolderID   *int64   `json:"folder_id,omitempty"`
	NoFolder   bool     `json:"no_folder,omitempty"`
	Archived   *bool    `json:"archived,omitempty"`
	Priority   string   `json:"priority,omitempty"`
	OwnerID    *int64   `json:"owner_id,omitempty"`
	NoOwner    bool     `json:"no_owner,omitempty"`
	AddTags    []string `json:"add_tags,omitempty"`
	RemoveTags []string `json:"remove_tags,omitempty"`
}

type CaseBulkResult struct {
	// Cases is how many cases the request named.
	Cases int `json:"cases"`
	// Versions is how many of them got a new version.
	Versions int `json:"versions"`
}

// CaseNeighbors says where a case is in the case list, for "2 of 24" and the
// previous and next links: the list of the folder and sort of the request (the
// folder of the case, by number, by default).
type CaseNeighbors struct {
	Position int  `json:"position"` // 1 for the first case; 0 for an archived case
	Total    int  `json:"total"`
	Prev     *int `json:"prev"`
	Next     *int `json:"next"`
}

// RowClash is a group of data rows that the same two or more tests cover.
type RowClash struct {
	// Rows are the numbers of the rows. Empty for a case with no data rows:
	// the tests all cover the case itself.
	Rows  []int       `json:"rows"`
	Tests []ClashTest `json:"tests"`
}

// ClashTest names one test of a RowClash.
type ClashTest struct {
	ID    int64  `json:"id"`
	File  string `json:"file"`
	Line  *int   `json:"line"`
	Title string `json:"title"`
}

// CaseCode is the Playwright test of an automated case, as testgem read it
// from the repository at the last sync.
// CaseCode is the Automation tab of a case: its tests, the rows that they
// cover, and one test with its steps and its check (the fields from File
// on). A case can have more than one test, for example one for each data row.
type CaseCode struct {
	// Tests are all tests that link the case, by file and line. Empty when
	// no test is linked.
	Tests []CaseTest `json:"tests"`
	// Rows says which data rows of the case have a test.
	Rows CaseTestRows `json:"rows"`
	// Clashes are the data rows with more than one test. One row has one
	// test: a person merges the tests, splits the row, or makes a new case.
	Clashes []RowClash `json:"clashes"`
	// TestID is the test that the fields below are about: the one of the
	// request ("?test="), else the one that most needs a person. 0 when no
	// test is linked.
	TestID int64  `json:"test_id"`
	File   string `json:"file"`
	Line   *int   `json:"line"`
	Title  string `json:"title"` // the title of the test in the code
	// Kind is "playwright", "gherkin", or "" when no test is linked.
	Kind string `json:"kind"`
	// Code is empty when testgem did not read the code yet. For a Playwright
	// test it starts with the beforeAll and beforeEach blocks of the file that
	// run for the test, below the line "// Before the test".
	Code      string `json:"code"`
	SyncState string `json:"sync_state"`
	// Compare says if the test follows the case:
	// "" (testgem did not read the test yet), "waiting" (the test or the case
	// changed, and the check waits for the AI), "off", "same" (follows),
	// "differs" (a person must look: see Findings), "gone".
	Compare string `json:"compare"`
	// Wait says why the check waits, when Compare is "waiting": "ai" (the AI
	// checks it), "off" (no AI key), "paused" (the AI is paused: WaitReason),
	// "failed" (the last check of the AI failed: WaitReason; testgem tries
	// again at a sync, 1 hour after the failure).
	Wait       string `json:"wait"`
	WaitReason string `json:"wait_reason"`
	// Findings say why a person must look, when Compare is "differs".
	Findings []CodeFinding `json:"findings"`
	// Guide are the steps of the case that the test must follow, a shared step
	// as one step with its title. A finding names its step. Empty when no
	// test is linked.
	Guide []CodeStep `json:"guide"`
	// Note is the reason of the last check, in one sentence.
	Note string `json:"note"`
	// CheckedHow says who made the last check: "ai", "words" (the words of
	// the steps are the same), "member" (a person said that the test is
	// fine), "update" (a person accepted an update of the case from the
	// code), "rule" (a rule of testgem sent it to a person), "" (no check yet).
	CheckedHow string     `json:"checked_how"`
	CheckedAt  *time.Time `json:"checked_at"`
	CheckedBy  *UserRef   `json:"checked_by"`
	// ApprovedCode is the code of the test at the last time that the AI or a
	// person said that it follows the case. Empty when there is none yet.
	// The checks compare the code now with it.
	ApprovedCode string `json:"approved_code"`
	// IssueURL is the GitHub issue that a person raised to change the test.
	IssueURL string `json:"issue_url"`
	// ReviewRev names the code and the case that the findings are about,
	// when Compare is "differs". "This is fine" sends it back, so that it
	// never accepts code that the person did not see.
	ReviewRev string `json:"review_rev"`
	// Warning says that the tag of the case is in more than one test.
	Warning string `json:"warning"`
	// Background is the lines of the Background of a Gherkin scenario (empty
	// for a Playwright test), as the
	// code has them (with Given, And …). The compare puts them next to the
	// preconditions of the case.
	Background []string `json:"background"`
	// Steps are the steps of the test: the test.step() names of Playwright,
	// or the steps of a Gherkin scenario.
	Steps []CodeStep `json:"steps"`
	// PreDiffs and StepDiffs are the rows of the compare that differ: the
	// preconditions next to the lines of the Background, and the steps of the
	// case next to the steps of the code. Empty when the compare is off or
	// when nothing differs.
	PreDiffs  []CodeRow `json:"pre_diffs"`
	StepDiffs []CodeRow `json:"step_diffs"`
	// SameRows counts the rows of the compare that are the same.
	SameRows int `json:"same_rows"`
	// URL is the file on GitHub, or empty when the project has no repository.
	URL string `json:"url"`
}

// CaseTest is one test that links a case.
type CaseTest struct {
	ID    int64  `json:"id"`
	File  string `json:"file"`
	Line  *int   `json:"line"`
	Title string `json:"title"` // the title of the test in the code
	Kind  string `json:"kind"`  // playwright | gherkin | "" (not read yet)
	// Compare as CaseCode.Compare, for this test.
	Compare string `json:"compare"`
	// Problems counts the findings of this test, when Compare is "differs".
	Problems int `json:"problems"`
	// AllRows: the test covers each data row (a tag of the whole case).
	AllRows bool `json:"all_rows"`
	// Rows are the numbers of the data rows that the test covers, when not
	// AllRows.
	Rows []int `json:"rows"`
	// RowsUnknown: the test computes its row in the code (@KEY-TCn-${row}),
	// and no Playwright report named its rows yet.
	RowsUnknown bool `json:"rows_unknown"`
	// URL is the test on GitHub, or empty when the project has no repository.
	URL string `json:"url"`
}

// CaseTestRows says which data rows of a case have a test.
type CaseTestRows struct {
	// Total is the number of data rows of the case now (0: no rows).
	Total int `json:"total"`
	// Numbers are the numbers of the rows, in their order.
	Numbers []int `json:"numbers"`
	// Untested are the numbers of the rows that no test covers, in the order
	// of the rows. A CI run leaves them out: a person tests them in a manual run.
	Untested []int `json:"untested"`
	// Unknown: a test computes its row, and no report named its rows yet.
	Unknown bool `json:"unknown"`
}

// CodeFinding is one reason why a person must look at the test of a case.
type CodeFinding struct {
	// Kind: "check_gone", "step_gone" and "skip" come from the rules of
	// testgem (the test has fewer checks or steps than the approved code, or
	// a new skip). "ai" comes from the AI. "not_ok" comes from a lead.
	Kind string `json:"kind"`
	// Step is the number of the step of the guide that the finding is about
	// (CaseCode.Guide, from 1), or 0: the finding is about the whole test.
	Step int    `json:"step"`
	Text string `json:"text"`
}

// CodeAccept is "This is fine" for the test of a case.
type CodeAccept struct {
	// ReviewRev is the review_rev of the CaseCode that the person saw.
	ReviewRev string `json:"review_rev"`
}

// CodeIssue is the text of a GitHub issue that asks to change the test of a
// case: the draft that testgem writes, and what the person sends.
type CodeIssue struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// CodeCheck is one check of a change of a test: the AI or a person decided
// it, or it went to a person.
type CodeCheck struct {
	ID         int64  `json:"id"`
	CaseNumber int    `json:"case_number"`
	CaseTitle  string `json:"case_title"`
	// File is the file of the test that was checked, or empty when the test
	// is not linked to the case any more.
	File string `json:"file"`
	// Result: "ai_ok" (the AI said that the test still follows the case),
	// "review" (the change went to a person), "member_ok" (a person said that
	// the test is fine), "update" (a person accepted an update of the case
	// from the code), "not_ok" (a lead said that a change is not OK).
	Result string `json:"result"`
	// Source says who sent a "review" to a person: "rule" or "ai".
	Source   string        `json:"source"`
	Note     string        `json:"note"`
	Findings []CodeFinding `json:"findings"`
	// OldCode is the approved code before the check, NewCode the code that
	// was checked.
	OldCode string   `json:"old_code"`
	NewCode string   `json:"new_code"`
	By      *UserRef `json:"by"`
	Model   string   `json:"model"`
	// CanRevert is true when a lead can say "Not OK": the check accepted the
	// code that the case still has as its approved code.
	CanRevert bool      `json:"can_revert"`
	Reverted  bool      `json:"reverted"`
	CreatedAt time.Time `json:"created_at"`
}

type CodeCheckList struct {
	Checks []CodeCheck `json:"checks"`
	Total  int         `json:"total"`
}

// CodeStep is one step: of the code, or of a case with its shared steps
// written out.
type CodeStep struct {
	Action   string `json:"action"`
	Expected string `json:"expected"`
	// Lines are the lines of a Gherkin step as the code has them, with their
	// words (When, Then, And …). Empty for Playwright and for a case.
	Lines []string `json:"lines,omitempty"`
	// SharedNumber is the number of the shared step when this step of a case
	// is a shared step. The compare counts a shared step as one step, with
	// its title as the action. 0 for an inline step and for the code.
	SharedNumber int `json:"shared_number,omitempty"`
}

// CodeRow is one row of the compare. Case or Code is null when that side
// has no step (or precondition) for this row.
type CodeRow struct {
	// Place is the number of the row in the full compare (1, 2 …).
	Place int       `json:"place"`
	Case  *CodeStep `json:"case"`
	Code  *CodeStep `json:"code"`
	Same  bool      `json:"same"`
	// Folder is the name of the folder of a precondition of the case that
	// comes from a folder. Empty for an own precondition and for a step.
	Folder string `json:"folder"`
}

// CaseRunResult is the result of a case in one run.
type CaseRunResult struct {
	Run         int             `json:"run"`
	RunName     string          `json:"run_name"`
	TypeName    string          `json:"type_name"`
	Source      string          `json:"source"`     // manual | ci
	RunStatus   string          `json:"run_status"` // open | closed
	Environment string          `json:"environment"`
	CreatedAt   time.Time       `json:"created_at"`
	Version     int             `json:"version"` // the version of the case that ran
	Status      string          `json:"status"`  // the worst row
	Rows        []CaseRowResult `json:"rows"`
}

type CaseRowResult struct {
	// Position is the place of the data row in the run, from 0.
	Position int `json:"position"`
	// RowNumber is the ID of the data row (DataRow.Number), 0 for a case
	// with no data rows.
	RowNumber int `json:"row_number"`
	// RowKey is the data row. It is empty for a case with no data rows.
	RowKey       string `json:"row_key"`
	Status       string `json:"status"`
	FailureLabel string `json:"failure_label"`
	DurationMS   *int   `json:"duration_ms"`
}

type FieldChange struct {
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
	// For a change of a step screenshot: the old and the new picture.
	OldImage *StepImage `json:"old_image,omitempty"`
	NewImage *StepImage `json:"new_image,omitempty"`
}

type Version struct {
	Version      int           `json:"version"`
	Current      bool          `json:"current"`
	AuthorKind   string        `json:"author_kind"` // user | ai
	Author       *UserRef      `json:"author"`
	Source       string        `json:"source"`
	Acceptance   string        `json:"acceptance"` // direct | accepted | auto_accepted
	AcceptedBy   *UserRef      `json:"accepted_by"`
	Summary      string        `json:"summary"`
	Why          string        `json:"why"`
	RestoredFrom *int          `json:"restored_from"`
	UndoUntil    *time.Time    `json:"undo_until"`
	CreatedAt    time.Time     `json:"created_at"`
	Changes      []FieldChange `json:"changes"`
}

// SharedChange is a new version of a shared step that changed a case, because
// the version of the case at that time used the shared step. It is not a
// version of the case.
type SharedChange struct {
	SharedNumber int           `json:"shared_number"`
	Title        string        `json:"title"`
	Version      int           `json:"version"`
	Author       *UserRef      `json:"author"`
	ByAI         bool          `json:"by_ai"`
	Summary      string        `json:"summary"`
	CreatedAt    time.Time     `json:"created_at"`
	Changes      []FieldChange `json:"changes"`
	// Gone is true when the shared step was deleted or converted back to steps
	// later. Its page and its history do not open any more.
	Gone bool `json:"gone"`
}

// FolderHistoryItem is one change in the history of a folder.
type FolderHistoryItem struct {
	// ID names a change of the name or the description (for its lines and the restore). It is 0 for
	// a change of the preconditions.
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"` // name | description | preconditions
	Author    *UserRef  `json:"author"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
	// Changes are the old and the new name, or the lines of the preconditions. It is empty for a
	// description: ask for the change to get its lines.
	Changes []FieldChange `json:"changes"`
	// CanRestore: the name or the description from before the change is not the one of now.
	CanRestore bool `json:"can_restore"`
}

// FolderTextChange is a change of the name or the description of a folder, line by line. The old
// text is the lines that are same or removed.
type FolderTextChange struct {
	ID    int64      `json:"id"`
	Kind  string     `json:"kind"` // name | description
	Lines []TextLine `json:"lines"`
}

const (
	LineSame    = "same"
	LineAdded   = "added"
	LineRemoved = "removed"
)

type TextLine struct {
	Op   string `json:"op"` // same | added | removed
	Text string `json:"text"`
}

// FolderChange is a change of the preconditions of a folder that the case is
// in now (or of a folder above it). It is not a version of the case.
type FolderChange struct {
	FolderID   int64         `json:"folder_id"`
	FolderName string        `json:"folder_name"`
	Author     *UserRef      `json:"author"`
	Summary    string        `json:"summary"`
	CreatedAt  time.Time     `json:"created_at"`
	Changes    []FieldChange `json:"changes"`
}

type RestoreRequest struct {
	Version int `json:"version"`
}

// ---- Shared steps ----------------------------------------------------------

type SharedLine struct {
	Action   string     `json:"action"`
	Expected string     `json:"expected"`
	Image    *StepImage `json:"image,omitempty"`
}

type SharedParam struct {
	Key     string    `json:"key"`
	Type    ParamType `json:"type"`
	Options []string  `json:"options"`
	Default string    `json:"default"`
}

type SharedContent struct {
	Title   string        `json:"title"`
	OwnerID *int64        `json:"owner_id"`
	Steps   []SharedLine  `json:"steps"`
	Params  []SharedParam `json:"params"`
}

type SharedStep struct {
	Number        int       `json:"number"`
	ProjectKey    string    `json:"project_key"`
	FolderID      *int64    `json:"folder_id"`
	ReviewState   string    `json:"review_state"`
	Version       int       `json:"version"`
	Owner         *UserRef  `json:"owner"`
	UsedIn        int       `json:"used_in"` // cases whose current version uses this step
	UpdatedAt     time.Time `json:"updated_at"`
	SharedContent `tstype:",extends"`
}

type SharedSummary struct {
	Number      int      `json:"number"`
	Title       string   `json:"title"`
	FolderID    *int64   `json:"folder_id"`
	ReviewState string   `json:"review_state"`
	StepCount   int      `json:"step_count"`
	UsedIn      int      `json:"used_in"`
	Owner       *UserRef `json:"owner"`
	// Params holds the names of the parameters, in their order.
	Params []string `json:"params"`
	// UpdatedAt and UpdatedBy are the time and the author of the current version.
	// UpdatedBy is nil for a change by the AI or by a member who was removed.
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy *UserRef  `json:"updated_by"`
	ByAI      bool      `json:"by_ai"`
}

// SharedPick is a shared step in the list of the picker "Insert shared steps":
// its current version with the lines, so the screen shows them before the insert.
type SharedPick struct {
	Number   int           `json:"number"`
	Title    string        `json:"title"`
	FolderID *int64        `json:"folder_id"`
	Version  int           `json:"version"`
	UsedIn   int           `json:"used_in"`
	Steps    []SharedLine  `json:"steps"`
	Params   []SharedParam `json:"params"`
	// MatchStep is the place (from 1) of the first line that matches the
	// search, when the title and the ID do not match. 0: no such line.
	MatchStep int `json:"match_step"`
}

// SharedPickList is one part of the search of the picker, with the count of
// all the shared steps that match.
type SharedPickList struct {
	Shared []SharedPick `json:"shared"`
	Total  int          `json:"total"`
}

type SharedCreate struct {
	FolderID      *int64 `json:"folder_id"`
	SharedContent `tstype:",extends"`
}

type SharedSave struct {
	BaseVersion   int `json:"base_version"`
	SharedContent `tstype:",extends"`
}

// SharedMove puts a shared step in a folder, or in no folder.
type SharedMove struct {
	FolderID *int64 `json:"folder_id,omitempty"`
	NoFolder bool   `json:"no_folder,omitempty"`
}

type SharedUsage struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	// LastRun is the result of the case in its newest run: passed, failed,
	// blocked, skipped or untested. Empty: the case was in no run.
	LastRun string `json:"last_run"`
}

// ---- Definitions -----------------------------------------------------------

// Definition is a definition of a case, in the content of the case. ID is 0
// for a new one.
type Definition struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Category: see DefinitionEntry. Empty: none.
	Category string `json:"category"`
	Text     string `json:"text"`
}

type DefinitionLevel string

const (
	DefinitionProject DefinitionLevel = "project"
	DefinitionFolder  DefinitionLevel = "folder"
	DefinitionCase    DefinitionLevel = "case"
)

// DefinitionEntry is a definition of the project, of a folder of cases or of
// a case: an object that a text can mention with [[name]].
type DefinitionEntry struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Category is a word of the team for the kind of object, for example
	// "Product". Empty: none. A text mentions a definition with a category as
	// [[Category: name]]; a save writes it in front of the name when it is not there.
	Category string          `json:"category"`
	Text     string          `json:"text"`
	Level    DefinitionLevel `json:"level"`
	// FolderID and FolderName: the folder of a folder definition.
	FolderID   *int64 `json:"folder_id"`
	FolderName string `json:"folder_name"`
	// CaseNumber: the case of a case definition.
	CaseNumber *int      `json:"case_number"`
	UpdatedAt  time.Time `json:"updated_at"`
	// UpdatedBy is nil for a case definition and for a member who was removed.
	UpdatedBy *UserRef `json:"updated_by"`
}

// DefinitionInput makes or changes a definition of the project or of a
// folder. FolderID is for a new definition only: no value makes a definition
// of the project. A definition of a case is part of the content of the case.
type DefinitionInput struct {
	Name string `json:"name"`
	// Category: no value keeps the category of a definition that exists; ""
	// removes it.
	Category *string `json:"category,omitempty"`
	Text     string  `json:"text"`
	FolderID *int64  `json:"folder_id,omitempty"`
}

// DefinitionDetail is one definition with the places that mention it and its changes.
type DefinitionDetail struct {
	DefinitionEntry `tstype:",extends"`
	UsedIn          []DefinitionUse    `json:"used_in"`
	History         []DefinitionChange `json:"history"`
}

// DefinitionUse is a place whose text mentions a definition now: a case (its
// current version), a shared step (its current version), a folder or a data set.
type DefinitionUse struct {
	Kind string `json:"kind"` // case | shared_step | folder | data_set
	// Number is the number of a case or a shared step; ID is the ID of a folder or a data set.
	Number int    `json:"number"`
	ID     int64  `json:"id"`
	Title  string `json:"title"`
}

// DefinitionChange is one save of a definition, newest first.
type DefinitionChange struct {
	At time.Time `json:"at"`
	By *UserRef  `json:"by"`
	// Summary: "Created", or each change: "Renamed from “Old”", "Category “Product”", "Changed the text".
	Summary string `json:"summary"`
}

// ---- Runs ------------------------------------------------------------------

// RunType says which cases a run gets and when the run counts as passed.
type RunType struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	ScopeKind      string   `json:"scope_kind"` // all | tags | folders | ai (the AI picks the cases for what changed)
	ScopeTags      []string `json:"scope_tags"`
	ScopeFolderIDs []int64  `json:"scope_folder_ids"`
	PassRule       string   `json:"pass_rule"` // all_pass | min_share | no_new_failures
	PassShare      int      `json:"pass_share"`
	FailOnHigh     bool     `json:"fail_on_high"`
	// StartedBy says how a run of this type starts: person | ci_schedule | ci_pr | ci_deploy.
	StartedBy string `json:"started_by"`
	// Branch: a Playwright report from this branch with no run type name gets
	// this run type, when CI starts the type. Empty: no match by branch.
	Branch string `json:"branch"`
	// AlwaysTags: the cases with one of these tags are in each run of the type.
	AlwaysTags []string `json:"always_tags"`
	// CaseCount is how many cases a run of this type gets today.
	CaseCount int `json:"case_count"`
	// RunCount is how many runs used this type.
	RunCount int `json:"run_count"`
}

type RunTypeInput struct {
	Name           string   `json:"name"`
	ScopeKind      string   `json:"scope_kind"`
	ScopeTags      []string `json:"scope_tags"`
	ScopeFolderIDs []int64  `json:"scope_folder_ids"`
	PassRule       string   `json:"pass_rule"`
	PassShare      int      `json:"pass_share"`
	FailOnHigh     bool     `json:"fail_on_high"`
	StartedBy      string   `json:"started_by"` // empty: person
	Branch         string   `json:"branch"`
	AlwaysTags     []string `json:"always_tags"`
}

// RunCounts counts the cases of a run by their result. The result of a case
// with data rows is its worst row.
type RunCounts struct {
	Total    int `json:"total"`
	Passed   int `json:"passed"`
	Failed   int `json:"failed"`
	Blocked  int `json:"blocked"`
	Skipped  int `json:"skipped"`
	Untested int `json:"untested"`
}

type RunSummary struct {
	Number      int    `json:"number"`
	Name        string `json:"name"`
	TypeName    string `json:"type_name"`
	Status      string `json:"status"`   // open | closed
	RuleMet     *bool  `json:"rule_met"` // null while the run is open
	PassRule    string `json:"pass_rule"`
	PassShare   int    `json:"pass_share"`
	FailOnHigh  bool   `json:"fail_on_high"`
	Environment string `json:"environment"`
	Build       string `json:"build"`
	// DataSetName is the data set that the run used in place of the test data of its cases, or empty.
	DataSetName string     `json:"data_set_name"`
	Source      string     `json:"source"` // manual | ci
	Branch      string     `json:"branch"`
	Commit      string     `json:"commit"`
	Counts      RunCounts  `json:"counts"`
	StartedBy   *UserRef   `json:"started_by"`
	CreatedAt   time.Time  `json:"created_at"`
	ClosedAt    *time.Time `json:"closed_at"`
}

type RunCreate struct {
	Name        string `json:"name"`
	RunTypeID   *int64 `json:"run_type_id"`
	Environment string `json:"environment"`
	Build       string `json:"build"`
	// CaseNumbers picks the cases by hand. Empty: the cases of the run type.
	CaseNumbers []int `json:"case_numbers"`
	// RepeatRun copies the cases of an earlier run. With RepeatOnlyFailed,
	// only its failed and blocked cases.
	RepeatRun *int `json:"repeat_run"`
	// DataSetID is a data set for this run only. A case whose parameters are
	// all in the data set runs with the rows of the data set.
	DataSetID *int64 `json:"data_set_id"`
	// PickID is the pick of the AI that CaseNumbers come from. The run keeps
	// the commit of the pick and the reason for each case.
	PickID           *int64 `json:"pick_id"`
	RepeatOnlyFailed bool   `json:"repeat_only_failed"`
	AssigneeID       *int64 `json:"assignee_id"`
	// SplitBetween shares the cases between these members, in turn. It wins over AssigneeID.
	SplitBetween []int64 `json:"split_between"`
}

// RunPrecondition is a precondition as a run copied it. Folder is the name of
// the folder that it came from, "" for a precondition of the case.
type RunPrecondition struct {
	Text   string    `json:"text"`
	Folder string    `json:"folder"`
	Steps  []RunStep `json:"steps"`
	// SharedStep: the precondition is a shared step (Text is its title, and
	// Steps are its lines).
	SharedStep bool `json:"shared_step"`
}

// RunStep is one step of a case as it was when the run started. The steps of
// a shared step are written out, with the title of the shared step.
type RunStep struct {
	Action      string     `json:"action"`
	Expected    string     `json:"expected"`
	SharedTitle string     `json:"shared_title"`
	Image       *StepImage `json:"image,omitempty"` // the screenshot of the case
}

type RunResult struct {
	ID          int64             `json:"id"`
	RowPosition int               `json:"row_position"`
	RowNumber   int               `json:"row_number"` // the ID of the row (DataRow.Number), 0 for a case with no rows
	RowKey      *string           `json:"row_key"`
	Values      map[string]string `json:"values"`
	Status      string            `json:"status"` // untested | passed | failed | blocked | skipped
	Actual      string            `json:"actual"`
	// StepMarks holds the steps the tester marked: step index to passed or failed.
	StepMarks map[string]string `json:"step_marks"`
	// PreMarks holds the preconditions the tester marked: index to met or not_met.
	PreMarks     map[string]string `json:"pre_marks"`
	Source       string            `json:"source"`        // manual | playwright
	FailureLabel *string           `json:"failure_label"` // product_bug | test_issue | environment
	Flaky        bool              `json:"flaky"`         // passed only after a retry
	IssueURL     string            `json:"issue_url"`     // the bug that was filed for this result
	Attachments  []Attachment      `json:"attachments"`
	Tests        []PlaywrightTest  `json:"tests"` // the Playwright tests behind this result
	ExecutedBy   *UserRef          `json:"executed_by"`
	ExecutedAt   *time.Time        `json:"executed_at"`
}

// Attachment is a screenshot, video or other file of a result.
type Attachment struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	// Step is the step (from 1) of a screenshot that a tester added to one
	// step. Empty for a file of the whole result.
	Step      *int      `json:"step,omitempty"`
	CreatedBy *UserRef  `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

type RunItem struct {
	ID            int64             `json:"id"`
	CaseNumber    int               `json:"case_number"`
	CaseVersion   int               `json:"case_version"`
	Title         string            `json:"title"`
	Priority      string            `json:"priority"`
	Automation    string            `json:"automation"`
	Assignee      *UserRef          `json:"assignee"`
	Status        string            `json:"status"` // the worst row
	Preconditions []RunPrecondition `json:"preconditions"`
	Steps         []RunStep         `json:"steps"`
	Params        []Param           `json:"params"`
	// Quarantined: the case does not count for the pass rule of this run.
	Quarantined bool `json:"quarantined"`
	// PickReason says why the case is in the run, when the AI picked the cases. Empty for other runs.
	PickReason string `json:"pick_reason"`
	// Defaults are the default values of the shared step parameters. A data
	// row value wins over a default.
	Defaults map[string]string `json:"defaults"`
	// Definitions are the definitions that the case mentions, as they were
	// when the run started. The text of the run names each one with its Name,
	// which is unique in the run.
	Definitions []RunDefinition `json:"definitions"`
	Results     []RunResult     `json:"results"`
	// LeftOutRows are the numbers of the data rows of the case that a CI run
	// left out, because no test covers them. A person tests them in a manual
	// run. Empty in other runs.
	LeftOutRows []int `json:"left_out_rows"`
}

// RunDefinition is a definition as a run shows it. Name is the name with its
// category ("Product: Simple product"), and with the place of a folder or case
// definition ("Simple product – CHK-TC12"), so that two definitions with one
// name stay apart in a run.
type RunDefinition struct {
	Name  string          `json:"name"`
	Text  string          `json:"text"`
	Level DefinitionLevel `json:"level"`
	// From is the name of the folder of a folder definition, the case ID of a
	// case definition, and "" for a definition of the project.
	From string `json:"from"`
}

type Run struct {
	RunSummary `tstype:",extends"`
	ProjectKey string `json:"project_key"`
	// AISummary is what the AI wrote about the failures of the run. Empty when the AI did not look.
	AISummary string    `json:"ai_summary"`
	Items     []RunItem `json:"items"`
}

// RunList is a run with a short line for each case, for the list of a run
// page: no steps and no test data. GET .../items/{item} gives a case in full.
type RunList struct {
	RunSummary `tstype:",extends"`
	ProjectKey string `json:"project_key"`
	AISummary  string `json:"ai_summary"`
	// Folders are the folders that have a case of the run now, in themselves
	// or in a folder inside them, in the order of the folder tree.
	Folders []RunFolder `json:"folders"`
	// Items are in the order of the folder tree: the own cases of a folder,
	// then the ones of the folders inside it. The cases with no folder are last.
	Items []RunListItem `json:"items"`
}

// RunFolder is a folder of the case list, in the list of a run.
type RunFolder struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
}

type RunListItem struct {
	ID         int64  `json:"id"`
	CaseNumber int    `json:"case_number"`
	Title      string `json:"title"`
	// FolderID is the folder where the case is now, not when the run started.
	FolderID    *int64          `json:"folder_id"`
	Assignee    *UserRef        `json:"assignee"`
	Status      string          `json:"status"` // the worst row
	Quarantined bool            `json:"quarantined"`
	Results     []RunListResult `json:"results"`
}

// RunListResult is the result of one data row, without its values and marks.
type RunListResult struct {
	ID           int64   `json:"id"`
	RowPosition  int     `json:"row_position"`
	RowNumber    int     `json:"row_number"`
	Status       string  `json:"status"`
	Source       string  `json:"source"`
	Flaky        bool    `json:"flaky"`
	FailureLabel *string `json:"failure_label"`
	IssueURL     string  `json:"issue_url"`
	// Actual and Tests are for the report of a closed run. An open run leaves
	// them out. The tests have no error text.
	Actual string           `json:"actual,omitempty"`
	Tests  []PlaywrightTest `json:"tests,omitempty"`
}

// RunChange is the answer of a change of a run with ?answer=short, in place
// of the full Run: the numbers of the run, and the case that changed (null
// for a change of the whole run).
type RunChange struct {
	Run  RunSummary `json:"run"`
	Item *RunItem   `json:"item"`
}

// ResultUpdate changes one result of a run. A field with no value keeps what is
// stored: two testers can work on one case, and a save must not put back an old
// value that its sender did not change.
type ResultUpdate struct {
	Status string `json:"status,omitempty"`
	// Actual: the note of the tester. "" removes it.
	Actual *string `json:"actual,omitempty"`
	// StepMarks: place of a step (from 0) to passed or failed. It replaces all marks.
	StepMarks map[string]string `json:"step_marks,omitempty"`
	// PreMarks: place of a precondition (from 0) to met or not_met. It replaces all marks.
	PreMarks map[string]string `json:"pre_marks,omitempty"`
	// SetStepMarks and SetPreMarks change the marks that they name and keep the others. "" removes a mark.
	SetStepMarks map[string]string `json:"set_step_marks,omitempty"`
	SetPreMarks  map[string]string `json:"set_pre_marks,omitempty"`
}

type AssignRequest struct {
	AssigneeID *int64 `json:"assignee_id"`
}

// ---- API tokens ------------------------------------------------------------

type Token struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Hint       string     `json:"hint"` // the last 4 characters
	LastUsedAt *time.Time `json:"last_used_at"`
	CreatedAt  time.Time  `json:"created_at"`
	// Secret is the token itself. The server gives it one time, when the token is made.
	Secret string `json:"secret,omitempty"`
}

type TokenCreate struct {
	Name string `json:"name"`
}

// ---- Playwright results ----------------------------------------------------

// PlaywrightReport is what the @testgem/playwright reporter sends when a
// Playwright process ends. One CI job with shards sends one report per shard.
type PlaywrightReport struct {
	Project string `json:"project"` // project key
	// RunKey is the same for all shards of one CI job. They go in one run.
	RunKey      string           `json:"run_key"`
	RunType     string           `json:"run_type"` // name of a run type; can be empty
	RunName     string           `json:"run_name"`
	Branch      string           `json:"branch"`
	Commit      string           `json:"commit"`
	Environment string           `json:"environment"`
	Shard       int              `json:"shard"`       // 1 when there are no shards
	ShardTotal  int              `json:"shard_total"` // 1 when there are no shards
	Tests       []PlaywrightTest `json:"tests"`
}

type PlaywrightTest struct {
	Title      string   `json:"title"` // "checkout.spec.ts › pays with a saved card"
	File       string   `json:"file"`
	Line       int      `json:"line"`
	Tags       []string `json:"tags"`    // "@CHK-TC128", or "@CHK-TC128-2" for the data row with the number 2 of the case
	Browser    string   `json:"browser"` // the Playwright project name
	Status     string   `json:"status"`  // passed | failed | skipped | flaky
	DurationMS int      `json:"duration_ms"`
	Error      string   `json:"error"`
	Retries    int      `json:"retries"`
}

type PlaywrightReceipt struct {
	// Results gives the result ID for each case number, so that the reporter
	// can add screenshots and videos. The key "128" is the case with no data
	// rows, and "128-2" is the data row with the number 2 (@CHK-TC128-2).
	Results  map[string]int64 `json:"results"`
	Run      int              `json:"run"` // the n in RUN-n
	Linked   int              `json:"linked"`
	Unlinked int              `json:"unlinked"`
	Closed   bool             `json:"closed"` // all shards reported, the run is judged
	// Keys are the key of the project and its old keys, upper case. A tag
	// with any of them points to a case of the project, so the reporter
	// uses them to find the result of a test for its files.
	Keys []string `json:"keys"`
}

// Automation is the Playwright view of a project.
type Automation struct {
	// Automated: the cases with a test for each data row (and the cases with
	// a test and no rows).
	Automated int `json:"automated"`
	// Partly: the cases with a test and data rows that no test covers.
	Partly int `json:"partly"`
	// PartlyCases are the first 200 of them, by case number.
	PartlyCases []PartlyCase `json:"partly_cases"`
	// Clashing: the cases with a data row that more than one test covers.
	Clashing int `json:"clashing"`
	// ClashingCases are the first 200 of them, by case number.
	ClashingCases []ClashingCase `json:"clashing_cases"`
	Manual        int            `json:"manual"`
	LastRun       *RunSummary    `json:"last_run"` // the last run that CI reported
	Unlinked      []UnlinkedTest `json:"unlinked"` // tests of that run with no case
	// Pipelines are the CI pipelines that report to the project.
	Pipelines []Pipeline `json:"pipelines"`
	// Flaky is how many cases are flaky now.
	Flaky int `json:"flaky"`
	// AutoQuarantine: testgem quarantines a case when it becomes flaky.
	AutoQuarantine bool              `json:"auto_quarantine"`
	Quarantined    []QuarantinedCase `json:"quarantined"`
}

// ClashingCase is a case with a data row that more than one test covers.
type ClashingCase struct {
	Number  int        `json:"number"`
	Title   string     `json:"title"`
	Clashes []RowClash `json:"clashes"`
}

// PartlyCase is a case with a test and data rows that no test covers.
type PartlyCase struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	// Tested and Untested are the numbers of its rows with a test and with
	// none, in the order of the rows.
	// A case with a test whose rows are not known yet is not in this list.
	Tested   []int `json:"tested"`
	Untested []int `json:"untested"`
}

// PickState is what "New run" shows for a run type that lets the AI pick its cases.
type PickState struct {
	// Waiting: the AI works on a pick now.
	Waiting bool `json:"waiting"`
	// Error says why the last request gave no pick. Empty when it gave one.
	Error string `json:"error"`
	// Pick is the newest pick of the run type, or null.
	Pick *CasePick `json:"pick"`
}

// CasePick is the cases that the AI picked for what changed in the repository.
type CasePick struct {
	ID      int64  `json:"id"`
	BaseSHA string `json:"base_sha"` // empty: no earlier run to compare with
	HeadSHA string `json:"head_sha"`
	Files   int    `json:"files"` // how many files changed
	// Note says why the list is as it is, for example "3 files changed since RUN-12."
	Note      string       `json:"note"`
	Cases     []PickedCase `json:"cases"`
	CreatedAt time.Time    `json:"created_at"`
}

type PickedCase struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Why    string `json:"why"`
}

// AutomationRating is the rating of the manual cases by the AI.
type AutomationRating struct {
	ReadyCount    int `json:"ready_count"`
	NotReadyCount int `json:"not_ready_count"`
	// Unrated is how many manual cases have no rating for their current version.
	Unrated int `json:"unrated"`
	// Waiting: the AI rates cases now.
	Waiting bool `json:"waiting"`
	// Ready are the cases that are ready to automate, 100 at most.
	Ready []RatedCase `json:"ready"`
}

type RatedCase struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// Pipeline is the CI runs with one run type name on one branch.
type Pipeline struct {
	TypeName string `json:"type_name"` // empty: reports with no run type
	Branch   string `json:"branch"`
	// The last run of the pipeline.
	LastRun    int       `json:"last_run"`
	LastStatus string    `json:"last_status"` // open | closed
	RuleMet    *bool     `json:"rule_met"`
	LastAt     time.Time `json:"last_at"`
	Runs7d     int       `json:"runs_7d"` // runs in the last 7 days
}

type QuarantinedCase struct {
	Number int       `json:"number"`
	Title  string    `json:"title"`
	Since  time.Time `json:"since"`
	Reason string    `json:"reason"`
}

type QuarantineRequest struct {
	On bool `json:"on"`
}

type UnlinkedTest struct {
	Title  string `json:"title"`
	File   string `json:"file"`
	Line   *int   `json:"line"`
	Status string `json:"status"`
	// Reason says why a test with a tag counts as a test with no case: an old
	// form of the tag, or a data row that the case does not have. Empty for a
	// test with no tag.
	Reason string `json:"reason"`
}

// ---- Code map --------------------------------------------------------------
//
// The map of test cases to code. Tools outside testgem decide which code
// belongs to which case and send it. How a tool finds the links (an AI that
// reads the code, a script that runs the tests) is its own business: testgem
// keeps one map for each project. A unit is one function, or the code outside
// all functions of a file. Its hash is the content hash that the tool made:
// testgem only compares it.

// CodeMapSave is a save of the map (POST …/code-map).
type CodeMapSave struct {
	// Commit is the commit that the tool read (40 or 64 hex characters).
	Commit string `json:"commit"`
	// Tool is a free name of the tool, for the screens.
	Tool string `json:"tool"`
	// Replace says what the save replaces:
	// "list": the list of files (no units): a file that is not in the list
	// goes, a new file is "not mapped yet", the units of the other files stay.
	// "files": all units of the files in the save.
	// "cases": the links of the cases in ran and in the units (for example
	// after a run of some of the tests). The links of the other cases stay.
	// "parts": the units of the save and the units in remove (for example
	// after a check found new and changed units). Each unit of the save is
	// added, or replaces the unit with its hash (with its cases, decision and
	// note). The other units of the files stay.
	Replace string          `json:"replace"`
	Files   []CodeMapFileIn `json:"files"`
	Units   []CodeUnitIn    `json:"units"`
	// Ran are more cases whose links a save with replace "cases" replaces:
	// case IDs or tags. A case in ran and in no unit loses its links.
	Ran []string `json:"ran,omitempty"`
	// Remove are units that a save with replace "parts" removes, with their
	// links: an old unit that a check marked changed, or code that is gone
	// from the file. A unit that the map does not have is skipped, so the
	// same save can be sent again.
	Remove []CodeUnitRef `json:"remove,omitempty"`
}

// CodeUnitRef names a unit of a save: File is the place of its file in files.
type CodeUnitRef struct {
	File int    `json:"file"`
	Hash string `json:"hash"`
}

// CodeMapFileIn is a file of a save or a check: the path in the repository and
// the git blob hash of the file at the commit.
type CodeMapFileIn struct {
	Path string `json:"path"`
	SHA  string `json:"sha"`
}

// CodeUnitIn is a unit of a save. File is the place of its file in files.
// A unit has cases, or a decision, or neither: then it is feature code with
// no case.
type CodeUnitIn struct {
	File   int    `json:"file"`
	Hash   string `json:"hash"`
	Symbol string `json:"symbol"`
	// Range is the lines at the commit, for example "120-148" or "3-5,9".
	Range string `json:"range"`
	// Cases are case IDs or tags: CHK-TC12, @CHK-TC12, CHK-12.
	Cases []string `json:"cases,omitempty"`
	// Decision is "", "library" (start-up, helpers, glue) or "unused".
	Decision string `json:"decision"`
	// Note is one sentence about what the code does.
	Note string `json:"note"`
}

// CodeMapSaved is the answer of a save.
type CodeMapSaved struct {
	Files int `json:"files"`
	Units int `json:"units"`
	Links int `json:"links"`
	// Removed counts the units of remove that the map had.
	Removed int `json:"removed"`
	// Skipped are cases that get no link: drafts and archived cases.
	Skipped []CodeMapSkip `json:"skipped"`
}

// CodeMapSkip is a case of a save that got no link, with the reason.
type CodeMapSkip struct {
	Case string `json:"case"`
	Why  string `json:"why"`
}

// CodeMapCheck tells testgem the units of files that changed
// (POST …/code-map/check). No AI and no test run is needed for it.
type CodeMapCheck struct {
	Commit string          `json:"commit"`
	Files  []CodeCheckFile `json:"files"`
}

// CodeCheckFile is a file of a check, with all its units now.
type CodeCheckFile struct {
	Path  string          `json:"path"`
	SHA   string          `json:"sha"`
	Units []CodeCheckUnit `json:"units"`
}

// CodeCheckUnit is a unit of a check: its hash, and where it is now.
type CodeCheckUnit struct {
	Hash   string `json:"hash"`
	Symbol string `json:"symbol"`
	Range  string `json:"range"`
}

// CodeMapChecked is the answer of a check, one entry for each file.
type CodeMapChecked struct {
	Files []CodeCheckResult `json:"files"`
}

// CodeCheckResult is what a check found in one file.
type CodeCheckResult struct {
	Path string `json:"path"`
	// Mapped is false when the map does not have the file (and no unit moved
	// to it).
	Mapped bool `json:"mapped"`
	// Kept counts the units with the same hash: they keep their cases.
	Kept int `json:"kept"`
	// Moved counts the units that came from a file that is gone.
	Moved int `json:"moved"`
	// New are the units of the check that the map does not have in this file:
	// they need a save.
	New []CodeCheckUnit `json:"new"`
	// Changed are the units whose hash the check did not have, with their old
	// symbol and cases, as a hint for the tool.
	Changed []CodeUnitView `json:"changed"`
}

// CodeUnitView is a unit as the screens and the tools see it.
type CodeUnitView struct {
	Path      string `json:"path"`
	Hash      string `json:"hash"`
	Symbol    string `json:"symbol"`
	Range     string `json:"range"`
	LineCount int    `json:"line_count"`
	Commit    string `json:"commit"`
	Decision  string `json:"decision"`
	Note      string `json:"note"`
	// State is "current", or "changed" (a check did not find its hash).
	State string `json:"state"`
	// FileState is "current", "changed" (not checked since the file changed)
	// or "gone".
	FileState string         `json:"file_state"`
	Cases     []CodeUnitCase `json:"cases"`
	// URL is the lines on GitHub at the commit, or "" with no repository.
	URL string `json:"url"`
}

// CodeUnitCase is a case of a unit.
type CodeUnitCase struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	// CaseChanged: the case has a newer version than when the tool saved the
	// link.
	CaseChanged bool `json:"case_changed"`
}

// CodeMapPath is a file of a list.
type CodeMapPath struct {
	Path string `json:"path"`
	// Units counts the units of the list entry, for example the changed ones.
	Units int `json:"units"`
}

// CodeMapLastSave is the last save of the map.
type CodeMapLastSave struct {
	Commit string    `json:"commit"`
	Tool   string    `json:"tool"`
	By     *UserRef  `json:"by"`
	At     time.Time `json:"at"`
}

// CodeMapTotals are the counts of the map. Units with the decision "library"
// or "unused", and the units of files that are gone, do not count. A unit
// that changed still counts, and waits for the tool.
type CodeMapTotals struct {
	Files        int `json:"files"`
	Units        int `json:"units"`
	Lines        int `json:"lines"`
	CoveredUnits int `json:"covered_units"`
	CoveredLines int `json:"covered_lines"`
}

// CodeMap is the map of a project (GET …/code-map).
type CodeMap struct {
	// HasMap: the project has a map.
	HasMap   bool             `json:"has_map"`
	LastSave *CodeMapLastSave `json:"last_save"`
	Totals   CodeMapTotals    `json:"totals"`
	// Gap is the feature code with no case, the most lines first, 200 at
	// most. GapCount counts all.
	Gap      []CodeUnitView `json:"gap"`
	GapCount int            `json:"gap_count"`
	// NotMapped are the files of a list with no unit yet.
	NotMapped []CodeMapPath `json:"not_mapped"`
	// Work counts what waits for a tool: files to check, changed units,
	// links whose case changed after the map, and files that are gone.
	Work CodeMapWorkCounts `json:"work"`
	// CasesWithNoCode are the accepted cases with no unit, 200 at most.
	CasesWithNoCode      []CodeUnitCase `json:"cases_with_no_code"`
	CasesWithNoCodeCount int            `json:"cases_with_no_code_count"`
}

// CodeMapWorkCounts counts the work of the tools.
type CodeMapWorkCounts struct {
	FilesToCheck int `json:"files_to_check"`
	ChangedUnits int `json:"changed_units"`
	// CaseChanged counts the cases with a newer version than their links.
	CaseChanged int `json:"case_changed"`
	GoneFiles   int `json:"gone_files"`
	NotMapped   int `json:"not_mapped"`
}

// CodeMapWork is the work of the tools (GET …/code-map/work), 500 entries at
// most in each list.
type CodeMapWork struct {
	// Check are the files that changed on the branch: send a check for each.
	Check []CodeMapPath `json:"check"`
	// NotMapped are the files of a list with no unit yet: send a save.
	NotMapped []CodeMapPath `json:"not_mapped"`
	// Changed are the files with units that changed: send a save.
	Changed []CodeMapPath `json:"changed"`
	// CaseChanged are the units whose case has a newer version than when the
	// tool saved the link: check the links again.
	CaseChanged []CodeUnitView `json:"case_changed"`
	// Gone are the files that are not on the branch now.
	Gone []CodeMapPath `json:"gone"`
}

// CaseCodeMap is the code of one case (GET …/cases/{n}/code-map).
type CaseCodeMap struct {
	Units []CodeUnitView `json:"units"`
	// HasMap: the project has a map.
	HasMap   bool             `json:"has_map"`
	LastSave *CodeMapLastSave `json:"last_save"`
}

// ---- Admin: AI and GitHub settings -----------------------------------------

type AIModel struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Recommended bool   `json:"recommended"`
}

// AIRule says what happens with one kind of AI proposal.
type AIRule struct {
	Mode          string `json:"mode"`           // ask | notify | auto
	MinConfidence int    `json:"min_confidence"` // 0: the rule has no confidence limit
	Locked        bool   `json:"locked"`         // true: a person always reviews this kind
}

type AISettings struct {
	Provider string `json:"provider"` // anthropic
	HasKey   bool   `json:"has_key"`
	KeyHint  string `json:"key_hint"` // the last 4 characters of the key
	Model    string `json:"model"`
	// TaskModels holds another model for a task: triage, draft.
	TaskModels      map[string]string  `json:"task_models"`
	MonthlyLimitUSD float64            `json:"monthly_limit_usd"` // 0: no limit
	SpentUSD        float64            `json:"spent_usd"`         // this month
	SpentByTask     map[string]float64 `json:"spent_by_task"`
	Rules           map[string]AIRule  `json:"rules"` // by kind: label, drift, draft, stale, dup
	// SendScreenshots: the AI gets the screenshots of a failed result when it
	// looks for the cause of the failure. Off on a new install.
	SendScreenshots bool      `json:"send_screenshots"`
	Models          []AIModel `json:"models"`
	Status          AIStatus  `json:"status"`
	// Failed are the AI tasks that failed in the last 7 days, newest first.
	Failed []FailedJob `json:"failed"`
}

type AISettingsUpdate struct {
	APIKey          *string           `json:"api_key,omitempty"` // empty text removes the key
	Model           *string           `json:"model,omitempty"`
	TaskModels      map[string]string `json:"task_models,omitempty"`
	MonthlyLimitUSD *float64          `json:"monthly_limit_usd,omitempty"`
	Rules           map[string]AIRule `json:"rules,omitempty"`
	SendScreenshots *bool             `json:"send_screenshots,omitempty"`
}

// AIStatus is what every member can see about the AI.
type AIStatus struct {
	State   string     `json:"state"` // off | ok | delayed | paused
	Reason  string     `json:"reason"`
	Since   *time.Time `json:"since"`
	Waiting []string   `json:"waiting"` // the jobs that wait, oldest first
	// Model is the model for most AI tasks. Empty when the AI is off.
	Model string `json:"model"`
	// Embeddings: the search for similar cases works (a provider and a key
	// are set, the database can store vectors, and the provider is not paused).
	Embeddings bool `json:"embeddings"`
}

// EmbedSettings is the embedding part of Admin › AI. An embedding is a list
// of numbers that holds the meaning of a case, so that testgem can find the
// cases that are similar to a text or to another case.
type EmbedSettings struct {
	Provider string `json:"provider"` // "" (off), voyage, google
	Model    string `json:"model"`
	HasKey   bool   `json:"has_key"`
	KeyHint  string `json:"key_hint"` // the last 4 characters of the key
	// DatabaseReady is false when the database cannot store vectors: a
	// PostgreSQL database with no pgvector extension.
	DatabaseReady bool `json:"database_ready"`
	// State: off | ok | delayed | paused. Reason says why.
	State  string     `json:"state"`
	Reason string     `json:"reason"`
	Since  *time.Time `json:"since"`
	// Embedded counts the cases that have an embedding of the model now;
	// Total counts the cases that need one (not archived).
	Embedded int `json:"embedded"`
	Total    int `json:"total"`
	// Refused counts the cases whose text the provider refused. testgem
	// tries them again when they change, or after a key save or key test.
	Refused int `json:"refused"`
	// The tokens and the price of this month (UTC). They do not count
	// against the monthly limit of the AI.
	TokensThisMonth int64           `json:"tokens_this_month"`
	SpentUSD        float64         `json:"spent_usd"`
	Providers       []EmbedProvider `json:"providers"`
}

type EmbedProvider struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Models []EmbedModel `json:"models"`
}

type EmbedModel struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	PerMillion  float64 `json:"per_million_usd"` // price of 1 million tokens
	Recommended bool    `json:"recommended"`
}

type EmbedSettingsUpdate struct {
	// Provider "" turns the embeddings off. A new provider needs a new key.
	Provider *string `json:"provider,omitempty"`
	Model    *string `json:"model,omitempty"`   // empty: the recommended model
	APIKey   *string `json:"api_key,omitempty"` // empty text removes the key
}

// SimilarCase is a case that is near in meaning to a text or to a case.
type SimilarCase struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Folder string `json:"folder"`
	// Score is from 0 to 1: 1 is the same meaning.
	Score float64 `json:"score"`
	Draft bool    `json:"draft"`
}

type SimilarCases struct {
	Cases []SimilarCase `json:"cases"`
	// Missing counts the cases with no embedding yet: the search cannot find them.
	Missing int `json:"missing"`
}

type TestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type GitHubSettings struct {
	HasToken  bool   `json:"has_token"`
	TokenHint string `json:"token_hint"`
	Login     string `json:"login"`   // the GitHub user of the token
	APIURL    string `json:"api_url"` // empty: github.com
	// Refused: GitHub refused the saved token (it expired, or someone
	// revoked it) since RefusedAt. Reason has the words of GitHub. The next
	// answer of GitHub that accepts the token clears it.
	Refused   bool       `json:"refused"`
	RefusedAt *time.Time `json:"refused_at"`
	Reason    string     `json:"reason"`
	// Projects are the projects that are not archived and have a
	// repository, with the state of each one (RepoAccess.State).
	Projects []GitHubProject `json:"projects"`
}

type GitHubProject struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Repo  string `json:"repo"` // owner/name, or the address as typed when it is not a repository
	State string `json:"state"`
}

// RepoAccess says if testgem can read a repository with the GitHub token of
// the install.
type RepoAccess struct {
	Repo string `json:"repo"` // owner/name; the address as typed when State is bad_address
	// State is one of:
	// "ok": the last check could read the repository.
	// "unknown": testgem has not checked it yet.
	// "no_token": GitHub is not connected.
	// "refused": GitHub refused the token (see RefusedAt).
	// "unseen": the token cannot see the repository (or it does not exist).
	// "bad_address": the address is not the address of a GitHub repository.
	State     string     `json:"state"`
	RefusedAt *time.Time `json:"refused_at"`
}

type GitHubSettingsUpdate struct {
	Token  *string `json:"token,omitempty"` // empty text removes the token
	APIURL *string `json:"api_url,omitempty"`
}

// AuditPage is one page of the audit log, newest first.
type AuditPage struct {
	Entries []Activity `json:"entries"`
	// More: there are older entries. Ask again with before = the ID of the last entry.
	More bool `json:"more"`
	// Before is set when a text search of an API token stopped at its limit
	// (10,000 entries for each request) before the page was full: ask again
	// with before = this value. The page can be empty then. The screens
	// never get it.
	Before int64 `json:"before,omitempty"`
}

type Activity struct {
	ID        int64     `json:"id"`
	ActorKind string    `json:"actor_kind"` // user | ai
	Actor     *UserRef  `json:"actor"`
	Text      string    `json:"text"`
	Project   string    `json:"project"` // project key, can be empty
	CreatedAt time.Time `json:"created_at"`
}

// ---- AI inbox --------------------------------------------------------------

// ChangeLine is one line of a proposed change, as the inbox shows it.
type ChangeLine struct {
	Op   string `json:"op"` // add | del | ctx
	Text string `json:"text"`
}

// Suggestion is one proposal of the AI.
type Suggestion struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"` // draft | gap | stale | label | dup | drift
	// Type says what an accept does: case (a new case) | label | update | deleted | shared |
	// review (a person says that the changed test of a case is fine).
	Type        string       `json:"type"`
	Title       string       `json:"title"`
	Why         string       `json:"why"`
	Source      string       `json:"source"`
	SourceURL   string       `json:"source_url"`
	Model       string       `json:"model"`
	Confidence  *int         `json:"confidence"`
	Status      string       `json:"status"` // pending | accepted | rejected | auto_accepted | undone
	Change      []ChangeLine `json:"change"`
	AcceptLabel string       `json:"accept_label"`
	After       string       `json:"after"`       // what the accept does, in words
	CaseNumber  *int         `json:"case_number"` // the case to open for "Edit first"
	// TestID is the test of the case that a warning about a changed or a gone
	// test is about (the id of a CaseTest), or nil.
	TestID    *int64     `json:"test_id"`
	RunNumber *int       `json:"run_number"`
	DecidedBy *UserRef   `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
	UndoUntil *time.Time `json:"undo_until"`
	CreatedAt time.Time  `json:"created_at"`
	// Notice is true for a change that a rule accepted with "Accept and
	// notify" and that no person marked as seen yet.
	Notice bool `json:"notice"`
	// Editable is the text that a person can change before the accept
	// ("Edit first"). Only a waiting proposal that updates a case has it.
	Editable *SuggestionEdit `json:"editable"`
}

// SuggestionEdit is the part of a proposed update that a person can change
// before the accept. The test data of the case is not a part of it.
type SuggestionEdit struct {
	Title string `json:"title"`
	// Preconditions are the texts, one for each precondition. A precondition
	// with the same text as one of the case keeps its setup steps.
	Preconditions []string `json:"preconditions"`
	Steps         []Step   `json:"steps"`
}

// FailedJob is an AI task that did not finish, with the reason.
type FailedJob struct {
	ID        int64     `json:"id"`
	What      string    `json:"what"`
	Project   string    `json:"project"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
}

type Inbox struct {
	Items []Suggestion `json:"items"`
	// Failed are the AI tasks of this project that failed in the last 2 days.
	Failed []FailedJob `json:"failed"`
	// Counts is the number of waiting proposals of each kind.
	Counts map[string]int `json:"counts"`
	// AutoToday is how many proposals an auto-accept rule accepted today.
	AutoToday int `json:"auto_today"`
}

// InboxReject rejects many waiting proposals: all of one kind, or the ones of
// a list. One of Kind and IDs is set.
type InboxReject struct {
	Kind string `json:"kind,omitempty"` // draft | gap | stale | label | dup
	// UpTo is the newest proposal that the person saw. With Kind, a newer one
	// stays: a reject has no undo.
	UpTo int64   `json:"up_to,omitempty"`
	IDs  []int64 `json:"ids,omitempty"`
}

// InboxRejected says how many proposals the request rejected.
type InboxRejected struct {
	Rejected int `json:"rejected"`
}

// DraftRequest asks the AI to draft cases from a text or from an issue.
type DraftRequest struct {
	Text     string `json:"text"`
	Issue    string `json:"issue"` // "#12" or the address of an issue
	FolderID *int64 `json:"folder_id"`
}

type Queued struct {
	Message string `json:"message"`
}

// ---- Issues ----------------------------------------------------------------

type CaseIssue struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	URL    string `json:"url"`
}

type IssueLinkRequest struct {
	Issue string `json:"issue"`
}

type BugDraft struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// ByAI is false when the AI is off and testgem made the draft from a template.
	ByAI bool `json:"by_ai"`
}

type LabelRequest struct {
	Label string `json:"label"` // product_bug | test_issue | environment | "" to remove it
}

type SyncReport struct {
	Messages []string `json:"messages"`
}

// ---- Project overview ------------------------------------------------------

// Attention is one line of "Needs attention" on the overview.
type Attention struct {
	Count int    `json:"count"`
	Title string `json:"title"`
	Text  string `json:"text"`
	Link  string `json:"link"` // path in the app, below /p/KEY; a help page starts with /help/
}

type TrendPoint struct {
	Run      int     `json:"run"`
	Name     string  `json:"name"`
	PassRate float64 `json:"pass_rate"` // 0 to 100
	RuleMet  bool    `json:"rule_met"`
}

type Overview struct {
	Cases        int          `json:"cases"`
	NewThisWeek  int          `json:"new_this_week"`
	AutomatedPct int          `json:"automated_pct"`
	LatestByType []RunSummary `json:"latest_by_type"` // the newest run of each run type
	Attention    []Attention  `json:"attention"`
	Trend        []TrendPoint `json:"trend"` // the last 14 closed runs, oldest first
	// WeekSummary is the summary of the last 7 days that the AI wrote, or empty.
	WeekSummary   string     `json:"week_summary"`
	WeekSummaryAt *time.Time `json:"week_summary_at"`
	// WeekSummaryWaiting: the AI writes a summary now.
	WeekSummaryWaiting bool `json:"week_summary_waiting"`
	// ReadyToAutomate is how many manual cases the AI rated as ready to automate.
	ReadyToAutomate int `json:"ready_to_automate"`
	// Setup is the setup checklist of the project.
	Setup []SetupStep `json:"setup"`
	// SetupHidden: a lead or an admin hid the checklist.
	SetupHidden bool `json:"setup_hidden"`
}

// SetupStep is one step of the setup checklist: project, ai_key, cases,
// playwright, repository, team.
type SetupStep struct {
	ID       string `json:"id"`
	Done     bool   `json:"done"`
	Optional bool   `json:"optional"`
}

type SharedVersion struct {
	Version   int       `json:"version"`
	Current   bool      `json:"current"`
	Author    *UserRef  `json:"author"`
	ByAI      bool      `json:"by_ai"`
	Summary   string    `json:"summary"`
	StepCount int       `json:"step_count"`
	CreatedAt time.Time `json:"created_at"`
}

// RowHistory is the result of the same case (and the same data row) in an earlier run.
type RowHistory struct {
	Run       int       `json:"run"`
	RunName   string    `json:"run_name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}
