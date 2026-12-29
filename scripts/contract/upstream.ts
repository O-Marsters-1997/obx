import ts from 'typescript'
import {
  Converter, type Declarations, EXTERNAL, exported, groupMembers, indexOnly, line, overloadName,
  pascal, stringLiterals, tsText, unmapped,
} from './convert'

const isStatic = (m: ts.ClassElement) =>
  ts.isConstructorDeclaration(m) ||
  (ts.canHaveModifiers(m) && !!ts.getModifiers(m)?.some((x) => x.kind === ts.SyntaxKind.StaticKeyword))

export function upstreamGo(decls: Declarations): { go: string; errors: string[] } {
  const errors: string[] = []
  const convert = new Converter(decls, { strict: false, classType: (name) => name })
  const attempt = (label: string, fn: () => string) => {
    try {
      return fn()
    } catch (err) {
      errors.push(`${label}: ${(err as Error).message}`)
      return ''
    }
  }

  const member = (owner: string, name: string, m: ts.ClassElement) => {
    if (ts.isConstructorDeclaration(m)) return `${name}${convert.signature(m, owner)}`
    if (ts.isMethodDeclaration(m)) return `${name}${convert.signature(m)}`
    if (ts.isPropertyDeclaration(m)) {
      const type = convert.type(m.type, m.name.getText())
      return `${name}() ${m.questionToken ? convert.optional(type) : type}`
    }
    if (ts.isGetAccessorDeclaration(m)) return `${name}() ${convert.type(m.type, m.name.getText())}`
    throw unmapped(m)
  }

  const inherited = (node: ts.ClassDeclaration): Set<string> => {
    const above = decls.classes.get(superclass(node)?.expression.getText() ?? '')
    if (!above) return new Set()
    const names = groupMembers(above.members.filter((m) => !isStatic(m)))
      .flatMap(([name, group]) => group.map((_, i) => overloadName(name, group, i)))
    return new Set([...names, ...inherited(above)])
  }

  const classBlock = (name: string, node: ts.ClassDeclaration) => {
    const above = inherited(node)
    const lines = (members: ts.ClassElement[], hidden: Set<string>) =>
      groupMembers(members).flatMap(([key, group]) =>
        group.map((m, i) => {
          const goName = overloadName(key, group, i)
          if (hidden.has(goName)) return `\t// Overrides: ${tsText(m)}`
          return attempt(`${name}.${key}`, () => {
            const params = [...(node.typeParameters ?? []), ...((m as ts.MethodDeclaration).typeParameters ?? [])]
            const { go, lossy } = convert.track(name, params, () => member(name, goName, m))
            return line(go, lossy, m)
          })
        }),
      )
    const parent = superclass(node)
    if (parent && !decls.classes.has(parent.expression.getText())) throw unmapped(parent)
    const body = [
      ...(parent ? [`\t${parent.expression.getText()}`] : []),
      ...lines(node.members.filter((m) => !isStatic(m)), above),
    ]
    const statics = lines(node.members.filter(isStatic), new Set())
    const out = `${head(node)}type ${name} interface {\n${body.join('\n')}\n}\n`
    return statics.length ? `${out}\ntype ${name}Static interface {\n${statics.join('\n')}\n}\n` : out
  }

  const interfaceBlock = (name: string, node: ts.InterfaceDeclaration) =>
    convert.track(name, node.typeParameters, () => {
      const index = indexOnly(node)
      if (index) return `type ${name} ${convert.indexMap(index)}\n`
      const embeds = (node.heritageClauses ?? []).flatMap((h) => [...h.types]).map((p) => {
        const parent = p.expression.getText()
        if (parent === 'Promise') return `\tAwait func() (${convert.type(p.typeArguments![0])}, error)`
        if (!decls.interfaces.has(parent) && !decls.classes.has(parent)) throw unmapped(p)
        return `\t${parent}`
      })
      return `${head(node)}type ${name} struct {\n${[...embeds, ...convert.fields(node.members)].join('\n')}\n}\n`
    }).go

  const aliasBlock = (name: string, node: ts.TypeAliasDeclaration) => {
    const literals = stringLiterals(node.type)
    if (literals) {
      const consts = literals.map((l) => `\t${name}${pascal(l)} ${name} = ${JSON.stringify(l)}`)
      return `type ${name} string\n\nconst (\n${consts.join('\n')}\n)\n`
    }
    const { go, lossy } = convert.track(name, node.typeParameters, () => convert.type(node.type))
    return `${lossy ? `// TypeScript: ${tsText(node.type)}\n` : ''}type ${name} ${go}\n`
  }

  const enumBlock = (name: string, node: ts.EnumDeclaration) => {
    if (node.members.length) throw unmapped(node)
    return `type ${name} int\n`
  }

  const each = <T>(from: Map<string, T>, fn: (name: string, node: T) => string) =>
    [...from]
      .sort(([a], [b]) => (a < b ? -1 : 1))
      .map(([name, node]) => attempt(name, () => fn(name, node)))

  const functions = each(decls.functions, (name, node) => {
    const { go, lossy } = convert.track('', node.typeParameters, () => `${exported(name)}${convert.signature(node)}`)
    return line(go, lossy, node)
  })
  const variables = each(decls.variables, (name, node) => {
    const { go, lossy } = convert.track('', undefined, () => `${exported(name)}() ${convert.type(node.type)}`)
    return line(go, lossy, node)
  })

  const external = EXTERNAL.map((n) => `\t${n} any`).join('\n')
  const blocks = [
    `// Browser and editor types that Obsidian refers to but does not declare.\ntype (\n${external}\n)\n`,
    `// Module holds Obsidian's top-level functions and values.\ntype Module interface {\n${[...functions, ...variables].join('\n')}\n}\n`,
    ...each(decls.classes, classBlock),
    ...each(decls.interfaces, interfaceBlock),
    ...each(decls.aliases, aliasBlock),
    ...each(decls.enums, enumBlock),
  ]
  return { go: blocks.join('\n'), errors }
}

function superclass(node: ts.ClassDeclaration): ts.ExpressionWithTypeArguments | undefined {
  return node.heritageClauses?.find((h) => h.token === ts.SyntaxKind.ExtendsKeyword)?.types[0]
}

function head(node: ts.ClassDeclaration | ts.InterfaceDeclaration): string {
  const heritage = node.heritageClauses ?? []
  if (!node.typeParameters && !heritage.some((h) => h.token === ts.SyntaxKind.ImplementsKeyword)) return ''
  const generics = node.typeParameters ? `<${node.typeParameters.map(tsText).join(', ')}>` : ''
  return `${['// TypeScript:', node.name!.text + generics, ...heritage.map(tsText)].join(' ')}\n`
}
