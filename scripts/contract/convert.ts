import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import ts from 'typescript'

const K = ts.SyntaxKind

const INT: Record<string, string> = {
  line: 'int', col: 'int', offset: 'int', level: 'int', parent: 'int',
  ctime: 'int64', mtime: 'int64', size: 'int64',
}

export const EXTERNAL = [
  'AddEventListenerOptions', 'Blob', 'ClipboardEvent', 'Document', 'DocumentFragment', 'DragEvent',
  'EditorView', 'Extension', 'HTMLButtonElement', 'HTMLDivElement', 'HTMLElement',
  'HTMLInputElement', 'HTMLSelectElement', 'HTMLTextAreaElement', 'KeyboardEvent', 'MouseEvent',
  'PointerEvent', 'RegExp', 'SVGSVGElement', 'StateField', 'TouchEvent', 'ViewPlugin', 'Window',
]

const GO_KEYWORDS = new Set([
  'break', 'case', 'chan', 'const', 'continue', 'default', 'defer', 'else', 'fallthrough', 'for',
  'func', 'go', 'goto', 'if', 'import', 'interface', 'map', 'package', 'range', 'return', 'select',
  'struct', 'switch', 'type', 'var',
])

export type Callable =
  | ts.MethodDeclaration | ts.MethodSignature | ts.FunctionDeclaration | ts.FunctionTypeNode
  | ts.CallSignatureDeclaration | ts.ConstructorDeclaration

export interface Declarations {
  source: ts.SourceFile
  classes: Map<string, ts.ClassDeclaration>
  interfaces: Map<string, ts.InterfaceDeclaration>
  aliases: Map<string, ts.TypeAliasDeclaration>
  enums: Map<string, ts.EnumDeclaration>
  functions: Map<string, ts.FunctionDeclaration>
  variables: Map<string, ts.VariableDeclaration>
  data: Set<string>
}

export function load(path: string): Declarations {
  const source = ts.createSourceFile(path, readFileSync(path, 'utf8'), ts.ScriptTarget.Latest, true)
  const d: Declarations = {
    source, classes: new Map(), interfaces: new Map(), aliases: new Map(), enums: new Map(),
    functions: new Map(), variables: new Map(), data: new Set(),
  }
  const add = <T>(to: Map<string, T>, name: string, node: T) => {
    if (to.has(name)) throw new Error(`${name}: declared twice upstream`)
    to.set(name, node)
  }
  for (const node of source.statements) {
    if (ts.isClassDeclaration(node) && node.name) add(d.classes, node.name.text, node)
    else if (ts.isInterfaceDeclaration(node)) add(d.interfaces, node.name.text, node)
    else if (ts.isTypeAliasDeclaration(node)) add(d.aliases, node.name.text, node)
    else if (ts.isEnumDeclaration(node)) add(d.enums, node.name.text, node)
    else if (ts.isFunctionDeclaration(node) && node.name) add(d.functions, node.name.text, node)
    else if (ts.isVariableStatement(node)) {
      for (const v of node.declarationList.declarations) add(d.variables, v.name.getText(), v)
    } else if (!isIgnorable(node)) {
      throw new Error(`no Go mapping for ${tsText(node).slice(0, 80)}`)
    }
  }
  return d
}

/** Loads obsidian.d.ts with the canvas.d.ts beside it, whose interfaces are data with a status. */
export function loadPackage(dir: string, file = 'obsidian.d.ts'): Declarations {
  const d = load(join(dir, file))
  const path = join(dir, 'canvas.d.ts')
  if (!existsSync(path)) return d
  const canvas = load(path)
  for (const section of ['classes', 'interfaces', 'aliases', 'enums', 'functions', 'variables'] as const) {
    const to: Map<string, ts.Node> = d[section]
    for (const [name, node] of canvas[section]) {
      if (to.has(name)) throw new Error(`${name}: declared twice upstream`)
      to.set(name, node)
    }
  }
  for (const name of canvas.interfaces.keys()) d.data.add(name)
  return d
}

function isIgnorable(node: ts.Statement): boolean {
  return ts.isImportDeclaration(node) || isGlobalBlock(node) ||
    (ts.isExportDeclaration(node) && !node.moduleSpecifier && !!node.exportClause &&
      ts.isNamedExports(node.exportClause) && node.exportClause.elements.length === 0)
}

export function isGlobalBlock(node: ts.Statement): node is ts.ModuleDeclaration {
  return ts.isModuleDeclaration(node) && node.name.text === 'global'
}

export const exported = (name: string) => name[0]!.toUpperCase() + name.slice(1)
export const memberName = (m: ts.NamedDeclaration) => m.name!.getText()
const isOptional = (m: { questionToken?: ts.QuestionToken }) => !!m.questionToken

export function tsText(node: ts.Node): string {
  return node.getText().replace(/\/\*[\s\S]*?\*\//g, '').replace(/\s+/g, ' ').trim()
}

export function unmapped(node: ts.Node): Error {
  return new Error(`no Go mapping for ${tsText(node)}`)
}

type StringLiteralType = ts.LiteralTypeNode & { literal: ts.StringLiteral }

const isNullish = (t: ts.TypeNode) =>
  t.kind === K.UndefinedKeyword || (ts.isLiteralTypeNode(t) && t.literal.kind === K.NullKeyword)
const isStringLiteral = (t: ts.TypeNode): t is StringLiteralType =>
  ts.isLiteralTypeNode(t) && ts.isStringLiteral(t.literal)

export function stringLiterals(t: ts.TypeNode): string[] | undefined {
  if (!ts.isUnionTypeNode(t) || !t.types.every(isStringLiteral)) return undefined
  return t.types.map((l) => (l as StringLiteralType).literal.text)
}

export interface Options {
  strict: boolean
  classType(name: string): string | undefined
}

export class Converter {
  readonly referenced = new Set<string>()
  private lossy = false
  private typeParams: Map<string, ts.TypeNode | undefined>[] = []
  private self = ''

  constructor(readonly decls: Declarations, readonly options: Options) {}

  track(owner: string, params: readonly ts.TypeParameterDeclaration[] | undefined, fn: () => string) {
    const outer = { lossy: this.lossy, self: this.self }
    this.lossy = false
    this.self = owner
    this.typeParams.push(new Map((params ?? []).map((p) => [p.name.text, p.constraint])))
    try {
      const go = fn()
      return { go, lossy: this.lossy }
    } finally {
      this.typeParams.pop()
      this.lossy = outer.lossy
      this.self = outer.self
    }
  }

  private lose(node: ts.Node, go: string): string {
    if (this.options.strict) throw unmapped(node)
    this.lossy = true
    return go
  }

  nilable(go: string): boolean {
    if (/^(\*|\[\]|map\[|func\()/.test(go) || go === 'any') return true
    if (EXTERNAL.includes(go) || this.decls.classes.has(go)) return true
    const declared = this.decls.interfaces.get(go)
    if (declared) return indexOnly(declared) !== undefined
    const alias = this.decls.aliases.get(go)
    if (!alias || stringLiterals(alias.type)) return false
    const target = this.track('', alias.typeParameters, () => this.type(alias.type))
    return this.nilable(target.go)
  }

  optional(go: string): string {
    return this.nilable(go) ? go : `*${go}`
  }

  type(node: ts.TypeNode | undefined, name = ''): string {
    if (!node) throw new Error(`no Go mapping for untyped ${name}`)
    switch (node.kind) {
      case K.StringKeyword: return 'string'
      case K.BooleanKeyword: return 'bool'
      case K.NumberKeyword: return INT[name] ?? 'float64'
      case K.AnyKeyword: return 'any'
      case K.UnknownKeyword:
      case K.NeverKeyword:
      case K.ObjectKeyword: return this.lose(node, 'any')
      case K.ThisType: return this.self || this.lose(node, 'any')
    }
    if (ts.isParenthesizedTypeNode(node)) return this.type(node.type, name)
    if (ts.isArrayTypeNode(node)) return `[]${this.type(node.elementType, name)}`
    if (ts.isUnionTypeNode(node)) return this.union(node, name)
    if (ts.isFunctionTypeNode(node)) return `func${this.signature(node)}`
    if (ts.isTypeReferenceNode(node)) return this.reference(node, name)
    if (ts.isLiteralTypeNode(node)) {
      if (ts.isStringLiteral(node.literal)) return this.lose(node, 'string')
      if (node.literal.kind === K.TrueKeyword || node.literal.kind === K.FalseKeyword) return this.lose(node, 'bool')
    }
    if (ts.isTemplateLiteralTypeNode(node)) return this.lose(node, 'string')
    if (ts.isTupleTypeNode(node)) return this.tuple(node)
    if (ts.isTypeLiteralNode(node) && !this.options.strict) {
      const index = indexOnly(node)
      return index ? this.indexMap(index) : `struct {\n${this.fields(node.members).join('\n')}\n}`
    }
    if (ts.isTypeOperatorNode(node) && node.operator === K.KeyOfKeyword) return this.lose(node, 'string')
    if (ts.isIndexedAccessTypeNode(node) || ts.isTypeQueryNode(node) || ts.isConstructorTypeNode(node)) {
      return this.lose(node, 'any')
    }
    throw unmapped(node)
  }

  private union(node: ts.UnionTypeNode, name: string): string {
    const rest = node.types.filter((t) => !isNullish(t))
    const absent = rest.length < node.types.length
    if (rest.length && rest.every((t) => t.kind === K.StringKeyword || isStringLiteral(t))) {
      if (rest.some(isStringLiteral)) this.lossy = true
      return absent ? '*string' : 'string'
    }
    if (rest.length === 1) return this.optional(this.type(rest[0], name))
    return this.lose(node, 'any')
  }

  private tuple(node: ts.TupleTypeNode): string {
    const parts = new Set(node.elements.map((e) => (ts.isRestTypeNode(e) ? '...' : this.type(e))))
    const [only] = parts
    if (parts.size === 1 && only !== '...') return `[${node.elements.length}]${only}`
    return this.lose(node, '[]any')
  }

  private reference(node: ts.TypeReferenceNode, name: string): string {
    const ref = node.typeName.getText()
    const args = node.typeArguments ?? []
    const scope = this.typeParams.findLast((s) => s.has(ref))
    if (scope) {
      const constraint = scope.get(ref)
      return this.lose(node, constraint ? this.type(constraint) : 'any')
    }
    if (ref === 'ArrayBuffer') return '[]byte'
    if (ref === 'Array' && args.length === 1) return `[]${this.type(args[0], name)}`
    if (ref === 'Record' && args.length === 2) return `map[${this.type(args[0])}]${this.type(args[1], name)}`
    if (this.options.strict && args.length) throw unmapped(node)
    if (ref === 'Promise') return this.options.strict ? this.lose(node, 'any') : `func() ${this.result(node)}`

    let go: string | undefined
    if (EXTERNAL.includes(ref)) go = this.options.strict ? undefined : ref
    else if (this.decls.classes.has(ref)) go = this.options.classType(ref)
    else if (this.decls.interfaces.has(ref)) {
      this.referenced.add(ref)
      go = ref
    } else if (!this.options.strict && (this.decls.aliases.has(ref) || this.decls.enums.has(ref))) go = ref
    else go = this.expandSequenceAlias(ref, name)
    if (!go) throw unmapped(node)
    return args.length ? this.lose(node, go) : go
  }

  private expandSequenceAlias(ref: string, name: string): string | undefined {
    const type = this.decls.aliases.get(ref)?.type
    return type && (ts.isArrayTypeNode(type) || ts.isTupleTypeNode(type)) ? this.type(type, name) : undefined
  }

  param(p: ts.ParameterDeclaration): { name: string; type: string } {
    if (!ts.isIdentifier(p.name)) throw unmapped(p)
    const type = this.type(p.type, p.name.text)
    const name = GO_KEYWORDS.has(p.name.text) ? `${p.name.text}_` : p.name.text
    if (p.dotDotDotToken) {
      if (this.options.strict || !type.startsWith('[]')) throw unmapped(p)
      return { name, type: `...${type.slice(2)}` }
    }
    return { name, type: isOptional(p) ? this.optional(type) : type }
  }

  result(node: ts.TypeNode | undefined): string {
    if (!node) throw new Error('no Go mapping for a missing return type')
    if (node.kind === K.VoidKeyword) return ''
    if (ts.isTypePredicateNode(node)) return this.lose(node, 'bool')
    if (ts.isTypeReferenceNode(node) && node.typeName.getText() === 'Promise') {
      const inner = node.typeArguments![0]!
      return inner.kind === K.VoidKeyword ? 'error' : `(${this.type(inner)}, error)`
    }
    return this.type(node)
  }

  signature(node: Callable, returns?: string): string {
    const params = node.parameters
      .filter((p) => p.name.getText() !== 'this')
      .map((p) => this.param(p))
      .map(({ name, type }) => (ts.isFunctionTypeNode(node) ? type : `${name} ${type}`))
    return `(${params.join(', ')}) ${returns ?? this.result(node.type)}`.trimEnd()
  }

  indexMap(index: ts.IndexSignatureDeclaration): string {
    return `map[${this.type(index.parameters[0]!.type)}]${this.type(index.type)}`
  }

  fields(members: ts.NodeArray<ts.TypeElement>): string[] {
    return groupMembers(members).flatMap(([name, group]) =>
      group.map((m, i) => {
        const field = overloadName(name, group, i)
        const { go, lossy } = this.track(this.self, (m as ts.MethodSignature).typeParameters, () => {
          if (ts.isPropertySignature(m)) {
            const type = this.type(m.type, name)
            return `${field} ${isOptional(m) ? this.optional(type) : type}`
          }
          if (this.options.strict) throw unmapped(m)
          if (ts.isGetAccessorDeclaration(m)) return `${field} ${this.type(m.type, name)}`
          if (ts.isMethodSignature(m) || ts.isCallSignatureDeclaration(m)) return `${field} func${this.signature(m)}`
          if (ts.isIndexSignatureDeclaration(m)) return `${field} ${this.indexMap(m)}`
          throw unmapped(m)
        })
        return line(go, lossy && !this.options.strict, m)
      }),
    )
  }
}

export function line(go: string, lossy: boolean, node: ts.Node): string {
  return lossy ? `\t// TypeScript: ${tsText(node)}\n\t${go}` : `\t${go}`
}

export function indexOnly(node: ts.InterfaceDeclaration | ts.TypeLiteralNode) {
  const [only] = node.members
  const extended = ts.isInterfaceDeclaration(node) && node.heritageClauses
  return node.members.length === 1 && !extended && ts.isIndexSignatureDeclaration(only!) ? only : undefined
}

export function groupMembers<T extends ts.ClassElement | ts.TypeElement>(members: Iterable<T>): [string, T[]][] {
  const groups = new Map<string, T[]>()
  for (const m of members) {
    const name = ts.isCallSignatureDeclaration(m) ? 'call'
      : ts.isIndexSignatureDeclaration(m) ? 'index'
      : ts.isConstructorDeclaration(m) ? 'new'
      : memberName(m)
    groups.set(name, [...(groups.get(name) ?? []), m])
  }
  return [...groups]
}

export function overloadName(name: string, group: readonly ts.Node[], i: number): string {
  if (group.length === 1) return exported(name)
  const events = group.map((m) => (m as ts.MethodDeclaration).parameters?.[0]?.type)
  if (events.every((t) => t && isStringLiteral(t))) {
    return exported(name) + pascal((events[i] as StringLiteralType).literal.text)
  }
  return i === 0 ? exported(name) : `${exported(name)}${i + 1}`
}

export function pascal(text: string): string {
  return text.split(/[^a-zA-Z0-9]+/).filter(Boolean).map(exported).join('')
}
