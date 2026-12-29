package vault

import (
	"cmp"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/O-Marsters-1997/obx/api"
)

var filterPattern = regexp.MustCompile(`^\s*(.+?)\s*(!=|>=|<=|=|>|<)\s*(.*?)\s*$`)

// ParseFilter reads a comparison such as "priority >= 2".
func ParseFilter(s string) (api.Filter, error) {
	m := filterPattern.FindStringSubmatch(s)
	if m == nil {
		return api.Filter{}, fmt.Errorf("filter %q: want PROPERTY OP VALUE, with = != > >= < or <=: %w", s, fs.ErrInvalid)
	}
	return api.Filter{Property: m[1], Op: api.Op(m[2]), Value: m[3]}, nil
}

func (a *App) Query(q api.Query) []*api.TFile {
	var out []string
	for _, p := range a.index.notePaths() {
		n := a.index.notes[p]
		if n.err == nil && n.matches(q) {
			out = append(out, p)
		}
	}
	return a.index.filesAt(out)
}

func (n *note) matches(q api.Query) bool {
	for _, f := range q.Filters {
		if !slices.ContainsFunc(items(n.cache.Frontmatter[f.Property]), func(v any) bool { return compare(v, f) }) {
			return false
		}
	}
	for _, want := range q.Tags {
		want = strings.ToLower(strings.TrimPrefix(want, "#"))
		if !slices.ContainsFunc(n.tags, func(tag string) bool {
			tag = strings.ToLower(tag)
			return tag == want || strings.HasPrefix(tag, want+"/")
		}) {
			return false
		}
	}
	return true
}

func compare(v any, f api.Filter) bool {
	got := fmt.Sprint(v)
	order := strings.Compare(got, f.Value)
	if want, err := strconv.ParseFloat(f.Value, 64); err == nil {
		n, err := strconv.ParseFloat(got, 64)
		if err != nil {
			return f.Op == "!="
		}
		order = cmp.Compare(n, want)
	}
	switch f.Op {
	case "=":
		return order == 0
	case "!=":
		return order != 0
	case ">":
		return order > 0
	case ">=":
		return order >= 0
	case "<":
		return order < 0
	case "<=":
		return order <= 0
	default:
		return false
	}
}

// Tags counts the notes that carry each tag.
func (a *App) Tags() map[string]int {
	out := map[string]int{}
	for _, n := range a.index.notes {
		tags := slices.Clone(n.tags)
		slices.Sort(tags)
		for _, tag := range slices.Compact(tags) {
			out[tag]++
		}
	}
	return out
}

func (a *App) Backlinks(file *api.TFile) []*api.TFile {
	var out []string
	for _, source := range a.index.notePaths() {
		if source == file.Path {
			continue
		}
		if slices.ContainsFunc(a.index.notes[source].links, func(l link) bool {
			dest, _ := a.index.links.resolve(l.path, source)
			return dest == file.Path
		}) {
			out = append(out, source)
		}
	}
	return a.index.filesAt(out)
}

func (a *App) Broken() []api.BrokenLink {
	out := []api.BrokenLink{}
	for _, source := range a.index.notePaths() {
		for _, l := range a.index.notes[source].links {
			if _, reason := a.index.links.resolve(l.path, source); reason != "" {
				out = append(out, api.BrokenLink{File: source, Link: l.path, Reason: reason})
			}
		}
	}
	return out
}

func (a *App) ParseErrors() []api.ParseError {
	var out []api.ParseError
	for _, p := range a.index.notePaths() {
		if err := a.index.notes[p].err; err != nil {
			out = append(out, api.ParseError{File: p, Err: err})
		}
	}
	return out
}

// PlanRename lists the link changes RenameFile would make, and writes nothing.
func (a *App) PlanRename(file *api.TFile, newPath string) ([]api.LinkChange, error) {
	plan, err := a.index.planRename(file.Path, newPath)
	return plan.changes, err
}
