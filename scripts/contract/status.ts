import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

export type Status = 'implemented' | 'planned' | 'needs-obsidian'

export interface Mapping {
  ts: string
  go: string
  symbol?: string // the Go expression to check, when it is not the default for the Member
}

export interface MemberStatus {
  status: Status
  reason?: string // required for needs-obsidian
  windowTypeReason?: string // required when a Window type appears and status is not needs-obsidian
  mapping?: Mapping
}

export interface ClassStatus {
  status?: Status // applies to every Member; exclusive with members
  reason?: string
  goType?: string // 'vault.Vault'; required once a Member is implemented
  kind?: 'service' | 'data' // service: methods, checked as an interface. data: struct fields
  members?: Record<string, MemberStatus> // statics are keyed 'static mkdir'
}

// Every file in scripts/contract/status/ holds part of a Contract. Loading merges them.
export interface Contract {
  obsidian: string // the accepted version
  classes: Record<string, ClassStatus> // classes, and interfaces with methods such as DataAdapter
  functions: Record<string, MemberStatus>
  values: Record<string, MemberStatus>
}

export type Problem = 'no-status' | 'no-reason' | 'window-type' | 'removed-upstream' | 'stale-mapping'

export interface Undecided {
  member: string // 'FileManager.trashFile'
  ts: string
  problem: Problem
}

export function loadContract(dir: string): Contract {
  const contract: Contract = { obsidian: '', classes: {}, functions: {}, values: {} }
  const seen = new Set<string>()
  for (const file of readdirSync(dir).filter((f) => f.endsWith('.json')).sort()) {
    const part: Partial<Contract> = JSON.parse(readFileSync(join(dir, file), 'utf8'))
    if (part.obsidian) contract.obsidian = part.obsidian
    for (const section of ['classes', 'functions', 'values'] as const) {
      for (const [name, status] of Object.entries(part[section] ?? {})) {
        if (seen.has(name)) throw new Error(`${name}: in two status files`)
        seen.add(name)
        Object.assign(contract[section], { [name]: status })
      }
    }
  }
  for (const [name, { status, members, goType }] of Object.entries(contract.classes)) {
    if (status && members) throw new Error(`${name}: has both status and members`)
    const implemented = status === 'implemented' || Object.values(members ?? {}).some((m) => m.status === 'implemented')
    if (implemented && !goType) throw new Error(`${name}: implemented without goType`)
  }
  return contract
}
