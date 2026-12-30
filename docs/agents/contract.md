# Obsidian contract

The scripts in `scripts/contract` read `obsidian.d.ts` and `canvas.d.ts` from the pinned `obsidian` package. Scripts are TypeScript, live under `scripts/`, and run with bun. Run `bun install` once.

| Command | What it does |
| --- | --- |
| `bun run gen` | Writes the three generated files below |
| `bun run test` | Checks that those files are current, that every exported type converts, and that upstream changes fail where they should |
| `bun run coverage` | Runs the Go tests and fails if any implemented method is never called |
| `bun run typecheck` | Type-checks the scripts |
| `bun run upgrade [version]` | Starts an upgrade to `version` (default latest): pins it, regenerates and writes the report to `scripts/contract/upgrade.json` |
| `bun run upgrade:status` | Lists the entries, undecided Members and generator conversion errors left, and fails if there are any. Once there are none it accepts the version and deletes `upgrade.json` |
| `bun run upgrade:check [version]` | Reports what changed from the accepted version to `version` (default latest). Downloads both packages outside the repo and writes nothing in it |

The report has three groups. `Breaks obx` is an implemented Member, or a type one uses, that was removed or changed (a new overload of it counts), with where it is implemented. `Update to match` is everything else that was added, removed, changed or deprecated. `Read this` is the changelog entries in between. It compares `obsidian.d.ts`, `canvas.d.ts` and `CHANGELOG.md`, not `publish.d.ts`. `bun run test` downloads 1.14.4 and 1.16.0, so it needs the network.

An upgrade is in progress while the `obsidian` version in `package.json` differs from the one in `status/version.json`, and `bun run test` fails until it is finished. Commit `upgrade.json` while you work through it and set an entry's `done` to `true` once it is dealt with. Never edit `status/version.json` by hand.

| Generated file | What it holds |
| --- | --- |
| `internal/obsidian/api_gen.go` | The strict contract that `internal/vault` must satisfy |
| `internal/obsidian/upstream/upstream_gen.go` | A snapshot of every type, function and value Obsidian exports, as Go |
| `docs/api-coverage.md` | Every Member with its status, and totals |

- Never edit a generated file. Raise the `obsidian` version with `bun run upgrade`, not by hand.
- `scripts/contract/status/*.json` gives every Member a status: `implemented`, `planned` or `needs-obsidian`. The types are in `status.ts`.
- `status/version.json` holds the accepted `obsidian` version. A class lives whole in one file; a name in two files is an error. Static members are keyed `static mkdir`.
- `needs-obsidian` needs a `reason`. A `planned` or `implemented` Member that uses a Window type needs a `windowTypeReason`.
- A Member with no status or a missing reason, or a status for a Member that is gone, does not stop the generator: it writes every file, then fails and lists them.
- Data types are never listed, except the interfaces in `canvas.d.ts`, whose fields are Members (`status/canvas.json`). The coverage page gives every other data type the strongest status of the Members that use it.
- A type with no Go mapping must stop the generator. Add a rule in `convert.ts`; never guess.
- In the snapshot only, a type Go cannot express becomes `any` or a wider type, with the original in a `// TypeScript:` comment. The contract never does this.
- To try another version, run `bun scripts/contract/gen.ts path/to/obsidian.d.ts output-folder`. Its `package.json` must sit beside it. A third argument replaces the `status` folder.
- Operations Obsidian has no public call for are methods on `vault.App`, never part of the contract.

## Rules

- Work only from Obsidian's public docs, the MIT-licensed type definitions and our own test files. Do not decompile the app, copy from `obsidian-headless`, or check results with the app or its CLI.
- Never test on a real vault. Use `internal/vault/testdata/vault` or a copy.
- Keep `internal/obsidian/OBSIDIAN-API-LICENSE.md` next to the generated code.
