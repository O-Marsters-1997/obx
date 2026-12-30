# Cover the whole Obsidian API

## Problem

obx implements 16 methods of the Obsidian API, and when Obsidian releases a new version the maintainer has to read a raw diff to find out what broke, what is new and what is now out of date.

## Why now

I replayed the upgrade from `obsidian` 1.14.4 to 1.16.0 through the current generator.

| What changed upstream | What obx says today |
| --- | --- |
| `FileManager.createNewNote` added | Generator stops and names it |
| `FileManager.trashFile` now returns a boolean | Nothing. It is a skipped member, so the change is one line in the diff of a 2,481-line generated file |
| `loadPixi`, `Plugin.registerPropertyType`, the `property-menu` event and `NewNoteOptions` added | Nothing. Same diff |
| `Array.contains`, `String.contains` and both `instanceOf` methods deprecated | Nothing, anywhere |
| Search now ignores accents (1.15.0) | Nothing. No type changed; only Obsidian's changelog says so |

The generator also writes no files until every error is fixed, so the maintainer cannot see the whole upgrade before starting on it.

## Goal

- Every member Obsidian exports has a recorded status. Nothing is missing by accident.
- Everything that can work on a vault folder with Obsidian closed is implemented in Go and tested.
- A member marked implemented exists in Go with the right signature, or `go build` fails.
- An upgrade starts with one local report that lists every change and the next step for each. It cannot be finished while a change is undecided.

## Concepts

**Member.** A method, field, event, function, value or type that `obsidian.d.ts` or `canvas.d.ts` exports.

**Status.** Every member has exactly one:

| Status | Meaning |
| --- | --- |
| implemented | Works in Go. A test calls it, unless it is a plain field |
| planned | Can work with Obsidian closed, not built yet |
| needs Obsidian | Cannot work without Obsidian's window, editor or running app. Has a reason. The Go type exists |

"obx does not delete", "covered by another method", "class field", "generic method" and "events are out of scope" stop being valid reasons. Those members become planned, then implemented. A class can have one status for all its members, so `Modal` is one entry and not sixteen.

**How a status is chosen.** Ask whether a program could get the right result with only the vault folder on disk. If it could, the member is planned or implemented. If it needs a window, an open editor or the running app, it needs Obsidian. New members have no default status. The generator still writes its files, then fails and lists every undecided member, so the maintainer sees the whole upgrade at once.

Types that only describe data, such as `CachedMetadata`, take their status from the members that use them. Nobody classifies them by hand.

**How a status is enforced.** All statuses live in `scripts/contract/status/`, split into one file per area, and the generator writes the build checks from it.

| Mistake | Caught by |
| --- | --- |
| A member has no status | The generator |
| A member is marked implemented or planned, but its signature uses a window or editor type such as `HTMLElement`, `Editor` or `WorkspaceLeaf` | The generator, unless the status records an exception with a reason |
| A member is marked implemented, but is missing from Go or has the wrong signature | `go build` |
| A method or function is marked implemented, but no test calls it | The coverage check. Go cannot measure this for plain fields such as `TFile.Path`, so only the build checks those |

The signature check cannot catch everything. `SecretStorage.getSecret` returns a plain string, so a person has to know that it needs Obsidian. The build also cannot tell whether a method behaves correctly. Tests do that.

**Upgrade report.** The list of changes between the version obx is pinned to and another version. It has three groups:

| Group | What goes in it | Must be resolved to finish the upgrade |
| --- | --- | --- |
| Breaks obx | An implemented member, or a type it uses, was removed or changed shape | Yes, by changing Go code |
| Update to match | Anything added, newly deprecated, or changed on a member obx does not implement | Yes, by recording a decision. The code can follow later |
| Read this | Obsidian's changelog entries for the versions in between. These cover behaviour changes that leave the types alone | Yes, by marking them read |

**Layers.** Three kinds of code stay apart, so that plugins never change what "covered" means:

| Layer | What it holds | Measured against |
| --- | --- | --- |
| Core API | Obsidian's own members | Obsidian's type definitions |
| obx extras | Operations Obsidian has no public call for, such as queries and broken links | Their own tests |
| Plugins | Code that uses the two layers above | Each plugin's own tests |

- Plugins are separate programs that use the core through messages. The core never depends on a plugin.
- Only Obsidian's members have a status or count towards coverage.
- A plugin cannot change a member's status. If a plugin offers a terminal version of `Modal`, `Modal` still needs Obsidian.

## Journeys

### J1. See what an Obsidian release changes before I upgrade

Surface: CLI

1. Run the upgrade check from the repo, with no version for the latest release or with a version to compare against.
2. Read the three groups. Each entry gives the member, its old and new signature, and Obsidian's note on it if there is one.
3. For each entry under "Breaks obx", read which Go file and method implement it.

→ The report lists every difference between the two versions, and `git status` shows no changed files. For 1.14.4 to 1.16.0, it includes every row of the table under "Why now".

### J2. Fix a breaking change

Surface: CLI

1. Start the upgrade. obx pins the new version, regenerates the Go types and prints the report as a checklist.
2. Open the first entry under "Breaks obx". It names the Go method to change and the signature it now needs.
3. Change the method and its test, mark the entry done, then run the check again.

→ The entry is gone from the checklist, and `go build ./...` and the tests pass against the new version.

### J3. Keep up with a change that breaks nothing

Surface: CLI

1. Open an entry under "Update to match", such as a new method or a deprecation.
2. Give it a status: implement it now, mark it planned, or mark it as needing Obsidian with a reason. For a deprecated or changed member, confirm the status it already has.
3. Mark the changelog entries as read, then run the check again.

→ The checklist is empty and `just ci` passes. If one entry is left undecided, the local checks and CI both fail and name it.

### J4. Find out that a new release exists

Surface: CLI

1. Run `just ci` before pushing. It runs the build, tests and contract checks, where today it only looks for merge conflicts.
2. Read the notice at the end: the pinned version, the latest version, and the command that shows the difference.

→ The notice appears whenever the pinned version is behind. It never fails the checks, and being offline only hides it.

### J5. See how much of the API obx covers

Surface: CLI

1. Open the coverage page in `docs/`.
2. Read the totals for each status, then find a class, function or type.

→ Every exported member is on the page with one status. The generator fails if a member has none.

### J6. Work with any file or folder in a vault

Surface: API

1. Open a vault and walk its folders from the root, through each folder's children and each file's parent.
2. Read a file's size and its created and modified times.
3. Create, append to, copy or overwrite a file, text or binary, and create folders.
4. Do the same by path through the vault's adapter.

→ Every `Vault`, `DataAdapter`, `FileSystemAdapter`, `TFile` and `TFolder` member that works on files is implemented, and the files on disk match what was asked for.

### J7. Delete a note without losing it by mistake

Surface: API

1. Move a file or folder to the vault's `.trash` folder or to the system trash.
2. Read the result, which says whether it moved.
3. Call the permanent delete only when that is what I mean.

→ A trashed file is in the trash with its content intact. If the system trash refuses, the result is false and the file is still in the vault.

### J8. Read links and properties the way a plugin does

Surface: API

1. Ask the metadata cache for all resolved and unresolved links in the vault.
2. Pass a note's metadata to Obsidian's helper functions to get its tags, aliases, headings or the target of a `#heading` link.
3. Parse and write YAML, normalize a path, or run a simple or fuzzy search over text.

→ Each top-level function that needs no window is implemented in Go under its Obsidian name, and its result matches Obsidian's published description.

### J9. React when a program changes the vault

Surface: API

1. Subscribe to create, modify, delete or rename on the vault, or to the metadata cache's events.
2. Change a note through obx in the same program.
3. Unsubscribe, or unload the component that owns the subscription.

→ The callback runs once per change with the arguments Obsidian documents, and never after unsubscribing.

### J10. Create a note or a link that follows the vault's settings

Surface: API

1. Open a vault whose owner has chosen a folder for new notes, an attachment folder and a link style.
2. Create a note, ask where an attachment should go, or generate a link to a file.

→ The note, attachment path and link follow the vault's settings. Where a setting is absent, they follow Obsidian's documented default. Obsidian does not publish the names of two settings, so a new note is always empty and `trashFile` always uses the system trash.

### J11. Read canvases and work with Bases values

Surface: API

1. Read a `.canvas` file into Go types, change a node and write it back.
2. Build and compare Bases values such as dates, lists and links.

→ The canvas file keeps every field obx does not know about, and Bases values compare as Obsidian documents.

### J12. Mark a member as implemented and have the build hold me to it

Surface: CLI

1. Change a member's status from planned to implemented and regenerate.
2. Run `go build ./...`. It fails and names the missing method, function or field.
3. Write the Go code and a test that calls it, then run the local checks.

→ The build and the coverage check pass. Deleting the Go code or changing its signature fails the build again, for methods, functions and fields alike, with no handwritten check to remember.

## Delivery slices

1. **See every upgrade.** The maintainer gets the report, the checklist and the notice, every member has a status, and the build enforces the implemented ones. This comes first because it protects the 16 methods obx already has, and because the planned list it produces is the backlog for the rest. Journeys: J1, J2, J3, J4, J5, J12
2. **All files and folders.** A Go caller can do everything to a vault's files that a plugin can, including delete. Journeys: J6, J7
3. **All metadata and helpers.** A Go caller can use Obsidian's own functions on notes, links, properties and search. Journeys: J8
4. **Events.** A Go caller can subscribe to changes. Journeys: J9
5. **Vault settings.** New notes, attachments and links land where the vault's owner expects. Journeys: J10
6. **Canvas and Bases.** Journeys: J11

After slice 6, no member is planned.

## Out of scope

- Working versions of `Workspace`, `Modal`, `Menu`, `Setting`, `Editor` and the other window classes. They keep their Go types, they appear in the upgrade report, and their status is "needs Obsidian". A method that pretends to open a window would compile and do nothing.
- `SecretStorage` and `App` local storage. Obsidian does not publish where it keeps them.
- Running a Bases query. Obsidian exports the results as types and has no public call that runs one.
- Additions to browser and JavaScript globals, such as `Array.contains`, as Go code. The upgrade report still lists their changes.
- `publish.d.ts`, which is for Obsidian Publish sites.
- Watching the disk for edits made by other programs. Events cover changes made through obx.
- Loading, configuring or running plugins, which [Plugins](plugins.md) covers. That work starts after slice 4. This PRD only keeps the layers apart.
- A public Go package for the core. It stays under `internal/`.
- A CLI command for each new method. Existing `obx` commands keep working as they do now.
- Fixing Go code automatically. The report says what to change; a person or an agent changes it.

The rules in `docs/agents/contract.md` still hold: work only from public docs and the type definitions, and never test on a real vault.

## Open questions

1. **Where do setting names come from?** Settled. Obsidian's official [obsidian-skills](https://github.com/obsidianmd/obsidian-skills/blob/HEAD/plugins/obsidian/skills/obsidian-markdown/SKILL.md) repo publishes the names, values and defaults of `useMarkdownLinks`, `newLinkFormat`, `attachmentFolderPath`, `newFileLocation` and `newFileFolderPath`, all in `app.json`. The deleted files choice and the default note template are not published there, so obx does not read them.
2. **How close must fuzzy search scores be?** Obsidian documents that it returns a score and the matched ranges, not how it calculates the score. Proposed answer: match the documented result and accent handling, and record that the scores differ.
