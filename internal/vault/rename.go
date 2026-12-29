package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/links"
	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type FileManager struct{ index *index }

var _ obsidian.FileManager = (*FileManager)(nil)

func (m *FileManager) RenameFile(file obsidian.TAbstractFile, newPath string) error {
	f, ok := file.(*obsidian.TFile)
	if !ok {
		return fmt.Errorf("rename folder: %w", errors.ErrUnsupported)
	}
	p, err := m.index.planRename(f.Path, newPath)
	if err != nil {
		return err
	}
	if err := m.index.apply(p); err != nil {
		return err
	}
	return m.index.scan()
}

func (m *FileManager) ProcessFrontMatter(file *obsidian.TFile, fn func(any), options *obsidian.DataWriteOptions) error {
	if !links.IsMarkdown(file.Path) {
		return fmt.Errorf("edit %s: not a note: %w", file.Path, fs.ErrInvalid)
	}
	_, err := m.index.edit(file, func(raw string) (string, error) { return note.SetFrontmatter(raw, fn) }, options)
	return err
}

type LinkChange struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func (a *App) PlanRename(file *obsidian.TFile, newPath string) ([]LinkChange, error) {
	plan, err := a.index.planRename(file.Path, newPath)
	return plan.changes, err
}

type renamePlan struct {
	from, to string
	contents map[string]string
	changes  []LinkChange
}

func (x *index) planRename(from, to string) (renamePlan, error) {
	if err := x.checkRename(from, to); err != nil {
		return renamePlan{}, err
	}
	moved := func(p string) string {
		if p == from {
			return to
		}
		return p
	}
	after := links.NewResolver(func(yield func(string) bool) {
		for p := range x.files {
			if !yield(moved(p)) {
				return
			}
		}
	})

	plan := renamePlan{from: from, to: to, contents: map[string]string{}}
	for _, source := range x.notePaths() {
		n := x.notes[source]
		var edits []note.Edit
		for _, l := range n.Links {
			dest, reason := x.links.Resolve(l.Path, source)
			if l.Path == "" || reason != links.Resolved {
				continue
			}
			want, newSource := moved(dest), moved(source)
			if got, _ := after.Resolve(l.Path, newSource); got == want {
				continue
			}
			edits = append(edits, note.Edit{Link: l, NewPath: after.Restyle(l.Path, want, newSource)})
		}
		if len(edits) == 0 {
			continue
		}
		content, changes, err := n.Rewrite(edits)
		if err != nil {
			return renamePlan{}, fmt.Errorf("rename %s: update %s: %w", from, source, err)
		}
		plan.contents[source] = content
		for _, c := range changes {
			plan.changes = append(plan.changes, LinkChange{File: source, Line: c.Line, Before: c.Before, After: c.After})
		}
	}
	return plan, nil
}

func (x *index) checkRename(from, to string) error {
	if err := checkPath(to); err != nil {
		return err
	}
	if strings.ContainsAny(to, "#^[]|\\\n") {
		return fmt.Errorf("path %q has a character that links cannot hold: %w", to, fs.ErrInvalid)
	}
	if links.IsMarkdown(from) != links.IsMarkdown(to) {
		return fmt.Errorf("rename %s to %s: a note must stay a .md file: %w", from, to, fs.ErrInvalid)
	}
	source, err := x.root.Lstat(from)
	if err != nil {
		return fmt.Errorf("rename file: %w", err)
	}
	if from == to {
		return fmt.Errorf("rename %s: %w", to, fs.ErrExist)
	}
	if dest, err := x.root.Lstat(to); err == nil && !os.SameFile(source, dest) {
		return fmt.Errorf("rename to %s: %w", to, fs.ErrExist)
	}
	return nil
}

func (x *index) apply(p renamePlan) (err error) {
	sources := slices.Sorted(maps.Keys(p.contents))
	for _, source := range sources {
		data, err := x.root.ReadFile(source)
		if err != nil {
			return fmt.Errorf("rename file: %w", err)
		}
		if string(data) != x.notes[source].Raw {
			return fmt.Errorf("rename %s: %s changed on disk since it was read; nothing was written", p.from, source)
		}
	}

	if err := x.root.MkdirAll(path.Dir(p.to), 0o755); err != nil {
		return fmt.Errorf("rename file: %w", err)
	}
	if err := x.root.Rename(p.from, p.to); err != nil {
		return fmt.Errorf("rename file: %w", err)
	}
	written := map[string]string{}
	defer func() {
		if err == nil {
			return
		}
		for target, source := range written {
			err = errors.Join(err, x.write(target, x.notes[source].Raw, nil))
		}
		err = errors.Join(err, x.root.Rename(p.to, p.from))
	}()
	for _, source := range sources {
		target := source
		if source == p.from {
			target = p.to
		}
		if err := x.write(target, p.contents[source], nil); err != nil {
			return err
		}
		written[target] = source
	}
	return nil
}
