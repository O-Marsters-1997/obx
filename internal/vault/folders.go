package vault

import (
	"maps"
	"slices"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func (v *Vault) GetRoot() *obsidian.TFolder { return v.index.folders["/"] }

func (v *Vault) GetFolderByPath(path string) *obsidian.TFolder { return v.index.folders[path] }

func (v *Vault) GetAllLoadedFiles() []obsidian.TAbstractFile {
	var out []obsidian.TAbstractFile
	RecurseChildren(v.GetRoot(), func(f obsidian.TAbstractFile) { out = append(out, f) })
	return out
}

func (v *Vault) GetAllFolders(includeRoot *bool) []*obsidian.TFolder {
	var out []*obsidian.TFolder
	for _, p := range slices.Sorted(maps.Keys(v.index.folders)) {
		if p != "/" || includeRoot != nil && *includeRoot {
			out = append(out, v.index.folders[p])
		}
	}
	return out
}

func RecurseChildren(root *obsidian.TFolder, cb func(obsidian.TAbstractFile)) {
	cb(root)
	for _, child := range root.Children {
		if folder, ok := child.(*obsidian.TFolder); ok {
			RecurseChildren(folder, cb)
			continue
		}
		cb(child)
	}
}

func (v *Vault) Rename(file obsidian.TAbstractFile, newPath string) error {
	from := file.Abstract().Path
	to, err := v.index.checkRename(from, newPath)
	if err != nil {
		return err
	}
	return v.index.rename(renamePlan{from: from, to: to})
}
