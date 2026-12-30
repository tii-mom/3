import { Address, beginCell } from '@ton/core'
import type { A9PaymentView } from '@/api/a9'

const senderJetton = '0:' + '4'.repeat(64)

export function prepare(data: A9PaymentView) {
  const comment = beginCell().storeUint(0, 32).storeStringTail(data.payment_memo)
  const payload = beginCell().storeUint(0x0f8a7ea5, 32).storeUint(data.id, 64).storeCoins(BigInt(data.amount_a9_raw))
    .storeAddress(Address.parse(data.merchant_wallet_raw)).storeAddress(Address.parse(data.payer_wallet_raw))
    .storeBit(false).storeCoins(1n).storeBit(true).storeRef(comment).endCell().toBoc().toString('base64')
  return {
    invoice_id: data.id, valid_until: Math.floor(Date.now() / 1000) + 120,
    chain_id: '-239', payer_wallet: data.payer_wallet_raw, jetton_wallet: senderJetton,
    messages: [{ address: senderJetton, amount: '120000000', payload }],
  }
}
