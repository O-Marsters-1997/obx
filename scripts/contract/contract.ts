import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import ts from 'typescript'
import { Converter, type Declarations, exported, groupMembers, indexOnly, memberName, unmapped } from './convert'

export const repo = join(import.meta.dir, '../..')

export interface Rules {
  implement: string[]
  skip: Record<string, string>
}

export const contract: Record<string, Rules> = JSON.parse(readFileSync(join(import.meta.dir, 'contract.json'), 'utf8'))

const HAND_WRITTEN: Record<string, string> = { TFile: '*TFile', TFolder: '*TFolder', TAbstractFile: 'TAbstractFile' }

export function contractGo(decls: Declarations): { go: string; errors: string[] } {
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

  const method = (members: ts.ClassElement[]) => {
    if (members.length > 1) throw new Error('overloaded; skip it or expose our own method')
    const [m] = members
    if (!m || !ts.isMethodDeclaration(m)) throw new Error('class field; skip it or expose our own method')
    if (m.typeParameters) throw unmapped(m)
    return `\t${exported(memberName(m))}${convert.signature(m)}`
  }

  const goInterface = (className: string, { implement, skip }: Rules) => {
    const node = decls.classes.get(className)
    if (!node) {
      errors.push(`${className}: removed upstream`)
      return ''
    }
    const upstream = new Map(groupMembers(node.members))
    const listed = new Set([...implement, ...Object.keys(skip)])
    for (const name of upstream.keys()) {
      if (!listed.has(name)) errors.push(`${className}.${name}: new upstream; add it to implement or skip in contract.json`)
    }
    for (const name of listed) {
      if (!upstream.has(name)) errors.push(`${className}.${name}: removed upstream`)
    }
    for (const name of implement) {
      if (name in skip) errors.push(`${className}.${name}: listed under both implement and skip`)
    }
    for (const [name, reason] of Object.entries(skip)) {
      if (!reason) errors.push(`${className}.${name}: skipped without a reason`)
    }
    const methods = implement
      .filter((name) => upstream.has(name))
      .map((name) => attempt(`${className}.${name}`, () => method(upstream.get(name)!)))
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

  const blocks = Object.entries(contract).map(([name, rules]) => goInterface(name, rules))
  for (const name of convert.referenced) blocks.push(attempt(name, () => goStruct(name)))
  return { go: blocks.join('\n'), errors }
}
