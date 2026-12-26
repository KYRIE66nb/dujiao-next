import test from 'node:test'
import assert from 'node:assert/strict'
import { filterVisiblePersonalSections, resolveTenantMode } from '../src/utils/tenantFeature.ts'

const sections = [
  { key: 'overview' },
  { key: 'orders' },
  { key: 'affiliate' },
  { key: 'reseller' },
  { key: 'wallet' },
]

test('main site exposes affiliate entry and reseller console for reseller owners', () => {
  const visible = filterVisiblePersonalSections(sections, {
    mode: 'main',
    canAccessResellerConsole: true,
  })
  assert.deepEqual(visible.map((item) => item.key), ['overview', 'orders', 'affiliate', 'reseller', 'wallet'])
})

test('reseller subsite hides affiliate entry', () => {
  const visible = filterVisiblePersonalSections(sections, {
    mode: 'reseller',
    canAccessResellerConsole: false,
  })
  assert.deepEqual(visible.map((item) => item.key), ['overview', 'orders', 'wallet'])
})

test('independent accounts need enrollment visibility and never gain main site tools', () => {
  const items = [...sections, { key: 'api' }]
  const store = { mode: 'reseller', canAccessResellerConsole: true } as const
  assert.deepEqual(filterVisiblePersonalSections(items, store).map(item => item.key), ['overview', 'orders', 'wallet'])
  assert.deepEqual(
    filterVisiblePersonalSections(items, { ...store, canApplyAtStore: true }).map(item => item.key),
    ['overview', 'orders', 'reseller', 'wallet'],
  )
  assert.deepEqual(
    filterVisiblePersonalSections(items, { ...store, mode: 'main' }).map(item => item.key),
    ['overview', 'orders', 'affiliate', 'reseller', 'wallet', 'api'],
  )
})

test('a recruiting storefront offers only the reseller application entry', () => {
  const visible = filterVisiblePersonalSections(sections, {
    mode: 'reseller',
    canAccessResellerConsole: false,
    canApplyAtStore: true,
  })
  assert.deepEqual(visible.map(item => item.key), ['overview', 'orders', 'reseller', 'wallet'])
})

test('non-reseller users never see the reseller console entry', () => {
  const visible = filterVisiblePersonalSections(sections, {
    mode: 'main',
    canAccessResellerConsole: false,
  })
  assert.equal(visible.some((item) => item.key === 'reseller'), false)
  assert.equal(visible.some((item) => item.key === 'affiliate'), true)
})

test('missing or unrecognized tenant config grants no main-site tools', () => {
  const items = [...sections, { key: 'api' }]
  for (const raw of [null, undefined, '', 'unrecognized', ['main']]) {
    const mode = resolveTenantMode(raw)
    assert.equal(mode, 'unknown')
    const visible = filterVisiblePersonalSections(items, { mode, canAccessResellerConsole: false })
    assert.deepEqual(visible.map(item => item.key), ['overview', 'orders', 'wallet'])
  }
  assert.equal(resolveTenantMode('main'), 'main')
  assert.equal(resolveTenantMode('reseller'), 'reseller')
})
