import { Address, Cell } from '@ton/core'
import type { A9PaymentView, A9PreparedPayment, A9WalletBinding } from '@/api/a9'

export function matchesOrder(invoice: A9PaymentView | undefined, type: string,
  id: number, orderNo?: string): invoice is A9PaymentView {
  if (!invoice || !Number.isSafeInteger(id) || id <= 0 || !orderNo || invoice.order_no !== orderNo) return false
  if (type === 'shop') {
    return invoice.order_type === 'shop' && invoice.shop_order_id === id && invoice.payment_order_id == null
  }
  return (type === 'balance' || type === 'subscription') && invoice.order_type === type &&
    invoice.payment_order_id === id && invoice.shop_order_id == null
}

export function a9OrderError(error: unknown, shop = false) {
  const e = error as { reason?: string; code?: string }
  const conflict = e?.reason === 'A9_ORDER_PENDING' || e?.code === 'A9_ORDER_PENDING'
  const place = shop ? '商城订单' : '我的订单'
  const problem = conflict ? '已有待核对的 A9 订单' : '暂时无法确认 A9 下单结果'
  return problem + '。请到“' + place + '”查询本人原单，勿重复下单或转账。如有疑问，请联系客服。'
}

export function sameInvoice(a: A9PaymentView, b: A9PaymentView) {
  return a.id === b.id && a.order_no === b.order_no && a.order_type === b.order_type &&
    a.payment_order_id === b.payment_order_id && a.shop_order_id === b.shop_order_id &&
    a.network === b.network && a.jetton_master_raw === b.jetton_master_raw &&
    a.merchant_wallet_raw === b.merchant_wallet_raw && a.payer_wallet_raw === b.payer_wallet_raw &&
    a.payment_memo === b.payment_memo && a.amount_a9_raw === b.amount_a9_raw &&
    a.expires_at === b.expires_at
}

export function walletMatches(invoice: A9PaymentView, wallet?: A9WalletBinding | null) {
  return !!wallet && wallet.network === invoice.network &&
    wallet.wallet_raw.toLowerCase() === invoice.payer_wallet_raw.toLowerCase()
}

export function pending(invoice: A9PaymentView) {
  return Number.isSafeInteger(invoice.id) && invoice.id > 0 &&
    Number.isSafeInteger(invoice.amount_a9_raw) && invoice.amount_a9_raw > 0 &&
    invoice.network === 'mainnet' &&
    invoice.status === 'pending' && !invoice.tx_hash && !invoice.paid_at &&
    Date.parse(invoice.expires_at) > Date.now()
}

// Only hand the wallet the single transfer format emitted by internal/a9/transfer.go.
// Rebuild the request from allowed fields so extra SDK options cannot pass through.
export function checkedTransfer(invoice: A9PaymentView, prepared: A9PreparedPayment) {
  const invalid = new Error('支付信息与原订单不一致，请联系客服核对。')
  try {
    const now = Math.floor(Date.now() / 1000)
    const payer = Address.parse(invoice.payer_wallet_raw)
    const merchant = Address.parse(invoice.merchant_wallet_raw)
    const message = prepared.messages[0]
    if (!pending(invoice) || invoice.wallet_attempted !== true ||
        invoice.payment_memo !== '3API:A9:' + invoice.order_no ||
        prepared.invoice_id !== invoice.id || prepared.chain_id !== '-239' ||
        !Number.isSafeInteger(prepared.valid_until) || prepared.valid_until <= now ||
        prepared.valid_until * 1000 > Date.parse(invoice.expires_at) ||
        !Address.parse(prepared.payer_wallet).equals(payer) ||
        !Address.parse(invoice.payer_wallet).equals(payer) ||
        !Address.parse(invoice.merchant_wallet).equals(merchant) ||
        prepared.messages.length !== 1 || message.amount !== '120000000' ||
        message.address !== prepared.jetton_wallet || Address.parse(message.address).workChain !== 0 ||
        !message.payload || message.payload.length > 4096) throw invalid

    const body = Cell.fromBase64(message.payload).beginParse()
    if (body.loadUint(32) !== 0x0f8a7ea5 || body.loadUintBig(64) !== BigInt(invoice.id) ||
        body.loadCoins() !== BigInt(invoice.amount_a9_raw) ||
        !body.loadAddress().equals(merchant) || !body.loadAddress().equals(payer) ||
        body.loadBit() || body.loadCoins() !== 1n || !body.loadBit()) throw invalid
    const comment = body.loadRef().beginParse()
    body.endParse()
    if (comment.loadUint(32) !== 0 || comment.loadStringTail() !== invoice.payment_memo) throw invalid
    comment.endParse()
    return {
      validUntil: prepared.valid_until,
      messages: [{ address: message.address, amount: message.amount, payload: message.payload }],
    }
  } catch {
    throw invalid
  }
}

// Only a user-confirmed, newly created invoice receives this in-memory permission.
// Consumed before the first asynchronous check. Reopening or polling cannot replay it.
export function newWalletHandoff(invoice: A9PaymentView, quotedRaw: number, session: () => boolean) {
  const original = { ...invoice }
  let unused = true
  return (candidate: A9PaymentView) => {
    const firstOpen = unused
    unused = false
    return firstOpen && session() && pending(original) && original.wallet_attempted === false &&
      sameInvoice(original, candidate) && original.amount_a9_raw === quotedRaw
  }
}

export function checkoutLimitKey(error: unknown) {
  const e = error as { reason?: string; code?: string }
  switch (e?.reason || e?.code) {
    case 'CHECKOUT_CANCEL_COOLDOWN': return 'payment.errors.cancelCooldown'
    case 'CHECKOUT_BURST_LIMITED': return 'payment.errors.checkoutBurst'
    case 'CANCEL_RATE_LIMITED': return 'payment.errors.cancelRateLimited'
    default: return ''
  }
}
