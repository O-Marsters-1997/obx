# Obsidian contract

`gen.mjs` turns `obsidian.d.ts` into the interfaces in `api/api_gen.go`. Needs Node 22 or later.

- Never edit `api/api_gen.go`. Run `npm ci` once, then `npm run gen`.
- `contract.json` lists every member of `Vault`, `MetadataCache` and `FileManager` under `implement` or `skip`, with a reason for each skip.
- A type with no Go mapping must stop the generator. Add a rule or skip the method; never guess.
- `npm test` checks that each kind of upstream change fails where it should.
- Operations Obsidian has no public call for go in `api/knowledge.go`.

## Rules

- Work only from Obsidian's public docs, the MIT-licensed type definitions and our own test files. Do not decompile the app, copy from `obsidian-headless`, or check results with the app or its CLI.
- Never test on a real vault. Use `testdata/vault` or a copy.
- Keep `api/OBSIDIAN-API-LICENSE.md` next to the generated code.
