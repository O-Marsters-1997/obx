import { existsSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import pkg from '../../package.json'
import { format } from './check'
import { contractGo, repo, statusDir, undecided } from './contract'
import { load } from './convert'
import { loadContract } from './status'
import type { Upgrade } from './upgrade'
import { upstreamGo } from './upstream'

export const upgradeFile = join(import.meta.dir, 'upgrade.json')

/** The Upgrade in progress, holding only the entries still to be done. */
export function remaining(): Upgrade | undefined {
  if (!existsSync(upgradeFile)) return
  const upgrade: Upgrade = JSON.parse(readFileSync(upgradeFile, 'utf8'))
  return { ...upgrade, entries: upgrade.entries.filter((e) => !e.done) }
}

function finish(): string {
  const pinned = pkg.devDependencies.obsidian
  const contract = loadContract(statusDir)
  const upgrade = remaining()
  if (!upgrade) {
    if (pinned === contract.obsidian) return `no upgrade in progress; obsidian ${pinned} is accepted`
    throw `package.json pins obsidian ${pinned} but ${contract.obsidian} is accepted; run \`bun run upgrade ${pinned}\``
  }
  if (upgrade.to !== pinned) {
    const restart = pinned === contract.obsidian ? '' : ` and run \`bun run upgrade ${pinned}\``
    throw `${upgradeFile} is for obsidian ${upgrade.to} but package.json pins ${pinned}; delete it${restart}`
  }

  const dir = join(repo, 'node_modules/obsidian')
  const installed: string = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')).version
  if (installed !== pinned) throw `obsidian ${installed} is installed but ${pinned} is pinned; run \`bun install\``

  const decls = load(join(dir, 'obsidian.d.ts'))
  const blockers = [
    ...new Set([...contractGo(decls, contract).errors, ...upstreamGo(decls).errors]),
    ...undecided(decls, contract).map((m) => `${m.member}: ${m.problem}`),
  ]
  if (upgrade.entries.length || blockers.length) {
    throw [
      format(upgrade),
      ...blockers,
      `\nmark each entry "done" in ${upgradeFile} once it is dealt with`,
    ].join('\n')
  }
  writeFileSync(join(statusDir, 'version.json'), `${JSON.stringify({ obsidian: pinned }, null, 2)}\n`)
  rmSync(upgradeFile)
  return `obsidian ${pinned} is accepted`
}

if (import.meta.main) {
  try {
    console.log(finish())
  } catch (problem) {
    console.error(String(problem))
    process.exit(1)
  }
}
