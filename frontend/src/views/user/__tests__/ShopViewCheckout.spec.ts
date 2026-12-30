import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { setSessionAccessToken } from '@/api/authSession'
import { prepare } from '@/components/shop/__tests__/preparedPayment'
import type { A9PaymentView } from '@/api/a9'
import ShopView from '../ShopView.vue'

const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
const api = vi.hoisted(() => ({
  createOrder: vi.fn(), myOrders: vi.fn(), walletBalance: vi.fn(), wallet: vi.fn(),
  listProducts: vi.fn(), listBanners: vi.fn(), cancelOrder: vi.fn(),
  getCheckoutInfo: vi.fn(), showToast: vi.fn(), bindWallet: vi.fn(),
  fetchPublicSettings: vi.fn(), getPayment: vi.fn(), preparePayment: vi.fn(),
  ensureBoundWalletConnected: vi.fn(), sendA9WalletTransaction: vi.fn(), showSuccess: vi.fn()
}))
vi.mock('vue-i18n', async importOriginal => ({ ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/composables/useA9TonConnect', () => api)
vi.mock('@/stores', () => ({ useAppStore: () => api }))
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({}) }))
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

async function openShop(realDialog = false) {
  const view = shallowMount(ShopView, {
    global: {
      stubs: {
        RouterLink: true, PaymentMethodSelector: false, PaymentMethodMark: false,
        AppLayout: { template: '<main><slot /></main>' },
        BaseDialog: { props: ['show'], template: '<div v-if="show" class="dialog"><slot /><slot name="footer" /></div>' },
        PlanCard: { props: ['product'], emits: ['select'], template: '<button id="buy" @click="$emit(\'select\', product)">buy</button>' },
        A9PaymentDialog: realDialog ? false : {
          props: ['show', 'invoice', 'takeHandoff'],
          template: '<div v-if="show" id="payment" :data-auto="!!takeHandoff">{{ invoice.order_no }}-{{ invoice.wallet_attempted }}</div>'
        }
      }
    }
  })
  await flushPromises()
  return view
}
beforeEach(() => {
  vi.resetAllMocks()
  route.query = {}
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
    await v.get('.dialog [data-method="a9"]').trigger('click')
    expect(v.get(confirm).attributes('disabled')).toBeDefined()
    expect(api.createOrder).not.toHaveBeenCalled()
    await v.get('[data-testid="bind-a9-wallet-button"]').trigger('click')
    await flushPromises()
    await v.get(confirm).trigger('click')
    await flushPromises()
    expect(api.createOrder).toHaveBeenCalledWith(expect.objectContaining({ product_id: 21, payment_type: 'a9', use_wallet: false }))
    expect(v.get('#payment').text()).toBe('DEMO-false')
    expect(v.get('#payment').attributes('data-auto')).toBe('true')
    v.unmount()
  })

  it('sends one 550 A9 wallet request straight from checkout without another click', async () => {
    const payer = '0:' + '1'.repeat(64)
    const merchant = '0:' + '2'.repeat(64)
    const master = '0:' + '3'.repeat(64)
    const fresh: A9PaymentView = {
      ...invoice, network: 'mainnet', order_type: 'shop', status: 'pending', amount_a9_raw: 550e9,
      amount_a9: '550', payer_wallet: payer, payer_wallet_raw: payer, merchant_wallet: merchant,
      merchant_wallet_raw: merchant, jetton_master: master, jetton_master_raw: master,
      payment_memo: '3API:A9:DEMO', expires_at: new Date(Date.now() + 600000).toISOString(),
      created_at: new Date().toISOString()
    }
    const prepared = prepare(fresh)
    api.listProducts.mockResolvedValue({ data: [{ ...product, price_a9_raw: 550e9, price_cny_minor: 5500 }] })
    api.wallet.mockResolvedValue({ data: { bound: true, wallet: { wallet_address: payer, wallet_raw: payer, network: 'mainnet' } } })
    api.createOrder.mockResolvedValue({ data: { ...receipt.data, a9_payment: { ...fresh } } })
    api.getPayment.mockImplementation(async () => ({ data: { ...fresh } }))
    api.preparePayment.mockImplementation(async () => {
      fresh.wallet_attempted = true
      return { data: prepared }
    })
    const v = await openShop(true)
    try {
      await v.get('#buy').trigger('click')
      await v.get('.dialog [data-method="a9"]').trigger('click')
      const button = v.get(confirm)
      expect(button.text()).toContain('550 A9')
      await Promise.all([button.trigger('click'), button.trigger('click')])
      await flushPromises()
      expect(api.createOrder).toHaveBeenCalledTimes(1)
      expect(api.preparePayment).toHaveBeenCalledTimes(1)
      expect(api.sendA9WalletTransaction).toHaveBeenCalledTimes(1)
      expect(api.sendA9WalletTransaction).toHaveBeenCalledWith({ messages: prepared.messages, validUntil: prepared.valid_until }, payer)
      expect(v.find('[data-testid="a9-pay-button"]').exists()).toBe(false)
      expect(v.text()).toContain('正在等待链上确认')
    } finally {
      v.unmount()
    }
  })

  it('shows A9 once and permits retry after an explicit pre-order rate limit', async () => {
    api.getCheckoutInfo.mockResolvedValue({ data: { methods: { a9: { available: true }, alipay: { available: true } } } })
    api.createOrder.mockRejectedValueOnce({ reason: 'CHECKOUT_CANCEL_COOLDOWN' })
    const v = await openShop()
    await v.get('#buy').trigger('click')
    const choice = '.dialog [data-method="a9"]'
    expect(v.findAll(choice)).toHaveLength(1)
    await v.get(choice).trigger('click')
    expect(v.get(choice).attributes('aria-pressed')).toBe('true')
    await v.get(confirm).trigger('click')
    await flushPromises()
    expect(api.showToast).toHaveBeenCalledWith('warning', 'payment.errors.cancelCooldown', 5000)
    expect(v.find('#payment').exists()).toBe(false)
    await v.get(confirm).trigger('click')
    await flushPromises()
    expect(v.get('#payment').attributes('data-auto')).toBe('true')
    v.unmount()
  })

  it('does not open the wallet after dismissing checkout during creation', async () => {
    let resolve!: (data: unknown) => void
    api.createOrder.mockImplementationOnce(() => new Promise(r => { resolve = r }))
    const v = await openShop()
    await v.get('#buy').trigger('click')
    await v.get('.dialog [data-method="a9"]').trigger('click')
    await v.get(confirm).trigger('click')
    await v.get('.dialog .btn-secondary').trigger('click')
    resolve(receipt)
    await flushPromises()
    expect(v.find('#payment').exists()).toBe(false)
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
      await v.get('.dialog [data-method="a9"]').trigger('click')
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
    expect(v.find('.dialog [data-method]').exists()).toBe(false)
    await v.get(confirm).trigger('click')
    await flushPromises()
    expect(api.createOrder).toHaveBeenCalledWith(expect.objectContaining({ payment_type: '', use_wallet: true }))
    expect(v.find('#payment').exists()).toBe(false)
    expect(api.walletBalance).toHaveBeenCalledTimes(2)
    v.unmount()
  })
})

describe('wallet return and lookup', () => {
  it('returns to the chosen item even with full rebate available and waits for confirmation', async () => {
    route.query = { product: '21', method: 'a9', buy: '1' }
    api.walletBalance.mockResolvedValue({ data: { enabled: true, available_cny_minor: 10000 } })
    const view = await openShop()
    expect(view.get(confirm).text()).toContain('2 A9')
    expect(view.get('.dialog').text()).not.toContain('¥')
    expect(api.createOrder).not.toHaveBeenCalled()
    expect(api.sendA9WalletTransaction).not.toHaveBeenCalled()
    view.unmount()
  })
  it('does not silently substitute another tender after a quote is withdrawn', async () => {
    api.listProducts.mockResolvedValue({ data: [{ ...product, price_a9_available: false }] })
    route.query = { product: '21', method: 'a9', buy: '1' }
    const view = await openShop()
    expect(view.find(confirm).exists()).toBe(false)
    expect(api.createOrder).not.toHaveBeenCalled()
    view.unmount()
  })
  it('allows retrieval beyond ten orders without opening payment', async () => {
    route.query = { view: 'orders' }
    api.myOrders.mockResolvedValue({ data: { items: [order], total: 11 } })
    const view = await openShop()
    await view.findAll('button').find(b => b.text() === '下一页')!.trigger('click')
    expect(api.myOrders).toHaveBeenLastCalledWith({ page: 2, page_size: 10 })
    expect(api.createOrder).not.toHaveBeenCalled()
    view.unmount()
  })
})
