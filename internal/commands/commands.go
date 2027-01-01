package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
	"go.yaml.in/yaml/v3"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
	"github.com/O-Marsters-1997/obx/internal/vault"
)

const (
	vaultFlag = "vault"
	jsonFlag  = "json"
)

func Flags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: vaultFlag, Usage: "vault `FOLDER`", Sources: cli.EnvVars("OBX_VAULT")},
		&cli.BoolFlag{Name: jsonFlag, Usage: "print JSON"},
	}
}

func Router() []*cli.Command {
	return []*cli.Command{
		{
			Name:      "query",
			Usage:     "list notes that match every filter and tag",
			ArgsUsage: `["PROPERTY OP VALUE"...]`,
			Description: "OP is one of = != > >= < <=. A note without the property never matches.\n" +
				`Example: obx query "status = active" "priority >= 2" --tag work`,
			Flags:  []cli.Flag{&cli.StringSliceFlag{Name: "tag", Usage: "match a tag and the tags nested under it, repeatable"}},
			Action: inVault(-1, query),
		},
		{Name: "tags", Usage: "count the notes that carry each tag", Action: inVault(0, tags)},
		{Name: "backlinks", Usage: "list notes that link to a note", ArgsUsage: "NOTE", Action: inVault(1, backlinks)},
		{Name: "broken", Usage: "list links that lead nowhere or to more than one file", Action: inVault(0, broken)},
		{
			Name:        "set-property",
			Usage:       "set one frontmatter property",
			ArgsUsage:   "NOTE PROPERTY VALUE",
			Description: "VALUE is read as YAML, so 3 is a number and [a, b] is a list.",
			Action:      inVault(3, setProperty),
		},
		{
			Name:      "rename",
			Usage:     "move a note and rewrite the links to it",
			ArgsUsage: "NOTE NEW-PATH",
			Flags:     []cli.Flag{&cli.BoolFlag{Name: "dry-run", Usage: "print the changes and write nothing"}},
			Action:    inVault(2, rename),
		},
	}
}

type knowledge interface {
	Query(q vault.Query) []*obsidian.TFile
	Tags() map[string]int
	Backlinks(file *obsidian.TFile) []*obsidian.TFile
	Broken() []vault.BrokenLink
	PlanRename(file *obsidian.TFile, newPath string) ([]vault.LinkChange, error)
}

type run struct {
	app       *vault.App
	knowledge knowledge
	cmd       *cli.Command
	args      []string
}

func inVault(args int, fn func(run) error) cli.ActionFunc {
	return func(_ context.Context, cmd *cli.Command) (err error) {
		if args >= 0 && cmd.Args().Len() != args {
			return fmt.Errorf("%s takes %d arguments, got %d", cmd.Name, args, cmd.Args().Len())
		}
		dir := cmd.String(vaultFlag)
		if dir == "" {
			return errors.New("no vault: pass --vault FOLDER or set OBX_VAULT")
		}
		app, err := vault.Open(dir, nil)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, app.Close()) }()
		if settingsErr := app.SettingsError(); settingsErr != nil {
			if _, err := fmt.Fprintf(cmd.Root().ErrWriter, "warning: %v\n", settingsErr); err != nil {
				return err
			}
		}
		for _, p := range app.ParseErrors() {
			if _, err := fmt.Fprintf(cmd.Root().ErrWriter, "warning: %s: %v\n", p.File, p.Err); err != nil {
				return err
			}
		}
		return fn(run{app: app, knowledge: app, cmd: cmd, args: cmd.Args().Slice()})
	}
}

func (r run) print(v any, text func(io.Writer) error) error {
	out := r.cmd.Root().Writer
	if r.cmd.Bool(jsonFlag) {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		return enc.Encode(v)
	}
	return text(out)
}

func (r run) printFiles(files []*obsidian.TFile) error {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	return r.print(paths, func(w io.Writer) error {
		for _, p := range paths {
			if _, err := fmt.Fprintln(w, p); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r run) note(name string) (*obsidian.TFile, error) {
	f := r.app.MetadataCache.GetFirstLinkpathDest(name, "")
	if name == "" || f == nil {
		return nil, fmt.Errorf("%q does not name exactly one file; try its path from the vault root", name)
	}
	return f, nil
}

func query(r run) error {
	q := vault.Query{Tags: r.cmd.StringSlice("tag")}
	for _, arg := range r.args {
		f, err := vault.ParseFilter(arg)
		if err != nil {
			return err
		}
		q.Filters = append(q.Filters, f)
	}
	return r.printFiles(r.knowledge.Query(q))
}

func tags(r run) error {
	counts := r.knowledge.Tags()
	return r.print(counts, func(w io.Writer) error {
		for _, tag := range slices.Sorted(maps.Keys(counts)) {
			if _, err := fmt.Fprintf(w, "%s\t%d\n", tag, counts[tag]); err != nil {
				return err
			}
		}
		return nil
	})
}

func backlinks(r run) error {
	f, err := r.note(r.args[0])
	if err != nil {
		return err
	}
	return r.printFiles(r.knowledge.Backlinks(f))
}

func broken(r run) error {
	links := r.knowledge.Broken()
	return r.print(links, func(w io.Writer) error {
		for _, l := range links {
			if _, err := fmt.Fprintf(w, "%s\t%s\t%s\n", l.File, l.Link, l.Reason); err != nil {
				return err
			}
		}
		return nil
	})
}

func setProperty(r run) error {
	f, err := r.note(r.args[0])
	if err != nil {
		return err
	}
	property := r.args[1]
	value, err := parseValue(r.args[2])
	if err != nil {
		return err
	}
	err = r.app.FileManager.ProcessFrontMatter(f, func(fm any) {
		fm.(map[string]any)[property] = value
	}, nil)
	if err != nil {
		return err
	}
	result := map[string]any{"file": f.Path, "property": property, "value": value}
	return r.print(result, func(w io.Writer) error {
		_, err := fmt.Fprintf(w, "%s\t%s = %v\n", f.Path, property, value)
		return err
	})
}

func parseValue(s string) (any, error) {
	if strings.HasPrefix(s, "[[") {
		return s, nil
	}
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(s), &node); err != nil {
		return nil, fmt.Errorf("read value %q: %w", s, err)
	}
	if len(node.Content) == 0 {
		return s, nil
	}
	if node.Content[0].Tag == "!!timestamp" {
		return s, nil
	}
	var v any
	if err := node.Decode(&v); err != nil {
		return nil, fmt.Errorf("read value %q: %w", s, err)
	}
	return v, nil
}

func rename(r run) error {
	f, err := r.note(r.args[0])
	if err != nil {
		return err
	}
	to := r.args[1]
	if strings.EqualFold(f.Extension, "md") && !strings.EqualFold(path.Ext(to), ".md") {
		to += ".md"
	}
	changes, err := r.knowledge.PlanRename(f, to)
	if err != nil {
		return err
	}
	dryRun := r.cmd.Bool("dry-run")
	if !dryRun {
		if err := r.app.FileManager.RenameFile(f, to); err != nil {
			return err
		}
	}
	result := struct {
		From    string             `json:"from"`
		To      string             `json:"to"`
		DryRun  bool               `json:"dry_run"`
		Changes []vault.LinkChange `json:"changes"`
	}{f.Path, to, dryRun, append([]vault.LinkChange{}, changes...)}
	return r.print(result, func(w io.Writer) error {
		if _, err := fmt.Fprintf(w, "%s -> %s\n", f.Path, to); err != nil {
			return err
		}
		for _, c := range changes {
			if _, err := fmt.Fprintf(w, "%s:%d\t%s -> %s\n", c.File, c.Line, c.Before, c.After); err != nil {
				return err
			}
		}
		return nil
	})
}
