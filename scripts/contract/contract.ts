import { join } from 'node:path'
import ts from 'typescript'
import { Converter, type Declarations, EXTERNAL, exported, groupMembers, indexOnly, memberName, tsText, unmapped } from './convert'
import type { ClassStatus, Contract, MemberStatus, Problem, Undecided } from './status'

export const repo = join(import.meta.dir, '../..')

export const statusDir = join(import.meta.dir, 'status')

export interface Member {
  key: string
  nodes: ts.Node[]
}

export interface Members {
  classes: Map<string, Member[]>
  functions: Map<string, ts.Node>
  values: Map<string, ts.Node>
}

const isStatic = (m: ts.Declaration) => !!(ts.getCombinedModifierFlags(m) & ts.ModifierFlags.Static)

export function upstreamMembers(decls: Declarations): Members {
  const members = (nodes: ts.NodeArray<ts.ClassElement> | ts.NodeArray<ts.TypeElement>): Member[] => {
    const all = [...nodes].filter((m) => !ts.isConstructorDeclaration(m))
    return [false, true].flatMap((statics) =>
      groupMembers(all.filter((m) => isStatic(m) === statics))
        .map(([name, group]) => ({ key: statics ? `static ${name}` : name, nodes: group })))
  }
  const hasMethods = (node: ts.InterfaceDeclaration) =>
    node.members.some((m) => ts.isMethodSignature(m) || ts.isCallSignatureDeclaration(m))
  return {
    classes: new Map([
      ...[...decls.classes].map(([name, node]) => [name, members(node.members)] as const),
      ...[...decls.interfaces].filter(([, node]) => hasMethods(node))
        .map(([name, node]) => [name, members(node.members)] as const),
    ]),
    functions: new Map(decls.functions),
    values: new Map(decls.variables),
  }
}

export function memberStatus(cls: ClassStatus | undefined, key: string): MemberStatus | undefined {
  return cls?.status ? { status: cls.status, reason: cls.reason } : own(cls?.members, key)
}

export function own<T>(record: Record<string, T> | undefined, key: string): T | undefined {
  return record && Object.hasOwn(record, key) ? record[key] : undefined
}

export function implementedMethods(decls: Declarations, contract: Contract): [string, string][] {
  return [...upstreamMembers(decls).classes]
    .filter(([name]) => contract.classes[name]?.kind !== 'data')
    .flatMap(([name, members]) =>
      members
        .filter(({ key }) => !key.startsWith('static ') && memberStatus(contract.classes[name], key)?.status === 'implemented')
        .map(({ key }): [string, string] => [name, key]))
}

export function typeNames(node: ts.Node, out = new Set<string>()): Set<string> {
  if (ts.isTypeReferenceNode(node)) out.add(node.typeName.getText())
  if (ts.isExpressionWithTypeArguments(node)) out.add(node.expression.getText())
  node.forEachChild((child) => {
    typeNames(child, out)
  })
  return out
}

export function undecided(decls: Declarations, contract: Contract): Undecided[] {
  const upstream = upstreamMembers(decls)
  const needsObsidian = (name: string) => {
    const cls = contract.classes[name]
    const statuses = cls?.status ? [cls.status] : Object.values(cls?.members ?? {}).map((m) => m.status)
    return statuses.length > 0 && statuses.every((s) => s === 'needs-obsidian')
  }
  const windowTypes = new Set([...EXTERNAL.filter((n) => n !== 'RegExp'), ...[...upstream.classes.keys()].filter(needsObsidian)])

  const out: Undecided[] = []
  const check = (member: string, nodes: ts.Node[], status: MemberStatus | undefined) => {
    const add = (problem: Problem) => out.push({ member, ts: nodes.map(tsText).join(' '), problem })
    if (!status) return add('no-status')
    if (status.status === 'needs-obsidian') {
      if (!status.reason) add('no-reason')
    } else if (!status.windowTypeReason && nodes.some((n) => [...typeNames(n)].some((t) => windowTypes.has(t)))) {
      add('window-type')
    }
  }
  const removed = (member: string) => out.push({ member, ts: '', problem: 'removed-upstream' })

  for (const [name, members] of upstream.classes) {
    for (const { key, nodes } of members) check(`${name}.${key}`, nodes, memberStatus(contract.classes[name], key))
  }
  for (const section of ['functions', 'values'] as const) {
    for (const [name, node] of upstream[section]) check(name, [node], own(contract[section], name))
    for (const name of Object.keys(contract[section])) if (!upstream[section].has(name)) removed(name)
  }
  for (const [name, { members }] of Object.entries(contract.classes)) {
    const known = new Set(upstream.classes.get(name)?.map((m) => m.key))
    if (!upstream.classes.has(name)) removed(name)
    else for (const key of Object.keys(members ?? {})) if (!known.has(key)) removed(`${name}.${key}`)
  }
  return out
}

const HAND_WRITTEN: Record<string, string> = { TFile: '*TFile', TFolder: '*TFolder', TAbstractFile: 'TAbstractFile' }

export function contractGo(decls: Declarations, contract: Contract): { go: string; errors: string[] } {
  const errors: string[] = []
  const convert = new Converter(decls, { strict: true, classType: (name) => HAND_WRITTEN[name] })
  const attempt = (label: string, fn: () => string) => {
    try {
      return fn()
    } catch (err) {
      errors.push(`${label}: ${(err as Error).message}`)
      return ''
    }
  }

  const method = (members: (ts.ClassElement | ts.TypeElement)[]) => {
    if (members.length > 1) throw new Error('overloaded; skip it or expose our own method')
    const [m] = members
    if (!m || !(ts.isMethodDeclaration(m) || ts.isMethodSignature(m))) throw new Error('class field; skip it or expose our own method')
    if (m.typeParameters) throw unmapped(m)
    return `\t${exported(memberName(m))}${convert.signature(m)}`
  }

  const goInterface = (className: string, keys: string[]) => {
    const node = (decls.classes.get(className) ?? decls.interfaces.get(className))!
    const upstream = new Map(groupMembers<ts.ClassElement | ts.TypeElement>(node.members))
    const methods = keys.map((name) => attempt(`${className}.${name}`, () => method(upstream.get(name)!)))
    return `type ${className} interface {\n${methods.join('\n')}\n}\n`
  }

  const goStruct = (name: string) => {
    const node = decls.interfaces.get(name)!
    const index = indexOnly(node)
    if (index) return `type ${name} ${convert.indexMap(index)}\n`
    const embeds = (node.heritageClauses ?? []).flatMap((h) => [...h.types]).map((p) => {
      const parent = p.expression.getText()
      if (!decls.interfaces.has(parent)) throw unmapped(p)
      convert.referenced.add(parent)
      return `\t${parent}`
    })
    return `type ${name} struct {\n${[...embeds, ...convert.fields(node.members)].join('\n')}\n}\n`
  }

  const services = new Map<string, string[]>()
  for (const [name, key] of implementedMethods(decls, contract)) {
    services.set(name, [...(services.get(name) ?? []), key])
  }
  const blocks = [...services].map(([name, keys]) => goInterface(name, keys))
  for (const name of convert.referenced) blocks.push(attempt(name, () => goStruct(name)))
  return { go: blocks.join('\n'), errors }
}
