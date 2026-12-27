<script setup lang="ts">
/**
 * 程序化商城页的客户端渲染实现。
 *
 * 爬虫优先拿到构建期生成的静态 HTML（内容完整、可索引）；
 * 真实用户从站内点击进入时走这个组件，用同一份公开接口渲染出可交互的列表。
 * 刻意不引入登录：看商品不需要登录，只有下单才需要。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { publicShopAPI, type PublicProduct } from '@/api/publicShop'

const route = useRoute()

const products = ref<PublicProduct[]>([])
const loading = ref(true)
const loadFailed = ref(false)

const isProductRoute = computed(() => route.name === 'ShopProductSeo')
const currentSlug = computed(() => String(route.params.slug || ''))

/** `gpt_topup-26` → 类目`gpt_topup`；`gpt_topup` → 直接是类目。 */
function parseSlug(slug: string): { category: string; productId: number | null } {
  const match = /^(.*)-(\d+)$/.exec(slug)
  if (match) return { category: match[1], productId: Number(match[2]) }
  return { category: slug, productId: null }
}

const parsed = computed(() => parseSlug(currentSlug.value))
const categorySlug = computed(() => parsed.value.category)
const activeProductId = computed(() => parsed.value.productId)

const scoped = computed(() =>
  products.value.filter((product) => (product.category || 'other') === categorySlug.value),
)

const current = computed(() =>
  activeProductId.value
    ? scoped.value.find((product) => product.id === activeProductId.value) || null
    : null,
)

/** 详情页只列同类其他商品，类目页列全部。 */
const listedProducts = computed(() => {
  if (!isProductRoute.value || !current.value) return scoped.value
  return scoped.value.filter((product) => product.id !== current.value!.id)
})

function priceOf(product: PublicProduct): string {
  const yuan = product.price_cny_minor / 100
  return Number.isInteger(yuan) ? `¥${yuan}` : `¥${yuan.toFixed(2)}`
}

const CATEGORY_LABELS: Record<string, string> = {
  gpt_topup: 'GPT 官方充值',
  gpt_account: 'GPT 成品号',
  gpt_rental: 'GPT 租号',
  gpt_usage: 'GPT 用量包',
  x_premium: 'X Premium',
  gemini: 'Gemini 会员',
  codex: 'Codex',
  other: '其他服务',
}

const categoryLabel = computed(() => CATEGORY_LABELS[categorySlug.value] || categorySlug.value)

const relatedGuides = [
  { to: '/chatgpt-recharge', label: 'ChatGPT 充值代充', text: '1-3 分钟到账，不索要账号密码' },
  { to: '/chatgpt-account', label: 'ChatGPT 成品号', text: '独享账号交付，拿到手就能用' },
  { to: '/chatgpt-rental', label: 'ChatGPT 租号', text: '短期使用，按租期付费' },
  { to: '/chatgpt-for-students', label: '大学生使用 ChatGPT', text: '论文辅助边界与预算选择' },
  { to: '/chatgpt-tutorial', label: 'ChatGPT 使用教程', text: '注册、界面与提示词写法' },
  { to: '/api-relay', label: 'AI API 中转站', text: '多模型统一接入与按量计费' },
]

async function load() {
  loading.value = true
  loadFailed.value = false
  try {
    const response = await publicShopAPI.listProducts()
    products.value = response?.data || []
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

onMounted(load)
watch(() => route.params.slug, load)
</script>

<template>
  <div class="catalog-page">
    <header class="catalog-header">
      <router-link to="/" class="brand" aria-label="3API 首页">
        <img src="/logo.svg" width="34" height="34" alt="" /><span>3API</span>
      </router-link>
      <nav aria-label="主要导航">
        <router-link to="/chatgpt-recharge">GPT 充值</router-link>
        <router-link to="/chatgpt-for-students">学生党</router-link>
        <router-link to="/chatgpt-tutorial">使用教程</router-link>
        <router-link to="/api-relay">API 中转站</router-link>
        <router-link to="/token-guide">Token 指南</router-link>
      </nav>
      <router-link to="/login" class="login">登录</router-link>
    </header>

    <main>
      <section class="hero">
        <img class="catalog-stack" src="/membership.webp" alt="" decoding="async" />
        <p class="eyebrow">{{ isProductRoute ? '商品详情' : '在售商品' }}</p>
        <h1 v-if="!isProductRoute">{{ categoryLabel }}</h1>
        <template v-else-if="current">
          <h1>{{ current.name }}</h1>
          <p class="summary">{{ current.description || current.name }}</p>
          <p class="price">
            {{ priceOf(current) }}
            <s v-if="current.original_price_cny_minor > current.price_cny_minor">
              {{ priceOf({ ...current, price_cny_minor: current.original_price_cny_minor }) }}
            </s>
          </p>
        </template>
        <h1 v-else-if="loading" aria-live="polite">正在加载商品…</h1>
        <h1 v-else-if="loadFailed">暂时无法获取商品信息</h1>
        <h1 v-else>商品不存在或已下架</h1>

        <div class="actions">
          <router-link :to="scoped.length ? `/#cat-${categorySlug}` : '/#plans'" class="primary">查看可选套餐</router-link>
          <router-link v-if="isProductRoute" :to="`/c/${categorySlug}`" class="secondary">
            查看{{ categoryLabel }}全部商品
          </router-link>
          <router-link v-else to="/chatgpt-recharge" class="secondary">了解代充流程</router-link>
        </div>
      </section>

      <section v-if="!current || listedProducts.length > 0 || loadFailed" class="listing" :aria-label="isProductRoute ? '同类商品' : '商品列表'">
        <h2 v-if="loading">加载中…</h2>
        <p v-else-if="loadFailed" class="empty">
          商品列表暂时无法加载。你可以稍后重试，或<router-link to="/chatgpt-recharge">查看代充说明</router-link>。
        </p>
        <p v-else-if="listedProducts.length === 0" class="empty">该类目暂时没有在售商品。</p>
        <ul v-else>
          <li v-for="product in listedProducts" :key="product.id">
            <router-link :to="`/p/${product.category || 'other'}-${product.id}`">
              <strong>{{ product.name }}</strong>
              <span class="desc">{{ product.description || product.spec_label || '查看详情' }}</span>
            </router-link>
            <span class="amount">{{ priceOf(product) }}
              <svg width="17" height="17" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M3 10h14M11 4l6 6-6 6"/></svg>
            </span>
          </li>
        </ul>
      </section>

      <section class="notes">
        <h2>下单前须知</h2>
        <ul>
          <li>全程不索要账号密码：代充只需一段登录状态凭证，充值完成后可一键登出所有设备让凭证失效。</li>
          <li>支付后 1-3 分钟到账，从你提交凭证那一刻开始计时；遇官方风控客服会主动联系说明。</li>
          <li>非用户原因导致的服务中断，一个月内按服务条款处理；转售、共享或用于违规场景不在质保范围内。</li>
          <li>本站是独立第三方服务平台，不是 OpenAI 官方，与 OpenAI 不存在授权、代理或合作关系。</li>
        </ul>
      </section>

      <section class="related">
        <h2>相关指南</h2>
        <div class="related-grid">
          <router-link v-for="link in relatedGuides" :key="link.to" :to="link.to">
            <strong>{{ link.label }}</strong>
            <span>{{ link.text }}</span>
          </router-link>
        </div>
      </section>
    </main>

    <footer class="catalog-footer">
      <span>© 2026 3API</span>
      <span>独立第三方 ChatGPT 会员与 AI API 服务平台</span>
      <router-link to="/chatgpt-recharge">ChatGPT 充值</router-link>
      <router-link to="/chatgpt-for-students">大学生使用 ChatGPT</router-link>
    </footer>
  </div>
</template>

<style scoped>
.catalog-page { min-height: 100vh; background: var(--ui-paper); color: var(--ui-ink); font-family: Outfit, "PingFang SC", sans-serif; }
.catalog-header { min-height: 68px; max-width: 1180px; margin: 0 auto; padding: 12px 24px; display: flex; align-items: center; gap: 36px; flex-wrap: wrap; border-bottom: 1px solid var(--ui-line); }
.brand { display: flex; align-items: center; gap: 10px; color: var(--ui-ink); font-size: 20px; font-weight: 800; text-decoration: none; }
.catalog-header nav { display: flex; gap: 24px; margin-left: auto; flex-wrap: wrap; }
.catalog-header nav a, .login { color: var(--ui-muted); font-size: 14px; font-weight: 600; text-decoration: none; }
.catalog-header nav a:hover, .login:hover { color: var(--ui-link); }
.login { padding: 8px 14px; border: 1px solid var(--ui-line); border-radius: 11px; }
.hero { max-width: 1180px; margin: 0 auto; padding: 64px 24px 40px; }
.eyebrow { margin: 0 0 16px; color: var(--ui-link); font: 700 12px/1.2 "JetBrains Mono", monospace; }
.hero h1 { margin: 0; max-width: 860px; font-size: clamp(30px, 4.6vw, 54px); line-height: 1.12; font-weight: 800; }
.summary { max-width: 720px; margin: 20px 0 0; color: var(--ui-muted); font-size: 17px; line-height: 1.75; }
.price { margin: 24px 0 0; font-size: 32px; font-weight: 800; color: var(--ui-link); }
.price s { margin-left: 12px; font-size: 18px; font-weight: 400; color: var(--ui-muted); }
.actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 30px; }
.primary, .secondary { min-height: 46px; display: inline-flex; align-items: center; padding: 0 20px; border-radius: 11px; font-weight: 700; text-decoration: none; }
.primary { background: var(--ui-brand); color: white; }
.primary:hover { background: var(--ui-brand-strong); }
.secondary { border: 1px solid var(--ui-line); color: var(--ui-ink); }
.listing { max-width: 1180px; margin: 0 auto; padding: 12px 24px 48px; }
.listing h2 { margin: 0 0 18px; font-size: 24px; }
.listing ul { list-style: none; margin: 0; padding: 0; border: 1px solid var(--ui-line); background: var(--ui-line); border-radius: 16px; overflow: hidden; display: grid; gap: 1px; }
.listing li { display: flex; align-items: center; justify-content: space-between; gap: 20px; padding: 20px 22px; background: var(--ui-surface); }
.listing li a { display: flex; flex-direction: column; gap: 6px; text-decoration: none; color: inherit; }
.listing li strong { font-size: 16px; }
.listing li .desc { color: var(--ui-muted); font-size: 14px; }
.listing .amount { font-weight: 800; white-space: nowrap; }
.empty { padding: 40px; background: var(--ui-surface); border: 1px solid var(--ui-line); color: var(--ui-muted); }
.notes { padding: 56px max(24px, calc((100vw - 1132px) / 2)); background: #1b1b1d; color: #f8f8f4; }
.notes h2 { margin: 0 0 24px; font-size: 30px; }
.notes ul { margin: 0; padding-left: 22px; }
.notes li { margin-bottom: 14px; color: #d7d7d8; line-height: 1.7; }
.related { max-width: 1132px; margin: 0 auto; padding: 64px 24px 56px; }
.related h2 { margin: 0 0 28px; font-size: 30px; }
.related-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 1px; border: 1px solid var(--ui-line); background: var(--ui-line); border-radius: 16px; overflow: hidden; }
.related-grid a { min-height: 118px; padding: 20px; display: flex; flex-direction: column; justify-content: space-between; gap: 12px; background: var(--ui-surface); color: var(--ui-ink); text-decoration: none; }
.related-grid a:hover { background: var(--ui-brand-soft); }
.related-grid strong { font-size: 16px; }
.related-grid span { color: var(--ui-muted); font-size: 13px; line-height: 1.6; }
.catalog-footer { max-width: 1180px; margin: 0 auto; padding: 28px 24px 44px; display: flex; gap: 24px; flex-wrap: wrap; border-top: 1px solid var(--ui-line); color: var(--ui-muted); font-size: 13px; }
.catalog-footer a { color: var(--ui-ink); }
@media (max-width: 820px) {
  .catalog-header { gap: 18px; }
  .catalog-header nav { width: 100%; order: 3; margin-left: 0; gap: 16px; }
  .login { margin-left: auto; }
  .related-grid { grid-template-columns: 1fr; }
  .listing li { flex-direction: column; align-items: flex-start; gap: 10px; }
}
.brand { font-size: 26px; letter-spacing: -.05em; gap: 6px; }
.hero { position: relative; isolation: isolate; overflow-wrap: anywhere; }
.hero h1 { letter-spacing: -.035em; line-height: 1.2; text-wrap: balance; }
.catalog-stack { display: none; }
@media (min-width: 900px) {
  .hero { min-height: 340px; padding-right: min(38vw,440px); padding-top: 76px; }
  .catalog-stack { display: block; position: absolute; width: 36%; top: 50%; transform: translateY(-50%); max-height: 100%; object-fit: contain; right: 0; pointer-events: none; }
  .hero::before { content: ""; position: absolute; z-index: -1; inset: 0 0 0 56%; background: radial-gradient(circle, var(--ui-line) .9px, transparent 1px) center / 16px 16px; mask-image: radial-gradient(ellipse, black 45%,transparent 77%); }
}
.listing li { position: relative; overflow-wrap: anywhere; transition: background-color .18s; }
.listing li a::before { content: ""; position: absolute; inset: 0; }
.listing li:is(:hover,:focus-within) { background: var(--ui-brand-soft); }
.listing li:is(:hover,:focus-within) .amount { color: var(--ui-link); }
.listing .amount { display: inline-flex; align-items: center; gap: 16px; font-variant-numeric: tabular-nums; }
.listing .amount svg { color: var(--ui-link); }
.notes ul { padding: 0; list-style: none; }
.notes li { display: flex; gap: 14px; }
.notes li::before { content: ""; width: 8px; height: 8px; background: var(--ui-signal); margin-top: .55em; flex: none; transform: skew(-22deg); }
@media (max-width: 700px) {
  .catalog-header { padding: 14px 18px; gap: 14px; }
  .catalog-header nav { flex-wrap: nowrap; overflow-x: auto; }
  .catalog-header nav a { white-space: nowrap; padding-block: 7px; }
  .hero { padding: 32px 18px; }
  .summary { font-size: 15px; }
  .actions { margin-top: 22px; }
  .listing { padding-inline: 18px; }
  .listing li { padding: 18px; }
}
</style>