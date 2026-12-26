import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildResellerProductSettingPayload,
  getResellerPricingModeLabelKey,
  isResellerProductSettingDetail,
  normalizeResellerProductSettingsPagination,
  normalizeResellerProductSettingForm,
  summarizeEffectivePrice,
  summarizeSupplyPrice,
  validateResellerDefaultMarkup,
  validateSupplyMarkup,
} from '../src/utils/resellerProductSettings.ts'

test('default supply distinguishes removal from a grant at cost and enforces its own cap', () => {
  assert.deepEqual(validateSupplyMarkup('  '), { ok: true, value: '' })
  assert.deepEqual(validateSupplyMarkup('0'), { ok: true, value: '0' })
  assert.deepEqual(validateSupplyMarkup(' 10000.00 '), { ok: true, value: '10000.00' })
  for (const invalid of ['10000.01', '-1', '0.001', '1e2']) {
    assert.equal(validateSupplyMarkup(invalid).ok, false)
  }
})

test('pricing mode label keys are stable', () => {
  assert.equal(getResellerPricingModeLabelKey('inherit'), 'inherit')
  assert.equal(getResellerPricingModeLabelKey('markup_percent'), 'markupPercent')
  assert.equal(getResellerPricingModeLabelKey('fixed_markup'), 'fixedMarkup')
  assert.equal(getResellerPricingModeLabelKey('fixed_price'), 'fixedPrice')
  assert.equal(getResellerPricingModeLabelKey('bad'), 'unknown')
})

test('form normalization defaults money fields and listed state', () => {
  assert.deepEqual(normalizeResellerProductSettingForm({ sku_id: 3 }), {
    sku_id: 3,
    is_listed: true,
    pricing_mode: 'inherit',
    markup_percent: '0.00',
    fixed_markup_amount: '0.00',
    fixed_price_amount: '0.00',
    sort_order: 0,
  })
})

test('payload builder trims empty rows by explicit sku scope', () => {
  const payload = buildResellerProductSettingPayload([
    { sku_id: 0, is_listed: true, pricing_mode: 'markup_percent', markup_percent: ' 12.50 ', fixed_markup_amount: '', fixed_price_amount: '', sort_order: 0 },
  ])
  assert.deepEqual(payload, {
    settings: [
      { sku_id: 0, is_listed: true, pricing_mode: 'markup_percent', markup_percent: '12.50', fixed_markup_amount: '0.00', fixed_price_amount: '0.00', sort_order: 0 },
    ],
  })
})

test('effective price summary prefers explicit effective price', () => {
  assert.equal(summarizeEffectivePrice({ effective_price_amount: '128.00', pricing_mode: 'fixed_price' }), '128.00')
  assert.equal(summarizeEffectivePrice(null), '-')
})

test('supply range uses only listed SKU prices and handles inherited prices', () => {
  assert.equal(summarizeSupplyPrice([], '100.00'), '100.00')
  assert.equal(summarizeSupplyPrice([
    { base_price_amount: '115.00' },
    { base_price_amount: '80.00' },
    { base_price_amount: '40.00', setting: { is_listed: false } },
  ], '100.00'), '80.00 - 115.00')
})

test('reset response is not treated as product setting detail', () => {
  assert.equal(isResellerProductSettingDetail({ deleted: true }), false)
  assert.equal(
    isResellerProductSettingDetail({
      product: { id: 9, title: { 'zh-CN': '商品' }, slug: 'demo', price_amount: '10.00', is_active: true },
      skus: [],
    }),
    true,
  )
})

test('product settings pagination normalizes API pagination payloads', () => {
  assert.deepEqual(
    normalizeResellerProductSettingsPagination({ page: '2', page_size: '30', total: '61', total_page: '3' }),
    { page: 2, page_size: 30, total: 61, total_page: 3 },
  )
  assert.deepEqual(
    normalizeResellerProductSettingsPagination(null, { page: 4, page_size: 20, total: 80, total_page: 4 }),
    { page: 4, page_size: 20, total: 80, total_page: 4 },
  )
})

test('default markup validation enforces format and max cap', () => {
  assert.deepEqual(validateResellerDefaultMarkup('0', '25.00'), { ok: true, value: '0' })
  assert.deepEqual(validateResellerDefaultMarkup(0, '25.00'), { ok: true, value: '0' })
  assert.deepEqual(validateResellerDefaultMarkup(' 12.5 ', '25.00'), { ok: true, value: '12.5' })
  assert.deepEqual(validateResellerDefaultMarkup('25.00', '25.00'), { ok: true, value: '25.00' })
  assert.deepEqual(validateResellerDefaultMarkup('42.75', '0.00'), { ok: true, value: '42.75' })
  assert.deepEqual(validateResellerDefaultMarkup('99999999.99', ''), { ok: true, value: '99999999.99' })

  assert.deepEqual(validateResellerDefaultMarkup('25.01', '25.00'), { ok: false, errorKey: 'exceeded' })

  for (const bad of ['-1', '2.123', '1e3', '100000000', '', 'abc']) {
    assert.deepEqual(validateResellerDefaultMarkup(bad, '25.00'), { ok: false, errorKey: 'invalid' })
  }
})
