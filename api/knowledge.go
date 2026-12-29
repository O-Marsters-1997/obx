package api

// Knowledge holds the operations Obsidian's public API has no call for.
type Knowledge interface {
	Query(q Query) []*TFile
	Tags() map[string]int
	Backlinks(file *TFile) []*TFile
	Broken() []BrokenLink
	ParseErrors() []ParseError
	PlanRename(file *TFile, newPath string) ([]LinkChange, error)
}

// Query matches notes that satisfy every filter and carry every tag.
type Query struct {
	Filters []Filter
	Tags    []string
}

// Op is a comparison: = != > >= < or <=.
type Op string

// Filter compares one frontmatter property. A note without it never matches,
// and a list matches when any item does.
type Filter struct {
	Property string
	Op       Op
	Value    string
}

// Reason says why a link has no destination.
type Reason string

const (
	ReasonMissing   Reason = "missing"
	ReasonAmbiguous Reason = "ambiguous"
)

// BrokenLink is a link that does not lead to exactly one file.
type BrokenLink struct {
	File   string `json:"file"`
	Link   string `json:"link"`
	Reason Reason `json:"reason"`
}

// ParseError is a note whose frontmatter could not be read.
type ParseError struct {
	File string
	Err  error
}

// LinkChange is one link rewritten by a rename. Line counts from 1.
type LinkChange struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Before string `json:"before"`
	After  string `json:"after"`
}
