package obsidian

type TAbstractFile interface {
	Abstract() *AbstractFile
}

type AbstractFile struct {
	Vault  Vault
	Path   string
	Name   string
	Parent *TFolder // nil for the root
}

type TFile struct {
	AbstractFile
	Stat      FileStats
	Basename  string
	Extension string
}

type TFolder struct {
	AbstractFile
	Children []TAbstractFile
}

func (f *AbstractFile) Abstract() *AbstractFile { return f }

func (f *TFolder) IsRoot() bool { return f.Path == "/" }
