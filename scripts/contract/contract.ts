import { join } from 'node:path'
import ts from 'typescript'
import { Converter, type Declarations, EXTERNAL, exported, groupMembers, indexOnly, memberName, tsText, unmapped } from './convert'
import type { ClassStatus, Contract, Mapping, MemberStatus, Problem, Undecided } from './status'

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
      ...[...decls.interfaces].filter(([name, node]) => decls.data.has(name) || hasMethods(node))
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

export interface Implemented {
  owner?: string
  key: string
  nodes: ts.Node[]
  mapping?: Mapping
}

export function implemented(decls: Declarations, contract: Contract): Implemented[] {
  const upstream = upstreamMembers(decls)
  const members = [...upstream.classes].flatMap(([owner, list]) =>
    list.map(({ key, nodes }) => ({ owner, key, nodes, status: memberStatus(contract.classes[owner], key) })))
  const standalone = (['functions', 'values'] as const).flatMap((section) =>
    [...upstream[section]].map(([key, node]) =>
      ({ owner: undefined, key, nodes: [node], status: own(contract[section], key) })))
  return [...members, ...standalone]
    .filter(({ status }) => status?.status === 'implemented')
    .map(({ owner, key, nodes, status }) => ({ owner, key, nodes, mapping: status!.mapping }))
}

const isStaticKey = (key: string) => key.startsWith('static ')

const isProperty = (node: ts.Node): node is ts.PropertyDeclaration | ts.PropertySignature =>
  ts.isPropertyDeclaration(node) || ts.isPropertySignature(node)

export function goSymbol({ owner, key, mapping }: Implemented, contract: Contract): string {
  if (mapping?.symbol) return mapping.symbol
  if (!owner) return `module.${exported(key)}`
  const goType = contract.classes[owner]!.goType!
  if (isStaticKey(key)) return `${goType.split('.')[0]}.${exported(key.slice('static '.length))}`
  return `(*${goType}).${exported(key)}`
}

export function calls(item: Implemented, contract: Contract): string[] {
  const { owner, key, nodes, mapping } = item
  if (ts.isVariableDeclaration(nodes[0]!)) return []
  const field = isProperty(nodes[0]!) || ts.isIndexSignatureDeclaration(nodes[0]!)
  if (owner && contract.classes[owner]!.kind === 'data' && field) return []
  const symbol = goSymbol(item, contract)
  if (mapping?.go.startsWith('interface')) {
    const type = /^\(\*(\w+\.\w+)\)\(nil\)$/.exec(symbol)?.[1]
    const methods = [...mapping.go.matchAll(/(?:\{|;|\n)\s*(\w+)\(/g)].map((m) => `${type}.${m[1]}`)
    if (type && methods.length) return methods
  }
  const generic = /^(\w+)\.(\w)(\w*)\[.*\]\.(\w+)$/.exec(symbol)
  if (generic) return [`${generic[1]}.${generic[2]!.toLowerCase()}${generic[3]}.${generic[4]}`]
  const method = /^\(\*(\w+\.\w+)\)\.(\w+)$/.exec(symbol)
  if (method) return [`${method[1]}.${method[2]}`]
  const fn = /^(\w+\.\w+)(\[.*\])?$/.exec(symbol)
  if (fn) return [fn[1]!]
  throw new Error(`${owner ? `${owner}.` : ''}${key}: cannot tell which Go function ${symbol} is`)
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
    const text = nodes.map(tsText).join(' ')
    const add = (problem: Problem) => out.push({ member, ts: text, problem })
    if (!status) return add('no-status')
    if (status.mapping && status.mapping.ts !== text) add('stale-mapping')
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

const HAND_WRITTEN: Record<string, string> = {
  EventRef: 'EventRef', TFile: '*TFile', TFolder: '*TFolder', TAbstractFile: 'TAbstractFile',
}

const IMPORTS: Record<string, string> = {
  regexp: 'regexp',
  time: 'time',
  json: 'encoding/json',
  ...Object.fromEntries(['bases', 'canvas', 'events', 'module', 'obsidian', 'vault']
    .map((name) => [name, `github.com/O-Marsters-1997/obx/internal/${name}`])),
}

export function contractGo(decls: Declarations, contract: Contract): { go: string; checks: string; errors: string[] } {
  const upstreamClasses = upstreamMembers(decls).classes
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
    if (members.length > 1) throw new Error('overloaded; give it a mapping')
    const [m] = members
    if (!m || !(ts.isMethodDeclaration(m) || ts.isMethodSignature(m))) throw new Error('class field; give it a mapping')
    if (m.typeParameters) throw unmapped(m)
    return `\t${exported(memberName(m))}${convert.signature(m)}`
  }

  const goInterface = (className: string, keys: string[]) => {
    const upstream = new Map(upstreamClasses.get(className)!.map(({ key, nodes }) => [key, nodes]))
    const methods = keys.map((name) => attempt(`${className}.${name}`, () =>
      method(upstream.get(name) as (ts.ClassElement | ts.TypeElement)[])))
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

  const qualify = (go: string) => go.replace(/(?<![.\w])[A-Z]\w*\b/g, (name) =>
    convert.referenced.has(name) || Object.hasOwn(HAND_WRITTEN, name) ? `obsidian.${name}` : name)

  const dataSubtypes = (parent: string): string[] =>
    [...decls.classes]
      .filter(([, node]) => node.heritageClauses?.some((h) => h.types.some((t) => t.expression.getText() === parent)))
      .flatMap(([name]) => {
        const cls = contract.classes[name]
        return cls?.kind === 'data' && cls.goType ? [cls.goType] : []
      })

  const assertion = (item: Implemented): string => {
    const { owner, key, nodes, mapping } = item
    const node = nodes[0]!
    const symbol = goSymbol(item, contract)
    if (mapping) {
      for (const [, name] of mapping.go.matchAll(/\bobsidian\.(\w+)/g)) {
        if (decls.interfaces.has(name!) && !upstreamClasses.has(name!)) convert.referenced.add(name!)
      }
      return `var _ ${mapping.go} = ${symbol}`
    }
    if (isStaticKey(key)) throw new Error('static; give it a mapping')
    if (ts.isVariableDeclaration(node)) {
      const go = convert.type(node.type, key)
      return `var _ ${qualify(go)} = ${symbol}`
    }
    if (nodes.length > 1) throw new Error('overloaded; give it a mapping')
    if (ts.isFunctionDeclaration(node)) {
      if (node.typeParameters) throw unmapped(node)
      const signature = convert.signature(node)
      return `var _ ${qualify(`func${signature}`)} = ${symbol}`
    }
    const goType = contract.classes[owner!]!.goType!
    if (isProperty(node)) {
      const type = convert.type(node.type, key)
      const go = node.questionToken ? convert.optional(type) : type
      const subtypes = dataSubtypes(owner!)
      return (subtypes.length ? subtypes : [goType])
        .map((t) => `var _ = func(f *${t}) ${qualify(go)} { return f.${exported(key)} }`)
        .join('\n')
    }
    if (!(ts.isMethodDeclaration(node) || ts.isMethodSignature(node)) || node.typeParameters) throw unmapped(node)
    const params = node.parameters.map((p) => convert.param(p).type)
    const result = convert.result(node.type)
    return `var _ func(${[`*${goType}`, ...params.map(qualify)].join(', ')}) ${qualify(result)} = ${symbol}`
  }

  const services = new Map<string, string[]>()
  const assertions: string[] = []
  for (const item of implemented(decls, contract)) {
    const { owner, key, mapping } = item
    if (owner && contract.classes[owner]!.kind !== 'data' && !mapping && !isStaticKey(key)) {
      services.set(owner, [...(services.get(owner) ?? []), key])
    } else {
      assertions.push(attempt(owner ? `${owner}.${key}` : key, () => assertion(item)))
    }
  }
  const version = `const APIVersion = ${JSON.stringify(contract.obsidian)}\n`
  const blocks = [version, ...[...services].map(([name, keys]) => goInterface(name, keys))]
  for (const name of convert.referenced) {
    if (!Object.hasOwn(HAND_WRITTEN, name)) blocks.push(attempt(name, () => goStruct(name)))
  }

  const satisfied = [...services.keys()]
    .map((name) => `var _ obsidian.${name} = (*${contract.classes[name]!.goType})(nil)`)
  const body = [...satisfied, ...assertions].join('\n')
  const imports = Object.entries(IMPORTS)
    .filter(([name]) => new RegExp(`(?<![.\\w])${name}\\.`).test(body))
    .map(([, path]) => `\t"${path}"`)
  return { go: blocks.join('\n'), checks: `import (\n${imports.join('\n')}\n)\n\n${body}\n`, errors }
}
