import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { implementedMethods, repo, statusDir } from './contract'
import { exported, load } from './convert'
import { loadContract } from './status'

const decls = load(join(repo, 'node_modules/obsidian/obsidian.d.ts'))

export const contractMethods = implementedMethods(decls, loadContract(statusDir))
  .map(([name, method]) => `${name}.${exported(method)}`)

export function untested(coverage: Map<string, number>): string[] {
  return contractMethods.filter((method) => !coverage.get(method))
}

export function parseCoverage(funcs: string, sourceLine: (file: string, line: number) => string): Map<string, number> {
  const out = new Map<string, number>()
  for (const [, file, line, name, percent] of funcs.matchAll(/^(\S+\.go):(\d+):\s+(\S+)\s+([\d.]+)%$/gm)) {
    const receiver = /^func \(\w* ?\*?(\w+)\)/.exec(sourceLine(file!, Number(line)))?.[1]
    if (receiver) out.set(`${receiver}.${name}`, Number(percent))
  }
  return out
}

function measure(): Map<string, number> {
  const go = (...args: string[]) => execFileSync('go', args, { cwd: repo, encoding: 'utf8' })
  const module = go('list', '-m').trim()
  const tmp = mkdtempSync(join(tmpdir(), 'obx-coverage-'))
  try {
    const profile = join(tmp, 'cover.out')
    go('test', `-coverprofile=${profile}`, './internal/vault')
    return parseCoverage(go('tool', 'cover', `-func=${profile}`), (file, line) =>
      readFileSync(join(repo, file.slice(module.length + 1)), 'utf8').split('\n')[line - 1] ?? '')
  } finally {
    rmSync(tmp, { recursive: true })
  }
}

if (import.meta.main) {
  const coverage = measure()
  for (const method of contractMethods) {
    console.log(`${(coverage.get(method) ?? 0).toFixed(1).padStart(5)}%  ${method}`)
  }
  const missing = untested(coverage)
  if (missing.length) {
    console.error(`\nnot run by any test in internal/vault:\n${missing.join('\n')}`)
    process.exit(1)
  }
}
