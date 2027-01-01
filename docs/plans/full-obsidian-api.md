# Plan: Cover the whole Obsidian API

> Source: docs/prds/full-obsidian-api.md
> Label: project:full-obsidian-api
> Feature branch: feat/full-obsidian-api

Every member Obsidian exports gets a status in `scripts/contract/status/`, and the generator turns the
implemented ones into Go build checks. Later phases move members from planned to implemented. Files,
metadata, events and settings live in `internal/vault`; standalone functions, Bases values and
canvases get their own packages.

Definitions are frozen once tickets are cut: changing one is a `contract-change` issue that blocks
dependent work, never a quiet edit.

## Phases

1. See every upgrade
   - [1a. Statuses](#phase-1a-see-every-upgrade-statuses)
   - [1b. The report](#phase-1b-see-every-upgrade-the-report)
2. [All files and folders](#phase-2-all-files-and-folders)
3. [All metadata and helpers](#phase-3-all-metadata-and-helpers)
4. [Events](#phase-4-events)
5. [Vault settings](#phase-5-vault-settings)
6. [Canvas and Bases](#phase-6-canvas-and-bases)

## Phase 1a: See every upgrade (statuses)

Journeys: J5, J12

**Glossary**

- **Member**: a method, field, event, function or value that Obsidian exports.
- **Status**: `implemented`, `planned` or `needs-obsidian`. Every Member has one.
- **Contract**: every Member and its Status. Replaces "the 16 methods" in `CONTEXT.md`.
- **Mapping**: a hand-chosen Go type for TypeScript the converter refuses, such as an overload or a
  union. It records the TypeScript it was chosen for, and goes stale if that changes.
- **Window type**: a browser type, or a class whose Status is `needs-obsidian`.

**New**

```ts
// scripts/contract/status.ts
export type Status = 'implemented' | 'planned' | 'needs-obsidian'

export interface Mapping {
  ts: string
  go: string
  symbol?: string // the Go expression to check, when it is not the default for the Member
}

export interface MemberStatus {
  status: Status
  reason?: string // required for needs-obsidian
  windowTypeReason?: string // required when a Window type appears and status is not needs-obsidian
  mapping?: Mapping
}

export interface ClassStatus {
  status?: Status // applies to every Member; exclusive with members
  reason?: string
  goType?: string // 'vault.Vault'; required once a Member is implemented
  kind?: 'service' | 'data' // service: methods, checked as an interface. data: struct fields
  members?: Record<string, MemberStatus> // statics are keyed 'static mkdir'
}

// Every file in scripts/contract/status/ holds part of a Contract. Loading merges them.
export interface Contract {
  obsidian: string // the accepted version
  classes: Record<string, ClassStatus> // classes, and interfaces with methods such as DataAdapter
  functions: Record<string, MemberStatus>
  values: Record<string, MemberStatus>
}

export type Problem = 'no-status' | 'no-reason' | 'window-type' | 'removed-upstream' | 'stale-mapping'

export interface Undecided {
  member: string // 'FileManager.trashFile'
  ts: string
  problem: Problem
}
```

```go
// internal/contract/contract_gen.go (generated; the only place that checks implementations)
var _ obsidian.Vault = (*vault.Vault)(nil)          // service
var _ = func(f *obsidian.TFile) string { return f.Path } // data field
```

```jsonc
// scripts/contract/status/version.json; replaces contract.json together with the files below
{ "obsidian": "1.16.0" }
```

```jsonc
// scripts/contract/status/vault.json
{
  "classes": {
    "Vault": { "goType": "vault.Vault", "kind": "service", "members": { "read": { "status": "implemented" } } }
  }
}
```

```jsonc
// scripts/contract/status/needs-obsidian.json; classes, functions and values that need Obsidian as a whole
{
  "classes": { "Modal": { "status": "needs-obsidian", "reason": "needs a window" } }
}
```

## Phase 1b: See every upgrade (the report)

Journeys: J1, J2, J3, J4

**Glossary**

- **Upgrade**: a move from the accepted version to another one. In progress while the `obsidian`
  version in `package.json` differs from the one in `status/version.json`.
- **Entry**: one difference to resolve, in the group `breaks`, `update` or `read`.

**New**

```ts
// scripts/contract/upgrade.ts
export type Group = 'breaks' | 'update' | 'read'
export type Change = 'added' | 'removed' | 'changed' | 'deprecated' | 'changelog'

export interface Entry {
  group: Group
  change: Change
  subject: string // a Member, type or browser global; for changelog, the version
  before?: string
  after?: string
  note?: string // the upstream deprecation or changelog text
  implementedAt?: string // 'internal/vault/files.go:Vault.Read', for breaks
  done: boolean
}

export interface Upgrade {
  from: string
  to: string
  entries: Entry[]
}
```

```jsonc
// scripts/contract/upgrade.json (committed; exists only while an Upgrade is in progress)
{ "from": "1.14.4", "to": "1.16.0", "entries": [] }
```

**Modified**

```jsonc
// package.json
{
  "scripts": {
    "upgrade:check": "report only: [version], default latest; writes nothing",
    "upgrade": "pin a version, regenerate, write upgrade.json",
    "upgrade:status": "print what is left; fail if any; accept the version once none are",
    "upgrade:notice": "print a line when a newer release exists; never fail"
  }
}
```

## Phase 2: All files and folders

Journeys: J6, J7

**Glossary**

- **Adapter**: reads and writes by path. Unlike the Vault, it can reach hidden files and folders.
- **System trash**: the operating system's trash. **Local trash** is the vault's `.trash` folder.

**New**

```go
// internal/vault/trash.go
type SystemTrash interface {
	// Trash reports false when the system refused and the file is still in place.
	Trash(absolutePath string) (bool, error)
}
```

```go
// internal/vault/adapter.go; implements DataAdapter and FileSystemAdapter
type Adapter struct{ /* unexported */ }
```

**Modified**

```go
// internal/obsidian/files.go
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

func (*TFolder) IsRoot() bool
```

```go
// internal/vault/app.go
type Options struct {
	SystemTrash SystemTrash // nil uses the operating system's
}

func Open(dir string, options *Options) (*App, error)
```

```go
// internal/vault/files.go; Mappings
func (v *Vault) Adapter() obsidian.DataAdapter
func (v *Vault) Copy(file obsidian.TAbstractFile, newPath string) (obsidian.TAbstractFile, error)
func RecurseChildren(root *obsidian.TFolder, cb func(obsidian.TAbstractFile))
func ReadLocalFile(path string) ([]byte, error)
func Mkdir(path string) error
```

Becomes implemented: every member of `TAbstractFile`, `TFile` and `TFolder`; `DataAdapter`,
`FileSystemAdapter` and `Vault`, except `getResourcePath`, `Vault.on` and `Vault.configDir`; and
`FileManager.trashFile`. `getResourcePath` and `FileManager.promptForDeletion` are `needs-obsidian`.
`FileManager.renameFile` and `Vault.rename` accept folders.

## Phase 3: All metadata and helpers

Journeys: J8

**Glossary**

- **Module function**: one of Obsidian's standalone functions. It works on its arguments alone.
- **Subpath**: the part of a link after `#`, which leads to a heading, a block or a footnote.

**New**

```go
// internal/module/frontmatter.go
// KeyMatch stands for TypeScript's `string | RegExp` property keys.
type KeyMatch func(name string) bool

func Key(name string) KeyMatch
func KeyPattern(re *regexp.Regexp) KeyMatch
```

```go
// internal/module/subpath.go
type SubpathType string

const (
	SubpathHeading  SubpathType = "heading"
	SubpathBlock    SubpathType = "block"
	SubpathFootnote SubpathType = "footnote"
)

// Subpath holds Obsidian's three result types; only the fields for its Type are set.
type Subpath struct {
	Type     SubpathType
	Start    obsidian.Loc
	End      *obsidian.Loc
	Current  *obsidian.HeadingCache
	Next     *obsidian.HeadingCache
	Block    *obsidian.BlockCache
	List     *obsidian.ListItemCache
	Footnote *obsidian.FootnoteCache
}
```

```go
// internal/module/debounce.go
type Debouncer[T any] interface {
	Call(arg T)
	Cancel()
	Run()
}
```

```go
// internal/module; Mappings
func ParseFrontMatterEntry(frontmatter any, key KeyMatch) any
func ParseFrontMatterStringArray(frontmatter any, key KeyMatch) []string
func ResolveSubpath(cache *obsidian.CachedMetadata, subpath string) *Subpath
func IterateRefs(refs []obsidian.Reference, cb func(obsidian.Reference) bool) bool
func IterateCacheRefs(cache *obsidian.CachedMetadata, cb func(obsidian.ReferenceCache) bool) bool
func HtmlToMarkdown(html string) string
func Debounce[T any](cb func(T), timeout time.Duration, resetTimer bool) Debouncer[T]
```

```go
// internal/vault/metadata.go; Mappings. Source path, then destination or link text, then count
func (c *MetadataCache) ResolvedLinks() map[string]map[string]int
func (c *MetadataCache) UnresolvedLinks() map[string]map[string]int
```

Becomes implemented, besides the Mappings above:

| Area | Functions |
| --- | --- |
| Links and paths | `getLinkpath`, `parseLinktext`, `normalizePath`, `stripHeading`, `stripHeadingForLink` |
| Properties | `getAllTags`, `getFrontMatterInfo`, `parseFrontMatterAliases`, `parseFrontMatterTags`, `parseYaml`, `stringifyYaml` |
| Search | `prepareSimpleSearch`, `prepareFuzzySearch`, `sortSearchResults` |
| Bytes | `arrayBufferToBase64`, `arrayBufferToHex`, `base64ToArrayBuffer`, `hexToArrayBuffer` |
| Version | `apiVersion` and `requireApiVersion`, which use the accepted version |

`parsePropertyId` waits for phase 6. Every other function and value is `needs-obsidian`, including
`request` and `requestUrl`, which need the network and not the vault.

## Phase 4: Events

Journeys: J9

**Glossary**

- **Event**: a change made through obx, announced to subscribers after the vault is up to date.
- **Component**: owns subscriptions and child Components, and releases them all when unloaded.

**New**

```go
// internal/obsidian/events.go
type EventRef struct {
	Source Events
	ID     uint64
}
```

```go
// internal/events/events.go; implements Events, embedded by Vault and MetadataCache
type Emitter struct{ /* unexported */ }
```

```go
// internal/events/component.go; implements Component
type Component struct{ /* unexported */ }

// Hooks stands in for overriding onload and onunload in a subclass.
type Hooks struct {
	Onload   func()
	Onunload func()
}

func NewComponent(hooks Hooks) *Component
```

**Modified**

```go
// internal/vault/files.go; Mappings of the Vault.on overloads
func (v *Vault) OnCreate(cb func(obsidian.TAbstractFile)) obsidian.EventRef
func (v *Vault) OnModify(cb func(obsidian.TAbstractFile)) obsidian.EventRef
func (v *Vault) OnDelete(cb func(obsidian.TAbstractFile)) obsidian.EventRef
func (v *Vault) OnRename(cb func(file obsidian.TAbstractFile, oldPath string)) obsidian.EventRef
```

```go
// internal/vault/metadata.go; Mappings of the MetadataCache.on overloads
func (c *MetadataCache) OnChanged(cb func(file *obsidian.TFile, data string, cache *obsidian.CachedMetadata)) obsidian.EventRef
func (c *MetadataCache) OnDeleted(cb func(file *obsidian.TFile, previous *obsidian.CachedMetadata)) obsidian.EventRef
func (c *MetadataCache) OnResolve(cb func(file *obsidian.TFile)) obsidian.EventRef
func (c *MetadataCache) OnResolved(cb func()) obsidian.EventRef
```

Becomes implemented: `Events` and `Component`, except `registerDomEvent` and `registerInterval`,
which need a window. `Tasks` is `needs-obsidian`: only the app's quit event hands one out.

## Phase 5: Vault settings

Journeys: J10

**Glossary**

- **Settings**: the choices in the vault's `app.json` that decide where new files go and how links
  are written.

**New**

```go
// internal/vault/settings.go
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
```

**Modified**

```go
// internal/vault/app.go; an obx extra
// SettingsError is non-nil when app.json could not be read and the defaults are in use.
func (a *App) SettingsError() error
```

Becomes implemented: `Vault.configDir`, and `getNewFileParent`, `createNewNote`,
`generateMarkdownLink` and `getAvailablePathForAttachment` on `FileManager`.

## Phase 6: Canvas and Bases

Journeys: J11

**Glossary**

- **Canvas**: a `.canvas` file of Nodes joined by Edges.
- **Bases value**: a typed value, such as a date or a list, that Bases compares and prints.

**New**

```go
// internal/canvas/canvas.go; Extra keeps the fields obx does not know about
type Canvas struct {
	Nodes []Node
	Edges []Edge
	Extra map[string]json.RawMessage
}

type NodeType string

const (
	NodeFile  NodeType = "file"
	NodeText  NodeType = "text"
	NodeLink  NodeType = "link"
	NodeGroup NodeType = "group"
)

// Node holds Obsidian's four node types; only the fields for its Type are set.
type Node struct {
	ID                  string
	Type                NodeType
	X, Y, Width, Height float64
	Color               *string
	File, Subpath       *string
	Text                *string
	URL                 *string
	Label               *string
	Background          *string
	BackgroundStyle     *string
	Extra               map[string]json.RawMessage
}

type Edge struct {
	ID                           string
	FromNode, ToNode             string
	FromSide, ToSide             *string
	FromEnd, ToEnd               *string
	Color, Label                 *string
	Extra                        map[string]json.RawMessage
}

func Parse(data []byte) (*Canvas, error)
func (c *Canvas) Encode() ([]byte, error)
```

```go
// internal/bases; each implements obsidian.Value
type (
	Null         struct{}
	String       struct{ Text string }
	Number       struct{ Number float64 }
	Boolean      struct{ Bool bool }
	Date         struct{ Time time.Time; HasTime bool }
	RelativeDate struct{ Date }
	Duration     struct{ /* unexported */ }
	List         struct{ Values []obsidian.Value }
	Object       struct{ /* unexported */ }
	Link         struct{ String }
	Tag          struct{ String }
	URL          struct{ String }
	HTML         struct{ String }
	Icon         struct{ String }
	Image        struct{ String }
	File         struct{ File *obsidian.TFile }
	RegExp       struct{ Pattern *regexp.Regexp }
)
```

Becomes implemented: every type in `canvas.d.ts`; `Value` and its subclasses, except `renderTo`;
and `parsePropertyId`. Bases views, entries and query results are `needs-obsidian`, because only a
running Bases view creates them. After this phase no Member is `planned`.

## Notes

- **Every member is classified in phase 1a.** Each later phase only moves members from planned to
  implemented, and adds the Mappings it lists.
- **Status files split by area so tickets rarely share one.** `vault`, `file-manager`,
  `metadata-cache`, `files`, `adapter`, `links`, `properties`, `helpers`, `search`, `events`, `canvas`,
  `bases` and `needs-obsidian`. A class lives whole in one file. The same name in two files is an error.
- **Data types are never listed in the status files.** They take the strongest status of the members
  that use them, in the order implemented, planned, needs Obsidian.
- **Undecided members do not stop the generator.** It writes every file, then fails and lists them.
  A type with no Go mapping still stops it, as today.
- **The accepted version only moves when an upgrade is finished.** CI fails while `package.json` and
  `status/version.json` disagree, so bumping the version by hand does not skip the report.
- **Only `upgrade:check`, `upgrade` and `upgrade:notice` use the network.** They run no package scripts.
- **`just ci` runs the build, tests, contract checks and upgrade notice.** Phase 1a adds all but the
  notice.
- **File pointers stay valid.** A rescan updates the existing `*TFile` or `*TFolder` for a path, and
  a rename changes it in place, so callers and event handlers never hold a stale one.
- **Tests never touch the real system trash.** They pass their own `SystemTrash`.
- **Obsidian's text goes through `internal/note` and `internal/links`.** `internal/module` calls
  them where they already do the work, and has no second parser.
- **Fuzzy search matches Obsidian's results and accent handling, not its scores.** The coverage page
  says so.
- **Sources.** Setting names come from Obsidian's `obsidian-skills` repo, linked in the PRD. The
  rules in `docs/agents/contract.md` still apply.

### PRD drift

- Every implemented member has a test that calls it → plain fields are checked by the build only,
  because Go coverage cannot see them. Edited in PRD
- Every type needs a chosen status → data types take theirs from the members that use them. Edited in PRD
- An undecided member stops the generator → it writes its files, then fails. Edited in PRD
- A fixed breakage leaves the checklist by itself → it is marked done. Edited in PRD
- Settings decide the trash and the new note template → their names are not published, so `trashFile`
  uses the system trash and new notes are empty. Edited in PRD
- The local checks already exist → `just ci` only looks for merge conflicts, so 1a extends it. Edited in PRD
- Slice 1 is one step → the plan splits it into 1a and 1b. Left in PRD
