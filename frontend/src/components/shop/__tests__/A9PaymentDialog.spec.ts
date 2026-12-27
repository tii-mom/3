import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { Address, beginCell } from '@ton/core'
import { a9API, type A9PaymentView } from '@/api/a9'
import { setSessionAccessToken } from '@/api/authSession'
import { matchesOrder } from '../a9PaymentSafety'
import A9PaymentDialog from '../A9PaymentDialog.vue'

const ui = vi.hoisted(() => ({
  connected: true, account: { address: '', chain: '-239' },
  connectWallet: vi.fn(), disconnect: vi.fn(), sendTransaction: vi.fn(),
  setConnectRequestParameters: vi.fn(),
}))
vi.mock('@tonconnect/ui', () => ({ TonConnectUI: vi.fn(() => ui) }))
vi.mock('@/api/client', () => ({ apiClient: {} }))
vi.mock('@/stores', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: vi.fn() }) }))
vi.mock('@/composables/useA9WalletAuth', () => ({
  useA9WalletAuth: () => ({ bindWallet: vi.fn(), busy: { value: false } }),
}))
vi.mock('@/components/common/BaseDialog.vue', () => ({
  default: { template: '<section><slot /></section>' },
}))

const payer = '0:' + '1'.repeat(64)
const merchant = '0:' + '2'.repeat(64)
const other = '0:' + '3'.repeat(64)
const senderJetton = '0:' + '4'.repeat(64)
const pay = '[data-testid=a9-pay-button]'
const query = '[data-testid=a9-query-button]'
let invoice: A9PaymentView
let prepared: ReturnType<typeof prepare>
let connected: string
let current: A9PaymentView
let dialog: ReturnType<typeof mount>

function prepare(data: A9PaymentView) {
  const comment = beginCell().storeUint(0, 32).storeStringTail(data.payment_memo)
  const payload = beginCell().storeUint(0x0f8a7ea5, 32).storeUint(data.id, 64).storeCoins(BigInt(data.amount_a9_raw))
    .storeAddress(Address.parse(data.merchant_wallet_raw)).storeAddress(Address.parse(data.payer_wallet_raw))
    .storeBit(false).storeCoins(1n).storeBit(true).storeRef(comment).endCell().toBoc().toString('base64')
  return {
    invoice_id: data.id, valid_until: Math.floor(Date.now() / 1000) + 120,
    chain_id: '-239', payer_wallet: payer, jetton_wallet: senderJetton,
    messages: [{ address: senderJetton, amount: '120000000', payload }],
  }
}

async function open() {
  dialog = mount(A9PaymentDialog, { props: { show: true, invoice: { ...invoice } } })
  await flushPromises()
}

beforeEach(async () => {
  vi.clearAllMocks()
  localStorage.clear()
  setSessionAccessToken('offline-session')
  ui.connected = true
  ui.account = { address: payer, chain: '-239' }
  ui.sendTransaction.mockResolvedValue({ boc: 'synthetic' })
  connected = payer
  invoice = {
    id: 1, shop_order_id: 91, order_no: 'demo-1', order_type: 'shop',
    status: 'pending', wallet_attempted: false,
    amount_a9_raw: 1000000001, amount_a9: '1.000000001', network: 'mainnet',
    jetton_master_raw: other, jetton_master: other,
    merchant_wallet_raw: merchant, merchant_wallet: merchant,
    payer_wallet_raw: payer, payer_wallet: payer, payment_memo: '3API:A9:demo-1',
    expires_at: new Date(Date.now() + 600000).toISOString(), created_at: new Date().toISOString(),
  }
  current = { ...invoice }
  prepared = prepare(invoice)
  vi.spyOn(a9API, 'wallet').mockImplementation(async () => ({ data: { bound: true,
    wallet: { wallet_address: connected, wallet_raw: connected, network: 'mainnet' } } }) as any)
  vi.spyOn(a9API, 'getPayment').mockImplementation(async () => ({ data: { ...current } }) as any)
  vi.spyOn(a9API, 'verifyPayment').mockImplementation(async () => ({ data: { ...current } }) as any)
  vi.spyOn(a9API, 'preparePayment').mockImplementation(async () => {
    current.wallet_attempted = true
    return { data: prepared } as any
  })
  await open()
})
afterEach(() => {
  dialog.unmount()
  vi.restoreAllMocks()
})

describe('A9 one-shot wallet handoff', () => {
  it('locks before the first await and never sends a second transaction', async () => {
    const button = dialog.get(pay)
    await Promise.all([button.trigger('click'), button.trigger('click')])
    await flushPromises()
    expect(a9API.preparePayment).toHaveBeenCalledTimes(1)
    expect(ui.sendTransaction).toHaveBeenCalledTimes(1)
    expect(dialog.find(pay).exists()).toBe(false)
  })

  it.each(['lost response', 'no receipt', 'missing result', 'user cancelled'])('recovers by GET alone after %s', async mode => {
    if (mode === 'lost response') {
      vi.mocked(a9API.preparePayment).mockImplementationOnce(async () => {
        current.wallet_attempted = true
        throw new Error('offline')
      })
    } else if (mode === 'no receipt') ui.sendTransaction.mockResolvedValueOnce({ hasResponse: false })
    else if (mode === 'missing result') ui.sendTransaction.mockResolvedValueOnce(undefined)
    else ui.sendTransaction.mockRejectedValueOnce(new Error('cancelled'))
    await dialog.get(pay).trigger('click')
    await flushPromises()
    expect(dialog.find(pay).exists()).toBe(false)
    dialog.unmount()
    localStorage.clear()
    setSessionAccessToken('offline-fresh')
    await open()
    expect(dialog.find(pay).exists()).toBe(false)
    for (const code of [404, 429, 503]) {
      vi.mocked(a9API.getPayment).mockRejectedValueOnce({ status: code })
      await dialog.get(query).trigger('click')
      await flushPromises()
      expect(dialog.find(pay).exists()).toBe(false)
    }
    current.status = 'paid'
    await dialog.get(query).trigger('click')
    await flushPromises()
    expect(dialog.emitted('paid')).toHaveLength(1)
    expect(a9API.verifyPayment).not.toHaveBeenCalled()
    expect(a9API.preparePayment).toHaveBeenCalledTimes(1)
    expect(ui.sendTransaction).toHaveBeenCalledTimes(mode === 'lost response' ? 0 : 1)
  })

  it('pins the business order and rejects a cross-type or ambiguous target', () => {
    expect(matchesOrder(invoice, 'shop', 91, 'demo-1')).toBe(true)
    expect(matchesOrder(invoice, 'balance', 91, 'demo-1')).toBe(false)
    expect(matchesOrder(invoice, 'shop', 92, 'demo-1')).toBe(false)
    expect(matchesOrder(invoice, 'shop', 91, 'other')).toBe(false)
    expect(matchesOrder({ ...invoice, payment_order_id: 2 }, 'shop', 91, 'demo-1')).toBe(false)
    const balance = { ...invoice, shop_order_id: undefined, payment_order_id: 91, order_type: 'balance' as const }
    expect(matchesOrder(balance, 'balance', 91, 'demo-1')).toBe(true)
    expect(matchesOrder(balance, 'subscription', 91, 'demo-1')).toBe(false)
  })

  it('switches to query-only when another tab obtained the permit during backgrounding', async () => {
    current.wallet_attempted = true
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(dialog.find(pay).exists()).toBe(false)
    expect(dialog.get('[data-testid=a9-query-only]').text()).toContain('联系客服')
    expect(a9API.preparePayment).not.toHaveBeenCalled()
    expect(ui.sendTransaction).not.toHaveBeenCalled()
  })

  it('requires an owned fresh read even for a cached paid invoice', async () => {
    dialog.unmount()
    invoice.status = 'paid'
    vi.mocked(a9API.getPayment).mockRejectedValueOnce({ status: 404 })
    await open()
    expect(dialog.text()).not.toContain(invoice.order_no)
    expect(dialog.text()).not.toContain('已确认收到')
    expect(dialog.emitted('paid')).toBeUndefined()
    expect(dialog.find(pay).exists()).toBe(false)
    current.status = 'review'
    await dialog.get(query).trigger('click')
    await flushPromises()
    expect(dialog.text()).toContain('人工核对')
  })

  it('allows an independent query while the wallet never responds', async () => {
    ui.sendTransaction.mockImplementationOnce(() => new Promise(() => {}))
    await dialog.get(pay).trigger('click')
    await flushPromises()
    current.status = 'paid'
    await dialog.get(query).trigger('click')
    await flushPromises()
    expect(dialog.emitted('paid')).toHaveLength(1)
  })

  it('ignores a late order response after the dialog switches to a new order', async () => {
    let reply!: (result: any) => void
    vi.mocked(a9API.getPayment).mockImplementationOnce(() => new Promise(resolve => { reply = resolve }))
    await dialog.get(query).trigger('click')
    await flushPromises()
    current = { ...invoice, id: 2, order_no: 'demo-2' }
    await dialog.setProps({ invoice: { ...current } })
    await flushPromises()
    reply({ data: { ...invoice, status: 'paid' } })
    await flushPromises()
    expect(dialog.text()).toContain('demo-2')
    expect(dialog.emitted('paid')).toBeUndefined()
    expect(dialog.get(pay).exists()).toBe(true)
  })

  it('never reopens a locally attempted invoice on a stale pending read', async () => {
    ui.sendTransaction.mockRejectedValueOnce(new Error('offline'))
    await dialog.get(pay).trigger('click')
    await flushPromises()
    current.wallet_attempted = false
    await dialog.get(query).trigger('click')
    await flushPromises()
    expect(dialog.find(pay).exists()).toBe(false)
  })

  it('does not prompt on a fresh GET that has already observed a competing payment', async () => {
    current.wallet_attempted = true
    await dialog.get(pay).trigger('click')
    await flushPromises()
    expect(a9API.preparePayment).not.toHaveBeenCalled()
    expect(ui.sendTransaction).not.toHaveBeenCalled()
  })

  it.each(['old worker', 'used elsewhere', 'expired', 'review', 'cancelled', 'wrong invoice'])('refuses %s on reopen', async mode => {
    dialog.unmount()
    if (mode === 'old worker') delete (current as any).wallet_attempted
    else if (mode === 'used elsewhere') current.wallet_attempted = true
    else if (mode === 'wrong invoice') current.id++
    else current.status = mode as A9PaymentView['status']
    await open()
    expect(dialog.find(pay).exists()).toBe(false)
    expect(a9API.preparePayment).not.toHaveBeenCalled()
  })

  it.each(['account', 'binding', 'chain', 'session', 'same login', 'price', 'paid elsewhere', 'closed'])('stops on changed %s after prepare', async mode => {
    vi.mocked(a9API.preparePayment).mockImplementationOnce(async () => {
      current.wallet_attempted = true
      if (mode === 'account') ui.account.address = other
      if (mode === 'binding') connected = other
      if (mode === 'chain') ui.account.chain = '-3'
      if (mode === 'session') setSessionAccessToken('offline-new-session')
      if (mode === 'same login') setSessionAccessToken('offline-session')
      if (mode === 'price') current.amount_a9_raw++
      if (mode === 'paid elsewhere') current.status = 'paid'
      if (mode === 'closed') await dialog.setProps({ show: false })
      return { data: prepared } as any
    })
    await dialog.get(pay).trigger('click')
    await flushPromises()
    expect(ui.sendTransaction).not.toHaveBeenCalled()
  })

  it.each(['expired', 'payer', 'network', 'id', 'different amount', 'different merchant', 'extra message', 'invalid memo', 'fees'])('rejects prepared transaction with %s', async mode => {
    if (mode === 'expired') prepared.valid_until = 1000
    if (mode === 'payer') prepared.payer_wallet = other
    if (mode === 'network') prepared.chain_id = '-3'
    if (mode === 'id') prepared.invoice_id++
    if (mode === 'different amount') prepared = prepare({ ...invoice, amount_a9_raw: invoice.amount_a9_raw + 1 })
    if (mode === 'different merchant') prepared = prepare({ ...invoice, merchant_wallet_raw: other })
    if (mode === 'extra message') prepared.messages.push(prepared.messages[0])
    if (mode === 'invalid memo') prepared = prepare({ ...invoice, payment_memo: 'other' })
    if (mode === 'fees') prepared.messages[0].amount = '999999999'
    await dialog.get(pay).trigger('click')
    await flushPromises()
    expect(ui.sendTransaction).not.toHaveBeenCalled()
    expect(dialog.find(pay).exists()).toBe(false)
  })
})
