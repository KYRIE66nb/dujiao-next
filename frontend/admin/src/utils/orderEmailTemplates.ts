export const resellerEmailSceneKeys = ['reseller_paid', 'reseller_refund'] as const
export type ResellerEmailScene = (typeof resellerEmailSceneKeys)[number]

export const orderEmailSceneKeys = [
  'default',
  'paid',
  'delivered',
  'delivered_with_content',
  'refunded',
  'partially_refunded',
  ...resellerEmailSceneKeys,
] as const

export type OrderEmailScene = (typeof orderEmailSceneKeys)[number]
export type OrderEmailSceneTemplate = Record<'zh-CN' | 'zh-TW' | 'en-US', { subject: string; body: string }>

const common = { domain: 'demo.example.com', order_no: 'DJ202612250001', currency: 'CNY' }
export const resellerExamples: Record<ResellerEmailScene, Record<string, string>> = {
  reseller_paid: { ...common, amount: '100.00', base_amount: '75.00', profit_amount: '25.00', available_at: '2026-12-26 12:00:00 +08:00' },
  reseller_refund: { ...common, refund_amount: '50.00', deduction: '12.50' },
}

export function previewResellerEmail(text: string, values: Record<string, string>) {
  const rendered = text.trim().replace(/\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g, (token, key) =>
    Object.prototype.hasOwnProperty.call(values, key) ? (values[key] ?? token) : token,
  )
  return { rendered, invalid: !rendered || rendered.includes('{{') || rendered.includes('}}') }
}
