import { expect, test } from 'bun:test'
import { notice } from './notice'

const registry = (version: unknown, status = 200) => async () => Response.json({ version }, { status })

test('names both versions and the compare command when behind', async () => {
  const line = await notice('1.9.0', registry('1.10.0'))
  expect(line).toContain('1.9.0')
  expect(line).toContain('1.10.0')
  expect(line).toContain('bun run upgrade:check')
})

test.each([
  ['current', registry('1.9.0')],
  ['ahead of latest', registry('1.8.0')],
  ['offline', () => Promise.reject(new Error('offline'))],
  ['refused', registry('1.10.0', 500)],
  ['missing a version', registry(undefined)],
])('says nothing when %s', async (_, get) => {
  expect(await notice('1.9.0', get)).toBeUndefined()
})
