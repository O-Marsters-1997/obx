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

func (m *FileManager) RenameFile(file obsidian.TAbstractFile, newPath string) error {
	p, err := m.index.planRename(file.Abstract().Path, newPath)
	if err != nil {
		return err
	}
	return m.index.rename(p)
}

func (m *FileManager) ProcessFrontMatter(file *obsidian.TFile, fn func(any), options *obsidian.DataWriteOptions) error {
	if !links.IsMarkdown(file.Path) {
		return fmt.Errorf("edit %s: not a note: %w", file.Path, fs.ErrInvalid)
	}
	_, err := m.index.edit(file.Path, func(raw string) (string, error) { return note.SetFrontmatter(raw, fn) }, options)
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

func (p renamePlan) moved(name string) string {
	if name == p.from {
		return p.to
	}
	if rest, ok := strings.CutPrefix(name, p.from+"/"); ok {
		return p.to + "/" + rest
	}
	return name
}

func (x *index) rename(p renamePlan) error {
	if err := x.apply(p); err != nil {
		return err
	}
	x.move(p)
	if err := x.scan(); err != nil {
		return fmt.Errorf("renamed %s to %s: %w", p.from, p.to, err)
	}
	return nil
}

func (x *index) move(p renamePlan) {
	files := map[string]*obsidian.TFile{}
	for name, f := range x.files {
		f.Path = p.moved(name)
		setNameParts(f)
		files[f.Path] = f
	}
	folders := map[string]*obsidian.TFolder{}
	for name, f := range x.folders {
		to := p.moved(name)
		if to != name {
			f.Path, f.Name = to, path.Base(to)
		}
		folders[to] = f
	}
	notes := map[string]*note.Note{}
	for name, n := range x.notes {
		if content, ok := p.contents[name]; ok {
			n = note.Parse(content)
		}
		notes[p.moved(name)] = n
	}
	x.files, x.folders, x.notes = files, folders, notes
	x.links = links.NewResolver(maps.Keys(files))
}

func (x *index) planRename(from, to string) (renamePlan, error) {
	to, err := x.checkRename(from, to)
	if err != nil {
		return renamePlan{}, err
	}
	if x.files[from] != nil && links.IsMarkdown(from) != links.IsMarkdown(to) {
		return renamePlan{}, fmt.Errorf("rename %s to %s: a note must stay a .md file: %w", from, to, fs.ErrInvalid)
	}
	plan := renamePlan{from: from, to: to, contents: map[string]string{}}
	after := links.NewResolver(func(yield func(string) bool) {
		for p := range x.files {
			if !yield(plan.moved(p)) {
				return
			}
		}
	})

	for _, source := range x.notePaths() {
		n := x.notes[source]
		var edits []note.Edit
		for _, l := range n.Links {
			dest, reason := x.links.Resolve(l.Path, source)
			if l.Path == "" || reason != links.Resolved {
				continue
			}
			want, newSource := plan.moved(dest), plan.moved(source)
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

func (x *index) checkRename(from, to string) (string, error) {
	if err := checkPath(to); err != nil {
		return "", err
	}
	if strings.ContainsAny(to, "#^[]|\\\n") {
		return "", fmt.Errorf("path %q has a character that links cannot hold: %w", to, fs.ErrInvalid)
	}
	if from == "/" {
		return "", fmt.Errorf("rename the vault root: %w", fs.ErrInvalid)
	}
	source, err := x.root.Lstat(from)
	if err != nil {
		return "", fmt.Errorf("rename file: %w", err)
	}
	for dir := path.Dir(to); dir != "."; dir = path.Dir(dir) {
		info, err := x.root.Lstat(dir)
		if err != nil {
			continue
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", fmt.Errorf("rename to %s: %s is a symlink: %w", to, dir, fs.ErrInvalid)
		}
		if os.SameFile(source, info) {
			return "", fmt.Errorf("rename %s to %s: a folder cannot move inside itself: %w", from, to, fs.ErrInvalid)
		}
	}
	to = path.Join(x.spelledOnDisk(path.Dir(to)), path.Base(to))
	if from == to {
		return "", fmt.Errorf("rename %s: %w", to, fs.ErrExist)
	}
	if dest, err := x.root.Lstat(to); err == nil && !os.SameFile(source, dest) {
		return "", fmt.Errorf("rename to %s: %w", to, fs.ErrExist)
	}
	return to, nil
}

func (x *index) spelledOnDisk(dir string) string {
	if dir == "." || x.folders[dir] != nil {
		return dir
	}
	if info, err := x.root.Lstat(dir); err == nil {
		for name := range x.folders {
			if other, err := x.root.Lstat(name); err == nil && os.SameFile(info, other) {
				return name
			}
		}
	}
	return path.Join(x.spelledOnDisk(path.Dir(dir)), path.Base(dir))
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
			before := &obsidian.DataWriteOptions{Mtime: &x.files[source].Stat.Mtime}
			err = errors.Join(err, x.write(target, x.notes[source].Raw, before))
		}
		err = errors.Join(err, x.root.Rename(p.to, p.from))
		clear(x.written)
	}()
	for _, source := range sources {
		target := p.moved(source)
		if err := x.write(target, p.contents[source], nil); err != nil {
			return err
		}
		written[target] = source
	}
	return nil
}
