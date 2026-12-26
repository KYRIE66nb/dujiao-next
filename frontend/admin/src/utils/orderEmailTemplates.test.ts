import { describe, expect, it } from 'vitest'
import { orderEmailSceneKeys, previewResellerEmail, resellerExamples } from './orderEmailTemplates'

describe('order email scenes', () => {
  it('previews reseller amounts and flags unsupported or malformed placeholders', () => {
    expect(previewResellerEmail('{{domain}} +{{ profit_amount }} {{currency}}', resellerExamples.reseller_paid))
      .toEqual({ rendered: 'demo.example.com +25.00 CNY', invalid: false })
    expect(previewResellerEmail('{{refund_amount}} / -{{deduction}}', resellerExamples.reseller_refund))
      .toEqual({ rendered: '50.00 / -12.50', invalid: false })
    for (const text of ['{{fulfillment_info}}', '{{refund_amount}}', '{{profit_amount}', '{{constructor}}', ' ']) {
      expect(previewResellerEmail(text, resellerExamples.reseller_paid).invalid).toBe(true)
    }
  })

  it('does not define canceled while retaining actionable refund notifications', () => {
    expect(orderEmailSceneKeys).not.toContain('canceled')
    expect(orderEmailSceneKeys).toContain('refunded')
    expect(orderEmailSceneKeys).toContain('partially_refunded')
  })
})
