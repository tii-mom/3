import { ref } from 'vue'
import { a9API, type A9WalletBinding } from '@/api/a9'
import { useAuthStore } from '@/stores/auth'
import { connectA9WalletWithProof } from './useA9TonConnect'

function walletError(error: any): Error {
  const message = String(error?.message || '')
  if (/user rejected|rejected|cancelled|canceled|closed/i.test(message)) return new Error('已取消钱包连接')
  if (message.startsWith('A9_') || message.startsWith('WALLET_')) return error
  return new Error(message || 'TON 钱包连接失败，请重试')
}

export function useA9WalletAuth() {
  const authStore = useAuthStore()
  const busy = ref(false)

  async function loginWithWallet(): Promise<void> {
    if (busy.value) return
    busy.value = true
    try {
      const challenge = (await a9API.challenge()).data
      const { verifyPayload } = await connectA9WalletWithProof(challenge.payload)
      const response = (await a9API.verify(verifyPayload)).data
      authStore.setA9AuthResponse(response)
    } catch (error: any) {
      throw walletError(error)
    } finally {
      busy.value = false
    }
  }

  async function bindWallet(): Promise<A9WalletBinding> {
    if (busy.value) throw new Error('钱包连接处理中，请稍候')
    busy.value = true
    try {
      const challenge = (await a9API.bindChallenge()).data
      const { verifyPayload } = await connectA9WalletWithProof(challenge.payload)
      const response = (await a9API.bindVerify(verifyPayload)).data
      if (!response.bound || !response.wallet) throw new Error('钱包绑定未完成，请重试')
      return response.wallet
    } catch (error: any) {
      throw walletError(error)
    } finally {
      busy.value = false
    }
  }

  return { busy, loginWithWallet, bindWallet }
}
