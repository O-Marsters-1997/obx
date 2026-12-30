import { afterAll, beforeAll, describe, expect, test } from 'bun:test'
import { execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { download } from './check'
import { repo, statusDir } from './contract'
import { loadContract, type Contract } from './status'
import { compare, type Upgrade } from './upgrade'

const tmp = mkdtempSync(join(tmpdir(), 'obx-upgrade-'))
afterAll(() => rmSync(tmp, { recursive: true }))

function write(dir: string, files: Record<string, string>): string {
  for (const [name, content] of Object.entries(files)) {
    mkdirSync(join(dir, name, '..'), { recursive: true })
    writeFileSync(join(dir, name), content)
  }
  return dir
}

const pkg = (version: string, dts: string, changelog = '') =>
  write(mkdtempSync(join(tmp, 'pkg-')), {
    'package.json': JSON.stringify({ version }), 'obsidian.d.ts': dts, 'CHANGELOG.md': changelog,
  })

const contract: Contract = {
  obsidian: '1.0.0',
  classes: {
    Vault: { goType: 'vault.Vault', kind: 'service', members: { read: { status: 'implemented' }, trash: { status: 'planned' } } },
  },
  functions: {},
  values: {},
}

const root = write(join(tmp, 'repo'), {
  'internal/vault/files.go': 'package vault\n\nfunc (v *Vault) Read(file *TFile) (string, error) {\n}\n',
})

const before = `
export class Vault {
  read(file: TFile): Promise<string>;
  trash(file: TFile): Promise<void>;
  on(name: 'create'): void;
}
export class TFile { path: string; }
export interface Options { a?: string; }
declare global {
  interface Array<T> {
    contains(target: T): boolean;
  }
}
`
const after = `
export class Vault {
  read(file: TFile): Promise<ArrayBuffer>;
  trash(file: TFile): Promise<boolean>;
  on(name: 'create'): void;
  on(name: 'rename'): void;
}
export class TFile { path: string | null; }
export interface Options { a?: string; }
export interface NewOptions { b?: string; }
export function loadThing(): void;
declare global {
  interface Array<T> {
    /** @deprecated Use includes. */
    contains(target: T): boolean;
  }
}
`
const changelog = `# Changelog

## [v1.2.0](https://example.com)

- Too new.

## [v1.1.0](https://example.com)

- Search ignores accents.

## [v1.0.0](https://example.com)

- Too old.
`

describe('compare', () => {
  let upgrade: Upgrade
  const entry = (subject: string) => upgrade.entries.filter((e) => e.subject === subject)
  beforeAll(() => {
    upgrade = compare(pkg('1.0.0', before), pkg('1.1.0', after, changelog), contract, root)
  })

  test('names both versions', () => {
    expect([upgrade.from, upgrade.to]).toEqual(['1.0.0', '1.1.0'])
  })

  test('a changed implemented member breaks, and says where it is implemented', () => {
    expect(entry('Vault.read')).toEqual([{
      group: 'breaks', change: 'changed', subject: 'Vault.read', done: false,
      before: 'read(file: TFile): Promise<string>;', after: 'read(file: TFile): Promise<ArrayBuffer>;',
      implementedAt: 'internal/vault/files.go:Vault.Read',
    }])
  })

  test('a changed type that an implemented member uses breaks', () => {
    expect(entry('TFile.path')[0]).toMatchObject({ group: 'breaks', implementedAt: 'internal/vault/files.go:Vault.Read' })
  })

  test('other changes and additions are updates', () => {
    expect(entry('Vault.trash')[0]).toMatchObject({ group: 'update', change: 'changed' })
    expect(entry('Vault.on')[0]).toMatchObject({ group: 'update', change: 'added', after: "on(name: 'rename'): void;" })
    expect(entry('NewOptions')[0]).toMatchObject({ group: 'update', change: 'added' })
    expect(entry('loadThing')[0]).toMatchObject({ group: 'update', change: 'added' })
    expect(entry('Options')).toEqual([])
  })

  test('a new deprecation of a browser global carries its note', () => {
    expect(entry('Array.contains')).toEqual([{
      group: 'update', change: 'deprecated', subject: 'Array.contains', note: 'Use includes.', done: false,
      before: 'contains(target: T): boolean;', after: 'contains(target: T): boolean;',
    }])
  })

  test('changelog entries after the old version, up to the new one, are to be read', () => {
    expect(upgrade.entries.filter((e) => e.group === 'read')).toEqual([
      { group: 'read', change: 'changelog', subject: '1.1.0', note: '- Search ignores accents.', done: false },
    ])
  })

  test('a removed implemented member breaks', () => {
    const gone = compare(pkg('1.0.0', before), pkg('1.1.0', before.replace('read(file: TFile): Promise<string>;', '')), contract, root)
    expect(gone.entries).toMatchObject([{ group: 'breaks', change: 'removed', subject: 'Vault.read' }])
  })
})

describe('obsidian 1.14.4 to 1.16.0', () => {
  let upgrade: Upgrade
  const status = () => execFileSync('git', ['status', '--porcelain'], { cwd: repo, encoding: 'utf8' })
  let clean: string
  beforeAll(async () => {
    clean = status()
    const [from, to] = await Promise.all([download('1.14.4', join(tmp, 'from')), download('1.16.0', join(tmp, 'to'))])
    upgrade = compare(from, to, loadContract(statusDir))
  }, 60_000)

  const entry = (subject: string) => upgrade.entries.find((e) => e.subject === subject)

  test.each([
    ['FileManager.createNewNote', 'added'],
    ['FileManager.trashFile', 'changed'],
    ['loadPixi', 'added'],
    ['Plugin.registerPropertyType', 'added'],
    ['NewNoteOptions', 'added'],
  ] as const)('reports %s as %s', (subject, change) => {
    expect(entry(subject)).toMatchObject({ change, group: 'update' })
  })

  test('reports the property-menu event', () => {
    expect(entry('Workspace.on')?.after).toContain("'property-menu'")
  })

  test('reports the new return type of trashFile', () => {
    expect(entry('FileManager.trashFile')).toMatchObject({
      before: 'trashFile(file: TAbstractFile): Promise<void>;', after: 'trashFile(file: TAbstractFile): Promise<boolean>;',
    })
  })

  test('reports the four deprecations', () => {
    expect(upgrade.entries.filter((e) => e.change === 'deprecated').map((e) => e.subject).sort())
      .toEqual(['Array.contains', 'Node.instanceOf', 'String.contains', 'UIEvent.instanceOf'])
  })

  test('reports the 1.15.0 change to search accents', () => {
    expect(entry('1.15.0')?.note).toContain('ignore accents')
  })

  test('changes no files in the repo', () => {
    expect(status()).toBe(clean)
  })
})
