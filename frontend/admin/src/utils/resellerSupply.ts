import type { AdminResellerPricing } from '../api/types'

export const supplyForm = (saved?: AdminResellerPricing) => ({
  supply: saved?.supply_price ?? '',
  minimum: saved?.minimum_price ?? '',
  overrides: (saved?.overrides ?? []).map(row => ({
    reseller: String(row.reseller_id),
    price: row.price,
  })),
})

export type SupplyForm = ReturnType<typeof supplyForm>

export function supplyPayload(form: SupplyForm, cost: number, invalid: string, duplicate: string): AdminResellerPricing {
  const amount = (value: string, minimum = 0) => {
    const text = String(value).trim()
    if (!/^\d{1,18}(?:\.\d{1,2})?$/.test(text) || Number(text) <= 0 || Number(text) < minimum) {
      throw new Error(invalid)
    }
    return text
  }
  const seen = new Set<number>()
  return {
    supply_price: form.supply === '' ? undefined : amount(form.supply, cost),
    minimum_price: form.minimum === '' ? undefined : amount(form.minimum),
    overrides: form.overrides.map(row => {
      const id = Number(row.reseller)
      if (!Number.isSafeInteger(id) || id <= 0) throw new Error(invalid)
      if (seen.has(id)) throw new Error(duplicate)
      seen.add(id)
      return { reseller_id: id, price: amount(row.price, cost) }
    }),
  }
}
