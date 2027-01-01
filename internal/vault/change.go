package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type change struct {
	index       *index
	madeFolders []string
	renamed     *renamePlan
}

func (x *index) change(apply func(*change) error) error {
	c := &change{index: x}
	err := apply(c)
	if err != nil {
		err = errors.Join(err, c.removeMadeFolders())
	} else if c.renamed != nil {
		x.move(*c.renamed)
	}
	if scanErr := x.scan(); scanErr != nil {
		err = errors.Join(err, fmt.Errorf("refresh the vault after a change: %w", scanErr))
	}
	return err
}

func (c *change) makeFolder(p string) error {
	var missing []string
	for dir := p; dir != "."; dir = path.Dir(dir) {
		if _, err := c.index.root.Lstat(dir); err == nil {
			break
		}
		missing = append(missing, dir)
	}
	c.madeFolders = append(missing, c.madeFolders...)
	return c.index.root.MkdirAll(p, 0o755)
}

func (c *change) removeMadeFolders() error {
	var errs []error
	for _, dir := range c.madeFolders {
		if _, err := c.index.root.Lstat(dir); err != nil {
			continue
		}
		if err := c.index.root.Remove(dir); err != nil {
			errs = append(errs, fmt.Errorf("remove new folder: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (c *change) write(p, data string, options *obsidian.DataWriteOptions) (err error) {
	x := c.index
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
	if err := x.root.Rename(tmp, p); err != nil {
		return err
	}
	x.written[p] = true
	return nil
}
