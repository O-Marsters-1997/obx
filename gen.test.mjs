import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

const here = import.meta.dirname
const upstream = join(here, 'node_modules/obsidian')
const dts = readFileSync(join(upstream, 'obsidian.d.ts'), 'utf8')
const tmp = mkdtempSync(join(tmpdir(), 'obx-gen-'))
after(() => rmSync(tmp, { recursive: true }))
cpSync(join(upstream, 'package.json'), join(tmp, 'package.json'))

function replaceOnce(text, from, to) {
  assert.equal(text.split(from).length, 2, `${from} should occur once`)
  return text.replace(from, () => to)
}

function generate(name, source) {
  const input = join(tmp, `${name}.d.ts`)
  const output = join(tmp, `${name}.go`)
  writeFileSync(input, source)
  const run = spawnSync('node', [join(here, 'gen.mjs'), input, output], { encoding: 'utf8' })
  return { ...run, output }
}

function buildWith(name, replaced, replacement) {
  const overlay = join(tmp, `${name}.json`)
  writeFileSync(overlay, JSON.stringify({ Replace: { [join(here, replaced)]: replacement } }))
  return spawnSync('go', ['build', '-overlay', overlay, './...'], { cwd: here, encoding: 'utf8' })
}

test('go build fails when our ProcessFrontMatter is gone', () => {
  const changed = join(tmp, 'rename.go')
  const ours = readFileSync(join(here, 'vault/rename.go'), 'utf8')
  writeFileSync(changed, replaceOnce(ours, ') ProcessFrontMatter(', ') processFrontMatter('))
  const build = buildWith('missing', 'vault/rename.go', changed)
  assert.notEqual(build.status, 0)
  assert.match(build.stderr, /missing method ProcessFrontMatter/)
})

test('go build fails when upstream renameFile gains a parameter', () => {
  const from = 'renameFile(file: TAbstractFile, newPath: string)'
  const gen = generate('param', replaceOnce(dts, from, 'renameFile(file: TAbstractFile, newPath: string, force: boolean)'))
  assert.equal(gen.status, 0, gen.stderr)
  const build = buildWith('param', 'api/api_gen.go', gen.output)
  assert.notEqual(build.status, 0)
  assert.match(build.stderr, /wrong type for method RenameFile/)
})

const generatorFailures = [
  ['new method', 'export class Vault extends Events {', 'export class Vault extends Events {\n    query(q: string): TFile[];', 'Vault.query: new upstream'],
  ['removed method', 'getFileCache(file: TFile): CachedMetadata | null;', '', 'MetadataCache.getFileCache: removed upstream'],
  ['type with no rule', 'getMarkdownFiles(): TFile[];', 'getMarkdownFiles(): Set<TFile>;', 'no Go mapping for'],
]
for (const [name, from, to, message] of generatorFailures) {
  test(`gen.mjs fails on a ${name}`, () => {
    const gen = generate(name.replaceAll(' ', '-'), replaceOnce(dts, from, to))
    assert.notEqual(gen.status, 0)
    assert.ok(gen.stderr.includes(message), gen.stderr)
  })
}
