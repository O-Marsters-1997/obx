import { afterAll, describe, expect, test } from 'bun:test'
import { spawnSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import ts from 'typescript'
import pkg from '../../package.json'
import { format } from './check'
import { calls, repo, statusDir as contractStatusDir } from './contract'
import { contractCalls, parseCoverage, untested } from './coverage'
import { remaining } from './finish'
import { loadContract, type Mapping } from './status'

const upstream = join(repo, 'node_modules/obsidian')
const dts = readFileSync(join(upstream, 'obsidian.d.ts'), 'utf8')
const tmp = mkdtempSync(join(tmpdir(), 'obx-gen-'))
afterAll(() => rmSync(tmp, { recursive: true }))

function replaceOnce(text: string, from: string, to: string): string {
  expect(text.split(from)).toHaveLength(2)
  return text.replace(from, () => to)
}

type Files = Record<string, any>

function statusDir(name: string, edit: (files: Files) => void): string {
  const dir = join(tmp, `${name}-status`)
  mkdirSync(dir)
  const from = join(import.meta.dir, 'status')
  const files: Files = Object.fromEntries(readdirSync(from).map((f) => [f, JSON.parse(readFileSync(join(from, f), 'utf8'))]))
  edit(files)
  for (const [file, content] of Object.entries(files)) writeFileSync(join(dir, file), JSON.stringify(content))
  return dir
}

function generate(name: string, source: string, statuses?: string) {
  const dir = join(tmp, name)
  mkdirSync(dir)
  for (const file of ['package.json', 'canvas.d.ts']) cpSync(join(upstream, file), join(dir, file))
  writeFileSync(join(dir, 'obsidian.d.ts'), source)
  const { status, stderr } = spawnSync(
    process.execPath,
    [join(import.meta.dir, 'gen.ts'), join(dir, 'obsidian.d.ts'), dir, ...(statuses ? [statuses] : [])],
    { encoding: 'utf8' },
  )
  return { status, stderr, dir }
}

function buildWith(name: string, replaced: string, replacement: string) {
  const overlay = join(tmp, `${name}.json`)
  writeFileSync(overlay, JSON.stringify({ Replace: { [join(repo, replaced)]: replacement } }))
  return spawnSync('go', ['build', '-overlay', overlay, './...'], { cwd: repo, encoding: 'utf8' })
}

test('the pinned obsidian version has been accepted', () => {
  const upgrade = remaining()
  const left = upgrade ? `\n${format(upgrade)}` : ''
  expect(pkg.devDependencies.obsidian, `finish the upgrade with \`bun run upgrade:status\`${left}`)
    .toBe(loadContract(contractStatusDir).obsidian)
})

describe('snapshot of the pinned obsidian package', () => {
  const { status, stderr, dir } = generate('pinned', dts)

  test('every type converts', () => {
    expect(stderr).toBe('')
    expect(status).toBe(0)
  })

  for (const file of ['internal/obsidian/api_gen.go', 'internal/contract/contract_gen.go', 'internal/obsidian/upstream/upstream_gen.go', 'docs/api-coverage.md']) {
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
    expect(changed.stderr).toContain('Added.hello: no-status')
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

  test.each([
    ['declared on a canvas node', 'Subpath', '\tFile, Subpath       *string', '\tFile                *string'],
    ['for unknown canvas keys', 'Extra', '\tColor, Label     *string\n\tExtra ', '\tColor, Label     *string\n\tOther '],
  ])('a field %s is gone', (_, missing, from, to) => {
    const changed = join(tmp, `canvas-${missing}.go`)
    const ours = readFileSync(join(repo, 'internal/canvas/canvas.go'), 'utf8')
    writeFileSync(changed, replaceOnce(ours, from, to))
    const build = buildWith(`canvas-${missing}`, 'internal/canvas/canvas.go', changed)
    expect(build.status).not.toBe(0)
    expect(build.stderr).toContain(missing)
  })

  test('upstream renameFile gains a parameter', () => {
    const from = 'renameFile(file: TAbstractFile, newPath: string)'
    const gen = generate('param', replaceOnce(dts, from, 'renameFile(file: TAbstractFile, newPath: string, force: boolean)'))
    expect(gen.stderr).toBe('')
    const build = buildWith('param', 'internal/obsidian/api_gen.go', join(gen.dir, 'internal/obsidian/api_gen.go'))
    expect(build.status).not.toBe(0)
    expect(build.stderr).toContain('wrong type for method RenameFile')
  })

  test.each([
    ['upstream getLinkpath gains a parameter', 'export function getLinkpath(linktext: string): string;', 'export function getLinkpath(linktext: string, strict: boolean): string;'],
    ['an implemented field changes type', '\n    basename: string;', '\n    basename: number;'],
  ])('%s', (name, from, to) => {
    const slug = name.replaceAll(' ', '-')
    const gen = generate(slug, replaceOnce(dts, from, to))
    expect(gen.stderr).toBe('')
    const build = buildWith(slug, 'internal/contract/contract_gen.go', join(gen.dir, 'internal/contract/contract_gen.go'))
    expect(build.status).not.toBe(0)
    expect(build.stderr).toContain('contract_gen.go')
  })
})

describe('a Mapping', () => {
  const vault = (f: Files) => f['vault.json'].classes.Vault.members
  const mapped = (upstreamTs: string, go: string, symbol?: string) =>
    ({ status: 'implemented', mapping: { ts: upstreamTs, go, symbol } })

  test('replaces the converted method with its own check', () => {
    const statuses = statusDir('mapped', (f) => {
      vault(f).getName = mapped('getName(): string;', 'func(*vault.Vault) string')
      vault(f)['static recurseChildren'] = mapped('static recurseChildren(root: TFolder, cb: (file: TAbstractFile) => any): void;', 'func()')
    })
    const gen = generate('mapped', dts, statuses)
    expect(gen.stderr).toBe('')
    const checks = readFileSync(join(gen.dir, 'internal/contract/contract_gen.go'), 'utf8')
    expect(checks).toContain('var _ func(*vault.Vault) string = (*vault.Vault).GetName\n')
    expect(checks).toContain('var _ func() = vault.RecurseChildren\n')
    expect(readFileSync(join(gen.dir, 'internal/obsidian/api_gen.go'), 'utf8'))
      .not.toMatch(/type Vault interface \{[^}]*GetName\(\)/)
  })

  test('goes stale when the upstream TypeScript changes', () => {
    const statuses = statusDir('stale', (f) => (vault(f).getName = mapped('getName(): number;', 'func(*vault.Vault) string')))
    const gen = generate('stale', dts, statuses)
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain('Vault.getName: stale-mapping')
  })

  test('is required for a static', () => {
    const statuses = statusDir('static', (f) => (vault(f)['static recurseChildren'] = { status: 'implemented' }))
    const gen = generate('static', dts, statuses)
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain('Vault.static recurseChildren: static; give it a mapping')
  })
})

describe('the generator fails on', () => {
  test.each([
    ['a contract type with no rule', 'getMarkdownFiles(): TFile[];', 'getMarkdownFiles(): Set<TFile>;', 'Vault.getMarkdownFiles: no Go mapping for'],
    ['an out-of-scope type with no rule', 'export function getLanguage(): string;', 'export function getLanguage(): Set<string>;', 'getLanguage: no Go mapping for'],
  ])('%s, writing nothing', (name, from, to, message) => {
    const gen = generate(name.replaceAll(' ', '-'), replaceOnce(dts, from, to))
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain(message)
    expect(existsSync(join(gen.dir, 'internal'))).toBe(false)
  })

  const written = (dir: string) => ['internal/obsidian/api_gen.go', 'internal/contract/contract_gen.go', 'internal/obsidian/upstream/upstream_gen.go', 'docs/api-coverage.md']
    .every((file) => existsSync(join(dir, file)))

  test.each([
    ['a new method', 'export class Vault extends Events {', 'export class Vault extends Events {\n    query(q: string): TFile[];', 'Vault.query: no-status'],
    ['a removed method', 'getFileCache(file: TFile): CachedMetadata | null;', '', 'MetadataCache.getFileCache: removed-upstream'],
    ['a new function', 'export function getLanguage(): string;', 'export function getLanguage(): string;\nexport function added(): string;', 'added: no-status'],
  ])('%s, after writing its files', (name, from, to, message) => {
    const gen = generate(name.replaceAll(' ', '-'), replaceOnce(dts, from, to))
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain(message)
    expect(written(gen.dir)).toBe(true)
  })

  test.each<[string, (files: Files) => void, string]>([
    ['a member with its status removed', (f) => delete f['vault.json'].classes.Vault.members.getName, 'Vault.getName: no-status'],
    ['a member named like an object property with its status removed', (f) => delete f['bases.json'].classes.Value.members.toString, 'Value.toString: no-status'],
    ['a member that needs Obsidian without a reason', (f) => delete f['needs-obsidian.json'].classes.Modal.reason, 'Modal.open: no-reason'],
    ['a planned member using a window type without a reason', (f) => delete f['search.json'].functions.htmlToMarkdown.windowTypeReason, 'htmlToMarkdown: window-type'],
  ])('%s, after writing its files', (name, edit, message) => {
    const gen = generate(name.replaceAll(' ', '-'), dts, statusDir(name.replaceAll(' ', '-'), edit))
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain(message)
    expect(written(gen.dir)).toBe(true)
  })

  test.each<[string, (files: Files) => void, string]>([
    ['a name in two status files', (f) => (f['links.json'].classes = { Vault: { status: 'planned' } }), 'Vault: in two status files'],
    ['a class with both status and members', (f) => (f['vault.json'].classes.Vault.status = 'planned'), 'Vault: has both status and members'],
    ['an implemented class with no goType', (f) => delete f['vault.json'].classes.Vault.goType, 'Vault: implemented without goType'],
  ])('%s', (name, edit, message) => {
    const gen = generate(name.replaceAll(' ', '-'), dts, statusDir(name.replaceAll(' ', '-'), edit))
    expect(gen.status).not.toBe(0)
    expect(gen.stderr).toContain(message)
  })
})

describe('the coverage page', () => {
  const page = readFileSync(join(repo, 'docs/api-coverage.md'), 'utf8')

  test.each([
    ['a method', '| `read` | implemented |'],
    ['a static method', '| `static mkdir` | implemented |'],
    ['a function', '| `getLinkpath` | implemented |'],
    ['a data type used by an implemented member', '| `CachedMetadata` | implemented |'],
    ['a canvas interface', '## CanvasFileData'],
    ['a canvas type alias', '| `BackgroundStyle` | implemented |'],
    ['a data type used only by members that need Obsidian', '| `EditorPosition` | needs-obsidian |'],
  ])('lists %s with its status', (_, row) => {
    expect(page).toContain(row)
  })
})

describe('coverage', () => {
  test('names methods by package and receiver, and functions by package', () => {
    const funcs = 'example.com/m/vault/files.go:3:\tRead\t\t80.0%\nexample.com/m/module/links.go:9:\tGetLinkpath\t\t100.0%\ntotal:\t(statements)\t90.0%\n'
    const source: Record<number, string> = { 3: 'func (v *Vault) Read(file *obsidian.TFile) (string, error) {', 9: 'func GetLinkpath() {}' }
    expect(parseCoverage(funcs, (_, line) => source[line]!))
      .toEqual(new Map([['vault.Vault.Read', 80], ['module.GetLinkpath', 100]]))
  })

  test('reads a generic receiver', () => {
    const funcs = 'example.com/m/module/debounce.go:3:\tRun\t\t50.0%\n'
    expect(parseCoverage(funcs, () => 'func (d *Debouncer[T]) Run() {')).toEqual(new Map([['module.Debouncer.Run', 50]]))
  })

  test('reports methods and functions no test runs', () => {
    const all = new Map(contractCalls.map((c) => [c, 100]))
    expect(untested(all)).toEqual([])
    all.set('vault.Vault.Read', 0)
    all.delete('module.GetLinkpath')
    expect(untested(all)).toEqual(['module.GetLinkpath', 'vault.Vault.Read'])
  })

  test('leaves out plain fields', () => {
    expect(contractCalls.filter((c) => /TFile|TFolder|TAbstractFile/.test(c))).toEqual(['obsidian.TFolder.IsRoot'])
  })

  test.each<[string, string, Mapping, string[]]>([
    ['a static', 'static recurseChildren', { ts: '', go: 'func()' }, ['vault.RecurseChildren']],
    ['a generic', 'read', { ts: '', go: 'func()', symbol: 'module.Debounce[string]' }, ['module.Debounce']],
    ['a generic interface method', 'read', { ts: '', go: 'func()', symbol: 'module.Debouncer[int].Call' }, ['module.debouncer.Call']],
    ['overloads', 'on', { ts: '', go: 'interface {\n\tOnCreate(func(any))\n\tOnDelete(func(any))\n}', symbol: '(*vault.Vault)(nil)' }, ['vault.Vault.OnCreate', 'vault.Vault.OnDelete']],
  ])('finds what to call for %s Mapping', (_, key, mapping, want) => {
    const contract = loadContract(contractStatusDir)
    expect(calls({ owner: 'Vault', key, nodes: [ts.factory.createToken(ts.SyntaxKind.Unknown)], mapping }, contract)).toEqual(want)
  })
})
