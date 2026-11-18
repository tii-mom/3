<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import {
  publicShopAPI,
  findGuestOrder,
  formatCNY,
  FULFILLMENT_LABELS,
  type GuestOrderLookup
} from '@/api/publicShop'
import { useClipboard } from '@/composables/useClipboard'
import DeliveryForm from '@/components/shop/DeliveryForm.vue'

const route = useRoute()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

/** 售后 QQ：与首页保持同一个号码 */
const QQ_AFTERSALES = '290115835'

const orderNo = ref('')
const contact = ref('')
const loading = ref(false)
const searched = ref(false)
const order = ref<GuestOrderLookup | null>(null)

/** 安全格式化时间：空值/非法值兜底为「—」，避免渲染 Invalid Date */
function formatDateTime(value?: string | null): string {
  if (!value) return '—'
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString('zh-CN')
}

const statusLabel = computed(() => {
  const labels: Record<string, string> = {
    pending: '待支付',
    paid: '已支付',
    fulfilled: '已完成',
    cancelled: '已取消',
    refunded: '已退款',
    failed: '失败'
  }
  return labels[order.value?.status || ''] || order.value?.status || '-'
})

/** 状态语气：成功用荧光绿，失败用珊瑚，未支付用虚线中性 */
const statusTone = computed(() => {
  const status = order.value?.status
  if (status === 'paid' || status === 'fulfilled') return 'ok'
  if (status === 'cancelled' || status === 'refunded' || status === 'failed') return 'bad'
  return 'idle'
})

const fulfilmentLabel = computed(() => {
  const labels: Record<string, string> = { pending: '待处理', fulfilled: '已交付', failed: '处理失败' }
  return labels[order.value?.fulfillment_status || ''] || '-'
})

const canEditDelivery = computed(() => {
  if (!order.value) return false
  if (order.value.status === 'cancelled' || order.value.status === 'refunded') return false
  return order.value.status !== 'pending'
})

onMounted(() => {
  const no = String(route.query.no || '')
  const ct = String(route.query.contact || '')
  if (no) {
    orderNo.value = no
    if (ct) contact.value = ct
    else {
      const saved = findGuestOrder(no)
      if (saved) contact.value = saved.contact
    }
    void search()
  }
})

async function search() {
  const no = orderNo.value.trim()
  const ct = contact.value.trim()
  if (!no || !ct) {
    appStore.showToast('error', '请填写订单号和联系方式', 3000)
    return
  }
  loading.value = true
  searched.value = true
  try {
    const response = await publicShopAPI.lookupOrder({ order_no: no, contact: ct })
    order.value = response.data || null
  } catch (error: any) {
    order.value = null
    appStore.showToast('error', error?.message || '没有找到这张订单，请核对订单号与联系方式', 3500)
  } finally {
    loading.value = false
  }
}

function copyQQ() {
  void copyToClipboard(QQ_AFTERSALES, `售后 QQ 已复制：${QQ_AFTERSALES}`)
}
</script>

<template>
  <div class="lookup">
    <div class="lk-grain" aria-hidden="true" />

    <header class="lk-nav">
      <div class="lk-wrap lk-nav__in">
        <RouterLink class="lk-brand" to="/">
          <span class="lk-brand__mark">3</span>
          <span class="lk-brand__name">3API</span>
          <span class="lk-brand__tag">订单查询</span>
        </RouterLink>
        <RouterLink class="lk-back" to="/">返回首页</RouterLink>
      </div>
    </header>

    <main class="lk-wrap lk-main">
      <section class="lk-head">
        <span class="lk-eyebrow">ORDER LOOKUP / 订单查询</span>
        <h1>查你的订单</h1>
        <p>输入订单号和下单时填写的联系方式，查看进度并补交所需信息。订单号在支付完成页和下单后的提示里都能找到。</p>
      </section>

      <section class="lk-card lk-search">
        <div class="lk-fields">
          <label class="lk-field">
            <span>订单号</span>
            <input v-model="orderNo" type="text" placeholder="例如 C20260909AB12CD" autocomplete="off" />
          </label>
          <label class="lk-field">
            <span>联系方式</span>
            <input v-model="contact" type="text" placeholder="下单时填写的手机号或邮箱" autocomplete="off" />
          </label>
        </div>
        <button type="button" class="lk-submit" :disabled="loading" @click="search">
          {{ loading ? '查询中…' : '查询订单' }}
        </button>
        <p class="lk-help">
          查不到？加售后 QQ
          <button type="button" class="lk-help__copy" @click="copyQQ">{{ QQ_AFTERSALES }}</button>
          ，把订单号发过去，人工帮你查。
        </p>
      </section>

      <section v-if="order" class="lk-card">
        <header class="lk-order__head">
          <div>
            <p class="lk-order__no">{{ order.order_no }}</p>
            <p class="lk-order__name">{{ order.snapshot_name }}</p>
          </div>
          <div class="lk-order__status">
            <span class="lk-status" :class="`lk-status--${statusTone}`">{{ statusLabel }}</span>
            <span class="lk-status lk-status--muted">
              {{ FULFILLMENT_LABELS[order.snapshot_fulfillment_mode] }} · {{ fulfilmentLabel }}
            </span>
          </div>
        </header>

        <dl class="lk-meta">
          <div>
            <dt>金额</dt>
            <dd>¥{{ formatCNY(order.snapshot_price_cny_minor) }}</dd>
          </div>
          <div>
            <dt>下单时间</dt>
            <dd>{{ formatDateTime(order.created_at) }}</dd>
          </div>
          <div v-if="order.paid_at">
            <dt>支付时间</dt>
            <dd>{{ formatDateTime(order.paid_at) }}</dd>
          </div>
          <div v-if="order.rental_duration">
            <dt>租期</dt>
            <dd>{{ order.rental_duration }}</dd>
          </div>
        </dl>

        <div v-if="order.fulfillment_note" class="lk-note">
          <p class="lk-note__title">处理备注</p>
          <p class="lk-note__body">{{ order.fulfillment_note }}</p>
        </div>

        <div v-if="order.delivery_submitted" class="lk-note lk-note--ok">
          <p class="lk-note__title">资料已提交</p>
          <p class="lk-note__body">
            {{ order.delivery_hint ? `已收到：${order.delivery_hint}` : '管理员正在处理，请稍候' }}
            如信息填错，可以在下方重新提交。
          </p>
        </div>

        <div v-if="order.status === 'pending'" class="lk-note lk-note--warn">
          <p class="lk-note__title">订单尚未支付</p>
          <p class="lk-note__body">支付完成后才能提交充值所需的信息。</p>
        </div>

        <div v-else-if="canEditDelivery" class="lk-deliver">
          <DeliveryForm
            mode="guest"
            :fulfillment-mode="order.snapshot_fulfillment_mode"
            :order-no="order.order_no"
            :contact="contact.trim()"
            :submitted="order.delivery_submitted"
            :hint="order.delivery_hint || ''"
            @submitted="search()"
          />
        </div>
      </section>

      <section v-else-if="searched && !loading" class="lk-empty">
        <p class="lk-empty__title">没有查到这张订单</p>
        <p class="lk-empty__hint">请核对订单号与联系方式是否与下单时一致；确实找不到就把订单号发给售后 QQ。</p>
      </section>
    </main>
  </div>
</template>

<style scoped>
/* 与首页同一套令牌：荧光绿强调、墨黑描边、奶油纸底、无模糊硬阴影 */
.lookup {
  --sh-lime: #c7ff00;
  --sh-ink: #17131f;
  --sh-paper: #fbfaf5;
  --sh-pale: #f3f0fa;
  --sh-line: #d9d5df;
  --sh-muted: #726d7f;
  --sh-body: #4a4457;
  --sh-white: #ffffff;
  --sh-coral: #ff6959;

  /* 卡片内部固定深字：深色主题下卡片仍是白底 */
  --lk-ink: #17131f;
  --lk-muted: #5b5568;

  --sh-bd: 3px;
  --sh-s1: 4px 4px 0 var(--sh-ink);
  --sh-s2: 6px 6px 0 var(--sh-ink);
  --sh-max: 840px;

  position: relative;
  min-height: 100vh;
  background: var(--sh-paper);
  color: var(--sh-ink);
  font-family: 'Outfit', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', system-ui, sans-serif;
  line-height: 1.6;
  overflow-x: clip;
  -webkit-font-smoothing: antialiased;
}

.lk-grain {
  position: fixed;
  inset: 0;
  z-index: 3;
  pointer-events: none;
  opacity: 0.055;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='140' height='140'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='140' height='140' filter='url(%23n)'/%3E%3C/svg%3E");
}

.lk-wrap {
  width: min(100% - 48px, var(--sh-max));
  margin-inline: auto;
}

/* ---------- 导航 ---------- */
.lk-nav {
  position: sticky;
  top: 0;
  z-index: 40;
  background: color-mix(in srgb, var(--sh-paper) 92%, transparent);
  backdrop-filter: blur(10px);
  border-bottom: var(--sh-bd) solid var(--sh-ink);
}

.lk-nav__in {
  height: 68px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.lk-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  color: inherit;
  text-decoration: none;
}

.lk-brand__mark {
  width: 36px;
  height: 36px;
  display: grid;
  place-items: center;
  border-radius: 10px;
  background: var(--sh-ink);
  color: var(--sh-lime);
  border: var(--sh-bd) solid var(--sh-ink);
  font-size: 20px;
  font-weight: 800;
  line-height: 1;
  padding-top: 2px;
}

.lk-brand__name {
  font-size: 19px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.lk-brand__tag {
  font-size: 10.5px;
  font-weight: 700;
  color: var(--sh-muted);
  border: 1.5px solid var(--sh-line);
  border-radius: 999px;
  padding: 3px 8px;
  white-space: nowrap;
}

.lk-back {
  display: inline-flex;
  align-items: center;
  height: 38px;
  padding: 0 16px;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  background: var(--sh-white);
  color: var(--lk-ink);
  font-size: 13px;
  font-weight: 800;
  text-decoration: none;
  box-shadow: 3px 3px 0 var(--sh-ink);
  transition: transform 0.12s ease-out, box-shadow 0.12s ease-out;
}

.lk-back:hover {
  transform: translate(-1px, -1px);
  box-shadow: 4px 4px 0 var(--sh-ink);
}

/* ---------- 主体 ---------- */
.lk-main {
  padding: 44px 0 96px;
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.lk-head {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 22px;
  border-top: var(--sh-bd) solid var(--sh-ink);
}

.lk-eyebrow {
  display: inline-flex;
  align-items: center;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  background: var(--sh-white);
  color: var(--lk-ink);
  padding: 5px 12px;
  font-size: 11.5px;
  font-weight: 800;
  letter-spacing: 0.08em;
}

.lk-head h1 {
  margin: 0;
  font-size: clamp(32px, 5vw, 48px);
  line-height: 1.06;
  font-weight: 800;
  letter-spacing: -0.03em;
  -webkit-text-stroke: 0.35px currentColor;
}

.lk-head p {
  margin: 0;
  max-width: 620px;
  font-size: 14px;
  line-height: 1.8;
  color: var(--sh-body);
}

.lk-card {
  background: var(--sh-white);
  color: var(--lk-ink);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 16px;
  box-shadow: var(--sh-s2);
  padding: 24px;
}

.lk-search {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.lk-fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}

.lk-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.lk-field span {
  font-size: 12.5px;
  font-weight: 800;
  color: var(--lk-ink);
  letter-spacing: 0.02em;
}

.lk-field input {
  height: 46px;
  padding: 0 13px;
  border-radius: 10px;
  border: 2px solid var(--lk-ink);
  background: var(--sh-white);
  color: var(--lk-ink);
  font-size: 14px;
  font-family: inherit;
  outline: none;
  transition: box-shadow 0.14s ease-out;
}

.lk-field input::placeholder {
  color: #9a94a6;
}

.lk-field input:focus {
  box-shadow: 3px 3px 0 var(--lk-ink);
}

.lk-submit {
  height: 50px;
  border: var(--sh-bd) solid var(--lk-ink);
  border-radius: 12px;
  background: var(--sh-lime);
  color: var(--lk-ink);
  font-family: inherit;
  font-size: 15px;
  font-weight: 800;
  cursor: pointer;
  box-shadow: var(--sh-s1);
  transition: transform 0.12s ease-out, box-shadow 0.12s ease-out, background 0.12s ease-out;
}

.lk-submit:hover:not(:disabled) {
  transform: translate(-1px, -1px);
  box-shadow: 5px 5px 0 var(--lk-ink);
}

.lk-submit:active:not(:disabled) {
  transform: translate(2px, 2px);
  box-shadow: 1px 1px 0 var(--lk-ink);
}

.lk-submit:disabled {
  background: #f3f0fa;
  color: #8b8499;
  cursor: not-allowed;
  box-shadow: none;
}

.lk-help {
  font-size: 12px;
  color: var(--lk-muted);
}

.lk-help__copy {
  font-family: inherit;
  font-size: 12px;
  font-weight: 800;
  color: var(--lk-ink);
  background: transparent;
  border: 0;
  border-bottom: 2px dashed rgba(23, 19, 31, 0.45);
  padding: 0 1px;
  cursor: pointer;
}

.lk-help__copy:hover {
  background: var(--sh-lime);
}

/* ---------- 订单结果 ---------- */
.lk-order__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding-bottom: 18px;
  border-bottom: 2px dashed rgba(23, 19, 31, 0.22);
}

.lk-order__no {
  font-family: 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  color: var(--lk-muted);
  letter-spacing: 0.02em;
}

.lk-order__name {
  margin: 6px 0 0;
  font-size: 20px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--lk-ink);
}

.lk-order__status {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 6px;
}

.lk-status {
  padding: 4px 11px;
  border-radius: 999px;
  border: 2px solid var(--lk-ink);
  font-size: 11.5px;
  font-weight: 800;
  white-space: nowrap;
  background: var(--sh-white);
  color: var(--lk-ink);
}

.lk-status--ok {
  background: var(--sh-lime);
}

.lk-status--bad {
  background: var(--sh-coral);
}

.lk-status--idle {
  border-style: dashed;
}

.lk-status--muted {
  border-width: 1.5px;
  border-color: rgba(23, 19, 31, 0.3);
  color: var(--lk-muted);
  font-weight: 700;
}

.lk-meta {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 16px;
  margin: 20px 0 0;
}

.lk-meta dt {
  font-size: 11.5px;
  font-weight: 700;
  color: var(--lk-muted);
}

.lk-meta dd {
  margin: 6px 0 0;
  font-size: 14px;
  font-weight: 700;
  color: var(--lk-ink);
  font-variant-numeric: tabular-nums;
}

.lk-note {
  margin-top: 18px;
  padding: 14px 16px;
  border-radius: 12px;
  border: 2px solid rgba(23, 19, 31, 0.28);
  background: #f3f0fa;
}

.lk-note--ok {
  border-color: var(--lk-ink);
  background: color-mix(in srgb, var(--sh-lime) 35%, #ffffff);
}

.lk-note--warn {
  border-color: var(--lk-ink);
  background: color-mix(in srgb, var(--sh-coral) 22%, #ffffff);
}

.lk-note__title {
  font-size: 13px;
  font-weight: 800;
  color: var(--lk-ink);
}

.lk-note__body {
  margin: 6px 0 0;
  font-size: 13px;
  line-height: 1.75;
  color: var(--lk-muted);
  white-space: pre-wrap;
}

.lk-deliver {
  margin-top: 22px;
  padding-top: 22px;
  border-top: 2px dashed rgba(23, 19, 31, 0.22);
}

/* 交付表单：收敛成描边组件，与整页一致。
   选择器统一带 .lookup 前缀，压过组件自带的 .dark 覆盖（同权重时顺序不可靠）。 */
.lookup .lk-deliver :deep(.delivery__title) {
  font-weight: 800;
  color: var(--lk-ink);
}

.lookup .lk-deliver :deep(.delivery__toggle) {
  color: var(--lk-ink);
  font-weight: 700;
  border-bottom: 2px dashed rgba(23, 19, 31, 0.45);
  border-radius: 0;
  padding: 2px 0;
}

.lookup .lk-deliver :deep(.delivery__field span) {
  font-weight: 700;
  color: var(--lk-ink);
}

.lookup .lk-deliver :deep(.delivery__field input),
.lookup .lk-deliver :deep(.delivery__field textarea),
.lookup .lk-deliver :deep(.delivery__field select) {
  border: 2px solid var(--lk-ink);
  border-radius: 10px;
  background: var(--sh-white);
  color: var(--lk-ink);
}

.lookup .lk-deliver :deep(.delivery__guide) {
  border: 2px dashed rgba(23, 19, 31, 0.28);
  border-radius: 10px;
  background: #fbfaf5;
  color: var(--lk-muted);
}

.lookup .lk-deliver :deep(.delivery__done) {
  border: 2px solid var(--lk-ink);
  border-radius: 12px;
  background: color-mix(in srgb, var(--sh-lime) 35%, #ffffff);
}

.lookup .lk-deliver :deep(.delivery__done-title) {
  color: var(--lk-ink);
  font-weight: 800;
}

.lookup .lk-deliver :deep(.delivery__done-body) {
  color: var(--lk-muted);
}

.lookup .lk-deliver :deep(.delivery__submit) {
  border: var(--sh-bd) solid var(--lk-ink);
  border-radius: 12px;
  background: var(--sh-lime);
  color: var(--lk-ink);
  font-weight: 800;
  box-shadow: var(--sh-s1);
}

.lookup .lk-deliver :deep(.delivery__submit:disabled) {
  background: #f3f0fa;
  color: #8b8499;
  border-color: rgba(23, 19, 31, 0.24);
  box-shadow: none;
}

.lookup .lk-deliver :deep(.delivery__hint) {
  color: var(--lk-muted);
}

/* ---------- 空态 ---------- */
.lk-empty {
  border: var(--sh-bd) dashed var(--sh-ink);
  border-radius: 16px;
  padding: 44px 24px;
  text-align: center;
  background: transparent;
}

.lk-empty__title {
  font-size: 17px;
  font-weight: 800;
  color: var(--sh-ink);
}

.lk-empty__hint {
  margin-top: 8px;
  font-size: 13px;
  line-height: 1.75;
  color: var(--sh-muted);
}

@media (max-width: 640px) {
  .lk-wrap {
    width: calc(100% - 36px);
  }

  .lk-main {
    padding: 30px 0 72px;
    gap: 18px;
  }

  .lk-fields,
  .lk-meta {
    grid-template-columns: 1fr;
  }

  .lk-card {
    padding: 18px;
  }

  .lk-order__head {
    flex-direction: column;
  }

  .lk-order__status {
    align-items: flex-start;
    flex-direction: row;
    flex-wrap: wrap;
  }

  .lk-brand__tag {
    display: none;
  }
}
</style>

<style>
/* 深色覆盖必须写在非 scoped 块里：scoped 会把 .dark 前缀编译掉。
   卡片保持白底深字，与首页一致。 */
.dark .lookup {
  --sh-paper: #131017;
  --sh-ink: #f2ecdd;
  --sh-pale: #1a1622;
  --sh-line: #3a3346;
  --sh-muted: #a49db4;
  --sh-body: #cfc8d8;
}

.dark .lookup .lk-brand__mark {
  background: #c7ff00;
  color: #17131f;
  border-color: #17131f;
}

.dark .lookup .lk-back,
.dark .lookup .lk-eyebrow {
  border-color: #17131f;
  box-shadow: 3px 3px 0 #f2ecdd;
}

.dark .lookup .lk-card {
  border-color: #17131f;
  box-shadow: 6px 6px 0 #f2ecdd;
}

.dark .lookup .lk-nav {
  background: rgba(19, 16, 23, 0.92);
  border-color: #f2ecdd;
}
</style>
