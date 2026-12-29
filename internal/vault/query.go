package vault

import (
	"cmp"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/links"
	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type Query struct {
	Filters []Filter
	Tags    []string
}

type Filter struct {
	Property string
	Op       string
	Value    string
}

type BrokenLink struct {
	File   string       `json:"file"`
	Link   string       `json:"link"`
	Reason links.Reason `json:"reason"`
}

type ParseError struct {
	File string
	Err  error
}

var filterPattern = regexp.MustCompile(`^\s*(.+?)\s*(!=|>=|<=|=|>|<)\s*(.*?)\s*$`)

func ParseFilter(s string) (Filter, error) {
	m := filterPattern.FindStringSubmatch(s)
	if m == nil {
		return Filter{}, fmt.Errorf("filter %q: want PROPERTY OP VALUE, with = != > >= < or <=: %w", s, fs.ErrInvalid)
	}
	return Filter{Property: m[1], Op: m[2], Value: m[3]}, nil
}

func (a *App) Query(q Query) []*obsidian.TFile {
	var out []string
	for _, p := range a.index.notePaths() {
		n := a.index.notes[p]
		if n.Err == nil && q.matches(n) {
			out = append(out, p)
		}
	}
	return a.index.filesAt(out)
}

func (q Query) matches(n *note.Note) bool {
	for _, f := range q.Filters {
		if !slices.ContainsFunc(n.PropertyValues(f.Property), f.matches) {
			return false
		}
	}
	for _, want := range q.Tags {
		want = strings.ToLower(strings.TrimPrefix(want, "#"))
		if !slices.ContainsFunc(n.Tags, func(tag string) bool {
			tag = strings.ToLower(tag)
			return tag == want || strings.HasPrefix(tag, want+"/")
		}) {
			return false
		}
	}
	return true
}

func (f Filter) matches(v any) bool {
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

func (a *App) Tags() map[string]int {
	out := map[string]int{}
	for _, n := range a.index.notes {
		tags := slices.Clone(n.Tags)
		slices.Sort(tags)
		for _, tag := range slices.Compact(tags) {
			out[tag]++
		}
	}
	return out
}

func (a *App) Backlinks(file *obsidian.TFile) []*obsidian.TFile {
	var out []string
	for _, source := range a.index.notePaths() {
		if source == file.Path {
			continue
		}
		if slices.ContainsFunc(a.index.notes[source].Links, func(l note.Link) bool {
			dest, _ := a.index.links.Resolve(l.Path, source)
			return dest == file.Path
		}) {
			out = append(out, source)
		}
	}
	return a.index.filesAt(out)
}

func (a *App) Broken() []BrokenLink {
	out := []BrokenLink{}
	for _, source := range a.index.notePaths() {
		for _, l := range a.index.notes[source].Links {
			if _, reason := a.index.links.Resolve(l.Path, source); reason != links.Resolved {
				out = append(out, BrokenLink{File: source, Link: l.Path, Reason: reason})
			}
		}
	}
	return out
}

func (a *App) ParseErrors() []ParseError {
	var out []ParseError
	for _, p := range a.index.notePaths() {
		if err := a.index.notes[p].Err; err != nil {
			out = append(out, ParseError{File: p, Err: err})
		}
	}
	return out
}
