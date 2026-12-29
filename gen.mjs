// Usage: node gen.mjs [obsidian.d.ts] [output.go]
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import ts from 'typescript'

const here = import.meta.dirname
const dts = resolve(process.argv[2] ?? join(here, 'node_modules/obsidian/obsidian.d.ts'))
const out = resolve(process.argv[3] ?? join(here, 'api/api_gen.go'))

const INT = {
  line: 'int', col: 'int', offset: 'int', level: 'int', parent: 'int',
  ctime: 'int64', mtime: 'int64', size: 'int64',
}
const HAND_WRITTEN = { TFile: '*TFile', TFolder: '*TFolder', TAbstractFile: 'TAbstractFile' }
const GO_KEYWORDS = new Set([
  'break', 'case', 'chan', 'const', 'continue', 'default', 'defer', 'else', 'fallthrough', 'for',
  'func', 'go', 'goto', 'if', 'import', 'interface', 'map', 'package', 'range', 'return', 'select',
  'struct', 'switch', 'type', 'var',
])

const K = ts.SyntaxKind
const errors = []
const contract = JSON.parse(readFileSync(join(here, 'contract.json'), 'utf8'))
const { version } = JSON.parse(readFileSync(join(dirname(dts), 'package.json'), 'utf8'))
const source = ts.createSourceFile(dts, readFileSync(dts, 'utf8'), ts.ScriptTarget.Latest, true)

const classes = new Map()
const interfaces = new Map()
for (const node of source.statements) {
  if (ts.isClassDeclaration(node)) classes.set(node.name.text, node)
  if (ts.isInterfaceDeclaration(node)) {
    interfaces.set(node.name.text, [...(interfaces.get(node.name.text) ?? []), node])
  }
}

const exported = (name) => name[0].toUpperCase() + name.slice(1)
const unmapped = (node) => new Error(`no Go mapping for ${node.getText()}`)
const nilable = (go) => /^(\*|\[\]|map\[|func\(|any$|TAbstractFile$|FrontMatterCache$)/.test(go)
const optional = (go) => (nilable(go) ? go : `*${go}`)
const needed = new Set()

const isNullish = (t) =>
  t.kind === K.UndefinedKeyword || (ts.isLiteralTypeNode(t) && t.literal.kind === K.NullKeyword)
const isStringy = (t) =>
  t.kind === K.StringKeyword || (ts.isLiteralTypeNode(t) && ts.isStringLiteral(t.literal))

function goType(node, name) {
  if (!node) throw new Error(`no Go mapping for untyped ${name}`)
  switch (node.kind) {
    case K.StringKeyword: return 'string'
    case K.BooleanKeyword: return 'bool'
    case K.NumberKeyword: return INT[name] ?? 'float64'
    case K.AnyKeyword: return 'any'
  }
  if (ts.isParenthesizedTypeNode(node)) return goType(node.type, name)
  if (ts.isArrayTypeNode(node)) return `[]${goType(node.elementType, name)}`
  if (ts.isUnionTypeNode(node)) {
    const rest = node.types.filter((t) => !isNullish(t))
    if (rest.length && rest.every(isStringy)) {
      return rest.length < node.types.length ? '*string' : 'string'
    }
    if (rest.length === 1) return optional(goType(rest[0], name))
    throw unmapped(node)
  }
  if (ts.isFunctionTypeNode(node)) {
    const params = node.parameters.map((p) => goParam(p).type)
    return `func(${params.join(', ')}) ${goResult(node.type)}`.trimEnd()
  }
  if (ts.isTypeReferenceNode(node)) {
    const ref = node.typeName.getText()
    const args = node.typeArguments ?? []
    if (ref === 'ArrayBuffer') return '[]byte'
    if (ref === 'Record' && args.length === 2) {
      return `map[${goType(args[0])}]${goType(args[1], name)}`
    }
    if (HAND_WRITTEN[ref]) return HAND_WRITTEN[ref]
    if (interfaces.has(ref) && args.length === 0) {
      needed.add(ref)
      return ref
    }
  }
  throw unmapped(node)
}

function goParam(p) {
  if (p.dotDotDotToken || !ts.isIdentifier(p.name)) throw unmapped(p)
  const type = goType(p.type, p.name.text)
  const name = GO_KEYWORDS.has(p.name.text) ? `${p.name.text}_` : p.name.text
  return { name, type: p.questionToken ? optional(type) : type }
}

function goResult(node) {
  if (node.kind === K.VoidKeyword) return ''
  if (ts.isTypeReferenceNode(node) && node.typeName.getText() === 'Promise') {
    const inner = node.typeArguments[0]
    return inner.kind === K.VoidKeyword ? 'error' : `(${goType(inner)}, error)`
  }
  return goType(node)
}

function goMethod(members) {
  if (members.length > 1) throw new Error('overloaded; skip it or expose our own method')
  const [m] = members
  if (!ts.isMethodDeclaration(m)) throw new Error('class field; skip it or expose our own method')
  if (m.typeParameters) throw unmapped(m)
  const params = m.parameters.map(goParam).map((p) => `${p.name} ${p.type}`)
  return `\t${exported(m.name.getText())}(${params.join(', ')}) ${goResult(m.type)}`
}

function attempt(label, fn) {
  try {
    return fn()
  } catch (err) {
    errors.push(`${label}: ${err.message}`)
    return ''
  }
}

function goInterface(className, { implement, skip }) {
  const node = classes.get(className)
  if (!node) {
    errors.push(`${className}: removed upstream`)
    return ''
  }
  const upstream = Map.groupBy(
    node.members.filter((m) => m.name),
    (m) => m.name.getText(),
  )
  const listed = new Set([...implement, ...Object.keys(skip)])
  for (const name of upstream.keys()) {
    if (!listed.has(name)) {
      errors.push(`${className}.${name}: new upstream; add it to implement or skip in contract.json`)
    }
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
    .map((name) => attempt(`${className}.${name}`, () => goMethod(upstream.get(name))))
  return `type ${className} interface {\n${methods.join('\n')}\n}\n`
}

function goStruct(name) {
  const nodes = interfaces.get(name)
  const members = nodes.flatMap((n) => [...n.members])
  if (members.length === 1 && ts.isIndexSignatureDeclaration(members[0])) {
    const [index] = members
    return `type ${name} map[${goType(index.parameters[0].type)}]${goType(index.type)}\n`
  }
  const parents = nodes.flatMap((n) => (n.heritageClauses ?? []).flatMap((h) => [...h.types]))
  const embeds = parents.map((p) => {
    const parent = p.expression.getText()
    if (!interfaces.has(parent)) throw unmapped(p)
    needed.add(parent)
    return `\t${parent}`
  })
  const fields = members.map((m) => {
    if (!ts.isPropertySignature(m)) throw unmapped(m)
    const field = m.name.getText()
    const type = goType(m.type, field)
    return `\t${exported(field)} ${m.questionToken ? optional(type) : type}`
  })
  return `type ${name} struct {\n${[...embeds, ...fields].join('\n')}\n}\n`
}

const blocks = Object.entries(contract).map(([name, rules]) => goInterface(name, rules))
for (const name of needed) blocks.push(attempt(name, () => goStruct(name)))

if (errors.length) {
  console.error(errors.join('\n'))
  process.exit(1)
}

const header = `// Code generated by gen.mjs from obsidian ${version}. DO NOT EDIT.\n\npackage api\n\n`
writeFileSync(out, execFileSync('gofmt', { input: header + blocks.join('\n'), encoding: 'utf8' }))
