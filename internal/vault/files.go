package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type Vault struct{ index *index }

func (v *Vault) GetName() string { return v.index.name }

func (v *Vault) GetFileByPath(path string) *obsidian.TFile { return v.index.files[path] }

func (v *Vault) GetAbstractFileByPath(path string) obsidian.TAbstractFile {
	if f, ok := v.index.files[path]; ok {
		return f
	}
	if f, ok := v.index.folders[path]; ok {
		return f
	}
	return nil
}

func (v *Vault) GetMarkdownFiles() []*obsidian.TFile {
	return v.index.filesAt(v.index.notePaths())
}

func (v *Vault) GetFiles() []*obsidian.TFile {
	return v.index.filesAt(slices.Sorted(maps.Keys(v.index.files)))
}

func (v *Vault) Read(file *obsidian.TFile) (string, error) {
	data, err := v.ReadBinary(file)
	return string(data), err
}

func (v *Vault) ReadBinary(file *obsidian.TFile) ([]byte, error) {
	data, err := v.index.root.ReadFile(file.Path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return data, nil
}

func (v *Vault) Create(path string, data string, options *obsidian.DataWriteOptions) (*obsidian.TFile, error) {
	if err := checkPath(path); err != nil {
		return nil, err
	}
	if _, err := v.index.root.Lstat(path); err == nil {
		return nil, fmt.Errorf("create %s: %w", path, fs.ErrExist)
	}
	if err := v.index.write(path, data, options); err != nil {
		return nil, err
	}
	if err := v.index.scan(); err != nil {
		return nil, err
	}
	return v.index.files[path], nil
}

func (v *Vault) Modify(file *obsidian.TFile, data string, options *obsidian.DataWriteOptions) error {
	_, err := v.Process(file, func(string) string { return data }, options)
	return err
}

func (v *Vault) Process(file *obsidian.TFile, fn func(string) string, options *obsidian.DataWriteOptions) (string, error) {
	return v.index.edit(file, func(raw string) (string, error) { return fn(raw), nil }, options)
}

func (x *index) edit(file *obsidian.TFile, fn func(string) (string, error), options *obsidian.DataWriteOptions) (string, error) {
	data, err := x.root.ReadFile(file.Path)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	next, err := fn(string(data))
	if err != nil {
		return "", fmt.Errorf("edit %s: %w", file.Path, err)
	}
	if next == string(data) && options == nil {
		return next, nil
	}
	if err := x.write(file.Path, next, options); err != nil {
		return "", err
	}
	return next, x.scan()
}

func (x *index) write(p, data string, options *obsidian.DataWriteOptions) (err error) {
	mode := fs.FileMode(0o644)
	var created time.Time
	if info, err := x.root.Stat(p); err == nil {
		mode = info.Mode().Perm()
		created = birthTime(filepath.Join(x.root.Name(), p), info)
	}
	tmp := path.Join(path.Dir(p), fmt.Sprintf(".obx-%d-%s", os.Getpid(), path.Base(p)))
	f, err := x.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("write %s: %w", p, err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(fmt.Errorf("write %s: %w", p, err), x.root.Remove(tmp))
		}
	}()
	if _, err := f.WriteString(data); err != nil {
		return closeAfter(f, err)
	}
	if err := f.Chmod(mode); err != nil {
		return closeAfter(f, err)
	}
	if err := f.Sync(); err != nil {
		return closeAfter(f, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	mtime := time.Now()
	if options != nil && options.Mtime != nil {
		mtime = time.UnixMilli(*options.Mtime)
	}
	if !created.IsZero() {
		if err := x.root.Chtimes(tmp, created, created); err != nil {
			return err
		}
	}
	if err := x.root.Chtimes(tmp, mtime, mtime); err != nil {
		return err
	}
	return x.root.Rename(tmp, p)
}

func closeAfter(c interface{ Close() error }, err error) error {
	return errors.Join(err, c.Close())
}

func checkPath(p string) error {
	if !fs.ValidPath(p) || p == "." {
		return fmt.Errorf("path %q must be relative to the vault root: %w", p, fs.ErrInvalid)
	}
	for part := range strings.SplitSeq(p, "/") {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("path %q is hidden from the vault: %w", p, fs.ErrInvalid)
		}
	}
	return nil
}
