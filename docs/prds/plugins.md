# Plugins

## Problem

Someone who wants obx to do more than Obsidian's official API has nowhere to put that code except the core, where it would have to be maintained like the official API.

## Goal

- Anyone can add behaviour to obx without changing the core or the contract.
- A plugin can be written in any language. Go and TypeScript have helpers.
- The logic of an existing Obsidian plugin runs on obx without being rewritten, if that logic is separate from its UI.

This work starts after slice 4 (events) of [Cover the whole Obsidian API](full-obsidian-api.md). Plugins need the files, metadata and events that slices 2 to 4 deliver.

## Concepts

**Plugin.** A separate program in its own folder, with a manifest. It is not part of the core, has no status in `contract.json`, and does not count towards coverage. The three layers in the coverage PRD define this boundary.

**Manifest.** A file in the plugin's folder. It gives the plugin's name, its version, the message format version it needs, the program to run, the commands it adds and the events it reacts to.

**Conversation.** obx starts the plugin's program and the two exchange JSON messages over the program's standard input and output until the work is done. obx opens the vault once for the whole run. The plugin can call every implemented member of the core API and every obx extra. Text for the user goes in a message, because standard output carries the conversation. Logs go to standard error.

**Reaction.** A plugin run that obx starts after one of its own commands creates, modifies, renames or deletes something in the vault. A reaction runs after the change and cannot block it. Edits made by a plugin do not start reactions, so plugins cannot trigger each other in a loop.

**Stand-in `obsidian` package.** A TypeScript package that takes the place of `obsidian` when a plugin's code runs on obx. The generator builds it from the same types and status file as the Go contract, so the two cannot disagree about what is covered. Calling a member that is not implemented throws an error with the member's name and status.

Some Obsidian calls, such as `getFileCache`, return an answer without a promise, so the stand-in cannot wait for obx to reply. It loads the vault's metadata when the plugin starts and answers those calls from memory. It updates that copy after each change the plugin makes.

## Journeys

### J1. Add a plugin to obx

Surface: CLI

1. Link the plugin's folder.
2. Read what the plugin will add: its commands, the events it reacts to and the program it runs. Confirm.
3. List the linked plugins.

→ The plugin is in the list and works in every vault. A folder with a missing or invalid manifest is refused with the reason, and so is a plugin that needs a newer message format than obx has.

### J2. Run a plugin's command

Surface: CLI

1. Run `obx <plugin> <command>` with any arguments.
2. Read the plugin's output, or add `--json` to get it as JSON.

→ The command's result is printed and its changes are in the vault. A plugin whose name matches a built-in `obx` command cannot be linked.

### J3. Have a plugin react to a change

Surface: CLI

1. Link a plugin that reacts to renames.
2. Rename a note with `obx rename`.
3. Read the output, which lists the rename and then each file the plugin changed.

→ The rename and the plugin's edits are both on disk, and no other plugin ran because of those edits. With `--dry-run`, no plugin runs.

### J4. Find out why a plugin failed

Surface: CLI

1. Run a command that a plugin reacts to, where the plugin crashes or returns an error.
2. Read which plugin failed, its error and what it wrote to standard error.

→ The original change is still in place, the other plugins still ran, and obx exits with an error so that scripts notice.

### J5. Stop using a plugin

Surface: CLI

1. Unlink the plugin.
2. List the linked plugins.

→ The plugin is gone from the list and never runs. Its folder, settings and data are untouched.

### J6. Write a plugin in Go

Surface: API

1. Create a Go module and add the obx plugin helper.
2. Write a command that reads notes and changes one, and a reaction to an event.
3. Link the folder and run the command.

→ The plugin works without importing the obx core or handling messages itself. Its own settings and data are in a folder that obx gives it, outside the vault.

### J7. Bring over the logic of an Obsidian plugin

Surface: API

1. Add the plugin's source as a dependency and use the stand-in `obsidian` package in place of the real one.
2. Write an entry file that calls the plugin's non-UI code and offers it as a command or a reaction.
3. Link the folder and run it.

→ The plugin's own files are unedited and its logic gives results from the vault. If the code calls a member that needs Obsidian, the error names that member.

### J8. Keep plugins working after an Obsidian upgrade

Surface: CLI

1. Upgrade the `obsidian` version as the coverage PRD describes.
2. Regenerate. The stand-in package updates along with the Go contract.
3. Build a TypeScript plugin against the new stand-in.

→ If a member the plugin uses was removed or changed shape, the TypeScript build fails and names it.

## Delivery slices

1. **Run my own plugin.** Someone can write a Go plugin, link it and run its commands. This tests the message format against real use before anything else depends on it. Journeys: J1, J2, J5, J6
2. **React to changes.** Plugins run after obx's own changes, and failures are easy to trace. Journeys: J3, J4
3. **Bring over Obsidian plugins.** TypeScript plugins run on the stand-in package. Journeys: J7, J8

## Out of scope

- Running a published Obsidian plugin's `main.js` as it is. Published plugins expect Obsidian's window, and obx does not imitate it.
- Reacting to edits made in Obsidian or any other app. That needs a watch mode, which is planned for later. It will send plugins the same events, so plugins will not need to change.
- Installing or updating plugins from GitHub, and a plugin directory. Linking a folder is enough while there is one author.
- Blocking or changing an edit before it happens.
- Plugins that depend on or call other plugins.
- Sandboxing. A plugin is ordinary code that runs as the user, so only link plugins you trust.
- A public Go package for the core. Go plugins use the helper.

## Risks

- A plugin that mixes logic with UI needs editing before it runs on obx. How much work a port takes depends on the plugin.
- Loading the vault's metadata at the start costs time and memory on a large vault. Measure this in slice 3 with a large generated vault, never a real one.
- Once plugins exist, changing the message format can break them. Slice 1 has to prove the format with at least one plugin that does something useful.

## Where the design comes from

The manifest, separate programs and folder linking follow the plugin system in [herdr](https://github.com/herdrdev/herdr), the terminal app. obx differs in one way: herdr plugins call back through its CLI or socket, and obx plugins use one conversation. Each `obx` command scans the whole vault, so a plugin that made many CLI calls would repeat that scan every time.
