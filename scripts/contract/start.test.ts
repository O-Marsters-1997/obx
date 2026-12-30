import { afterAll, beforeAll, describe, expect, test } from 'bun:test'
import { spawnSync } from 'node:child_process'
import { cpSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'
import pkg from '../../package.json'
import { repo } from './contract'
import type { Upgrade } from './upgrade'

const FROM = '1.14.4'
const TO = pkg.devDependencies.obsidian

const copy = mkdtempSync(join(tmpdir(), 'obx-start-'))
afterAll(() => rmSync(copy, { recursive: true }))

const read = (file: string) => readFileSync(join(copy, file), 'utf8')
const json = (file: string) => JSON.parse(read(file))
const write = (file: string, value: unknown) => writeFileSync(join(copy, file), JSON.stringify(value, null, 2))
const bun = (...args: string[]) => spawnSync(process.execPath, args, { cwd: copy, encoding: 'utf8' })

const upgradeFile = 'scripts/contract/upgrade.json'
const versionFile = 'scripts/contract/status/version.json'
const vaultFile = 'scripts/contract/status/vault.json'
const pinned = (): string => json('package.json').devDependencies.obsidian
const versionTest = () => bun('test', 'scripts/contract/contract.test.ts', '-t', 'has been accepted')
const pin = (version: string) =>
  write('package.json', { ...json('package.json'), devDependencies: { ...pkg.devDependencies, obsidian: version } })

describe(`an upgrade from ${FROM}`, () => {
  let vault: string

  beforeAll(() => {
    cpSync(repo, copy, { recursive: true, verbatimSymlinks: true, filter: (src) => basename(src) !== '.git' })
    rmSync(join(copy, upgradeFile), { force: true })
    rmSync(join(copy, 'docs/api-coverage.md'))
    write(versionFile, { obsidian: FROM })
    pin(FROM)
    vault = read(vaultFile)
  })

  test('a version bumped by hand fails the status check and the tests', () => {
    pin(TO)
    const status = bun('run', 'upgrade:status')
    expect(status.status).not.toBe(0)
    expect(status.stderr).toContain(`bun run upgrade ${TO}`)
    expect(versionTest().status).not.toBe(0)
    pin(FROM)
  })

  test('starting pins, regenerates and writes every entry while a member has no status', () => {
    const statuses = JSON.parse(vault)
    delete statuses.classes.Vault.members.getName
    write(vaultFile, statuses)

    const start = bun('run', 'upgrade', TO)

    expect(start.status).not.toBe(0)
    expect(start.stderr).toContain('Vault.getName: no-status')
    expect(pinned()).toBe(TO)
    expect(read('docs/api-coverage.md')).toContain(`from obsidian ${TO}`)
    const upgrade: Upgrade = json(upgradeFile)
    expect([upgrade.from, upgrade.to]).toEqual([FROM, TO])
    expect(upgrade.entries.map((e) => e.subject)).toContain('FileManager.trashFile')
  }, 60_000)

  test('starting again keeps the marks already made', () => {
    const before = read(upgradeFile)
    expect(bun('run', 'upgrade', TO).status).not.toBe(0)
    expect(read(upgradeFile)).toBe(before)
  })

  test('the status check and the tests name each entry left', () => {
    for (const run of [bun('run', 'upgrade:status'), versionTest()]) {
      expect(run.status).not.toBe(0)
      expect(run.stdout + run.stderr).toContain('changed FileManager.trashFile')
    }
    expect(json(versionFile).obsidian).toBe(FROM)
  }, 60_000)

  test('a member with no status stops the upgrade finishing', () => {
    const upgrade: Upgrade = json(upgradeFile)
    write(upgradeFile, { ...upgrade, entries: upgrade.entries.map((e) => ({ ...e, done: true })) })

    const status = bun('run', 'upgrade:status')

    expect(status.status).not.toBe(0)
    expect(status.stderr).toContain('Vault.getName: no-status')
    expect(existsSync(join(copy, upgradeFile))).toBe(true)
  })

  test('a member the generator cannot convert stops the upgrade finishing', () => {
    const statuses = JSON.parse(vault)
    statuses.classes.Vault.members['static recurseChildren'] = { status: 'implemented' }
    write(vaultFile, statuses)

    const status = bun('run', 'upgrade:status')

    expect(status.status).not.toBe(0)
    expect(status.stderr).toContain('Vault.static recurseChildren: static; give it a mapping')
    expect(json(versionFile).obsidian).toBe(FROM)
  })

  test('once everything is done the version is accepted', () => {
    writeFileSync(join(copy, vaultFile), vault)

    const status = bun('run', 'upgrade:status')

    expect(status.stderr).not.toContain('error')
    expect(status.status).toBe(0)
    expect(json(versionFile)).toEqual({ obsidian: TO })
    expect(existsSync(join(copy, upgradeFile))).toBe(false)
    expect(versionTest().status).toBe(0)
  }, 60_000)
})
