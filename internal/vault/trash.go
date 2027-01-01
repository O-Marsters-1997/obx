package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type SystemTrash interface {
	Trash(absolutePath string) (bool, error)
}

type osTrash struct{}

func (osTrash) Trash(absolutePath string) (bool, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("/usr/bin/trash", absolutePath)
	case "linux":
		cmd = exec.Command("gio", "trash", absolutePath)
	default:
		return false, nil
	}
	runErr := cmd.Run()
	if runErr == nil {
		return true, nil
	}
	if _, err := os.Lstat(absolutePath); err != nil {
		return false, fmt.Errorf("system trash: %w", errors.Join(runErr, err))
	}
	return false, nil
}

const localTrash = ".trash"

func (v *Vault) Trash(file obsidian.TAbstractFile, system bool) error {
	p, info, err := v.index.existing(file)
	if err != nil {
		return fmt.Errorf("trash: %w", err)
	}
	if system {
		if ok, err := v.index.systemTrash(p); ok || err != nil {
			return err
		}
	}
	return v.index.moveToLocalTrash(p, info.IsDir())
}

func (x *index) moveToLocalTrash(p string, isDir bool) error {
	err := x.change(func(c *change) error {
		if err := c.makeFolder(localTrash); err != nil {
			return err
		}
		to, err := x.freePath(path.Join(localTrash, path.Base(p)), isDir)
		if err != nil {
			return err
		}
		return x.root.Rename(p, to)
	})
	if err != nil {
		return fmt.Errorf("trash %s: %w", p, err)
	}
	return nil
}

func (m *FileManager) TrashFile(file obsidian.TAbstractFile) (bool, error) {
	p, _, err := m.index.existing(file)
	if err != nil {
		return false, fmt.Errorf("trash: %w", err)
	}
	return m.index.systemTrash(p)
}

func (x *index) systemTrash(p string) (ok bool, err error) {
	err = x.change(func(*change) error {
		ok, err = x.system.Trash(filepath.Join(x.root.Name(), p))
		return err
	})
	if err != nil {
		return ok, fmt.Errorf("trash %s: %w", p, err)
	}
	return ok, nil
}

func (x *index) freePath(want string, isDir bool) (string, error) {
	ext := ""
	if !isDir && path.Ext(want) != path.Base(want) {
		ext = path.Ext(want)
	}
	to := want
	for n := 1; ; n++ {
		_, err := x.root.Lstat(to)
		if errors.Is(err, fs.ErrNotExist) {
			return to, nil
		}
		if err != nil {
			return "", err
		}
		to = fmt.Sprintf("%s %d%s", strings.TrimSuffix(want, ext), n, ext)
	}
}

func (v *Vault) Delete(file obsidian.TAbstractFile, force *bool) error {
	p, info, err := v.index.existing(file)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	remove := v.index.root.Remove
	if info.IsDir() {
		if force == nil || !*force {
			if err := v.index.checkNothingHidden(p); err != nil {
				return fmt.Errorf("delete %s: %w", p, err)
			}
		}
		remove = v.index.root.RemoveAll
	}
	if err := v.index.change(func(*change) error { return remove(p) }); err != nil {
		return fmt.Errorf("delete %s: %w", p, err)
	}
	return nil
}

func (x *index) checkNothingHidden(folder string) error {
	return fs.WalkDir(x.root.FS(), folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == folder {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") || !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s is hidden from the vault; pass force to delete it: %w", p, fs.ErrInvalid)
		}
		return nil
	})
}
