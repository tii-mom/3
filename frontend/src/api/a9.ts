import { apiClient } from './client'
import type { AuthResponse } from '@/types'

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
  shop_order_id: number
  order_no: string
  status: 'pending' | 'paid' | 'expired' | 'review' | 'cancelled'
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
    return apiClient.post<AuthResponse>('/auth/a9/verify', data)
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
}

/** Formats A9 atomic units (9 decimals) without floating point loss. */
export function formatA9Raw(raw: number | string | null | undefined): string {
  const n = Number(raw || 0)
  if (!Number.isFinite(n) || n <= 0) return '0'
  const whole = Math.floor(n / 1_000_000_000)
  const frac = String(Math.round(n - whole * 1_000_000_000)).padStart(9, '0').replace(/0+$/, '')
  return frac ? `${whole.toLocaleString('en-US')}.${frac}` : whole.toLocaleString('en-US')
}
