<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  a9API,
  formatA9Raw,
  type A9PaymentView,
  type A9WalletBinding,
} from '@/api/a9'
import { useAppStore } from '@/stores'
import { useA9WalletAuth } from '@/composables/useA9WalletAuth'
import { ensureBoundWalletConnected, sendA9WalletTransaction } from '@/composables/useA9TonConnect'
import BaseDialog from '@/components/common/BaseDialog.vue'

const props = defineProps<{
  show: boolean
  invoice: A9PaymentView | null
}>()
const emit = defineEmits<{
  close: []
  paid: [invoice: A9PaymentView]
  refresh: []
}>()

const appStore = useAppStore()
const { bindWallet, busy: binding } = useA9WalletAuth()
const boundWallet = ref<A9WalletBinding | null>(null)
const sending = ref(false)
const verifying = ref(false)
const walletError = ref('')
const status = ref<A9PaymentView | null>(null)
let pollTimer: ReturnType<typeof setTimeout> | null = null
let stopped = false

const current = computed(() => status.value || props.invoice)
const isPaid = computed(() => current.value?.status === 'paid')
const isExpired = computed(() => {
  if (!current.value) return true
  if (current.value.status === 'expired') return true
  return new Date(current.value.expires_at).getTime() <= Date.now()
})
const needsBinding = computed(() =>
  !!current.value && (
    !boundWallet.value ||
    boundWallet.value.wallet_raw.toLowerCase() !== current.value.payer_wallet_raw.toLowerCase()
  )
)
const orderTypeLabel = computed(() => {
  switch (current.value?.order_type) {
    case 'balance': return '余额充值单'
    case 'subscription': return '订阅单'
    default: return '商城订单'
  }
})
const paidMessage = computed(() =>
  current.value?.order_type === 'shop' || !current.value?.order_type
    ? '链上已确认收到 A9，订单已进入交付流程。'
    : '链上已确认收到 A9，权益正在入账。'
)

function formatTime(value?: string): string {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function shortAddress(value?: string): string {
  if (!value) return '-'
  return value.length > 20 ? `${value.slice(0, 8)}…${value.slice(-8)}` : value
}

function stopPolling() {
  stopped = true
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = null
}

async function loadBoundWallet() {
  try {
    const res = (await a9API.wallet()).data
    boundWallet.value = res.bound ? (res.wallet || null) : null
  } catch {
    boundWallet.value = null
  }
}

async function connectBoundWallet() {
  if (binding.value || !current.value) return
  walletError.value = ''
  try {
    if (!boundWallet.value) {
      boundWallet.value = await bindWallet()
    }
    if (boundWallet.value.wallet_raw.toLowerCase() !== current.value.payer_wallet_raw.toLowerCase()) {
      throw new Error('当前账号绑定的钱包与该订单付款钱包不一致，请重新下单')
    }
    await ensureBoundWalletConnected(current.value.payer_wallet_raw)
    appStore.showSuccess('TON 钱包已连接')
  } catch (error: any) {
    walletError.value = error?.message || '连接 TON 钱包失败，请重试'
  }
}

async function refreshStatus(options: { silent?: boolean; triggerVerify?: boolean } = {}) {
  if (!current.value) return
  if (!options.silent) verifying.value = true
  try {
    const res = (options.triggerVerify
      ? await a9API.verifyPayment(current.value.id)
      : await a9API.getPayment(current.value.id)).data
    status.value = res
    if (res.status === 'paid') {
      stopPolling()
      emit('paid', res)
      emit('refresh')
    } else if (['expired', 'review', 'cancelled'].includes(res.status)) {
      stopPolling()
      emit('refresh')
    }
  } catch (error: any) {
    if (!options.silent) appStore.showError(error?.message || '查询 A9 支付状态失败')
  } finally {
    if (!options.silent) verifying.value = false
  }
}

async function payWithWallet() {
  if (!current.value || sending.value) return
  walletError.value = ''
  const invoice = current.value
  try {
    if (needsBinding.value) {
      await connectBoundWallet()
      if (!boundWallet.value) return
    } else {
      await ensureBoundWalletConnected(invoice.payer_wallet_raw)
    }
    sending.value = true
    const prepared = (await a9API.preparePayment(invoice.id)).data
    await sendA9WalletTransaction({
      validUntil: prepared.valid_until,
      messages: prepared.messages,
    })
    appStore.showSuccess('交易已提交，正在等待链上确认')
    await refreshStatus({ triggerVerify: true, silent: true })
    schedulePoll()
  } catch (error: any) {
    walletError.value = error?.message || '发起 A9 支付失败'
  } finally {
    sending.value = false
  }
}

function schedulePoll() {
  if (stopped || !current.value || !['pending'].includes(current.value.status)) return
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = setTimeout(async () => {
    if (stopped) return
    await refreshStatus({ silent: true, triggerVerify: true })
    if (!stopped && current.value?.status === 'pending') {
      await loadBoundWallet()
      schedulePoll()
    }
  }, 6000)
}

watch(
  () => [props.show, props.invoice?.id] as const,
  async ([show]) => {
    if (!show) {
      stopPolling()
      return
    }
    stopped = false
    status.value = props.invoice
    walletError.value = ''
    await loadBoundWallet()
    schedulePoll()
  },
  { immediate: true }
)

onBeforeUnmount(stopPolling)
</script>

<template>
  <BaseDialog :show="show" title="使用 A9 支付" width="narrow" @close="emit('close')">
    <div v-if="current" class="space-y-4" data-testid="a9-payment-dialog">
      <div class="rounded-2xl border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800">
        <div class="flex items-center justify-between gap-3">
          <span class="text-sm text-gray-500 dark:text-gray-400">应付 A9</span>
          <strong class="text-2xl tabular-nums text-gray-950 dark:text-white">{{ formatA9Raw(current.amount_a9_raw) }} A9</strong>
        </div>
        <div class="mt-3 space-y-1.5 text-xs text-gray-500 dark:text-gray-400">
          <div class="flex justify-between gap-3"><span>{{ orderTypeLabel }}</span><span class="font-mono">{{ current.order_no }}</span></div>
          <div class="flex justify-between gap-3"><span>付款钱包</span><span class="font-mono" :title="current.payer_wallet">{{ shortAddress(current.payer_wallet) }}</span></div>
          <div class="flex justify-between gap-3"><span>收款钱包</span><span class="font-mono" :title="current.merchant_wallet">{{ shortAddress(current.merchant_wallet) }}</span></div>
          <div class="flex justify-between gap-3"><span>链上备注</span><span class="font-mono">{{ current.payment_memo }}</span></div>
          <div class="flex justify-between gap-3"><span>支付截止</span><span>{{ formatTime(current.expires_at) }}</span></div>
        </div>
      </div>

      <div v-if="isPaid" class="rounded-2xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm font-semibold text-emerald-800 dark:border-emerald-500/20 dark:bg-emerald-500/10 dark:text-emerald-200" role="status">
        {{ paidMessage }}
        <a v-if="current.tx_hash" class="mt-1 block break-all font-mono text-xs font-normal" target="_blank" rel="noopener noreferrer" :href="`https://tonviewer.com/transaction/${current.tx_hash}`">{{ current.tx_hash }}</a>
      </div>
      <div v-else-if="current.status === 'review'" class="rounded-2xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200" role="alert">
        已检测到这笔订单的转账，但金额或时间不符合自动入账条件，已转人工核对。请勿重复支付，并联系客服处理。
      </div>
      <div v-else-if="isExpired" class="rounded-2xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200" role="alert">
        支付窗口已过期，请返回重新下单。若你已付款，可点击下方「我已支付，重新核验」并联系客服。
      </div>
      <div v-else class="rounded-2xl border border-primary-200 bg-primary-50 px-4 py-3 text-xs leading-5 text-primary-800 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-200">
        支付通过 TON 钱包签名完成：请在钱包内核对收款地址、A9 数量与备注后确认。3API 不会索取助记词或私钥；链上确认后订单会自动进入交付。
      </div>

      <div v-if="walletError" class="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300" role="alert">
        {{ walletError }}
      </div>

      <div v-if="needsBinding && !isPaid && !isExpired" class="rounded-2xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
        <p class="text-sm font-semibold text-gray-900 dark:text-white">先绑定并连接付款钱包</p>
        <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">只有订单指定的付款钱包转入 A9 才能自动入账。连接时仅验证钱包归属，不会转账。</p>
        <button type="button" class="btn-secondary mt-3 w-full justify-center rounded-xl px-4 py-2.5" :disabled="binding || sending" @click="connectBoundWallet">
          {{ binding ? '等待钱包确认...' : (boundWallet ? '连接已绑定的钱包' : '连接并绑定 TON 钱包') }}
        </button>
      </div>

      <div class="flex flex-col gap-2">
        <button
          v-if="!isPaid && !isExpired && current.status === 'pending' && !needsBinding"
          type="button"
          class="btn-primary min-h-11 w-full justify-center rounded-xl px-4 py-2.5"
          :disabled="sending || verifying"
          data-testid="a9-pay-button"
          @click="payWithWallet"
        >
          {{ sending ? '等待钱包签名...' : '使用 TON 钱包支付 ' + formatA9Raw(current.amount_a9_raw) + ' A9' }}
        </button>
        <button
          v-if="!isPaid && current.status !== 'cancelled'"
          type="button"
          class="btn-secondary w-full justify-center rounded-xl px-4 py-2.5"
          :disabled="verifying || sending"
          @click="refreshStatus({ triggerVerify: true })"
        >
          {{ verifying ? '正在核验链上记录...' : '我已支付，重新核验' }}
        </button>
        <button type="button" class="btn-secondary w-full justify-center rounded-xl px-4 py-2.5" @click="emit('close')">
          {{ isPaid ? '完成' : '稍后支付' }}
        </button>
      </div>
      <p class="text-center text-[11px] text-gray-400 dark:text-gray-500">链上确认由 TonCenter 索引与 3API 后台核验；钱包支付网络费（TON）由付款方承担。</p>
    </div>
  </BaseDialog>
</template>
