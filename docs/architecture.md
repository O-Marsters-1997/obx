# Architecture

How obx fits together, and where to look when you trace a command through it. Terms are defined in
[CONTEXT.md](../CONTEXT.md).

Each command opens the vault folder, reads every note into memory, does its work and exits. Nothing is
cached between runs.

## The parts

An arrow means "calls" or "uses".

```mermaid
flowchart TD
  user([Terminal]) --> main["cmd/obx<br/>flags and exit code"]
  main --> commands["internal/commands<br/>arguments in, text or JSON out"]
  commands --> app

  subgraph vault["internal/vault: the only package that touches the vault folder"]
    app["App<br/>query, tags, backlinks, broken"]
    api["Vault, Adapter, FileManager<br/>reads and changes"]
    cache["MetadataCache<br/>links, headings, tags"]
    index["index<br/>files, folders, notes, link resolver"]
    change["change<br/>every Vault change"]
    app --> index
    api --> index
    cache --> index
    api --> change
    change --> index
  end

  commands --> api
  commands --> cache
  index --> note["internal/note<br/>parses and edits one note's text"]
  index --> links["internal/links<br/>works out where a link leads"]
  index --> disk[("Vault folder")]
  change --> disk
  vault --> events["internal/events<br/>subscriptions"]
```

`internal/module` (Obsidian's Module functions), `internal/bases` and `internal/canvas` are not in the
diagram because no command uses them yet. They cover the rest of Obsidian's API.

## Reading: `obx backlinks Alpha`

```mermaid
sequenceDiagram
  participant C as commands
  participant V as vault
  participant N as note
  participant L as links
  participant D as Vault folder
  C->>V: Open(folder)
  V->>D: walk every file and folder
  loop each Markdown file
    V->>D: read it
    V->>N: Parse(text)
    N-->>V: links, tags, headings, properties
  end
  V->>L: NewResolver(all paths)
  C->>V: GetFirstLinkpathDest("Alpha")
  V->>L: Resolve
  L-->>V: path of the note
  C->>V: Backlinks(file)
  loop each link in each note
    V->>L: Resolve(link, source note)
  end
  V-->>C: notes that link to it
  C->>C: print text or JSON
```

To follow it in the code:

1. `inVault` in [commands.go](../internal/commands/commands.go) opens the vault and runs the command.
2. `Open` and `scan` in [app.go](../internal/vault/app.go) fill the index.
3. `Parse` in [note.go](../internal/note/note.go) turns a note's text into links, tags and metadata.
4. `Resolve` in [links.go](../internal/links/links.go) decides where a link leads
   ([ADR 1](adr/0001-link-resolution.md)).
5. `Backlinks` in [query.go](../internal/vault/query.go) answers the question. `Query`, `Tags` and
   `Broken` sit beside it.

## Changing: every write takes the same path

Every operation that creates, edits, copies, renames, trashes or deletes something runs inside
`index.change` in [change.go](../internal/vault/change.go).

```mermaid
flowchart TD
  op["Vault, Adapter or FileManager<br/>checks the path"] --> apply["change: run the operation on the disk"]
  apply --> ok{Did it work?}
  ok -->|yes, a rename| move["move: give the held files their new paths"]
  ok -->|yes, anything else| scan
  ok -->|no| undo["removeMadeFolders: remove the folders it made"]
  move --> scan["scan: walk the folder"]
  undo --> scan
  scan --> same{"Same file, size<br/>and modified time?"}
  same -->|yes| keep["keep the parsed note"]
  same -->|no| parse["read and parse the note"]
  keep --> announce
  parse --> announce["announce: compare before and after,<br/>then raise Events"]
  announce --> result["return the result, or every error"]
```

- **A failed change still refreshes.** What obx holds in memory matches the disk either way.
- **Undo is per operation.** A failed copy removes what it copied, and a failed rename puts the file and
  the edited notes back. `change` then removes any folders the operation made. A delete cannot be undone,
  so obx announces whatever went.
- **Events come from the comparison** in [announce.go](../internal/vault/announce.go), not from the
  operation. An edit by another program is therefore announced with obx's next change.
- **Held files stay valid.** A `*TFile` keeps its identity through a refresh or a rename.
- **Known limit.** If another program edits a note in place, keeping its size and restoring its modified
  time, obx does not notice until the vault is next opened.

## Renaming: `obx rename Alpha archive/Omega`

A rename is the longest path, because it also rewrites links.

```mermaid
sequenceDiagram
  participant C as commands
  participant V as vault
  participant L as links
  participant N as note
  participant D as Vault folder
  C->>V: PlanRename
  Note over V,N: planRename: nothing is written
  V->>L: resolve every link before and after the move
  V->>N: Rewrite the links that would change
  V-->>C: link changes
  opt not --dry-run
    C->>V: RenameFile
    V->>V: planRename again, then change
    V->>D: check the linking notes are unedited
    V->>D: move the file
    V->>D: write each edited note
    V->>V: move, scan, announce
  end
  C->>C: print the changes
```

To follow it in the code, start at `rename` in [commands.go](../internal/commands/commands.go), then read
`planRename`, `checkRename` and `applyRename` in [rename.go](../internal/vault/rename.go). `Rewrite` is in
[rewrite.go](../internal/note/rewrite.go).

`set-property` is shorter: `ProcessFrontMatter` in the same file calls `SetFrontmatter` in
[frontmatter.go](../internal/note/frontmatter.go), then writes the note through `change`.

## The Obsidian contract

obx's Go types are generated from Obsidian's own type definitions, so the build fails if the two disagree.
[agents/contract.md](agents/contract.md) has the details.

```mermaid
flowchart LR
  dts["obsidian.d.ts and canvas.d.ts<br/>from the pinned npm package"] --> gen["scripts/contract<br/>bun run gen"]
  status["status/*.json<br/>what obx implements"] --> gen
  gen --> apigen["internal/obsidian/api_gen.go<br/>types and interfaces"]
  gen --> upstream["internal/obsidian/upstream<br/>snapshot of the whole API"]
  gen --> check["internal/contract<br/>build-time checks"]
  gen --> coverage["docs/api-coverage.md"]
  apigen --> impl["internal/vault, events, module,<br/>bases, canvas"]
  check -.->|fails the build if a member<br/>is missing or differs| impl
```
