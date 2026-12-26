import { apiClient } from './client'
import type { LoginResponse } from './auth'

export interface A9PublicConfig {
  wallet_login_enabled: boolean
  payment_enabled: boolean
  network: string
  chain_id: string
  token_symbol: string
  token_decimals: number
  jetton_master: string
  merchant_wallet: string
  dapp_origin: string
}

export interface A9WalletBinding {
  wallet_raw: string
  wallet_address: string
  network: string
  wallet_version?: string
}

export interface A9WalletStatus {
  bound: boolean
  wallet?: A9WalletBinding
}

export interface A9Challenge {
  payload: string
  expires_at: number
  network: string
  domain: string
  purpose: 'login' | 'bind'
}

export interface A9TonProof {
  timestamp: number
  domain: { lengthBytes: number; value: string }
  signature: string
  payload: string
}

export interface A9VerifyPayload {
  address: string
  network: string
  publicKey: string
  walletStateInit: string
  proof: A9TonProof
}

export interface A9PaymentView {
  id: number
  shop_order_id?: number
  payment_order_id?: number
  order_type?: 'shop' | 'balance' | 'subscription'
  order_no: string
  status: 'pending' | 'paid' | 'expired' | 'review' | 'cancelled'
  wallet_attempted: boolean
  amount_a9_raw: number
  amount_a9: string
  network: string
  jetton_master_raw: string
  jetton_master: string
  merchant_wallet_raw: string
  merchant_wallet: string
  payer_wallet_raw: string
  payer_wallet: string
  payment_memo: string
  tx_hash?: string
  expires_at: string
  created_at: string
  paid_at?: string
}

export interface A9CheckoutInfo {
  enabled: boolean
  network?: string
  token_symbol?: string
  token_decimals?: number
  cny_per_a9?: string
  round_increment_raw?: number
  min_amount?: number
  max_amount?: number
  daily_limit?: number
  requires_bound_wallet: boolean
}

export interface A9PreparedPayment {
  invoice_id: number
  valid_until: number
  chain_id: string
  payer_wallet: string
  jetton_wallet: string
  messages: Array<{ address: string; amount: string; payload: string }>
}

export const a9API = {
  config() {
    return apiClient.get<A9PublicConfig>('/a9/config')
  },
  challenge() {
    return apiClient.post<A9Challenge>('/auth/a9/challenge', {})
  },
  verify(data: A9VerifyPayload) {
    return apiClient.post<LoginResponse>('/auth/a9/verify', data)
  },
  bindChallenge() {
    return apiClient.post<A9Challenge>('/auth/a9/bind/challenge', {})
  },
  bindVerify(data: A9VerifyPayload) {
    return apiClient.post<A9WalletStatus>('/auth/a9/bind/verify', data)
  },
  wallet() {
    return apiClient.get<A9WalletStatus>('/auth/a9/wallet')
  },
  preparePayment(id: number) {
    return apiClient.post<A9PreparedPayment>(`/shop/a9-payments/${id}/prepare`, {})
  },
  verifyPayment(id: number) {
    return apiClient.post<A9PaymentView>(`/shop/a9-payments/${id}/verify`, {})
  },
  getPayment(id: number) {
    return apiClient.get<A9PaymentView>(`/shop/a9-payments/${id}`)
  },
  getPaymentForOrder(orderId: number) {
    return apiClient.get<A9PaymentView>(`/payment/orders/${orderId}/a9-payment`)
  },
}

/** Formats A9 atomic units (9 decimals) without floating point loss. */
export function formatA9Raw(raw: number | string | null | undefined): string {
  const n = Number(raw || 0)
  if (!Number.isFinite(n) || n <= 0) return '0'
  const whole = Math.floor(n / 1_000_000_000)
  const frac = String(Math.round(n - whole * 1_000_000_000)).padStart(9, '0').replace(/0+$/, '')
  return frac ? `${whole.toLocaleString('en-US')}.${frac}` : whole.toLocaleString('en-US')
}

function parsePositiveDecimal(value: string): { numerator: bigint; scale: number } | null {
  const normalized = String(value || '').trim()
  if (!/^\d+(?:\.\d+)?$/.test(normalized)) return null
  const [whole, fraction = ''] = normalized.split('.')
  const numerator = BigInt(`${whole}${fraction}`)
  if (numerator <= 0n) return null
  return { numerator, scale: fraction.length }
}

/**
 * Mirrors backend computeA9PriceRaw for a CNY-minor amount: convert at the
 * admin anchor (CNY per 1 A9), then round the A9 raw unit count up to the
 * configured increment. Returns 0 for invalid/out-of-range inputs.
 */
export function computeA9RawFromCNY(
  cnyMinor: number,
  cnyPerA9: string | number | null | undefined,
  roundIncrementRaw: number | null | undefined,
): number {
  if (!Number.isSafeInteger(cnyMinor) || cnyMinor <= 0) return 0
  if (!Number.isSafeInteger(roundIncrementRaw) || Number(roundIncrementRaw) <= 0) return 0
  const rate = parsePositiveDecimal(String(cnyPerA9 ?? ''))
  if (!rate) return 0
  const increment = BigInt(Number(roundIncrementRaw))
  const numerator = BigInt(cnyMinor) * 10_000_000n * (10n ** BigInt(rate.scale))
  const denominator = rate.numerator * increment
  const units = (numerator + denominator - 1n) / denominator
  const raw = units * increment
  if (raw <= 0n || raw > 9_000_000_000_000_000n) return 0
  return Number(raw)
}
