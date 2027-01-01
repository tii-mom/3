import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { PublicProduct } from '@/api/publicShop'
import PlanCard from '../PlanCard.vue'

const product: PublicProduct = {
  id: 1, name: 'GPT 充值', category: 'gpt_topup', description: '', image_url: '',
  product_type: 'account', price_cny_minor: 10000, original_price_cny_minor: 0,
  sold_count: 127, fulfillment_mode: 'manual', delivery_form_hint: '',
  badge_text: '', spec_label: '', highlight: false, gallery: [], sort_order: 0
}

describe('PlanCard sales visibility', () => {
  it('omits sales and empty metadata on the homepage, including for signed-in visitors', () => {
    const card = mount(PlanCard, { props: { product, showCommission: true } })
    expect(card.text()).not.toContain('已售')
    expect(card.find('.tier-card__meta').exists()).toBe(false)
  })

  it('keeps the original price and out-of-stock state without showing sales', () => {
    const card = mount(PlanCard, {
      props: { product: { ...product, original_price_cny_minor: 12000, stock_quantity: 0 } }
    })
    expect(card.get('.tier-card__meta').text()).toContain('原价 ¥120')
    expect(card.text()).not.toContain('已售')
    expect(card.get('button').text()).toContain('暂时缺货')
    expect(card.get('button').element.disabled).toBe(true)
  })

  it('still displays positive sales when the standalone shop opts in', async () => {
    const card = mount(PlanCard, { props: { product, showSoldCount: true } })
    expect(card.text()).toContain('已售 127 份')
    await card.setProps({ product: { ...product, sold_count: 0 } })
    expect(card.find('.tier-card__meta').exists()).toBe(false)
  })
})
