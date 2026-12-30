package vault_test

import (
	"encoding/json"
	"errors"
	"testing"
)

const appJSON = ".obsidian/app.json"

func TestVault_ConfigDir(t *testing.T) {
	t.Parallel()
	app, _ := openFiles(t, nil)
	if got := app.Vault.ConfigDir(); got != ".obsidian" {
		t.Errorf("ConfigDir() = %q, want .obsidian", got)
	}
}

func TestApp_SettingsError(t *testing.T) {
	t.Parallel()
	const defaultLink = "[[One]]"

	link := func(t *testing.T, files map[string]string) (string, error) {
		t.Helper()
		files["a/One.md"] = ""
		app, _ := openFiles(t, files)
		file := app.Vault.GetFileByPath("a/One.md")
		return app.FileManager.GenerateMarkdownLink(file, "b.md", nil, nil), app.SettingsError()
	}

	t.Run("no app.json", func(t *testing.T) {
		t.Parallel()
		got, err := link(t, map[string]string{})
		if got != defaultLink || err != nil {
			t.Errorf("got %q, %v, want %q, nil", got, err, defaultLink)
		}
	})

	t.Run("missing settings", func(t *testing.T) {
		t.Parallel()
		got, err := link(t, map[string]string{appJSON: `{"alwaysUpdateLinks": true}`})
		if got != defaultLink || err != nil {
			t.Errorf("got %q, %v, want %q, nil", got, err, defaultLink)
		}
	})

	t.Run("broken JSON", func(t *testing.T) {
		t.Parallel()
		got, err := link(t, map[string]string{appJSON: `{"useMarkdownLinks": true,`})
		var syntax *json.SyntaxError
		if got != defaultLink || !errors.As(err, &syntax) {
			t.Errorf("got %q, %v, want %q and a syntax error", got, err, defaultLink)
		}
	})

	t.Run("wrong type drops every setting", func(t *testing.T) {
		t.Parallel()
		got, err := link(t, map[string]string{appJSON: `{"useMarkdownLinks": true, "newLinkFormat": 1}`})
		var wrongType *json.UnmarshalTypeError
		if got != defaultLink || !errors.As(err, &wrongType) {
			t.Errorf("got %q, %v, want %q and a type error", got, err, defaultLink)
		}
	})
}
