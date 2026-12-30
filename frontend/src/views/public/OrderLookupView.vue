<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/stores/app'
import {
  publicShopAPI,
  findGuestOrder,
  formatCNY,
  type GuestOrderLookup
} from '@/api/publicShop'
import { useClipboard } from '@/composables/useClipboard'
import { deliveryProgress } from '@/components/shop/delivery'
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
  const item = order.value
  if (!item) return '—'
  return deliveryProgress(item.status, item.fulfillment_status, item.snapshot_product_type, item.snapshot_fulfillment_mode, item.delivery_submitted) || '—'
})

const canEditDelivery = computed(() => {
  if (!order.value) return false
  return order.value.status === 'paid' && order.value.snapshot_product_type !== 'platform_usd_balance' && order.value.fulfillment_status !== 'fulfilled'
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
    <header class="lk-nav">
      <div class="lk-wrap lk-nav__in">
        <RouterLink class="lk-brand" to="/">
          <img src="/logo.svg" width="36" height="36" alt="" />
          <span class="lk-brand__name">3API</span>
          <span class="lk-brand__tag">订单查询</span>
        </RouterLink>
        <RouterLink class="lk-back" to="/">返回首页</RouterLink>
      </div>
    </header>

    <main class="lk-wrap lk-main">
      <section class="lk-head">
        <span class="lk-eyebrow">ORDER LOOKUP / 订单查询</span>
        <h1>查看订单进度</h1>
        <nav class="lk-choices" aria-label="登录查单">
          <RouterLink to="/shop?view=orders"><b>商城订单 ↗</b><span>TON 钱包 / 账号登录购买</span></RouterLink>
          <RouterLink to="/orders"><b>充值与订阅 ↗</b><span>余额到账与套餐开通</span></RouterLink>
        </nav>
        <h2 class="text-lg font-semibold">游客查单</h2>
        <p>用订单号和下单时填写的联系方式查询，无需登录。</p>
      </section>

      <form class="lk-card lk-search" :aria-busy="loading" @submit.prevent="!loading && search()">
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
        <button type="submit" class="lk-submit" :disabled="loading">
          {{ loading ? '查询中…' : '查询订单' }}
        </button>
        <p class="lk-help">
          查不到？加售后 QQ
          <button type="button" class="lk-help__copy" @click="copyQQ">{{ QQ_AFTERSALES }}</button>
          ，把订单号发过去，人工帮你查。
        </p>
      </form>

      <section v-if="order" class="lk-card">
        <header class="lk-order__head">
          <div>
            <p class="lk-order__no">{{ order.order_no }}</p>
            <p class="lk-order__name">{{ order.snapshot_name }}</p>
          </div>
          <div class="lk-order__status">
            <span class="lk-status" :class="`lk-status--${statusTone}`">{{ statusLabel }}</span>
            <span class="lk-status lk-status--muted">
              {{ fulfilmentLabel }}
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
            {{ order.delivery_hint ? `已收到：${order.delivery_hint}` : '已收到交付资料' }}
            <template v-if="canEditDelivery">如信息填错，可以在下方重新提交。</template>
          </p>
        </div>

        <div v-if="order.status === 'pending'" class="lk-note lk-note--warn">
          <p class="lk-note__title">订单尚未支付</p>
          <p class="lk-note__body">付款后请查看交付进度，已付款请勿重复下单。</p>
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

      <section v-else-if="searched && !loading" class="lk-empty" role="status">
        <p class="lk-empty__title">没有查到这张订单</p>
        <p class="lk-empty__hint">请核对订单号与联系方式是否与下单时一致；确实找不到就把订单号发给售后 QQ。</p>
      </section>
    </main>
  </div>
</template>

<style scoped>
.lookup {
  min-height: 100dvh;
  padding-bottom: 72px;
  color: var(--ui-ink);
  background: var(--ui-paper);
  isolation: isolate;
  position: relative;
}
.lookup::before {
  content: "";
  position: absolute;
  z-index: -1;
  inset: 0 0 auto;
  height: 510px;
  background: radial-gradient(circle, #8884 .8px, transparent 1px) center / 18px 18px;
  mask-image: linear-gradient(black 38%, transparent);
}
.lk-wrap { width: min(90%, 880px); margin-inline: auto; }
.lk-nav { background: var(--ui-surface); border-bottom: 1px solid var(--ui-line); }
.lk-nav__in, .lk-brand, .lk-order__head, .lk-order__status { display: flex; align-items: center; gap: 10px; }
.lk-nav__in { width: min(89%, 1200px); min-height: 74px; justify-content: space-between; }
.lk-brand__name { font-size: 26px; font-weight: 800; letter-spacing: -.055em; }
.lk-brand__tag { padding-left: 15px; border-left: 1px solid var(--ui-line); color: var(--ui-muted); font-size: 13px; }
.lk-back { border: 1px solid var(--ui-line); border-radius: 10px; font-size: 14px; font-weight: 550; padding: 9px 16px; }
.lk-back:hover { color: var(--ui-link); border-color: currentColor; }
.lk-main { padding-top: clamp(40px, 7vw, 92px); }
.lk-head, .lk-card, .lk-empty {
  padding: clamp(24px, 4vw, 44px);
  background: var(--ui-surface);
  border: 1px solid var(--ui-line);
  border-radius: 22px;
  box-shadow: var(--ui-shadow);
  overflow-wrap: anywhere;
}
.lk-head {
  padding-bottom: 22px;
  position: relative;
  border-bottom: 0;
  border-radius: 22px 22px 0 0;
}
.lk-head::after {
  content: "";
  position: absolute;
  right: 5%;
  top: 42px;
  width: 110px;
  height: 36px;
  background: repeating-linear-gradient(90deg, currentColor 0 2px, transparent 2px 6px, currentColor 6px 10px, transparent 10px 12px, currentColor 12px 13px, transparent 13px 17px);
}
.lk-eyebrow { color: var(--ui-link); font-weight: 650; letter-spacing: .08em; font-size: 12px; }
.lk-head h1 { font-weight: 750; font-size: clamp(30px, 4vw, 42px); margin: 8px 0; letter-spacing: -.03em; }
.lk-head p, .lk-empty__hint { color: var(--ui-muted); line-height: 1.8; font-size: 15px; }
.lk-search { border-top: 0; border-radius: 0 0 22px 22px; padding-top: 10px; }
.lk-fields, .lk-meta { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 18px; }
.lk-field span { display: block; font-size: 14px; font-weight: 600; margin-bottom: 8px; }
.lk-field input {
  border: 1px solid var(--ui-line);
  background: var(--ui-surface-muted);
  padding-inline: 15px;
  font-size: 16px;
  height: 50px;
  width: 100%;
  border-radius: 11px;
}
.lk-field input:focus { outline: none; border-color: var(--ui-link); box-shadow: 0 0 0 3px var(--ui-brand-soft); }
.lk-submit {
  width: 100%;
  min-height: 48px;
  border-radius: 11px;
  background: var(--ui-ink);
  color: var(--ui-surface);
  font-weight: 650;
  margin: 24px 0 18px;
}
.lk-submit:disabled { opacity: .6; }
.lk-submit:hover:not(:disabled) { background: var(--ui-brand-strong); color: white; }
.lk-help { color: var(--ui-muted); text-align: center; font-size: 13px; line-height: 1.9; }
.lk-help__copy { color: var(--ui-link); font-weight: 650; }
.lk-card + .lk-card, .lk-empty { margin-top: 24px; }
.lk-order__head { justify-content: space-between; flex-wrap: wrap; }
.lk-order__no, .lk-meta dt { color: var(--ui-muted); font-size: 13px; }
.lk-order__name, .lk-empty__title { font-size: 20px; margin-block: 6px; font-weight: 650; }
.lk-order__status { flex-wrap: wrap; }
.lk-status { border-radius: 8px; font-size: 13px; padding: 5px 10px; font-weight: 550; color: var(--ui-muted); background: var(--ui-surface-muted); }
.lk-status--ok, .lk-note--ok { background: #daf8ef; color: #045e4c; }
.lk-status--bad { background: #ffe7ec; color: #ad2337; }
.lk-status--idle, .lk-note--warn { background: #fff1d8; color: #844301; }
.lk-meta { grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); border-top: 1px solid var(--ui-line); padding-top: 22px; margin-top: 20px; }
.lk-meta dd { margin-top: 6px; font-weight: 600; font-size: 14px; }
.lk-note, .lk-deliver { margin-top: 20px; }
.lk-note { padding: 18px; font-size: 14px; border-radius: 12px; }
.lk-note:not(.lk-note--ok, .lk-note--warn) { background: var(--ui-surface-muted); }
.lk-note__title { font-weight: 650; margin-bottom: 6px; }
.lk-note__body { line-height: 1.85; white-space: pre-wrap; }
@media (max-width: 640px) {
  .lk-nav__in { min-height: 64px; }
  .lk-brand__tag, .lk-head::after { display: none; }
  .lk-fields, .lk-meta { grid-template-columns: 1fr; }
  .lk-field input { font-size: 16px; }
  .lk-main { padding-top: 52px; }
}
.lk-card.lk-search { box-shadow: 0 20px 46px -38px #15151540; }
.lk-order__head { padding-bottom: 4px; }
.lk-order__no { font: 12px/1.7 ui-monospace, monospace; }
.lk-submit { transition: background .2s ease, color .2s ease; }
.lk-head::after { opacity: .5; }
.lk-card:focus-within { border-color: color-mix(in srgb, var(--ui-signal) 30%, var(--ui-line)); }
@media (max-width: 620px) {
  .lk-head::after { display: none; }
  .lk-field { min-width: 0; }
  .lk-main { padding-top: 28px; }
}
.lk-choices { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin: 22px 0 28px; }
.lk-choices a { display: grid; gap: 5px; border: 1px solid var(--ui-line); border-radius: 14px; padding: 15px; font-size: 15px; }
.lk-choices a:hover, .lk-choices a:focus-visible { color: var(--ui-link); border-color: currentColor; background: var(--ui-brand-soft); }
.lk-choices span { font-size: 12px; color: var(--ui-muted); }
@media (max-width: 420px) { .lk-choices { grid-template-columns: 1fr; gap: 8px; } .lk-choices a { display: flex; align-items: center; justify-content: space-between; padding: 12px; } }
</style>
