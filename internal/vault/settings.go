package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
)

const configDir = ".obsidian"

type LinkFormat string

const (
	LinkShortest LinkFormat = "shortest" // default
	LinkRelative LinkFormat = "relative"
	LinkAbsolute LinkFormat = "absolute"
)

type NewFileLocation string

const (
	NewFileRoot    NewFileLocation = "root" // default
	NewFileCurrent NewFileLocation = "current"
	NewFileFolder  NewFileLocation = "folder"
)

type Settings struct {
	UseMarkdownLinks     bool            `json:"useMarkdownLinks"`
	NewLinkFormat        LinkFormat      `json:"newLinkFormat"`
	AttachmentFolderPath string          `json:"attachmentFolderPath"` // default "/"; "./x" is below the note
	NewFileLocation      NewFileLocation `json:"newFileLocation"`
	NewFileFolderPath    string          `json:"newFileFolderPath"`
}

func (v *Vault) ConfigDir() string { return configDir }

func (x *index) readSettings() error {
	defaults := Settings{NewLinkFormat: LinkShortest, AttachmentFolderPath: "/", NewFileLocation: NewFileRoot}
	x.settings = defaults
	name := path.Join(configDir, "app.json")
	data, err := x.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(data, &x.settings)
	}
	if err != nil {
		x.settings = defaults
		return fmt.Errorf("read %s: %w", name, err)
	}
	return nil
}
