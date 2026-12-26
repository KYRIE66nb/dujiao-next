import { expect, test } from 'vitest'
import { supplyForm, supplyPayload } from './resellerSupply'

test('round-trips profile pricing and clears only the edited fields', () => {
  const saved = { supply_price: '80', minimum_price: '88.99', overrides: [{ reseller_id: 7, price: '73.25' }] }
  const form = supplyForm(saved)
  expect(supplyPayload(form, 60, 'invalid', 'duplicate')).toEqual(saved)
  form.supply = ''
  form.overrides.splice(0)
  expect(JSON.parse(JSON.stringify(supplyPayload(form, 60, 'invalid', 'duplicate')))).toEqual({ minimum_price: '88.99', overrides: [] })
  expect(saved.overrides).toHaveLength(1)
})

test('rejects losses, invalid amounts and ambiguous reseller overrides', () => {
  const form = supplyForm()
  const payload = () => supplyPayload(form, 60, 'invalid', 'duplicate')
  for (const value of ['-1', '0', '59.99', '72.123', 'abc']) {
    form.supply = value
    expect(payload).toThrow('invalid')
  }
  form.supply = '80'
  form.overrides.push({ reseller: '7', price: '75' }, { reseller: '07', price: '78' })
  expect(payload).toThrow('duplicate')
})
