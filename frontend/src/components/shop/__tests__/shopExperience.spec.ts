import { describe, expect, it } from 'vitest'
import { beginShopLogin, takeShopLogin } from '../checkoutLogin'
import { deliveryProgress } from '../delivery'
import { usdLabel } from '../usdReference'

describe('display-only references and fulfillment', () => {
  it('discards old, future, invalid or missing rates', () => {
    const rate = { date: '2026-12-20', usd_per_cny: 0.14 }
    const now = Date.parse(rate.date)
    expect(usdLabel(5500, rate, now)).toBe('≈ US$7.70')
    expect(usdLabel(5500, null, now)).toBe('')
    expect(usdLabel(5500, rate, now - 1)).toBe('')
    expect(usdLabel(5500, rate, now + 5 * 86400000)).toBe('')
    expect(usdLabel(5500, { ...rate, usd_per_cny: NaN }, now)).toBe('')
  })
  it('distinguishes receipt, action required and actual grant', () => {
    expect(deliveryProgress('paid', 'pending', 'platform_usd_balance')).toContain('等待自动发放')
    expect(deliveryProgress('fulfilled', 'fulfilled', 'platform_usd_balance')).toBe('已自动发放')
    expect(deliveryProgress('paid', 'pending', 'virtual', 'account_delivery')).toContain('待提交')
    expect(deliveryProgress('paid', 'pending', 'virtual', 'account_delivery', true)).toContain('等待人工')
    expect(deliveryProgress('refunded', 'fulfilled', 'virtual')).toBe('')
  })
  it('rejects copied, altered and cancelled login intents', () => {
    const url = '/shop?product=1&method=a9&buy=1'
    expect(takeShopLogin(url)).toBe(false)
    beginShopLogin(url)
    expect(takeShopLogin(url + '1')).toBe(false)
    expect(takeShopLogin(url)).toBe(false)
    beginShopLogin(url)?.()
    expect(takeShopLogin(url)).toBe(false)
  })
})
