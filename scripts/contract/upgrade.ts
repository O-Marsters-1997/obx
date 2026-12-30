import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import ts from 'typescript'
import { memberStatus, own, repo, typeNames, upstreamMembers } from './contract'
import { type Declarations, exported, isGlobalBlock, load, memberName, tsText } from './convert'
import type { Contract, MemberStatus } from './status'

export type Group = 'breaks' | 'update' | 'read'
export type Change = 'added' | 'removed' | 'changed' | 'deprecated' | 'changelog'

export interface Entry {
  group: Group
  change: Change
  subject: string // a Member, type or browser global; for changelog, the version
  before?: string
  after?: string
  note?: string // the upstream deprecation or changelog text
  implementedAt?: string // 'internal/vault/files.go:Vault.Read', for breaks
  done: boolean
}

export interface Upgrade {
  from: string
  to: string
  entries: Entry[]
}

type Shapes = Map<string, ts.Node[]>

function head(node: ts.ClassDeclaration | ts.InterfaceDeclaration): ts.Node[] {
  return [node.name!, ...(node.typeParameters ?? []), ...(node.heritageClauses ?? [])]
}

function declaration(decls: Declarations, name: string) {
  return decls.classes.get(name) ?? decls.interfaces.get(name) ?? decls.aliases.get(name) ?? decls.enums.get(name)
}

function collector() {
  const out: Shapes = new Map()
  const add = (name: string, ...nodes: ts.Node[]) => out.set(name, [...(out.get(name) ?? []), ...nodes])
  return { out, add }
}

function shapes(decls: Declarations): Shapes {
  const upstream = upstreamMembers(decls)
  const { out, add } = collector()
  for (const [name, node] of [...upstream.functions, ...upstream.values]) add(name, node)
  for (const [name, members] of upstream.classes) {
    add(name, ...head(declaration(decls, name) as ts.ClassDeclaration))
    for (const { key, nodes } of members) add(`${name}.${key}`, ...nodes)
  }
  for (const [name, node] of [...decls.interfaces, ...decls.aliases, ...decls.enums]) {
    if (!upstream.classes.has(name)) add(name, node)
  }
  return out
}

function globals(decls: Declarations): Shapes {
  const { out, add } = collector()
  for (const block of decls.source.statements.filter(isGlobalBlock)) {
    for (const node of (block.body as ts.ModuleBlock).statements) {
      if (ts.isInterfaceDeclaration(node)) {
        for (const m of node.members) add(`${node.name.text}.${m.name ? memberName(m) : 'call'}`, m)
      } else if (ts.isVariableStatement(node)) {
        for (const v of node.declarationList.declarations) add(v.name.getText(), v)
      } else add((node as ts.FunctionDeclaration).name?.text ?? tsText(node), node)
    }
  }
  return out
}

interface Declared {
  path: string
  text: string
  note?: string
}

function declared(nodes: ts.Node[]): Declared[] {
  const out: Declared[] = []
  const record = (node: ts.Node, path: string, text: string) => {
    const tag = ts.getJSDocDeprecatedTag(node)
    out.push({ path, text, note: tag && (ts.getTextOfJSDocComment(tag.comment) ?? '') })
  }
  const walk = (node: ts.Node, parent: string) => {
    if (ts.isIdentifier(node)) return
    const name = (node as ts.NamedDeclaration).name?.getText()
    record(node, `${parent}${name ?? node.kind}`, tsText(node))
    node.forEachChild((child) => walk(child, name ? `${parent}${name}.` : parent))
  }
  for (const node of nodes) {
    if (ts.isIdentifier(node)) record(node.parent, node.text, node.text)
    else walk(node, '')
  }
  return out
}

function newlyDeprecated(was: ts.Node[], is: ts.Node[]) {
  const unclaimed = declared(was)
  const now = declared(is)
  const earlier = new Map<Declared, Declared>()
  for (const sameText of [true, false]) {
    for (const item of now) {
      if (earlier.has(item)) continue
      const at = unclaimed.findIndex((o) => o.path === item.path && (!sameText || o.text === item.text))
      if (at >= 0) earlier.set(item, unclaimed.splice(at, 1)[0]!)
    }
  }
  return now
    .filter((item) => item.note !== undefined && earlier.get(item)?.note === undefined)
    .map((item) => ({ before: earlier.get(item)?.text, after: item.text, note: item.note! }))
}

function usedBy(decls: Declarations, contract: Contract, root: string): Map<string, Set<string>> {
  const upstream = upstreamMembers(decls)
  const sources = readdirSync(join(root, 'internal'), { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .sort()
    .map((f) => [`internal/${f}`, readFileSync(join(root, 'internal', f), 'utf8')] as const)

  const locate = (status: MemberStatus, key: string, goType: string | undefined) => {
    const [pkg, type] = goType?.split('.') ?? []
    const fallback = exported(key.replace(/^static /, ''))
    const symbol = status.mapping?.symbol ?? (type ? `${type}.${fallback}` : fallback)
    const words = symbol.match(/\w+/g)!
    const name = words.at(-1)!
    const receiver = /^[A-Z]/.test(words.at(-2) ?? '') ? words.at(-2) : undefined
    const inPackage = sources.filter(([file]) => !pkg || file.startsWith(`internal/${pkg}/`))
    const funcOrElseType = [
      `^func ${receiver ? `\\(\\w+ \\*?${receiver}\\) ` : '(\\([^)]*\\) )?'}${name}\\b`,
      ...(type ? [`^type ${type}\\b`] : []),
    ]
    for (const pattern of funcOrElseType) {
      const found = inPackage.find(([, text]) => new RegExp(pattern, 'm').test(text))
      if (found) return `${found[0]}:${symbol}`
    }
    return symbol
  }

  const implemented = new Map<string, { at: string; nodes: ts.Node[] }>()
  for (const [name, members] of upstream.classes) {
    const cls = contract.classes[name]
    for (const { key, nodes } of members) {
      const status = memberStatus(cls, key)
      if (status?.status === 'implemented') implemented.set(`${name}.${key}`, { at: locate(status, key, cls!.goType), nodes })
    }
  }
  for (const section of ['functions', 'values'] as const) {
    for (const [name, node] of upstream[section]) {
      const status = own(contract[section], name)
      if (status?.status === 'implemented') implemented.set(name, { at: locate(status, name, undefined), nodes: [node] })
    }
  }

  const used = new Map<string, Set<string>>()
  const mark = (subject: string, at: string) => used.set(subject, (used.get(subject) ?? new Set()).add(at))
  for (const [subject, { at, nodes }] of implemented) {
    mark(subject, at)
    const seen = new Set<string>()
    const queue = [...nodes]
    for (let node = queue.pop(); node; node = queue.pop()) {
      for (const name of typeNames(node)) {
        const cls = contract.classes[name]
        const declared = declaration(decls, name)
        if (seen.has(name) || !declared) continue
        seen.add(name)
        mark(name, at)
        if (cls?.kind === 'service' || cls?.status === 'needs-obsidian') continue
        const members = upstream.classes.get(name)
        for (const member of members ?? []) {
          mark(`${name}.${member.key}`, at)
          queue.push(...member.nodes)
        }
        queue.push(...(members ? head(declared as ts.ClassDeclaration) : [declared]))
      }
    }
  }
  return used
}

function diff(before: Shapes, after: Shapes, used: Map<string, Set<string>>): Entry[] {
  return [...new Set([...before.keys(), ...after.keys()])].sort().flatMap((subject) => {
    const was = before.get(subject) ?? []
    const is = after.get(subject) ?? []
    const [oldTexts, newTexts] = [was.map(tsText), is.map(tsText)]
    const gone = oldTexts.filter((t) => !newTexts.includes(t))
    const fresh = newTexts.filter((t) => !oldTexts.includes(t))
    const entries: Entry[] = []
    if (gone.length || fresh.length) {
      let change: Change = 'added'
      if (!is.length) change = 'removed'
      else if (gone.length) change = 'changed'
      const at = was.length ? used.get(subject) : undefined
      entries.push({
        group: at ? 'breaks' : 'update', change, subject, done: false,
        ...(gone.length && { before: gone.join('\n') }),
        ...(fresh.length && { after: fresh.join('\n') }),
        ...(at && { implementedAt: [...at].sort().join(', ') }),
      })
    }
    for (const { before: earlier, after: later, note } of was.length ? newlyDeprecated(was, is) : []) {
      entries.push({
        group: 'update', change: 'deprecated', subject, ...(earlier && { before: earlier }), after: later, note, done: false,
      })
    }
    return entries
  })
}

function changelog(text: string, from: string, to: string): Entry[] {
  return text.split(/^## /m).slice(1).flatMap((section): Entry[] => {
    const [heading = '', ...body] = section.split('\n')
    const version = /\[v([\d.]+)\]/.exec(heading)?.[1]
    if (!version || Bun.semver.order(version, from) <= 0 || Bun.semver.order(version, to) > 0) return []
    return [{ group: 'read', change: 'changelog', subject: version, note: body.join('\n').trim(), done: false }]
  })
}

/** Compares two unpacked obsidian packages against the Contract. */
export function compare(fromDir: string, toDir: string, contract: Contract, root = repo): Upgrade {
  const read = (dir: string, file: string) => readFileSync(join(dir, file), 'utf8')
  const version = (dir: string): string => JSON.parse(read(dir, 'package.json')).version
  const [from, to] = [version(fromDir), version(toDir)]
  const old = load(join(fromDir, 'obsidian.d.ts'))
  const next = load(join(toDir, 'obsidian.d.ts'))
  const canvas = (dir: string): Shapes => {
    const path = join(dir, 'canvas.d.ts')
    return existsSync(path) ? shapes(load(path)) : new Map()
  }
  return {
    from,
    to,
    entries: [
      ...diff(shapes(old), shapes(next), usedBy(old, contract, root)),
      ...diff(canvas(fromDir), canvas(toDir), new Map()),
      ...diff(globals(old), globals(next), new Map()),
      ...changelog(read(toDir, 'CHANGELOG.md'), from, to),
    ],
  }
}
