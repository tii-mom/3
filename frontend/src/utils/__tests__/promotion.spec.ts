import { describe, expect, it } from 'vitest'
import {
  buildProductPromotionLink,
  commissionAmountMinor,
  formatCommissionAmount
} from '../promotion'

describe('commissionAmountMinor', () => {
  it('按 bps 折算到分，并向下取整', () => {
    // ¥1475.00 × 10% = ¥147.50
    expect(commissionAmountMinor(147500, 1000)).toBe(14750)
    // ¥139.00 × 15% = ¥20.85
    expect(commissionAmountMinor(13900, 1500)).toBe(2085)
  })

  it('除不尽时四舍五入到分，与后台结算口径一致', () => {
    // ¥9.99 × 3% = 29.97 分 → 30 分（后台 issueCommissionTx 同样是 +0.5 取整）
    expect(commissionAmountMinor(999, 300)).toBe(30)
    // ¥1.00 × 3% = 3 分，无小数
    expect(commissionAmountMinor(100, 300)).toBe(3)
  })

  it('0 或负的佣金比例、非正价格一律为 0', () => {
    expect(commissionAmountMinor(147500, 0)).toBe(0)
    expect(commissionAmountMinor(147500, -100)).toBe(0)
    expect(commissionAmountMinor(0, 1000)).toBe(0)
    expect(commissionAmountMinor(-100, 1000)).toBe(0)
  })

  it('bps 超过 10000 时按 100% 封顶', () => {
    expect(commissionAmountMinor(10000, 20000)).toBe(10000)
  })

  it('NaN / Infinity 不产生 NaN 金额', () => {
    expect(commissionAmountMinor(Number.NaN, 1000)).toBe(0)
    expect(commissionAmountMinor(10000, Number.POSITIVE_INFINITY)).toBe(0)
  })
})

describe('formatCommissionAmount', () => {
  it('整数金额不带小数位', () => {
    expect(formatCommissionAmount(150000, 1000)).toBe('150')
  })

  it('非整数保留两位并去掉末尾 0', () => {
    // ¥147.50 → "147.5"
    expect(formatCommissionAmount(147500, 1000)).toBe('147.5')
    // ¥20.85 → "20.85"
    expect(formatCommissionAmount(13900, 1500)).toBe('20.85')
  })

  it('不足一元时也能正确展示', () => {
    expect(formatCommissionAmount(999, 300)).toBe('0.3')
  })
})

describe('buildProductPromotionLink', () => {
  const product = { id: 21, category: 'gpt_topup', price_cny_minor: 13900, commission_bps: 1000 }

  it('指向免登录的公开商品页并带上推广码', () => {
    expect(buildProductPromotionLink(product, 'AFF123', 'https://3api.shop')).toBe(
      'https://3api.shop/p/gpt_topup-21?aff=AFF123'
    )
  })

  it('不再指向需要登录的 /shop', () => {
    const link = buildProductPromotionLink(product, 'AFF123', 'https://3api.shop')
    expect(link).not.toContain('/shop?')
  })

  it('缺类目时回落 other，链接仍然可用', () => {
    expect(
      buildProductPromotionLink({ ...product, category: null }, 'AFF123', 'https://3api.shop')
    ).toBe('https://3api.shop/p/other-21?aff=AFF123')
  })

  it('缺推广码或 origin 时返回空串', () => {
    expect(buildProductPromotionLink(product, '', 'https://3api.shop')).toBe('')
    expect(buildProductPromotionLink(product, '   ', 'https://3api.shop')).toBe('')
    expect(buildProductPromotionLink(product, 'AFF123', '')).toBe('')
  })

  it('推广码做 URL 编码，不破坏查询串', () => {
    expect(buildProductPromotionLink(product, 'A&B', 'https://3api.shop')).toBe(
      'https://3api.shop/p/gpt_topup-21?aff=A%26B'
    )
  })
})
