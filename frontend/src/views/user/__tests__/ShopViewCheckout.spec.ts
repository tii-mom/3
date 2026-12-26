import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { setSessionAccessToken } from '@/api/authSession'
import ShopView from '../ShopView.vue'

const api = vi.hoisted(() => ({
  createOrder: vi.fn(), myOrders: vi.fn(), walletBalance: vi.fn(), wallet: vi.fn(),
  listProducts: vi.fn(), listBanners: vi.fn(), cancelOrder: vi.fn(),
  getCheckoutInfo: vi.fn(), showToast: vi.fn(), bindWallet: vi.fn(),
  fetchPublicSettings: vi.fn()
}))
vi.mock('@/stores', () => ({ useAppStore: () => api }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), useRouter: () => ({}) }))
vi.mock('@/api/shop', () => ({ shopAPI: api, resolveShopAssetUrl: () => '' }))
vi.mock('@/api/publicShop', () => ({ publicShopAPI: { listCategories: async () => ({ data: [] }) } }))
vi.mock('@/api/payment', () => ({ paymentAPI: api }))
vi.mock('@/api/user', () => ({ default: { getAffiliateDetail: async () => null } }))
vi.mock('@/api/a9', () => ({ a9API: api, formatA9Raw: (value: number) => String(value / 1e9) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({}) }))
vi.mock('@/composables/useA9WalletAuth', async () => {
  const { ref } = await import('vue')
  return { useA9WalletAuth: () => ({ busy: ref(false), bindWallet: api.bindWallet }) }
})
const product = { id: 21, name: 'Fixture', price_cny_minor: 1000, price_a9_raw: 2e9, price_a9_available: true }
const wallet = { wallet_address: 'lab', network: 'testnet', wallet_raw: 'fixture' }
const invoice = {
  id: 12, shop_order_id: 34, order_type: 'shop', order_no: 'DEMO', amount_a9_raw: 2e9,
  network: 'testnet', payer_wallet_raw: 'fixture', status: 'pending', wallet_attempted: false
}
const order = {
  id: 34, product_id: 21, order_no: 'DEMO', snapshot_price_cny_minor: 1000,
  snapshot_name: 'Fixture', status: 'pending', a9_payment: invoice
}
const receipt = { data: { shop_order_id: 34, order_no: 'DEMO', a9_payment: invoice } }
const confirm = '[data-testid="confirm-shop-checkout"]'

async function openShop() {
  const view = shallowMount(ShopView, {
    global: {
      stubs: {
        AppLayout: { template: '<main><slot /></main>' },
        BaseDialog: { props: ['show'], template: '<div v-if="show" class="dialog"><slot /><slot name="footer" /></div>' },
        PlanCard: { props: ['product'], emits: ['select'], template: '<button id="buy" @click="$emit(\'select\', product)">buy</button>' },
        A9PaymentDialog: {
          props: ['show', 'invoice'],
          template: '<div v-if="show" id="payment">{{ invoice.order_no }}-{{ invoice.wallet_attempted }}</div>'
        }
      }
    }
  })
  await flushPromises()
  return view
}
beforeEach(() => {
  vi.resetAllMocks()
  setSessionAccessToken('fixture')
  api.listBanners.mockResolvedValue({ data: [] })
  api.listProducts.mockResolvedValue({ data: [product] })
  api.myOrders.mockResolvedValue({ data: { items: [] } })
  api.getCheckoutInfo.mockResolvedValue({ data: { methods: { alipay: { available: true } } } })
  api.walletBalance.mockResolvedValue({ data: { enabled: true, available_cny_minor: 200 } })
  api.wallet.mockResolvedValue({ data: { bound: true, wallet } })
  api.createOrder.mockResolvedValue(receipt)
})

describe('ShopView checkout', () => {
  it('requires binding before a wallet order and keeps the CNY rebate separate', async () => {
    api.wallet.mockResolvedValue({ data: { bound: false } })
    api.bindWallet.mockResolvedValue(wallet)
    const v = await openShop()
    await v.get('#buy').trigger('click')
    expect(v.text()).toContain('需支付¥8')
    await v.get('.dialog select').setValue('a9')
    expect(v.get(confirm).attributes('disabled')).toBeDefined()
    expect(api.createOrder).not.toHaveBeenCalled()
    await v.get('[data-testid="bind-a9-wallet-button"]').trigger('click')
    await flushPromises()
    await v.get(confirm).trigger('click')
    await flushPromises()
    expect(api.createOrder).toHaveBeenCalledWith(expect.objectContaining({ product_id: 21, payment_type: 'a9', use_wallet: false }))
    expect(v.get('#payment').text()).toBe('DEMO-false')
    v.unmount()
  })

  it.each(['lost', 'foreign', 'switched', 'wrong-wallet'])('does not issue a second order after %s', async (reason) => {
    const v = await openShop()
    api.createOrder.mockImplementationOnce(async () => {
      if (reason === 'lost') throw new Error('offline')
      if (reason === 'switched') setSessionAccessToken('another-session')
      if (reason === 'foreign') return { data: { ...receipt.data, shop_order_id: 98 } }
      if (reason === 'wrong-wallet') return { data: { ...receipt.data, a9_payment: { ...invoice, payer_wallet_raw: 'other' } } }
      return receipt
    })
    for (let attempt = 0; attempt < 2; attempt++) {
      await v.get('#buy').trigger('click')
      await v.get('.dialog select').setValue('a9')
      await v.get(confirm).trigger('click')
      await flushPromises()
      expect(v.find('#payment').exists()).toBe(false)
    }
    expect(api.createOrder).toHaveBeenCalledTimes(1)
    expect(api.showToast).toHaveBeenCalledWith('warning', expect.stringContaining('勿重复下单'), 5000)
    expect(api.myOrders).toHaveBeenCalledTimes(3)
    v.unmount()
  })

  it('shows an already closed order as query only', async () => {
    api.myOrders.mockResolvedValue({ data: { items: [{ ...order, status: 'cancelled' }] } })
    const v = await openShop()
    await v.findAll('button').find(button => button.text() === '查询 A9 订单')!.trigger('click')
    expect(v.get('#payment').text()).toBe('DEMO-true')
    expect(api.createOrder).not.toHaveBeenCalled()
    expect(api.cancelOrder).not.toHaveBeenCalled()
    v.unmount()
  })

  it('rejects an invoice for a different target', async () => {
    api.myOrders.mockResolvedValue({ data: { items: [{ ...order, a9_payment: { ...invoice, payment_order_id: 76 } }] } })
    const v = await openShop()
    await v.findAll('button').find(button => button.text() === '查询 A9 订单')!.trigger('click')
    expect(v.find('#payment').exists()).toBe(false)
    expect(api.showToast).toHaveBeenCalledWith('error', expect.stringContaining('不一致'), 4000)
    expect(api.createOrder).not.toHaveBeenCalled()
    v.unmount()
  })

  it('preserves checkout by full CNY rebate without an external payment', async () => {
    api.walletBalance.mockResolvedValue({ data: { enabled: true, available_cny_minor: 1000 } })
    api.createOrder.mockResolvedValue({ data: { fully_paid_by_wallet: true } })
    const v = await openShop()
    await v.get('#buy').trigger('click')
    expect(v.find('.dialog select').exists()).toBe(false)
    await v.get(confirm).trigger('click')
    await flushPromises()
    expect(api.createOrder).toHaveBeenCalledWith(expect.objectContaining({ payment_type: '', use_wallet: true }))
    expect(v.find('#payment').exists()).toBe(false)
    expect(api.walletBalance).toHaveBeenCalledTimes(2)
    v.unmount()
  })
})
