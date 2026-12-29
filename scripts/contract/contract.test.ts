import { afterAll, describe, expect, test } from 'bun:test'
import { spawnSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { repo } from './contract'
import { contractMethods, parseCoverage, untested } from './coverage'

const upstream = join(repo, 'node_modules/obsidian')
const dts = readFileSync(join(upstream, 'obsidian.d.ts'), 'utf8')
const tmp = mkdtempSync(join(tmpdir(), 'obx-gen-'))
afterAll(() => rmSync(tmp, { recursive: true }))

function replaceOnce(text: string, from: string, to: string): string {
  expect(text.split(from)).toHaveLength(2)
  return text.replace(from, () => to)
}

function generate(name: string, source: string) {
  const dir = join(tmp, name)
  mkdirSync(dir)
  cpSync(join(upstream, 'package.json'), join(dir, 'package.json'))
  writeFileSync(join(dir, 'obsidian.d.ts'), source)
  const { status, stderr } = spawnSync(
    process.execPath,
    [join(import.meta.dir, 'gen.ts'), join(dir, 'obsidian.d.ts'), dir],
    { encoding: 'utf8' },
  )
  return { status, stderr, dir }
}

function buildWith(name: string, replaced: string, replacement: string) {
  const overlay = join(tmp, `${name}.json`)
  writeFileSync(overlay, JSON.stringify({ Replace: { [join(repo, replaced)]: replacement } }))
  return spawnSync('go', ['build', '-overlay', overlay, './...'], { cwd: repo, encoding: 'utf8' })
}

describe('snapshot of the pinned obsidian package', () => {
  const { status, stderr, dir } = generate('pinned', dts)

  test('every type converts', () => {
    expect(stderr).toBe('')
    expect(status).toBe(0)
  })

  for (const file of ['internal/obsidian/api_gen.go', 'internal/obsidian/upstream/upstream_gen.go', 'docs/api-coverage.md']) {
    test(`${file} is up to date`, () => {
      expect(readFileSync(join(repo, file), 'utf8') === readFileSync(join(dir, file), 'utf8')).toBe(true)
    })
  }

  test('every exported name is in the generated Go', () => {
    const go = readFileSync(join(dir, 'internal/obsidian/upstream/upstream_gen.go'), 'utf8')
    const declared = new Set([...go.matchAll(/^type (\w+) /gm)].map((m) => m[1]!))
    const module = /^type Module interface \{\n([\s\S]*?)^\}/m.exec(go)![1]!
    const members = new Set([...module.matchAll(/^\t(\w+)\(/gm)].map((m) => m[1]!))
    const names = [...dts.matchAll(/^export (?:declare )?(?:abstract )?(class|interface|type|enum|function|const|let|var) (\w+)/gm)]
    expect(names.length).toBeGreaterThan(300)
    const missing = names.filter(([, kind, name]) =>
      ['function', 'const', 'let', 'var'].includes(kind!)
        ? !members.has(name![0]!.toUpperCase() + name!.slice(1))
        : !declared.has(name!))
    expect(missing.map(([, , name]) => name)).toEqual([])
  })

  test('a new upstream class changes the snapshot', () => {
    const changed = generate('class', `${dts}\nexport class Added {\n    hello(): string;\n}\n`)
    expect(changed.stderr).toBe('')
    expect(readFileSync(join(changed.dir, 'internal/obsidian/upstream/upstream_gen.go'), 'utf8')).toContain('type Added interface {\n\tHello() string\n}')
  })
})

describe('go build fails when', () => {
  test('our ProcessFrontMatter is gone', () => {
    const changed = join(tmp, 'rename.go')
    const ours = readFileSync(join(repo, 'internal/vault/rename.go'), 'utf8')
    writeFileSync(changed, replaceOnce(ours, ') ProcessFrontMatter(', ') processFrontMatter('))
    const build = buildWith('missing', 'internal/vault/rename.go', changed)
    expect(build.status).not.toBe(0)
    expect(build.stderr).toContain('missing method ProcessFrontMatter')
  })

  test('upstream renameFile gains a parameter', () => {
    const from = 'renameFile(file: TAbstractFile, newPath: string)'
    const gen = generate('param', replaceOnce(dts, from, 'renameFile(file: TAbstractFile, newPath: string, force: boolean)'))
    expect(gen.stderr).toBe('')
    const build = buildWith('param', 'internal/obsidian/api_gen.go', join(gen.dir, 'internal/obsidian/api_gen.go'))
    expect(build.status).not.toBe(0)
    expect(build.stderr).toContain('wrong type for method RenameFile')
  })
})

describe('the generator fails on', () => {
  test.each([
    ['a new method', 'export class Vault extends Events {', 'export class Vault extends Events {\n    query(q: string): TFile[];', 'Vault.query: new upstream'],
    ['a removed method', 'getFileCache(file: TFile): CachedMetadata | null;', '', 'MetadataCache.getFileCache: removed upstream'],
    ['a contract type with no rule', 'getMarkdownFiles(): TFile[];', 'getMarkdownFiles(): Set<TFile>;', 'Vault.getMarkdownFiles: no Go mapping for'],
    ['an out-of-scope type with no rule', 'export function getLanguage(): string;', 'export function getLanguage(): Set<string>;', 'getLanguage: no Go mapping for'],
  ])('%s', (name, from, to, message) => {
    const gen = generate(name.replaceAll(' ', '-'), replaceOnce(dts, from, to))
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain(message)
    expect(existsSync(join(gen.dir, 'internal'))).toBe(false)
  })
})

describe('coverage', () => {
  test('reads the receiver from the source line', () => {
    const funcs = 'example.com/m/vault/files.go:3:\tRead\t\t80.0%\nexample.com/m/vault/files.go:9:\thelper\t\t100.0%\ntotal:\t(statements)\t90.0%\n'
    const source: Record<number, string> = { 3: 'func (v *Vault) Read(file *obsidian.TFile) (string, error) {', 9: 'func helper() {}' }
    expect(parseCoverage(funcs, (_, line) => source[line]!)).toEqual(new Map([['Vault.Read', 80]]))
  })

  test('reports methods no test runs', () => {
    const all = new Map(contractMethods.map((m) => [m, 100]))
    expect(untested(all)).toEqual([])
    all.set('Vault.Read', 0)
    all.delete('FileManager.RenameFile')
    expect(untested(all)).toEqual(['Vault.Read', 'FileManager.RenameFile'])
  })
})
