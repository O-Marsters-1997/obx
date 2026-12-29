package obsidian

type TAbstractFile interface {
	abstractFile()
}

type TFile struct {
	Path      string
	Name      string
	Basename  string
	Extension string
}

type TFolder struct {
	Path string
	Name string
}

func (*TFile) abstractFile()   {}
func (*TFolder) abstractFile() {}
