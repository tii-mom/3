import { Address } from '@ton/core'
import { TonConnectUI } from '@tonconnect/ui'
import { buildApiUrl } from '@/api/url'
import type { A9VerifyPayload } from '@/api/a9'

let tonUI: TonConnectUI | null = null

function getUI(): TonConnectUI {
  if (!tonUI) {
    const manifest = new URL(buildApiUrl('/a9/tonconnect-manifest'), window.location.origin).href
    tonUI = new TonConnectUI({
      manifestUrl: manifest,
      restoreConnection: false,
      actionsConfiguration: { returnStrategy: 'none' },
    })
  }
  return tonUI
}

/** Normalizes a TON Connect account address to raw `wc:hex64`. */
export function normalizeTonAddress(address: string): string {
  const parsed = Address.parse(address)
  return parsed.toRawString()
}

export interface A9ConnectedWalletProof {
  verifyPayload: A9VerifyPayload
  walletRaw: string
}

/**
 * Opens TON Connect with a fresh server challenge. The returned ton_proof is
 * sent to 3API, which verifies StateInit, public key, wallet code hash, domain,
 * timestamp and signature before issuing a 3API session.
 */
export async function connectA9WalletWithProof(payload: string): Promise<A9ConnectedWalletProof> {
  const ui = getUI()
  if (ui.connected) {
    await ui.disconnect()
  }
  ui.setConnectRequestParameters({ state: 'ready', value: { tonProof: payload } })
  let wallet: any
  try {
    wallet = await ui.connectWallet()
  } finally {
    ui.setConnectRequestParameters(null)
  }
  const account = wallet?.account || {}
  const proof = wallet?.connectItems?.tonProof?.proof
  if (!account.address || account.chain !== '-239' || !account.walletStateInit || !account.publicKey) {
    throw new Error('请使用 TON 主网标准钱包，并确认钱包公开信息完整')
  }
  if (!proof || proof.payload !== payload || !proof.signature || !proof.domain?.value) {
    throw new Error('钱包没有返回可验证的 ton_proof，请重试')
  }
  return {
    walletRaw: normalizeTonAddress(account.address),
    verifyPayload: {
      address: account.address,
      network: account.chain,
      publicKey: account.publicKey,
      walletStateInit: account.walletStateInit,
      proof: {
        timestamp: Number(proof.timestamp),
        domain: { lengthBytes: Number(proof.domain.lengthBytes), value: String(proof.domain.value) },
        signature: proof.signature,
        payload: proof.payload,
      },
    },
  }
}

/**
 * Ensures the browser is connected to the wallet already bound to this 3API
 * account. It never sends a transaction; the caller must still confirm TON Connect.
 */
export async function ensureBoundWalletConnected(expectedWalletRaw: string): Promise<void> {
  const ui = getUI()
  if (ui.connected && ui.account) {
    if (ui.account.chain === '-239' && normalizeTonAddress(ui.account.address) === expectedWalletRaw) return
    await ui.disconnect()
  }
  ui.setConnectRequestParameters(null)
  const wallet: any = await ui.connectWallet()
  const connectedRaw = wallet?.account?.address ? normalizeTonAddress(wallet.account.address) : ''
  if (wallet?.account?.chain !== '-239' || connectedRaw !== expectedWalletRaw) {
    await ui.disconnect()
    throw new Error('当前连接的钱包与 3API 账号绑定的钱包不一致，请切换钱包后重试')
  }
}

export async function sendA9WalletTransaction(transaction: {
  validUntil: number
  messages: Array<{ address: string; amount: string; payload: string }>
}, expectedWalletRaw: string): Promise<void> {
  const ui = getUI()
  if (!ui.connected || ui.account?.chain !== '-239' ||
      normalizeTonAddress(ui.account.address) !== expectedWalletRaw) {
    throw new Error('钱包或网络已变化，请核对原订单。')
  }
  const result = await ui.sendTransaction({
    ...transaction,
    from: expectedWalletRaw,
    network: '-239',
  } as Parameters<TonConnectUI['sendTransaction']>[0])
  if (!result || ('hasResponse' in result && result.hasResponse === false)) {
    throw new Error('钱包未返回交易回执，请在钱包内确认交易是否已发出')
  }
}

export async function disconnectA9Wallet(): Promise<void> {
  if (tonUI?.connected) await tonUI.disconnect()
}
