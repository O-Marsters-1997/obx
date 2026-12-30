import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { calls, implemented, repo, statusDir } from './contract'
import { loadPackage } from './convert'
import { loadContract } from './status'

const decls = loadPackage(join(repo, 'node_modules/obsidian'))
const contract = loadContract(statusDir)

export const contractCalls = [...new Set(implemented(decls, contract).flatMap((item) => calls(item, contract)))].sort()

export function untested(coverage: Map<string, number>): string[] {
  return contractCalls.filter((call) => !coverage.get(call))
}

export function parseCoverage(funcs: string, sourceLine: (file: string, line: number) => string): Map<string, number> {
  const out = new Map<string, number>()
  for (const [, file, line, name, percent] of funcs.matchAll(/^(\S+\.go):(\d+):\s+(\S+)\s+([\d.]+)%$/gm)) {
    const receiver = /^func \(\w* ?\*?(\w+)(?:\[[^\]]*\])?\)/.exec(sourceLine(file!, Number(line)))?.[1]
    const pkg = file!.split('/').at(-2)
    out.set([pkg, receiver, name].filter(Boolean).join('.'), Number(percent))
  }
  return out
}

function measure(): Map<string, number> {
  const go = (...args: string[]) => execFileSync('go', args, { cwd: repo, encoding: 'utf8' })
  const module = go('list', '-m').trim()
  const packages = [...new Set(contractCalls.map((call) => `./internal/${call.split('.')[0]}`))]
  const tmp = mkdtempSync(join(tmpdir(), 'obx-coverage-'))
  try {
    const profile = join(tmp, 'cover.out')
    go('test', `-coverprofile=${profile}`, ...packages)
    return parseCoverage(go('tool', 'cover', `-func=${profile}`), (file, line) =>
      readFileSync(join(repo, file.slice(module.length + 1)), 'utf8').split('\n')[line - 1] ?? '')
  } finally {
    rmSync(tmp, { recursive: true })
  }
}

if (import.meta.main) {
  const coverage = measure()
  for (const call of contractCalls) {
    console.log(`${(coverage.get(call) ?? 0).toFixed(1).padStart(5)}%  ${call}`)
  }
  const missing = untested(coverage)
  if (missing.length) {
    console.error(`\nnot run by any test in its own package:\n${missing.join('\n')}`)
    process.exit(1)
  }
}
