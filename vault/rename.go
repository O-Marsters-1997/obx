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

	"github.com/O-Marsters-1997/obx/api"
)

// FileManager makes changes that keep links and frontmatter intact.
type FileManager struct{ index *index }

var _ api.FileManager = (*FileManager)(nil)

// RenameFile moves a file and rewrites every link that would stop leading to it.
// If a write fails, the files already written are put back.
func (m *FileManager) RenameFile(file api.TAbstractFile, newPath string) error {
	f, ok := file.(*api.TFile)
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

// ProcessFrontMatter calls fn with a map[string]any and writes back only the
// properties it changed.
func (m *FileManager) ProcessFrontMatter(file *api.TFile, fn func(any), options *api.DataWriteOptions) error {
	if !isMarkdown(file.Path) {
		return fmt.Errorf("edit %s: not a note: %w", file.Path, fs.ErrInvalid)
	}
	_, err := m.index.edit(file, func(raw string) (string, error) { return setFrontmatter(raw, fn) }, options)
	return err
}

type renamePlan struct {
	from, to string
	contents map[string]string
	changes  []api.LinkChange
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
	after := newResolver(func(yield func(string) bool) {
		for p := range x.files {
			if !yield(moved(p)) {
				return
			}
		}
	})

	plan := renamePlan{from: from, to: to, contents: map[string]string{}}
	for _, source := range x.notePaths() {
		n := x.notes[source]
		var edits []edit
		for _, l := range n.links {
			dest, reason := x.links.resolve(l.path, source)
			if l.path == "" || reason != "" {
				continue
			}
			want, newSource := moved(dest), moved(source)
			if got, _ := after.resolve(l.path, newSource); got == want {
				continue
			}
			if l.at.start < 0 {
				return renamePlan{}, fmt.Errorf("rename %s: cannot rewrite the frontmatter link to %s in %s", from, l.path, source)
			}
			edits = append(edits, edit{l, l.encode(after.restyle(l.path, want, newSource))})
		}
		if len(edits) == 0 {
			continue
		}
		slices.SortFunc(edits, func(a, b edit) int { return a.link.at.start - b.link.at.start })
		plan.contents[source] = replaceAll(n.raw, edits)
		for _, e := range edits {
			w, at := e.link.whole, e.link.at
			plan.changes = append(plan.changes, api.LinkChange{
				File:   source,
				Line:   strings.Count(n.raw[:w.start], "\n") + 1,
				Before: n.raw[w.start:w.end],
				After:  n.raw[w.start:at.start] + e.text + n.raw[at.end:w.end],
			})
		}
	}
	return plan, nil
}

type edit struct {
	link link
	text string
}

func replaceAll(raw string, edits []edit) string {
	var b strings.Builder
	last := 0
	for _, e := range edits {
		b.WriteString(raw[last:e.link.at.start])
		b.WriteString(e.text)
		last = e.link.at.end
	}
	b.WriteString(raw[last:])
	return b.String()
}

func (x *index) checkRename(from, to string) error {
	if err := checkPath(to); err != nil {
		return err
	}
	if strings.ContainsAny(to, "#^[]|\\\n") {
		return fmt.Errorf("path %q has a character that links cannot hold: %w", to, fs.ErrInvalid)
	}
	if isMarkdown(from) != isMarkdown(to) {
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
		if string(data) != x.notes[source].raw {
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
			err = errors.Join(err, x.write(target, x.notes[source].raw, nil))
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
