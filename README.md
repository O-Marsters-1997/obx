# obx

Read, query and rename notes in an Obsidian vault folder from the terminal. It works on the files directly, so Obsidian can be closed and nothing runs in the background.

obx is a personal project and is not affiliated with Obsidian.

## Install

```sh
go install ./cmd/obx
export OBX_VAULT=~/path/to/vault
```

## Use

```sh
obx query "status = active" "priority >= 2" --tag work
obx tags
obx backlinks Alpha
obx broken
obx set-property Alpha status paused
obx rename Alpha archive/Omega --dry-run
```

Every command takes `--json`, and `--vault FOLDER` overrides `OBX_VAULT`. Name a note by its file name if that is unique, or by its path from the vault root. Notes with invalid frontmatter are reported on stderr and skipped by `query`.

`rename` rewrites every link that would stop leading to the right note. Run it with `--dry-run` first.

## Develop

[docs/architecture.md](docs/architecture.md) shows how the parts fit together and follows a command through the code.

`bun install && bun run gen` regenerates the Go types from Obsidian's type definitions. See [docs/agents/contract.md](docs/agents/contract.md) for how that works, and [docs/api-coverage.md](docs/api-coverage.md) for what obx implements.
