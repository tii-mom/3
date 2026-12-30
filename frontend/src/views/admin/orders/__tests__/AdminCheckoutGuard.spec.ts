import { expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import AdminOrdersView from '../AdminOrdersView.vue'

const api = vi.hoisted(() => ({ getOrder: vi.fn(), getOrders: vi.fn() }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: api, default: api }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn() }) }))
vi.mock('vue-i18n', async original => ({
  ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (k: string) => k }),
}))

it('displays the selected buyer’s windows and ignores an older detail response', async () => {
  const rows = [1, 2].map(id => ({ id, amount: 2, pay_amount: 1, payment_type: 'a9', a9_amount_raw: 550e9, status: 'COMPLETED' }))
  api.getOrders.mockResolvedValue({ data: { items: rows } })
  let finish!: (value: unknown) => void
  api.getOrder.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
    .mockResolvedValueOnce({ data: { order: rows[1], checkout_guard: {
      at: '2026-12-30T02:00:00Z',
      cancel: { count: 4, limit: 3, seconds: 300, until: '2026-12-30T02:02:00Z' },
      pending: { count: 1, limit: 6, seconds: 60 }
    } } })
  const view = shallowMount(AdminOrdersView, { global: { stubs: {
    AppLayout: { template: '<div><slot /></div>' },
    BaseDialog: { props: ['show'], template: '<section v-if="show"><slot /></section>' },
    OrderTable: { props: ['orders'], template: '<div id="rows"><slot v-for="row in orders" name="actions" :row="row"/></div>' }
  } } })
  await flushPromises()
  const buttons = view.findAll('#rows button')
  await buttons[0].trigger('click')
  await buttons[1].trigger('click')
  await flushPromises()
  finish({ data: { order: rows[0] } })
  await flushPromises()
  const text = view.get('[data-testid="checkout-guard"]').text()
  expect(text).toContain('4 / 3')
  expect(text).toContain('预计')
  expect(text).toContain('1 / 6')
  expect(view.get('section').text()).toContain('550 A9')
  view.unmount()
})
