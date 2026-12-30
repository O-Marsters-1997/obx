@AGENTS.md

## Fleet

Run `bun install --frozen-lockfile --ignore-scripts` once in each new worktree.

These files are generated and committed. On a conflict, take either side, run `bun run gen` and
commit the result:

- `internal/obsidian/api_gen.go`
- `internal/obsidian/upstream/upstream_gen.go`
- `internal/contract/contract_gen.go`
- `docs/api-coverage.md`
