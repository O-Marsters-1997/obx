package vault

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

var fileExtension = regexp.MustCompile(`^\.[A-Za-z0-9]*[A-Za-z][A-Za-z0-9]*$`)

func (m *FileManager) GetNewFileParent(sourcePath string, _ *string) *obsidian.TFolder {
	dir := "."
	switch s := m.index.settings; s.NewFileLocation {
	case NewFileRoot:
	case NewFileCurrent:
		dir = path.Dir(sourcePath)
	case NewFileFolder:
		dir = path.Clean(strings.Trim(s.NewFileFolderPath, "/"))
	}
	return m.index.folderAt(dir)
}

func (x *index) folderAt(dir string) *obsidian.TFolder {
	if dir == "." {
		return x.folders["/"]
	}
	dir = x.spelledOnDisk(dir)
	if f := x.folders[dir]; f != nil {
		return f
	}
	return &obsidian.TFolder{AbstractFile: obsidian.AbstractFile{
		Vault: x.vault, Path: dir, Name: path.Base(dir), Parent: x.folderAt(path.Dir(dir)),
	}}
}

func (m *FileManager) CreateNewNote(options *obsidian.NewNoteOptions) (*obsidian.TFile, error) {
	var o obsidian.NewNoteOptions
	if options != nil {
		o = *options
	}
	name := "Untitled"
	if o.Name != nil && *o.Name != "" {
		name = *o.Name
	}
	if !fileExtension.MatchString(path.Ext(name)) {
		name += ".md"
	}
	var source string
	if o.SourcePath != nil {
		source = *o.SourcePath
	}
	parent := cmp.Or(o.Parent, m.GetNewFileParent(source, nil))
	p, err := m.index.freeNewPath(path.Join(strings.TrimPrefix(parent.Path, "/"), name))
	if err != nil {
		return nil, fmt.Errorf("create new note: %w", err)
	}
	err = m.index.change(func(c *change) error {
		if err := c.makeFolder(path.Dir(p)); err != nil {
			return err
		}
		return c.write(p, "", nil)
	})
	if err != nil {
		return nil, fmt.Errorf("create new note: %w", err)
	}
	return m.index.files[p], nil
}

func (x *index) freeNewPath(want string) (string, error) {
	if err := checkPath(want); err != nil {
		return "", err
	}
	p, err := x.freePath(want, false)
	if err != nil {
		return "", err
	}
	return x.checkNew(p)
}

func (m *FileManager) GetAvailablePathForAttachment(filename string, sourcePath *string) (string, error) {
	if !fs.ValidPath(filename) || filename == "." || strings.Contains(filename, "/") {
		return "", fmt.Errorf("attachment %q must be a file name: %w", filename, fs.ErrInvalid)
	}
	dir := m.index.settings.AttachmentFolderPath
	if dir == "." || strings.HasPrefix(dir, "./") {
		var source string
		if sourcePath != nil {
			source = *sourcePath
		}
		dir = path.Join(path.Dir(source), dir)
	}
	p, err := m.index.freeNewPath(path.Join(strings.Trim(dir, "/"), filename))
	if err != nil {
		return "", fmt.Errorf("attachment %s: %w", filename, err)
	}
	if err := m.index.change(func(c *change) error { return c.makeFolder(path.Dir(p)) }); err != nil {
		return "", fmt.Errorf("attachment %s: %w", filename, err)
	}
	return p, nil
}

func (m *FileManager) GenerateMarkdownLink(file *obsidian.TFile, sourcePath string, subpath, alias *string) string {
	s := m.index.settings
	styleExample := "x"
	switch s.NewLinkFormat {
	case LinkShortest:
	case LinkRelative:
		styleExample = "./x"
	case LinkAbsolute:
		styleExample = "folder/x"
	}
	if s.UseMarkdownLinks {
		styleExample += ".md"
	}
	target := m.index.links.Restyle(styleExample, file.Path, sourcePath)

	var sub, text string
	if subpath != nil {
		sub = *subpath
	}
	if alias != nil {
		text = *alias
	}
	if s.UseMarkdownLinks {
		return "[" + cmp.Or(text, file.Basename) + "](" + note.EncodeDestination(target, sub) + ")"
	}
	if text != "" {
		text = "|" + text
	}
	return "[[" + target + sub + text + "]]"
}
