<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  a9API,
  formatA9Raw,
  type A9PaymentView,
  type A9WalletBinding,
} from '@/api/a9'
import { useAppStore } from '@/stores'
import { useA9WalletAuth } from '@/composables/useA9WalletAuth'
import { ensureBoundWalletConnected, sendA9WalletTransaction } from '@/composables/useA9TonConnect'
import { capturePaymentSession } from '@/api/authSession'
import { checkedTransfer, pending, sameInvoice, walletMatches } from './a9PaymentSafety'
import UsdtReference from './UsdtReference.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'

const props = defineProps<{
  show: boolean
  invoice: A9PaymentView | null
  showReference?: boolean
  takeHandoff?: (invoice: A9PaymentView) => boolean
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
const dispatched = ref(false)
const walletReturned = ref(false)
const inspected = ref(false)
const ready = ref(false)
const attempted = ref(false)
let pollTimer: ReturnType<typeof setTimeout> | null = null
let generation = 0
let sameSession = () => false

const current = computed(() => status.value || props.invoice)
const isPaid = computed(() => current.value?.status === 'paid')
const isExpired = computed(() => current.value?.status === 'expired' ||
  Date.parse(current.value?.expires_at || '') <= Date.now())
const canPay = computed(() => !!current.value && ready.value && !attempted.value &&
  current.value.wallet_attempted === false && pending(current.value))
const needsBinding = computed(() => !!current.value && !walletMatches(current.value, boundWallet.value))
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
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = null
}

function invalidate() {
  generation++
  dispatched.value = false
  walletReturned.value = false
  stopPolling()
  inspected.value = false
  ready.value = false
  boundWallet.value = null
  verifying.value = false
  sending.value = false
}

function active(run: number, invoice: A9PaymentView) {
  if (run !== generation || !props.show || !props.invoice || !sameInvoice(invoice, props.invoice)) return false
  if (sameSession()) return true
  invalidate()
  walletError.value = '登录状态已变化，请重新打开订单核对支付进度。'
  return false
}

function close() {
  invalidate()
  emit('close')
}

function accept(invoice: A9PaymentView, fresh: A9PaymentView) {
  if (!sameInvoice(invoice, fresh)) throw new Error('订单信息已变化，请关闭后重新核对。')
  if (fresh.wallet_attempted !== false) attempted.value = true
  inspected.value = true
  status.value = fresh
  if (fresh.status !== 'pending') {
    stopPolling()
    if (fresh.status === 'paid' && invoice.status !== 'paid') emit('paid', fresh)
    emit('refresh')
  }
}

function schedulePoll() {
  stopPolling()
  if (current.value?.status === 'pending') {
    pollTimer = setTimeout(() => refreshStatus(true), 6000)
  }
}

// Unknown outcomes use GET only, even after closing the dialog or reloading.
// Only the server's atomic prepare can move a new invoice into the attempted state.
async function refreshStatus(silent = false) {
  const run = generation
  const invoice = current.value
  if (!invoice || verifying.value || (sending.value && !dispatched.value) ||
      !active(run, invoice) || (inspected.value && invoice.status === 'paid')) return
  stopPolling()
  verifying.value = true
  try {
    const fresh = (await a9API.getPayment(invoice.id)).data
    if (!active(run, invoice)) return
    accept(invoice, fresh)
    if (!active(run, invoice)) return
    if (!attempted.value && pending(fresh)) {
      const wallet = (await a9API.wallet()).data
      if (!active(run, invoice)) return
      boundWallet.value = wallet.bound ? wallet.wallet || null : null
    }
    ready.value = true
    if (!silent || fresh.status === 'paid') walletError.value = ''
  } catch {
    if (!active(run, invoice)) return
    ready.value = false
    if (!silent) walletError.value = '暂时无法确认，请稍后查询原订单，勿重复付款。'
  } finally {
    if (active(run, invoice)) {
      verifying.value = false
      schedulePoll()
    }
  }
}

async function connectBoundWallet() {
  const run = generation
  const invoice = current.value
  if (!invoice || !active(run, invoice) || !canPay.value || binding.value || sending.value || verifying.value) return
  walletError.value = ''
  sending.value = true
  stopPolling()
  try {
    const wallet = boundWallet.value || await bindWallet()
    if (!active(run, invoice)) return
    if (!walletMatches(invoice, wallet)) throw new Error('绑定钱包与订单不一致，请核对原账号。')
    await ensureBoundWalletConnected(invoice.payer_wallet_raw)
    if (!active(run, invoice)) return
    boundWallet.value = wallet
    appStore.showSuccess('TON 钱包已连接')
  } catch {
    if (active(run, invoice)) walletError.value = '请确认所连钱包与订单指定的钱包一致。'
  } finally {
    if (active(run, invoice)) {
      sending.value = false
      schedulePoll()
    }
  }
}

async function payWithWallet(automatic = false) {
  const run = generation
  const invoice = current.value
  if (!invoice || !active(run, invoice) || !canPay.value || !pending(invoice) ||
      needsBinding.value || sending.value || binding.value || verifying.value) return
  sending.value = true
  stopPolling()
  walletError.value = ''
  try {
    await ensureBoundWalletConnected(invoice.payer_wallet_raw)
    if (!active(run, invoice)) return
    // Recheck the order after leaving the page for wallet connection.
    const before = (await a9API.getPayment(invoice.id)).data
    if (!active(run, invoice)) return
    accept(invoice, before)
    if (!active(run, invoice) || !pending(before) || attempted.value) return
    const binding = (await a9API.wallet()).data
    if (!active(run, invoice)) return
    if (!binding.bound || !walletMatches(invoice, binding.wallet)) throw new Error('钱包绑定已变化')
    if (automatic && document.visibilityState === 'hidden') return
    attempted.value = true
    const prepared = (await a9API.preparePayment(invoice.id)).data
    if (!active(run, invoice)) return
    const final = (await a9API.getPayment(invoice.id)).data
    if (!active(run, invoice)) return
    accept(invoice, final)
    if (!active(run, invoice) || !pending(final)) return
    const confirmed = (await a9API.wallet()).data
    if (!active(run, invoice)) return
    if (!confirmed.bound || !walletMatches(invoice, confirmed.wallet)) throw new Error('钱包绑定已变化')
    if (final.wallet_attempted !== true) throw new Error('付款状态尚未确认')
    const transaction = checkedTransfer(final, prepared)
    dispatched.value = true
    schedulePoll()
    await sendA9WalletTransaction(transaction, invoice.payer_wallet_raw)
    if (active(run, invoice) && current.value?.status === 'pending') {
      walletReturned.value = true
      appStore.showSuccess('钱包已返回，等待链上确认')
    }
  } catch {
    if (!active(run, invoice)) return
    if (current.value?.status === 'paid') return
    if (!attempted.value) ready.value = false
    walletError.value = attempted.value
      ? '未能确认付款结果，请查询原订单或联系客服，勿重复转账。'
      : '连接或核验失败，请核对账号和钱包后查询订单。'
  } finally {
    if (active(run, invoice)) {
      sending.value = false
      if (attempted.value && current.value?.status === 'pending') void refreshStatus(true)
      else schedulePoll()
    }
  }
}

watch(
  () => [props.show, props.invoice?.id] as const,
  ([show]) => {
    invalidate()
    status.value = props.invoice
    attempted.value = props.invoice?.wallet_attempted === true
    walletError.value = ''
    sameSession = capturePaymentSession()
    if (!show || !props.invoice) return
    const invoice = props.invoice
    const run = generation
    const automatic = props.takeHandoff?.(invoice)
    void refreshStatus().then(() => {
      if (!automatic || !active(run, invoice) || document.visibilityState === 'hidden') return
      // payWithWallet checks the fresh status and binding again before prepare.
      return payWithWallet(true)
    })
  },
  { immediate: true }
)

// Revalidate on resume. A stale response must never dispatch a wallet request.
function onVisibilityChange() {
  if (document.visibilityState === 'visible' && props.show) void refreshStatus(true)
}
onMounted(() => document.addEventListener('visibilitychange', onVisibilityChange))
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
  invalidate()
})
</script>

<template>
  <BaseDialog :show="show" title="使用 A9 支付" width="narrow" @close="close">
    <div v-if="current && !inspected" class="space-y-3">
      <p role="status">{{ walletError || '正在核对原订单…' }}</p>
      <button v-if="walletError" type="button" class="btn-secondary w-full" data-testid="a9-query-button"
        :disabled="verifying" @click="refreshStatus()">查询支付进度</button>
      <button type="button" class="btn-secondary w-full" @click="close">关闭</button>
    </div>
    <div v-else-if="current" class="space-y-4" data-testid="a9-payment-dialog">
      <div class="rounded-2xl border border-gray-100 bg-gray-50 p-4 dark:border-dark-700 dark:bg-dark-800">
        <div class="flex items-center justify-between gap-3">
          <span class="text-sm text-gray-500 dark:text-gray-400">应付 A9</span>
          <strong class="min-w-0 break-all text-right text-2xl tabular-nums text-gray-950 dark:text-white">{{ formatA9Raw(current.amount_a9_raw) }} A9</strong>
        </div>
        <UsdtReference v-if="showReference && !isPaid && current.amount_a9_raw === invoice?.amount_a9_raw"
          class="block text-right text-gray-600 dark:text-gray-300" :raw="current.amount_a9_raw" detail />
        <div class="mt-3 space-y-1.5 text-xs text-gray-500 dark:text-gray-400">
          <div class="flex justify-between gap-3"><span>{{ orderTypeLabel }}</span><span class="min-w-0 break-all text-right font-mono">{{ current.order_no }}</span></div>
          <div class="flex justify-between gap-3"><span>付款钱包</span><span class="font-mono" :title="current.payer_wallet">{{ shortAddress(current.payer_wallet) }}</span></div>
          <div class="flex justify-between gap-3"><span>收款钱包</span><span class="font-mono" :title="current.merchant_wallet">{{ shortAddress(current.merchant_wallet) }}</span></div>
          <div class="flex justify-between gap-3"><span class="shrink-0">链上备注</span><span class="min-w-0 break-all text-right font-mono">{{ current.payment_memo }}</span></div>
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
      <div v-else-if="isExpired || current.status === 'cancelled'" class="rounded-2xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-500/20 dark:bg-amber-500/10 dark:text-amber-200" role="alert">
        支付窗口已关闭。如已发起转账，请查询原订单或联系客服，勿重复支付。
      </div>
      <div v-else-if="sending" role="status" class="flex items-center gap-3 rounded-xl bg-primary-50 p-3 text-sm text-primary-800 dark:bg-primary-500/10 dark:text-primary-200">
        <span class="h-4 w-4 shrink-0 rounded-full border-2 border-current border-t-transparent motion-safe:animate-spin" aria-hidden="true"></span>
        {{ dispatched ? '请在 TON 钱包核对金额、地址和备注并确认。' : '正在连接 TON 钱包并核对订单…' }}
      </div>
      <div v-else-if="walletReturned" data-testid="a9-query-only" class="rounded-xl bg-primary-50 p-3 text-sm text-primary-800 dark:bg-primary-500/10 dark:text-primary-200" role="status">
        钱包已返回，正在等待链上确认。页面会自动更新，请勿重复转账。
      </div>
      <div v-else-if="attempted" data-testid="a9-query-only" class="rounded-xl bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-500/10 dark:text-amber-200" role="status">
        这笔订单可能已发起支付，或属于无法确认付款记录的历史订单。仅可查询原订单，请勿再次转账。如未完成付款，请提供订单号，联系客服核对。
      </div>
      <div v-else class="rounded-2xl border border-primary-200 bg-primary-50 px-4 py-3 text-xs leading-5 text-primary-800 dark:border-primary-500/20 dark:bg-primary-500/10 dark:text-primary-200">
        请在 TON 钱包内核对收款地址、A9 数量与备注。每笔订单只能发起一次付款，取消或中断后请查询原订单。
      </div>

      <div v-if="walletError" class="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 dark:border-red-900/60 dark:bg-red-950/30 dark:text-red-300" role="alert">
        {{ walletError }}
      </div>

      <div v-if="canPay && needsBinding" class="rounded-2xl border border-gray-200 bg-white p-4 dark:border-dark-700 dark:bg-dark-900">
        <p class="text-sm font-semibold text-gray-900 dark:text-white">先绑定并连接付款钱包</p>
        <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">只有订单指定的付款钱包转入 A9 才能自动入账。连接时仅验证钱包归属，不会转账。</p>
        <button type="button" class="btn-secondary mt-3 w-full justify-center rounded-xl px-4 py-2.5" :disabled="binding || sending" @click="connectBoundWallet">
          {{ binding ? '等待钱包确认...' : (boundWallet ? '连接已绑定的钱包' : '连接并绑定 TON 钱包') }}
        </button>
      </div>

      <div class="flex flex-col gap-2">
        <button
          v-if="canPay && !needsBinding && !sending"
          type="button"
          class="btn-primary min-h-11 w-full justify-center rounded-xl px-4 py-2.5"
          :disabled="sending || verifying"
          data-testid="a9-pay-button"
          @click="payWithWallet()"
        >
          {{ '使用 TON 钱包支付 ' + formatA9Raw(current.amount_a9_raw) + ' A9' }}
        </button>
        <button
          v-if="!isPaid"
          type="button"
          class="btn-secondary w-full justify-center rounded-xl px-4 py-2.5"
          :disabled="verifying || (sending && !dispatched)"
          data-testid="a9-query-button"
          @click="refreshStatus()"
        >
          {{ verifying ? '正在查询支付进度...' : '查询支付进度' }}
        </button>
        <button type="button" class="btn-secondary w-full justify-center rounded-xl px-4 py-2.5" @click="close">
          {{ isPaid ? '完成' : '关闭' }}
        </button>
      </div>
      <p class="text-center text-[11px] text-gray-400 dark:text-gray-500">链上确认由 TonCenter 索引与 3API 后台核验。钱包支付网络费（TON）由付款方承担。</p>
    </div>
  </BaseDialog>
</template>
