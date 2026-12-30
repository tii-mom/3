<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import FAQ_ITEMS from '@/content/home-faq.json'
import {
  publicShopAPI,
  type PublicBanner,
  type PublicCategory,
  type PublicProduct
} from '@/api/publicShop'
import { SHOP_CATEGORIES, normalizeShopCategory } from '@/constants/shop'
import userAPI from '@/api/user'
import { resolveShopAssetUrl } from '@/api/shop'
import { useGuestCheckout } from '@/composables/useGuestCheckout'
import { useRevealOnScroll } from '@/composables/useRevealOnScroll'
import { useClipboard } from '@/composables/useClipboard'
import PlanCard from '@/components/home/PlanCard.vue'
import { beginShopLogin } from '@/components/shop/checkoutLogin'
import OrderSheet from '@/components/home/OrderSheet.vue'
import SessionGuide from '@/components/home/SessionGuide.vue'
import ApiLanding from '@/components/home/api/ApiLanding.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PaymentStatusPanel from '@/components/payment/PaymentStatusPanel.vue'

const { vReveal } = useRevealOnScroll()
const { copyToClipboard } = useClipboard()
const router = useRouter()
const {
  isLoggedIn,
  submitting,
  payDialog,
  startCheckout,
  goToOrderPage,
  closePayDialog,
  loadPaymentMethods,
  paymentMethods,
  walletEligible,
  walletAvailableMinor,
  loadWalletBalance
} = useGuestCheckout()

const products = ref<PublicProduct[]>([])
const banners = ref<PublicBanner[]>([])
const affCode = ref('')
const loading = ref(true)
const sheetOpen = ref(false)
const selectedProduct = ref<PublicProduct | null>(null)
const openFaq = ref<number | null>(0)

/** 后台配置的品类（首页横版分类导航的数据源，见 /public/shop/categories）。 */
const categories = ref<PublicCategory[]>([])

/**
 * 商品按品类分组。
 *
 * 品类集合与顺序**以后台配置为准**（不再是前端硬编码枚举）；后台停用的品类不会出现在列表里，
 * 其商品也已被后端过滤。所有分组都用 v-show 保留在 DOM 中（爬虫仍能抓到全部商品），
 * 只是同时只显示一个，避免「全部展开」把页面拉得很长。
 */
function compareProducts(a: PublicProduct, b: PublicProduct) {
  if (a.highlight !== b.highlight) return a.highlight ? -1 : 1
  if (a.sort_order !== b.sort_order) return a.sort_order - b.sort_order
  return a.id - b.id
}

/** 品类元信息：接口优先，接口未就绪时退化为内置兜底，保证首屏不出现空导航。 */
const categoryMetaList = computed(() => {
  if (categories.value.length) {
    return categories.value.map((item) => ({
      value: item.slug,
      label: item.label,
      blurb: item.blurb
    }))
  }
  return SHOP_CATEGORIES.map((item) => ({ value: item.value, label: item.label, blurb: item.blurb }))
})

const categoryGroups = computed(() => {
  const buckets = new Map<string, PublicProduct[]>()
  for (const product of products.value) {
    const key = normalizeShopCategory(product.category)
    const bucket = buckets.get(key)
    if (bucket) bucket.push(product)
    else buckets.set(key, [product])
  }

  const groups = categoryMetaList.value.map((meta) => ({
    value: meta.value,
    label: meta.label,
    blurb: meta.blurb,
    items: (buckets.get(meta.value) || []).slice().sort(compareProducts)
  }))

  // 兜底：商品挂在一个已从后台删除的品类上时，补一个「其他服务」分组，
  // 否则这些商品在首页会凭空消失（后端 LEFT JOIN 保证了它们仍然返回）。
  const known = new Set(groups.map((group) => group.value))
  const orphans: PublicProduct[] = []
  for (const [key, items] of buckets) {
    if (!known.has(key)) orphans.push(...items)
  }
  if (orphans.length) {
    const otherIndex = groups.findIndex((group) => group.value === 'other')
    if (otherIndex >= 0) {
      groups[otherIndex].items = groups[otherIndex].items.concat(orphans).sort(compareProducts)
    } else {
      groups.push({
        value: 'other',
        label: '其他服务',
        blurb: '其余增值服务',
        items: orphans.sort(compareProducts)
      })
    }
  }

  return groups
})

/**
 * 只渲染「有商品」的分类：空分类不占导航位、不出空面板，
 * 后台新建但还没上架商品的品类不会在首页留下一个点不开的空 tab。
 */
const visibleCategoryGroups = computed(() => categoryGroups.value.filter((group) => group.items.length > 0))

/** 当前激活的分类 tab。 */
const activeCategory = ref('')

/** 默认激活后台排序最靠前、且有商品的分类（避免一进页面就是空分类）。 */
function syncActiveCategory() {
  const groups = visibleCategoryGroups.value
  if (!groups.length) {
    activeCategory.value = ''
    return
  }
  if (groups.some((group) => group.value === activeCategory.value)) return
  activeCategory.value = groups[0].value
}

/** 切换分类（同时更新地址栏 hash，便于分享和刷新后保持位置）。 */
function selectCategory(value: string, options: { scroll?: boolean } = {}) {
  if (!visibleCategoryGroups.value.some((group) => group.value === value)) return
  activeCategory.value = value
  if (typeof history !== 'undefined' && history.replaceState) {
    history.replaceState(null, '', `#cat-${value}`)
  }
  if (options.scroll) {
    void nextTick(() => {
      document.getElementById('plans')?.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth', block: 'start' })
    })
  }
}

/** 跳到某个分类（首屏「查看套餐」入口用），分类不存在时退化为滚动到套餐区。 */
function goToCategory(value: string) {
  if (visibleCategoryGroups.value.some((group) => group.value === value)) {
    selectCategory(value, { scroll: true })
    return
  }
  document.getElementById('plans')?.scrollIntoView({ behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth', block: 'start' })
}

/** 从地址栏 hash（#cat-xxx）恢复上次浏览的分类。 */
function restoreCategoryFromHash() {
  const match = /^#cat-([a-z0-9_]+)$/i.exec(window.location.hash)
  if (!match) return false
  const slug = match[1]
  if (!visibleCategoryGroups.value.some((group) => group.value === slug)) return false
  activeCategory.value = slug
  return true
}

/** 跑马灯：深色段与浅色段之间的过渡带，一列服务承诺横向滚动 */
const MARQUEE: string[] = [
  'ChatGPT Plus / Pro 官方渠道代充',
  '成品号独享交付',
  'X 蓝V 认证',
  'Gemini Advanced 会员',
  '支付宝 · A9 / TON',
  '随时查看订单进度',
  '非人为中断 30 天质保',
  '全程不需要账号密码'
]

/** 首页联系方式（用户要求固定展示，不依赖后台设置）：仅 QQ 交流群 / 售后 QQ，均带一键复制。 */
const QQ_GROUP = '531564948'
const QQ_AFTERSALES = '290115835'

async function copyQQ(value: string, label: string) {
  await copyToClipboard(value, `${label}已复制：${value}`)
}
// 下单抽屉里的支付方式：把后台配置的完整渠道集合交给抽屉，
// 由抽屉按「抵扣后的应付金额」再过滤单笔限额（金额变了，可用渠道也会变）。

/** 三种交付方式对比：按「方式」分组而不是按维度分行，移动端更好读 */
const COMPARISON: { name: string; for: string; rows: [string, string][] }[] = [
  {
    name: '代充值',
    for: '已有账号要续费',
    rows: [
      ['需要提供', '登录凭证'],
      ['账号归属', '你自己的号'],
      ['交付时效', '1-3 分钟'],
      ['成本', '低']
    ]
  },
  {
    name: '成品号',
    for: '想换个新号',
    rows: [
      ['需要提供', '接收邮箱'],
      ['账号归属', '交付给你'],
      ['交付时效', '人工发货'],
      ['成本', '中']
    ]
  },
  {
    name: '租号',
    for: '短期试用',
    rows: [
      ['需要提供', '接收邮箱'],
      ['账号归属', '租期内使用'],
      ['交付时效', '人工发货'],
      ['成本', '最低']
    ]
  }
]

// 登录态可能晚于首次渲染才恢复：一旦变成已登录就补拉返点余额
watch(isLoggedIn, (loggedIn) => {
  if (loggedIn) void loadWalletBalance()
})

onMounted(async () => {
  // 支付渠道与控制台商城同源，后台开关与限额即时生效
  void loadPaymentMethods()
  // 登录用户的返点余额：拿到才在下单抽屉里展示抵扣入口
  void loadWalletBalance()
  try {
    const [productRes, bannerRes, categoryRes] = await Promise.all([
      publicShopAPI.listProducts(),
      publicShopAPI.listBanners().catch(() => null),
      publicShopAPI.listCategories().catch(() => null)
    ])
    products.value = productRes.data || []
    categories.value = categoryRes?.data || []
    const list = bannerRes?.data || []
    banners.value = list.filter((item) => item.enabled)
  } catch {
    products.value = []
  } finally {
    loading.value = false
  }
  // 分类导航：优先恢复地址栏 hash（#cat-xxx），否则选中第一个有商品的分类
  if (restoreCategoryFromHash()) {
    await nextTick()
    const tab = document.getElementById(`category-tab-${activeCategory.value}`)
    tab?.scrollIntoView({ block: 'center', inline: 'nearest', behavior: 'instant' })
  } else {
    syncActiveCategory()
  }
  // 推广奖励只在登录后展示
  if (isLoggedIn.value) {
    try {
      const detail = await userAPI.getAffiliateDetail()
      affCode.value = detail?.aff_code?.trim() || ''
    } catch {
      affCode.value = ''
    }
  }
})

function openSheet(product: PublicProduct) {
  selectedProduct.value = product
  sheetOpen.value = true
}

/** A9 is an authenticated on-chain checkout: hand off to /shop with this
 *  product and the A9 payment option preselected. Guests sign in first. */
function openA9Checkout() {
  const product = selectedProduct.value
  if (!product || !sheetOpen.value || submitting.value) return
  const target = `/shop?product=${product.id}&method=a9&buy=1`
  sheetOpen.value = false
  if (isLoggedIn.value) {
    void router.push(target)
  } else {
    const cancel = beginShopLogin(target)
    void router.push({ path: '/login', query: { redirect: target } }).then(failure => {
      if (failure) cancel?.()
    }, () => cancel?.())
  }
}

function openBannerProduct(productID: number) {
  const product = products.value.find((item) => item.id === productID)
  if (!product) return
  openSheet(product)
}

async function handleSubmit(payload: { contact: string; paymentType: string; useWallet: boolean }) {
  if (!selectedProduct.value) return
  const ok = await startCheckout(selectedProduct.value, payload.contact, payload.paymentType, payload.useWallet)
  if (ok) {
    sheetOpen.value = false
  }
}

function handlePaymentSuccess() {
  goToOrderPage()
}

/** 移动端导航抽屉 */
const navOpen = ref(false)
const navToggle = ref<HTMLButtonElement | null>(null)
function dismissMenu() {
  if (!navOpen.value) return
  navOpen.value = false
  navToggle.value?.focus()
}
function navigateCategory(event: KeyboardEvent, index: number) {
  const groups = visibleCategoryGroups.value
  if (!groups.length) return
  let next = index
  if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = groups.length - 1
  else if (event.key === 'ArrowRight') next = (index + 1) % groups.length
  else if (event.key === 'ArrowLeft') next = (index + groups.length - 1) % groups.length
  else return
  event.preventDefault()
  selectCategory(groups[next].value)
  document.getElementById(`category-tab-${groups[next].value}`)?.focus()
}

/**
 * 移动端套餐折叠：单列铺开 6 个套餐要滑 4 屏，先只给 3 个。
 * 按分类 slug 记状态，切回该分类时保持上次的选择。
 */
const expandedGroups = ref<Record<string, boolean>>({})

function toggleGroup(value: string) {
  expandedGroups.value = { ...expandedGroups.value, [value]: !expandedGroups.value[value] }
}

/** 卡片列数：按商品数选，避免最后一行只剩一张卡落单 */
function colCount(total: number) {
  if (total <= 4) return Math.max(total, 1)
  return total % 4 === 0 ? 4 : 3
}

</script>

<template>
  <div class="sales-home">
    <!-- 导航 -->
    <header class="sh-nav" @keydown.esc="dismissMenu">
      <div class="sh-nav__in">
        <a class="sh-brand" href="/">
          <img src="/logo.svg" width="36" height="36" alt="" />
          <span class="sh-brand__name">3API</span>
          <span class="sh-brand__tag">独立第三方服务</span>
        </a>
        <nav class="sh-nav__links">
          <a href="#api">API 接入</a>
          <a href="#quickstart">快速上手</a>
          <a href="#clients">客户端</a>
          <a href="#shop">套餐商城</a>
          <RouterLink to="/docs">接入文档</RouterLink>
        </nav>
        <div class="sh-nav__actions">
          <button
            class="sh-nav__menu"
            type="button"
            ref="navToggle"
            :aria-label="navOpen ? '收起菜单' : '展开菜单'"
            aria-controls="storefront-menu"
            :aria-expanded="navOpen"
            @click="navOpen = !navOpen"
          >
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
          </button>
          <RouterLink class="sh-nav__support" to="/order">查订单</RouterLink>
          <RouterLink v-if="!isLoggedIn" class="sh-nav__login" to="/login">登录</RouterLink>
          <RouterLink class="sh-btn sh-btn--primary sh-btn--sm" :to="isLoggedIn ? '/dashboard' : { path: '/login', query: { redirect: '/dashboard' } }">
            进入控制台
            <svg width="15" height="15" viewBox="0 0 24 24" stroke="currentColor" fill="none" stroke-width="2" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7"/></svg>
          </RouterLink>
        </div>
      </div>
      <nav v-if="navOpen" id="storefront-menu" class="sh-nav__drawer" aria-label="移动导航">
        <a href="#api" @click="navOpen = false">API 接入</a>
        <a href="#quickstart" @click="navOpen = false">快速上手</a>
        <a href="#clients" @click="navOpen = false">客户端</a>
        <a href="#shop" @click="navOpen = false">套餐商城</a>
        <RouterLink to="/docs" @click="navOpen = false">接入文档</RouterLink>
        <RouterLink to="/order" @click="navOpen = false">查订单</RouterLink>
        <RouterLink :to="isLoggedIn ? '/dashboard' : '/login'" @click="navOpen = false">{{ isLoggedIn ? '控制台' : '登录' }}</RouterLink>
      </nav>
    </header>

    <main>
      <!-- 方案 A：API 接入作为首要卖点，下方保留会员充值与成品号商城 -->
      <ApiLanding />

      <section id="shop" class="sh-shop-bridge" aria-labelledby="shop-bridge-title">
        <div class="sh-wrap sh-shop-bridge__in">
          <div class="sh-shop-bridge__copy">
            <span class="sh-section-tag">3API SHOP</span>
            <h2 id="shop-bridge-title" class="sh-h2">会员充值与成品号</h2>
            <p>
              支付宝可免登录购买，A9 可用 TON 钱包登录。商城与 API 用量分开计费。
            </p>
          </div>
          <a class="sh-btn sh-btn--primary" href="#plans">
            查看商城套餐
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
          </a>
        </div>
      </section>

      <!-- 活动横幅：后台配置了才渲染 -->
      <section v-if="banners.length" class="sh-banners">
        <div class="sh-wrap">
          <article v-for="banner in banners" :key="banner.id" class="sh-banner">
            <div v-if="banner.image_url" class="sh-banner__media">
              <img :src="resolveShopAssetUrl(banner.image_url)" :alt="banner.title" loading="lazy" />
            </div>
            <div class="sh-banner__body">
              <h3>{{ banner.title }}</h3>
              <p v-if="banner.subtitle">{{ banner.subtitle }}</p>
            </div>
            <button v-if="banner.product_id" type="button" class="sh-btn sh-btn--primary sh-btn--sm" @click="openBannerProduct(banner.product_id)">
              {{ banner.button_text || '立即查看' }}
            </button>
          </article>
        </div>
      </section>

      <!-- 01 套餐 -->
      <section id="plans" class="sh-sec">
        <div class="sh-wrap">
          <header class="sh-sec__head" v-reveal>
            <h2 class="sh-h2">选择套餐</h2>
            <span v-if="products.length" class="sh-count">{{ products.length }} 个套餐</span>
            <a class="sh-upgrade-link" href="#contact">已有会员？咨询升级 <span aria-hidden="true">↗</span></a>
          </header>

          <template v-if="loading">
            <div class="sh-grid sh-grid--4">
              <div v-for="i in 4" :key="i" class="sh-skeleton" />
            </div>
          </template>

          <template v-else-if="visibleCategoryGroups.length">
            <div class="sh-tabs" role="tablist" aria-label="商品分类">
              <button
                v-for="(group, index) in visibleCategoryGroups"
                :id="`category-tab-${group.value}`"
                :key="group.value"
                :tabindex="group.value === activeCategory ? 0 : -1"
                @keydown="navigateCategory($event, index)"
                type="button"
                role="tab"
                class="sh-tab"
                :aria-selected="group.value === activeCategory"
                :aria-controls="`cat-${group.value}`"
                @click="selectCategory(group.value)"
              >
                <img v-if="group.value === 'claude'" src="/logos/claude.svg" alt="" width="20" height="20" />
                <img v-else-if="group.value.startsWith('gpt_')" class="sh-knot" src="/logos/openai-knot@128.png" alt="" width="20" height="20" />
                <svg v-else-if="group.value === 'x_premium'" width="17" height="17" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                  <path d="M18.9 2H22l-7.3 8.4 8.5 11.6h-6.7l-5.2-7.1L5 22H2l7.9-9.1L1.7 2h6.9l4.6 6.3L18.9 2Zm-1.1 18h1.9L7.5 4H5.4Z" />
                </svg>
                <svg v-else width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="4"/><path d="m6 9 3 3-3 3m6 0h5"/></svg>
                {{ group.label }}
                <span class="sh-tab__n">{{ group.items.length }}</span>
              </button>
            </div>

            <section
              v-for="group in visibleCategoryGroups"
              v-show="group.value === activeCategory"
              :id="`cat-${group.value}`"
              :key="group.value"
              class="sh-group"
              role="tabpanel"
              :aria-labelledby="`category-tab-${group.value}`"
            >
              <div
                class="sh-grid"
                :class="{ 'is-expanded': expandedGroups[group.value] }"
                :style="{ '--cols': colCount(group.items.length) }"
              >
                <PlanCard
                  v-for="(product, index) in group.items"
                  :key="product.id"
                  :product="product"
                  :index="index"
                  :show-commission="isLoggedIn"
                  :show-a9-price="true"
                  :aff-code="affCode"
                  @select="openSheet"
                />
              </div>

              <!-- 手机上超出 3 个的部分先折叠，避免滑 4 屏才看完一个分类 -->
              <button
                v-if="group.items.length > 3"
                type="button"
                class="sh-more"
                :aria-expanded="!!expandedGroups[group.value]"
                @click="toggleGroup(group.value)"
              >
                {{ expandedGroups[group.value] ? '收起' : `展开全部 ${group.items.length} 个套餐` }}
                <svg
                  width="13"
                  height="13"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2.6"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  :style="{ transform: expandedGroups[group.value] ? 'rotate(180deg)' : 'none' }"
                ><path d="M6 9l6 6 6-6" /></svg>
              </button>
            </section>

            <div class="sh-upgrade">
              <p>价格以支付前页面为准。已有 Plus 或其他低档订阅，请先联系客服确认升级差价与办理方式。</p>
              <a href="#contact">咨询升级 ↗</a>
            </div>
            <div class="sh-trust">
              <div class="sh-trust__item">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3l7.5 3.2v5.5c0 4.6-3.2 8.2-7.5 9.6-4.3-1.4-7.5-5-7.5-9.6V6.2L12 3z" /></svg>
                <h4>独立第三方服务</h4>
                <p>与任何官方主体无隶属关系。</p>
              </div>
              <div class="sh-trust__item">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="10" width="16" height="10" rx="2.4" /><path d="M8 10V7a4 4 0 118 0v3" /><circle cx="12" cy="15" r="1.2" /></svg>
                <h4>不收账号密码</h4>
                <p>只收履约所需的登录凭证。</p>
              </div>
              <div class="sh-trust__item">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="3" width="14" height="18" rx="2.4" /><path d="M9 8h6M9 12h6M9 16h3" /></svg>
                <h4>订单全程留痕</h4>
                <p>凭订单号随时查询状态。</p>
              </div>
              <div class="sh-trust__item">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 13v-1a8 8 0 0116 0v1" /><rect x="2.5" y="13" width="4" height="6" rx="2" /><rect x="17.5" y="13" width="4" height="6" rx="2" /><path d="M20 19c0 1.7-1.6 3-4 3h-2" /></svg>
                <h4>售后有回应</h4>
                <p>遇到问题可通过 QQ 处理。</p>
              </div>
            </div>
          </template>

          <div v-else class="sh-empty">
            <p class="sh-empty__title">套餐正在准备中</p>
            <p class="sh-empty__desc">可以先联系客服咨询，或稍后再来看看</p>
          </div>
        </div>
      </section>

      <!-- 下单步骤 -->
      <section class="sh-steps">
        <div class="sh-steps__in">
          <div class="sh-steps__item">
            <span class="sh-steps__num">01</span>
            <div><h3>选套餐</h3><p>GPT 20 / 100 / 200 / 500 · Claude · 成品号</p></div>
          </div>
          <div class="sh-steps__item">
            <span class="sh-steps__num">02</span>
            <div><h3>选择支付方式</h3><p>支付宝可免登录，A9 使用 TON 钱包</p></div>
          </div>
          <div class="sh-steps__item">
            <span class="sh-steps__num">03</span>
            <div><h3>自助激活</h3><p>在订单中提交凭证、查看进度</p></div>
          </div>
          <div class="sh-steps__cta">
            <button class="sh-btn sh-btn--primary sh-btn--sm" type="button" @click="copyQQ(QQ_AFTERSALES, '售后 QQ')">
              <svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor"><path d="M21.4 15a40 40 0 00-.8-2.3l-1.1-2.7c.01-.03.02-.56.02-.84C19.5 4.6 17.35 0 12 0S4.47 4.63 4.47 9.24c0 .27.01.8.01.84L3.4 12.77A39 39 0 002.6 15c-1.02 3.28-.69 4.64-.44 4.67.54.07 2.1-2.47 2.1-2.47 0 1.47.76 3.39 2.4 4.77-.61.19-1.36.48-1.85.84-.43.32-.38.65-.3.78.34.58 5.88.37 7.48.19 1.6.18 7.14.39 7.48-.19.08-.13.13-.46-.3-.78-.48-.36-1.23-.65-1.84-.84 1.63-1.38 2.39-3.3 2.39-4.77 0 0 1.56 2.54 2.1 2.47.25-.03.58-1.39-.44-4.67" /></svg>
              QQ 客服
            </button>
          </div>
        </div>
      </section>

      <!-- 02 流程 -->
      <section id="flow" class="sh-sec sh-sec--pale">
        <div class="sh-wrap">
          <header class="sh-sec__head" v-reveal>
            <span class="sh-sec__idx">02</span>
            <div class="sh-sec__head-l">
              <span class="sh-section-tag">简单 3 步</span>
              <h2 class="sh-h2">充值流程</h2>
            </div>
            <div class="sh-sec__head-r">
              <p class="sh-lead">选好商品，按页面提示付款。<b>人工发货</b>的商品请在订单中查看进度。</p>
            </div>
          </header>

          <div class="sh-flow">
            <article class="sh-flow__card">
              <span class="sh-flow__n">1</span>
              <h3>线上下单</h3>
              <p>游客用支付宝，填写联系方式即可。选择 A9 可以直接用 <b>TON 钱包</b>登录。</p>
            </article>
            <article class="sh-flow__card">
              <span class="sh-flow__n">2</span>
              <h3>完成付款</h3>
              <p>A9 登录后返回所选商品。确认下单，再到钱包核对数量和网络费，等待<b>链上确认</b>。</p>
            </article>
            <article class="sh-flow__card">
              <span class="sh-flow__n">3</span>
              <h3>提交凭证</h3>
              <p>在「查订单」页粘贴登录凭证（Session），<b>不需要密码</b>。</p>
            </article>
            <article class="sh-flow__card">
              <span class="sh-flow__n sh-flow__n--check">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12.5l5 5L20 6.5" /></svg>
              </span>
              <h3>长期维护</h3>
              <p>续费提醒、账号异常和售后问题，<b>QQ 随时联系</b>。</p>
            </article>
          </div>

          <div class="sh-guide">
            <div class="sh-guide__head">
              <h3>怎么拿到登录凭证</h3>
              <p>四步搞定，复制粘贴即可，不需要懂技术</p>
            </div>
            <SessionGuide />
          </div>
        </div>
      </section>

      <!-- 03 对比 -->
      <section id="compare" class="sh-sec">
        <div class="sh-wrap">
          <header class="sh-sec__head" v-reveal>
            <span class="sh-sec__idx">03</span>
            <div class="sh-sec__head-l">
              <span class="sh-section-tag">怎么选</span>
              <h2 class="sh-h2">方案对比</h2>
            </div>
            <div class="sh-sec__head-r">
              <p class="sh-lead">不知道选哪种？先看账号归谁、要不要提供凭证、多久能用。</p>
            </div>
          </header>

          <div class="sh-compare">
            <article
              v-for="(col, index) in COMPARISON"
              :key="col.name"
              class="sh-compare__card"
              :class="{ 'sh-compare__card--hot': index === 0 }"
            >
              <div class="sh-compare__head">
                <h3>{{ col.name }}</h3>
                <p>{{ col.for }}</p>
              </div>
              <dl class="sh-compare__rows">
                <div v-for="row in col.rows" :key="row[0]" class="sh-compare__row">
                  <dt>{{ row[0] }}</dt>
                  <dd>{{ row[1] }}</dd>
                </div>
              </dl>
            </article>
          </div>
        </div>
      </section>

      <!-- 05 FAQ -->
      <section id="faq" class="sh-sec sh-sec--pale">
        <div class="sh-wrap">
          <header class="sh-sec__head" v-reveal>
            <span class="sh-sec__idx">04</span>
            <div class="sh-sec__head-l">
              <span class="sh-section-tag">常见问题</span>
              <h2 class="sh-h2">常见问题</h2>
            </div>
            <div class="sh-sec__head-r">
              <p class="sh-lead">分成「代充相关」与「下单管理」两组；游客凭联系方式查单，A9 订单请登录付款时的账号查看。</p>
            </div>
          </header>

          <div class="sh-faq">
            <div class="sh-faq__group">
              <span class="sh-section-tag">代充相关</span>
              <h3>套餐与开通流程</h3>
              <div
                v-for="(item, index) in FAQ_ITEMS.slice(0, 5)"
                :key="item.q"
                class="sh-faq__item"
                :class="{ 'sh-faq__item--open': openFaq === index }"
              >
                <button type="button" :aria-expanded="openFaq === index" class="sh-faq__q" @click="openFaq = openFaq === index ? null : index">
                  <span>{{ item.q }}</span>
                  <span class="sh-faq__sign">
                    <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M6 1.5v9M1.5 6h9" /></svg>
                  </span>
                </button>
                <p v-if="openFaq === index" class="sh-faq__a">{{ item.a }}</p>
              </div>
            </div>

            <div class="sh-faq__group">
              <span class="sh-section-tag">下单管理</span>
              <h3>付款与订单</h3>
              <div
                v-for="(item, index) in FAQ_ITEMS.slice(5)"
                :key="item.q"
                class="sh-faq__item"
                :class="{ 'sh-faq__item--open': openFaq === index + 5 }"
              >
                <button type="button" :aria-expanded="openFaq === index + 5" class="sh-faq__q" @click="openFaq = openFaq === index + 5 ? null : index + 5">
                  <span>{{ item.q }}</span>
                  <span class="sh-faq__sign">
                    <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M6 1.5v9M1.5 6h9" /></svg>
                  </span>
                </button>
                <p v-if="openFaq === index + 5" class="sh-faq__a">{{ item.a }}</p>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 服务一览 -->
      <div class="sh-tape" aria-hidden="true">
        <div class="sh-tape__track">
          <div v-for="pass in 2" :key="pass" class="sh-tape__grp">
            <template v-for="(item, index) in MARQUEE" :key="`${pass}-${index}`">
              <span>{{ item }}</span>
              <i />
            </template>
          </div>
        </div>
      </div>

      <!-- 收尾 -->
      <section id="contact" class="sh-closing">
        <div class="sh-wrap sh-closing__in">
          <div>
            <h2>准备好了就开始吧</h2>
            <p>选好商品，用支付宝或 A9 付款，在「查订单」查看交付进度。</p>
          </div>
          <div class="sh-closing__side">
            <button class="sh-closing__stamp" type="button" @click="copyQQ(QQ_GROUP, 'QQ 群')">QQ 群 {{ QQ_GROUP }}</button>
            <button class="sh-closing__stamp" type="button" @click="copyQQ(QQ_AFTERSALES, '售后 QQ')">售后 {{ QQ_AFTERSALES }}</button>
            <a class="sh-btn sh-btn--primary" href="#plans">
              立即充值
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
            </a>
          </div>
        </div>
      </section>
    </main>

    <footer class="sh-footer">
      <div class="sh-wrap">
        <div class="sh-footer__top">
          <div class="sh-footer__brand">
            <a class="sh-brand" href="/">
              <img src="/logo.svg" width="36" height="36" alt="" />
              <span class="sh-brand__name">3API</span>
            </a>
            <p>AI API 接入 · 会员充值与成品号服务</p>
          </div>
          <div class="sh-footer__cols">
            <div>
              <h4>服务</h4>
              <a href="#plans" @click.prevent="goToCategory('gpt_topup')">代充值</a>
              <a href="#plans" @click.prevent="goToCategory('gpt_account')">成品号</a>
              <a href="#plans" @click.prevent="goToCategory('gpt_rental')">租号</a>
            </div>
            <div>
              <h4>帮助</h4>
              <RouterLink to="/order">查订单</RouterLink>
              <a href="#flow">充值流程</a>
              <a href="#faq">常见问题</a>
            </div>
            <div>
              <h4>开发者</h4>
              <RouterLink to="/docs">接入文档</RouterLink>
              <RouterLink to="/api-relay">API 中转</RouterLink>
              <RouterLink to="/openai-api">OpenAI 接入</RouterLink>
              <RouterLink to="/login">控制台登录</RouterLink>
            </div>
            <div>
              <h4>条款</h4>
              <RouterLink to="/legal/terms">服务条款</RouterLink>
              <RouterLink to="/legal/privacy">隐私政策</RouterLink>
              <RouterLink to="/legal/usage-policy">使用政策</RouterLink>
            </div>
          </div>
        </div>
        <p class="sh-footer__legal">
          本站为独立第三方服务平台，非 OpenAI 或 ChatGPT 官方网站，与相关官方主体不存在授权、代理或合作关系。
        </p>
        <p class="sh-footer__legal-links">
          <RouterLink to="/legal/terms">服务条款</RouterLink>
          <span aria-hidden="true">·</span>
          <RouterLink to="/legal/privacy">隐私政策</RouterLink>
          <span aria-hidden="true">·</span>
          <RouterLink to="/legal/usage-policy">使用政策</RouterLink>
          <span aria-hidden="true">·</span>
          <RouterLink to="/legal/supported-regions">支持的国家和地区</RouterLink>
          <span aria-hidden="true">·</span>
          <RouterLink to="/legal/service-specific-terms">服务特定条款</RouterLink>
        </p>
      </div>
    </footer>

    <!-- 悬浮客服 -->
    <button class="sh-fab" aria-label="QQ 客服" title="QQ 客服" type="button" @click="copyQQ(QQ_AFTERSALES, '售后 QQ')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" aria-hidden="true"><path d="M4 13v-2a8 8 0 1 1 16 0v3m0 2v1q0 4-6 4"/><rect x="2" y="11" width="5" height="7" rx="2"/><rect x="17" y="11" width="5" height="7" rx="2"/></svg>
      QQ 客服
    </button>

    <OrderSheet
      :open="sheetOpen"
      :product="selectedProduct"
      :payment-methods="paymentMethods"
      :submitting="submitting"
      :support-qq="QQ_AFTERSALES"
      :wallet-eligible="walletEligible"
      :wallet-available-minor="walletAvailableMinor"
      @close="sheetOpen = false"
      @submit="handleSubmit"
      @a9-checkout="openA9Checkout"
    />

    <BaseDialog :show="payDialog.open" title="请完成支付" width="narrow" @close="closePayDialog">
      <PaymentStatusPanel
        v-if="payDialog.open"
        :order-id="payDialog.orderId"
        :qr-code="payDialog.qrCode"
        :expires-at="payDialog.expiresAt"
        :payment-type="payDialog.paymentType"
        :pay-url="payDialog.payUrl"
        order-type="shop"
        @done="closePayDialog"
        @success="handlePaymentSuccess"
      />
    </BaseDialog>
  </div>
</template>

<style scoped src="@/styles/storefront.css"></style>
