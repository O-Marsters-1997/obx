import pkg from '../../package.json'

const LATEST = 'https://registry.npmjs.org/obsidian/latest'

export async function notice(
  pinned: string,
  get: (url: string, init: RequestInit) => Promise<Response> = fetch,
): Promise<string | undefined> {
  try {
    const res = await get(LATEST, { signal: AbortSignal.timeout(3000) })
    if (!res.ok) return
    const { version } = (await res.json()) as { version: string }
    if (Bun.semver.order(version, pinned) > 0) {
      return `obsidian ${version} is available (pinned ${pinned}); compare them with \`bun run upgrade:check\``
    }
  } catch {
    return
  }
}

if (import.meta.main) {
  const line = await notice(pkg.devDependencies.obsidian)
  if (line) console.log(line)
}
