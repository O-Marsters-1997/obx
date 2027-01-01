# obx context

## Purpose

Read, query and rename notes in an Obsidian vault folder from the terminal, with Obsidian closed and nothing running

Glossary of the terms this project uses. Add an entry when a word acquires a specific meaning here.

| Term | Meaning |
| ---- | ------- |
| Vault | A folder of Markdown notes. Hidden files and folders are not part of it |
| Broken link | A link that leads to no file (`missing`) or to more than one (`ambiguous`) |
| Backlink | A note that links to the given file. A note's links to itself do not count |
| Member | A method, field, event, function or value that Obsidian exports |
| Status | `implemented`, `planned` or `needs-obsidian`. Every Member has one |
| Contract | Every Member and its Status, held in `scripts/contract/status/` |
| Mapping | A hand-chosen Go type for TypeScript the converter refuses, such as an overload or a union. It records the TypeScript it was chosen for, and goes stale if that changes |
| Window type | A browser type, or a class whose Status is `needs-obsidian` |
| Upgrade | A move from the accepted version to another one. In progress while the `obsidian` version in `package.json` differs from the one in `status/version.json` |
| Entry | One difference to resolve in an Upgrade, in the group `breaks`, `update` or `read` |
| Adapter | Reads and writes by path. Unlike the Vault, it can reach hidden files and folders |
| System trash | The operating system's trash |
| Local trash | The vault's `.trash` folder |
| Module function | One of Obsidian's standalone functions. It works on its arguments alone |
| Subpath | The part of a link after `#`, which leads to a heading, a block or a footnote |
| Vault change | One attempt to change files or folders. Whether it works or fails, obx then refreshes what it holds in memory and announces Events |
| Event | A change made through obx, announced to subscribers after the vault is up to date |
| Component | Owns subscriptions and child Components, and releases them all when unloaded |
| Settings | The choices in the vault's `app.json` that decide where new files go and how links are written |
| Canvas | A `.canvas` file of Nodes joined by Edges |
| Bases value | A typed value, such as a date or a list, that Bases compares and prints |
