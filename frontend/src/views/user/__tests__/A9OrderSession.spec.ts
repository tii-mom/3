import { flushPromises, shallowMount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { setSessionAccessToken } from '@/api/authSession'
import UserOrdersView from '../UserOrdersView.vue'

const stubs = vi.hoisted(() => ({ getPaymentForOrder: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/payment', () => ({
  paymentAPI: { getMyOrders: async () => ({ data: { total: 1, items: [
    { id: 7, payment_type: 'a9', order_type: 'balance', out_trade_no: 'local', status: 'COMPLETED' },
  ] } }) },
}))
vi.mock('@/api/a9', () => ({ a9API: stubs }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showError: stubs.showError }) }))
vi.mock('vue-router', async () => ({
  ...await vi.importActual<typeof import('vue-router')>('vue-router'),
  useRouter: () => ({ push: vi.fn() }),
}))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (s: string) => s }),
}))

describe('A9 order history session', () => {
  it.each(['before query', 'after query', 'unchanged'])('checks account continuity %s', async mode => {
    vi.clearAllMocks()
    localStorage.clear()
    setSessionAccessToken('local-only')
    stubs.getPaymentForOrder.mockImplementation(async () => {
      if (mode === 'after query') localStorage.setItem('a9_session_revision', 'changed')
      return { data: { payment_order_id: 7, order_type: 'balance', order_no: 'local', status: 'paid' } }
    })
    const wrapper = shallowMount(UserOrdersView, {
      global: { stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        OrderTable: { props: ['orders', 'loading'], template: '<slot v-if="orders.length" name="actions" :row="orders[0]" />' },
        A9PaymentDialog: { props: ['show'], template: '<div v-if="show" data-open />' },
      } },
    })
    await flushPromises()
    if (mode === 'before query') localStorage.setItem('a9_session_revision', 'changed')
    await wrapper.get('[data-testid=order-continue-a9]').trigger('click')
    await flushPromises()
    expect(stubs.getPaymentForOrder).toHaveBeenCalledTimes(mode === 'before query' ? 0 : 1)
    expect(wrapper.find('[data-open]').exists()).toBe(mode === 'unchanged')
    if (mode !== 'unchanged') expect(stubs.showError).toHaveBeenCalledWith(expect.stringContaining('登录状态已变化'))
    wrapper.unmount()
  })
})
