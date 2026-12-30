import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { download, format } from './check'
import { repo, statusDir } from './contract'
import { upgradeFile } from './finish'
import { loadContract } from './status'
import { compare } from './upgrade'

if (existsSync(upgradeFile)) {
  console.error(`an upgrade is in progress; finish it with \`bun run upgrade:status\`, or delete ${upgradeFile} to drop its marks`)
  process.exit(1)
}

const contract = loadContract(statusDir)
const tmp = mkdtempSync(join(tmpdir(), 'obx-start-'))
try {
  const [from, to] = await Promise.all([
    download(contract.obsidian, join(tmp, 'from')),
    download(process.argv[2] ?? 'latest', join(tmp, 'to')),
  ])
  const upgrade = compare(from, to, contract)
  if (upgrade.to === upgrade.from) {
    console.error(`obsidian ${upgrade.to} is already the accepted version`)
    process.exitCode = 1
  } else {
    execFileSync(process.execPath, ['add', '--dev', '--exact', '--ignore-scripts', `obsidian@${upgrade.to}`], {
      cwd: repo, stdio: 'inherit',
    })
    writeFileSync(upgradeFile, `${JSON.stringify(upgrade, null, 2)}\n`)
    const gen = spawnSync(process.execPath, [join(import.meta.dir, 'gen.ts')], { stdio: 'inherit' })
    console.log(format(upgrade))
    process.exitCode = gen.status ?? 1
  }
} finally {
  rmSync(tmp, { recursive: true })
}
