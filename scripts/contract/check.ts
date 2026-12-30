import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { statusDir } from './contract'
import { loadContract } from './status'
import { compare, type Group, type Upgrade } from './upgrade'

const REGISTRY = 'https://registry.npmjs.org/obsidian'

const TITLES: Record<Group, string> = { breaks: 'Breaks obx', update: 'Update to match', read: 'Read this' }

async function get(url: string): Promise<Response> {
  const res = await fetch(url, { signal: AbortSignal.timeout(30_000) })
  if (!res.ok) throw new Error(`${url}: ${res.status}`)
  return res
}

/** Unpacks a published obsidian version into a directory without running package scripts. */
export async function download(version: string, into: string): Promise<string> {
  const { dist } = (await (await get(`${REGISTRY}/${encodeURIComponent(version)}`)).json()) as {
    dist: { tarball: string; integrity: string }
  }
  const tarball = Buffer.from(await (await get(dist.tarball)).arrayBuffer())
  if (`sha512-${createHash('sha512').update(tarball).digest('base64')}` !== dist.integrity) {
    throw new Error(`obsidian ${version}: the download does not match the registry's checksum`)
  }
  mkdirSync(into, { recursive: true })
  execFileSync('tar', ['-xzf', '-', '-C', into, '--strip-components=1'], { input: tarball })
  return into
}

export function format({ from, to, entries }: Upgrade): string {
  const indent = (label: string, text: string | undefined) =>
    text ? [`    ${label}: ${text.split('\n').join('\n      ')}`] : []
  const groups = (Object.keys(TITLES) as Group[]).flatMap((group) => {
    const found = entries.filter((e) => e.group === group)
    return [
      '', `${TITLES[group]} (${found.length})`,
      ...found.flatMap((e) => [
        `- ${e.change} ${e.subject}`,
        ...indent('before', e.before),
        ...indent('after', e.after),
        ...indent('note', e.note),
        ...indent('implemented at', e.implementedAt),
      ]),
    ]
  })
  return [`obsidian ${from} -> ${to}`, ...groups].join('\n')
}

if (import.meta.main) {
  const contract = loadContract(statusDir)
  const tmp = mkdtempSync(join(tmpdir(), 'obx-check-'))
  try {
    const [from, to] = await Promise.all([
      download(contract.obsidian, join(tmp, 'from')),
      download(process.argv[2] ?? 'latest', join(tmp, 'to')),
    ])
    console.log(format(compare(from, to, contract)))
  } finally {
    rmSync(tmp, { recursive: true })
  }
}
