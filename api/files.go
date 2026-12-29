package api

// TAbstractFile is a *TFile or a *TFolder.
type TAbstractFile interface {
	abstractFile()
}

// TFile is a file, identified by its slash-separated path from the vault root.
type TFile struct {
	Path      string
	Name      string
	Basename  string
	Extension string
}

// TFolder is a folder. The vault root has the path "/".
type TFolder struct {
	Path string
	Name string
}

func (*TFile) abstractFile()   {}
func (*TFolder) abstractFile() {}
