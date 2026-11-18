<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import FAQ_ITEMS from '@/content/home-faq.json'
import {
  formatCNY,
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
import OrderSheet from '@/components/home/OrderSheet.vue'
import SessionGuide from '@/components/home/SessionGuide.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PaymentStatusPanel from '@/components/payment/PaymentStatusPanel.vue'

const { vReveal } = useRevealOnScroll()
const { copyToClipboard } = useClipboard()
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
      document.getElementById('plans')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    })
  }
}

/** 跳到某个分类（首屏「查看套餐」入口用），分类不存在时退化为滚动到套餐区。 */
function goToCategory(value: string) {
  if (visibleCategoryGroups.value.some((group) => group.value === value)) {
    selectCategory(value, { scroll: true })
    return
  }
  document.getElementById('plans')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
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

/** 按展示顺序（推荐位 → sort_order → id）排好的商品，首屏所有选品都从这里取 */
const HERO_FEATURES = [
  {
    label: '不需要账号密码',
    path: 'M12 3l7 3v6c0 4.2-2.9 7.4-7 9-4.1-1.6-7-4.8-7-9V6z'
  },
  {
    label: '1-3 分钟到账',
    path: 'M12 7v5l3.2 1.9M12 3a9 9 0 100 18 9 9 0 000-18z'
  },
  {
    label: '30 天质保',
    path: 'M4.5 12.5l4.5 4.5L19.5 6.5'
  }
]

/** 跑马灯：深色段与浅色段之间的过渡带，一列服务承诺横向滚动 */
const MARQUEE: string[] = [
  'ChatGPT Plus / Pro 官方渠道代充',
  '成品号独享交付',
  'X 蓝V 认证',
  'Gemini Advanced 会员',
  '支付宝安全支付',
  '支付后凭订单号查进度',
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
  if (!restoreCategoryFromHash()) syncActiveCategory()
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

/**
 * 移动端套餐折叠：单列铺开 6 个套餐要滑 4 屏，先只给 3 个。
 * 按分类 slug 记状态，切回该分类时保持上次的选择。
 */
const expandedGroups = ref<Record<string, boolean>>({})

function toggleGroup(value: string) {
  expandedGroups.value = { ...expandedGroups.value, [value]: !expandedGroups.value[value] }
}

/** 票券档位数字：从商品名里取数字，取不到就回落到静态值 */
function tierNumber(product: PublicProduct | null) {
  if (!product) return '20'
  const matched = /(\d{2,3})/.exec(product.name)
  return matched ? matched[1] : '20'
}

/** 票券用真实商品：最便宜一档 + 主推（无主推取最高档） */
const heroCheap = computed(() => {
  const all = products.value.slice()
  const topup = all.filter((item) => normalizeShopCategory(item.category) === 'gpt_topup')
  const list = (topup.length ? topup : all).sort((x, y) => x.price_cny_minor - y.price_cny_minor)
  return list[0] || null
})
const heroTop = computed(() => {
  const list = products.value.slice().sort(compareProducts)
  return list.find((item) => item.highlight) || list[list.length - 1] || null
})

/** 卡片列数：按商品数选，避免最后一行只剩一张卡落单 */
function colCount(total: number) {
  if (total <= 4) return Math.max(total, 1)
  return total % 4 === 0 ? 4 : 3
}

</script>

<template>
  <div class="sales-home">
    <!-- 纸张颗粒：整页唯一的质感层，纯 CSS/SVG，不参与交互 -->
    <div class="sh-grain" aria-hidden="true" />

    <!-- 顶部公告条 -->
    <div class="sh-topbar">
      <div class="sh-topbar__in">
        <p class="sh-topbar__txt">GPT 20 美金 ¥147 起 · 官方渠道直充 · 平均 1-3 分钟到账 · 全程不需要账号密码</p>
        <a class="sh-topbar__cta" href="#contact">
          咨询客服
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
        </a>
      </div>
    </div>

    <!-- 导航 -->
    <header class="sh-nav">
      <div class="sh-nav__in">
        <a class="sh-brand" href="/">
          <span class="sh-brand__mark">3</span>
          <span class="sh-brand__name">3API</span>
          <span class="sh-brand__tag">独立第三方服务</span>
        </a>
        <nav class="sh-nav__links">
          <a href="#plans">套餐</a>
          <a href="#flow">流程</a>
          <a href="#compare">怎么选</a>
          <a href="#faq">常见问题</a>
          <RouterLink to="/order">查订单</RouterLink>
        </nav>
        <div class="sh-nav__actions">
          <button
            class="sh-nav__menu"
            type="button"
            aria-label="展开菜单"
            :aria-expanded="navOpen"
            @click="navOpen = !navOpen"
          >
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
          </button>
          <RouterLink class="sh-nav__login" to="/login">登录</RouterLink>
          <a class="sh-btn sh-btn--lime sh-btn--sm" href="#plans">立即充值</a>
        </div>
      </div>
      <nav v-if="navOpen" class="sh-nav__drawer">
        <a href="#plans" @click="navOpen = false">套餐</a>
        <a href="#flow" @click="navOpen = false">流程</a>
        <a href="#compare" @click="navOpen = false">怎么选</a>
        <a href="#faq" @click="navOpen = false">常见问题</a>
        <RouterLink to="/order" @click="navOpen = false">查订单</RouterLink>
      </nav>
    </header>

    <main>
      <!-- 首屏 -->
      <section class="sh-hero">
        <div class="sh-hero__in">
          <div class="sh-hero__copy">
            <span class="sh-eyebrow">GPT / CLAUDE 会员开通服务</span>
            <h1>
              ChatGPT 会员代充，<br />
              <span class="sh-hl">安全稳定有保障。</span>
            </h1>
            <p class="sh-hero__desc">
              GPT 20 / 100 / 200 / 500 四档可选，<b>官方渠道直充</b>，平均 1-3 分钟到账。
              成品号与租号即买即用，<b>全程不需要账号密码</b>。
            </p>
            <div class="sh-hero__actions">
              <a class="sh-btn sh-btn--ink" href="#plans" @click.prevent="goToCategory('gpt_topup')">
                马上选套餐
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
              </a>
              <RouterLink class="sh-btn sh-btn--paper" to="/order">
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.6-3.6" /></svg>
                我的订单
              </RouterLink>
            </div>
            <ul class="sh-hero__facts">
              <li v-for="feature in HERO_FEATURES" :key="feature.label" class="sh-hero__fact">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path :d="feature.path" /></svg>
                {{ feature.label }}
              </li>
            </ul>
          </div>

          <!-- 票券视觉：数字与票价都取真实商品，取不到时回落到静态值 -->
          <div class="sh-tickets" aria-hidden="true">
            <div class="sh-ticket sh-ticket--1">
              <svg viewBox="0 0 560 300" width="500" height="268" overflow="visible">
                <path d="M32 5 L528 5 L555 32 L555 268 L528 295 L32 295 L5 268 L5 176 A26 26 0 0 0 5 124 L5 32 Z" transform="translate(9 9)" fill="var(--sh-ink)" />
                <path d="M32 5 L528 5 L555 32 L555 268 L528 295 L32 295 L5 268 L5 176 A26 26 0 0 0 5 124 L5 32 Z" fill="var(--sh-t1)" stroke="var(--sh-ink)" stroke-width="5" stroke-linejoin="round" />
              </svg>
              <div class="sh-ticket__body">
                <span class="sh-ticket__kicker">GPT</span>
                <span class="sh-ticket__num">{{ tierNumber(heroCheap) }}</span>
                <span class="sh-ticket__unit">美金订阅</span>
                <div class="sh-ticket__price">
                  <b>{{ heroCheap ? `¥${formatCNY(heroCheap.price_cny_minor)}` : '¥147' }}</b>
                  <i>/ 次</i>
                </div>
                <div class="sh-ticket__barcode"><i /></div>
                <svg class="sh-ticket__spark" viewBox="0 0 24 24" fill="var(--sh-ink)"><path d="M12 0l2.2 8.1L22 12l-7.8 3.9L12 24l-2.2-8.1L2 12l7.8-3.9L12 0z" /></svg>
              </div>
              <div class="sh-ticket__seal">付款到账后<b>平均 3 分钟</b>内开通</div>
              <span class="sh-ticket__sticker">成品号 <b>即买即用</b></span>
            </div>

            <div class="sh-ticket sh-ticket--2">
              <svg viewBox="0 0 560 300" width="440" height="236" overflow="visible">
                <path d="M32 5 L528 5 L555 32 L555 268 L528 295 L32 295 L5 268 L5 176 A26 26 0 0 0 5 124 L5 32 Z" transform="translate(9 9)" fill="var(--sh-ink)" />
                <path d="M32 5 L528 5 L555 32 L555 268 L528 295 L32 295 L5 268 L5 176 A26 26 0 0 0 5 124 L5 32 Z" fill="var(--sh-t2)" stroke="var(--sh-ink)" stroke-width="5" stroke-linejoin="round" />
              </svg>
              <div class="sh-ticket__body">
                <span class="sh-ticket__kicker">GPT</span>
                <span class="sh-ticket__num">{{ tierNumber(heroTop) }}</span>
                <span class="sh-ticket__unit">美金订阅</span>
                <div class="sh-ticket__price">
                  <b>{{ heroTop ? `¥${formatCNY(heroTop.price_cny_minor)}` : '¥1,580' }}</b>
                  <i>/ 月</i>
                </div>
                <div class="sh-ticket__barcode"><i /></div>
              </div>
              <div class="sh-ticket__seal sh-ticket__seal--coral">官方直充<b>1-3 分钟</b>到账</div>
            </div>
          </div>
        </div>
      </section>

      <!-- 胶带跑马灯 -->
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

      <!-- 深色三步条 -->
      <section class="sh-steps">
        <div class="sh-steps__in">
          <div class="sh-steps__item">
            <span class="sh-steps__num">01</span>
            <div><h3>选套餐</h3><p>GPT 20 / 100 / 200 / 500 · Claude · 成品号</p></div>
          </div>
          <div class="sh-steps__item">
            <span class="sh-steps__num">02</span>
            <div><h3>扫码付款</h3><p>支持支付宝</p></div>
          </div>
          <div class="sh-steps__item">
            <span class="sh-steps__num">03</span>
            <div><h3>自助激活</h3><p>在订单中提交凭证、查看进度</p></div>
          </div>
          <div class="sh-steps__cta">
            <button class="sh-btn sh-btn--lime sh-btn--sm" type="button" @click="copyQQ(QQ_AFTERSALES, '售后 QQ')">
              <svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor"><path d="M21.4 15a40 40 0 00-.8-2.3l-1.1-2.7c.01-.03.02-.56.02-.84C19.5 4.6 17.35 0 12 0S4.47 4.63 4.47 9.24c0 .27.01.8.01.84L3.4 12.77A39 39 0 002.6 15c-1.02 3.28-.69 4.64-.44 4.67.54.07 2.1-2.47 2.1-2.47 0 1.47.76 3.39 2.4 4.77-.61.19-1.36.48-1.85.84-.43.32-.38.65-.3.78.34.58 5.88.37 7.48.19 1.6.18 7.14.39 7.48-.19.08-.13.13-.46-.3-.78-.48-.36-1.23-.65-1.84-.84 1.63-1.38 2.39-3.3 2.39-4.77 0 0 1.56 2.54 2.1 2.47.25-.03.58-1.39-.44-4.67" /></svg>
              QQ 客服
            </button>
          </div>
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
            <button v-if="banner.product_id" type="button" class="sh-btn sh-btn--ink sh-btn--sm" @click="openBannerProduct(banner.product_id)">
              {{ banner.button_text || '立即查看' }}
            </button>
          </article>
        </div>
      </section>

      <!-- 01 套餐 -->
      <section id="plans" class="sh-sec">
        <div class="sh-wrap">
          <header class="sh-sec__head" v-reveal>
            <span class="sh-sec__idx">01</span>
            <div class="sh-sec__head-l">
              <span class="sh-section-tag">四档清楚展示，选择更快</span>
              <h2 class="sh-h2">挑一个适合你的方案</h2>
            </div>
            <div class="sh-sec__head-r">
              <p class="sh-lead">价格以支付前页面显示为准，支持支付宝 · 共 {{ products.length }} 个套餐</p>
            </div>
          </header>

          <div class="sh-upgrade">
            <p><b>已有会员，想升级？</b> Plus 或现有低档订阅可向更高档升级。请先联系客服确认差价与办理方式，再下单付款。</p>
            <a class="sh-btn sh-btn--paper sh-btn--sm" href="#contact">咨询升级</a>
          </div>

          <template v-if="loading">
            <div class="sh-grid sh-grid--4">
              <div v-for="i in 4" :key="i" class="sh-skeleton" />
            </div>
          </template>

          <template v-else-if="visibleCategoryGroups.length">
            <div class="sh-tabs" role="tablist" aria-label="商品分类">
              <button
                v-for="group in visibleCategoryGroups"
                :key="group.value"
                type="button"
                role="tab"
                class="sh-tab"
                :aria-selected="group.value === activeCategory"
                :aria-controls="`cat-${group.value}`"
                @click="selectCategory(group.value)"
              >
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
                  :aff-code="affCode"
                  @select="openSheet"
                />
              </div>

              <!-- 手机上超出 3 个的部分先折叠，避免滑 4 屏才看完一个分类 -->
              <button
                v-if="group.items.length > 3"
                type="button"
                class="sh-more"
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

      <!-- 02 流程 -->
      <section id="flow" class="sh-sec sh-sec--pale">
        <div class="sh-wrap">
          <header class="sh-sec__head" v-reveal>
            <span class="sh-sec__idx">02</span>
            <div class="sh-sec__head-l">
              <span class="sh-section-tag">简单 3 步</span>
              <h2 class="sh-h2">下单、付款，自助激活</h2>
            </div>
            <div class="sh-sec__head-r">
              <p class="sh-lead">确认到账后平均 <b>1-3 分钟</b>完成处理。凭证与使用说明保存在订单中，由你自助完成。</p>
            </div>
          </header>

          <div class="sh-flow">
            <article class="sh-flow__card">
              <span class="sh-flow__n">1</span>
              <h3>线上下单</h3>
              <p>选套餐 → 填<b>接收邮箱</b>与联系方式 → 跳转支付宝付款。</p>
            </article>
            <article class="sh-flow__card">
              <span class="sh-flow__n">2</span>
              <h3>完成付款</h3>
              <p>支持支付宝，<b>支付后自动进入订单</b>，订单号立刻可见。</p>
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
              <h2 class="sh-h2">三种方式，对号入座</h2>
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
              <h2 class="sh-h2">下单前，先把疑问说清楚</h2>
            </div>
            <div class="sh-sec__head-r">
              <p class="sh-lead">分成「代充相关」与「下单管理」两组；游客可直接购买，注册后还能跨设备查全部订单。</p>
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
                <button type="button" class="sh-faq__q" @click="openFaq = openFaq === index ? null : index">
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
                <button type="button" class="sh-faq__q" @click="openFaq = openFaq === index + 5 ? null : index + 5">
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

      <!-- 收尾 -->
      <section id="contact" class="sh-closing">
        <div class="sh-wrap sh-closing__in">
          <div>
            <h2>准备好了就开始吧</h2>
            <p>选套餐 → 支付宝付款 → 提交凭证，全程不需要账号密码。</p>
          </div>
          <div class="sh-closing__side">
            <button class="sh-closing__stamp" type="button" @click="copyQQ(QQ_GROUP, 'QQ 群')">QQ 群 {{ QQ_GROUP }}</button>
            <button class="sh-closing__stamp" type="button" @click="copyQQ(QQ_AFTERSALES, '售后 QQ')">售后 {{ QQ_AFTERSALES }}</button>
            <a class="sh-btn sh-btn--ink" href="#plans">
              立即充值
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
            </a>
          </div>
        </div>
      </section>
    </main>

    <footer class="sh-footer">
      <div class="sh-wrap">
        <span class="sh-footer__wm" aria-hidden="true">3API</span>
        <div class="sh-footer__top">
          <div class="sh-footer__brand">
            <a class="sh-brand" href="/">
              <span class="sh-brand__mark">3</span>
              <span class="sh-brand__name">3API</span>
            </a>
            <p>ChatGPT / Claude 会员代充与成品号服务</p>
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
    <button class="sh-fab" type="button" @click="copyQQ(QQ_AFTERSALES, '售后 QQ')">
      <svg viewBox="0 0 24 24" fill="currentColor"><path d="M21.4 15a40 40 0 00-.8-2.3l-1.1-2.7c.01-.03.02-.56.02-.84C19.5 4.6 17.35 0 12 0S4.47 4.63 4.47 9.24c0 .27.01.8.01.84L3.4 12.77A39 39 0 002.6 15c-1.02 3.28-.69 4.64-.44 4.67.54.07 2.1-2.47 2.1-2.47 0 1.47.76 3.39 2.4 4.77-.61.19-1.36.48-1.85.84-.43.32-.38.65-.3.78.34.58 5.88.37 7.48.19 1.6.18 7.14.39 7.48-.19.08-.13.13-.46-.3-.78-.48-.36-1.23-.65-1.84-.84 1.63-1.38 2.39-3.3 2.39-4.77 0 0 1.56 2.54 2.1 2.47.25-.03.58-1.39-.44-4.67" /></svg>
      QQ 客服
    </button>

    <!-- 移动端底部 CTA -->
    <div class="sh-mobile-cta">
      <a href="#plans">立即充值</a>
    </div>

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


<style scoped>
/* ==========================================================================
   3API 首页 · 印刷招贴 / 新粗野主义
   规则：3px 墨线描边 + 无模糊硬阴影 + 奶油纸底 + 单一荧光绿强调色
   令牌一律 --sh- 前缀，深色覆盖在文件末尾的非 scoped 块里（scoped 会失效）
   ========================================================================== */
.sales-home {
  --sh-lime: #c7ff00;
  --sh-ink: #17131f;
  --sh-paper: #fbfaf5;
  --sh-pale: #f3f0fa;
  --sh-line: #d9d5df;
  --sh-muted: #726d7f;
  --sh-body: #4a4457;
  --sh-white: #ffffff;
  --sh-coral: #ff6959;
  --sh-purple: #685df5;
  --sh-t1: #dcbcff;
  --sh-t2: #9399ff;
  --sh-t3: #ff8b7f;
  --sh-t4: #c7ff00;

  --sh-bd: 3px;
  --sh-r-sm: 10px;
  --sh-r-md: 14px;
  --sh-r-lg: 18px;
  --sh-s1: 4px 4px 0 var(--sh-ink);
  --sh-s2: 6px 6px 0 var(--sh-ink);
  --sh-s3: 10px 10px 0 var(--sh-ink);

  --sh-max: 1200px;
  --sh-font: 'Outfit', 'PingFang SC', 'Hiragino Sans GB', 'Microsoft YaHei', system-ui, sans-serif;
  --sh-display: 'Outfit', 'PingFang SC', 'Helvetica Neue', Arial, sans-serif;

  position: relative;
  background: var(--sh-paper);
  color: var(--sh-ink);
  font-family: var(--sh-font);
  font-size: 16px;
  line-height: 1.6;
  overflow-x: clip;
}

.sales-home *,
.sales-home *::before,
.sales-home *::after {
  box-sizing: border-box;
}

.sales-home :where(h1, h2, h3, h4, p, dl, dd, ul) {
  margin: 0;
  padding: 0;
}

.sales-home :where(ul) {
  list-style: none;
}

.sales-home :where(a) {
  color: inherit;
  text-decoration: none;
}

.sales-home ::selection {
  background: var(--sh-lime);
  color: var(--sh-ink);
}

/* 纸张颗粒 */
.sh-grain {
  position: fixed;
  inset: 0;
  z-index: 3;
  pointer-events: none;
  opacity: 0.055;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='140' height='140'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='140' height='140' filter='url(%23n)'/%3E%3C/svg%3E");
}

/* 滚动入场 */
.reveal {
  opacity: 0;
  transform: translateY(14px);
  transition: opacity 0.45s ease-out, transform 0.45s ease-out;
}

.is-revealed {
  opacity: 1;
  transform: none;
}

@media (prefers-reduced-motion: reduce) {
  .reveal {
    opacity: 1;
    transform: none;
    transition: none;
  }
}

.sh-wrap {
  width: min(100% - 64px, var(--sh-max));
  margin-inline: auto;
}

/* ---------- 通用件 ---------- */
.sh-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  padding: 4px 11px;
  font-size: 11.5px;
  font-weight: 800;
  letter-spacing: 0.06em;
  background: var(--sh-white);
  color: var(--sh-ink);
}

.sh-section-tag {
  display: inline-flex;
  align-items: center;
  background: var(--sh-white);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  padding: 5px 12px;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0.04em;
  color: var(--sh-ink);
  align-self: flex-start;
}

.sh-h2 {
  font-size: clamp(32px, 4.2vw, 56px);
  line-height: 1.06;
  font-weight: 800;
  letter-spacing: -0.025em;
  -webkit-text-stroke: 0.35px currentColor;
}

.sh-lead {
  font-size: 14.5px;
  line-height: 1.75;
  color: var(--sh-muted);
}

.sh-lead b {
  color: var(--sh-ink);
  font-weight: 800;
}

.sh-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 52px;
  padding: 0 26px;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  font-family: inherit;
  font-size: 15px;
  font-weight: 800;
  letter-spacing: 0.01em;
  cursor: pointer;
  box-shadow: var(--sh-s1);
  transition: transform 0.12s ease-out, box-shadow 0.12s ease-out, background 0.12s ease-out;
  white-space: nowrap;
}

.sh-btn:hover {
  transform: translate(-1px, -1px);
  box-shadow: 5px 5px 0 var(--sh-ink);
}

.sh-btn:active {
  transform: translate(2px, 2px);
  box-shadow: 1px 1px 0 var(--sh-ink);
}

.sh-btn--ink {
  background: var(--sh-ink);
  color: var(--sh-paper);
}

.sh-btn--ink:hover {
  background: #241f2e;
}

.sh-btn--lime {
  background: var(--sh-lime);
  color: var(--sh-ink);
}

.sh-btn--paper {
  background: var(--sh-white);
  color: var(--sh-ink);
}

.sh-btn--sm {
  height: 42px;
  padding: 0 18px;
  font-size: 13px;
}

/* ---------- 公告条 ---------- */
.sh-topbar {
  background: var(--sh-lime);
  border-bottom: var(--sh-bd) solid var(--sh-ink);
  color: var(--sh-ink);
}

.sh-topbar__in {
  width: min(100% - 64px, var(--sh-max));
  margin-inline: auto;
  height: 40px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.sh-topbar__txt {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sh-topbar__cta {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: var(--sh-ink);
  color: var(--sh-paper);
  border-radius: 999px;
  font-size: 12px;
  font-weight: 800;
  padding: 6px 12px;
}

/* ---------- 导航 ---------- */
.sh-nav {
  position: sticky;
  top: 0;
  z-index: 50;
  background: var(--sh-paper);
  border-bottom: var(--sh-bd) solid var(--sh-ink);
}

.sh-nav__in {
  width: min(100% - 64px, var(--sh-max));
  margin-inline: auto;
  height: 70px;
  display: flex;
  align-items: center;
  gap: 28px;
}

.sh-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: none;
}

.sh-brand__mark {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  background: var(--sh-ink);
  color: var(--sh-lime);
  display: grid;
  place-items: center;
  font-family: var(--sh-display);
  font-size: 21px;
  font-weight: 800;
  line-height: 1;
  padding-top: 2px;
  border: var(--sh-bd) solid var(--sh-ink);
}

.sh-brand__name {
  font-size: 20px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.sh-brand__tag {
  font-size: 10.5px;
  font-weight: 700;
  color: var(--sh-muted);
  border: 1.5px solid var(--sh-line);
  border-radius: 999px;
  padding: 3px 8px;
  white-space: nowrap;
}

.sh-nav__links {
  display: flex;
  align-items: center;
  gap: 26px;
  margin-inline: auto;
}

.sh-nav__links a {
  font-size: 14.5px;
  font-weight: 700;
  position: relative;
  padding: 4px 0;
}

.sh-nav__links a::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  bottom: -2px;
  height: 3px;
  background: var(--sh-lime);
  border-radius: 2px;
  transform: scaleX(0);
  transform-origin: left;
  transition: transform 0.16s ease-out;
}

.sh-nav__links a:hover::after {
  transform: scaleX(1);
}

.sh-nav__actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex: none;
}

.sh-nav__login {
  font-size: 14px;
  font-weight: 700;
  padding: 8px 6px;
}

.sh-nav__menu {
  display: none;
  place-items: center;
  width: 40px;
  height: 40px;
  border: var(--sh-bd) solid var(--sh-ink);
  background: var(--sh-white);
  border-radius: 11px;
  color: var(--sh-ink);
  cursor: pointer;
  box-shadow: 2px 2px 0 var(--sh-ink);
}

.sh-nav__drawer {
  display: none;
  flex-direction: column;
  gap: 2px;
  padding: 8px 20px 16px;
  border-top: var(--sh-bd) solid var(--sh-ink);
  background: var(--sh-white);
}

.sh-nav__drawer a {
  padding: 11px 2px;
  font-size: 15px;
  font-weight: 800;
  border-bottom: 1px solid var(--sh-line);
}

.sh-nav__drawer a:last-child {
  border-bottom: 0;
}

/* ---------- 首屏 ---------- */
.sh-hero {
  position: relative;
  padding: 54px 0 44px;
  overflow: hidden;
}

.sh-hero__in {
  width: min(100% - 64px, var(--sh-max));
  margin-inline: auto;
  display: grid;
  grid-template-columns: 1.08fr 0.92fr;
  gap: 30px;
  align-items: center;
}

.sh-hero h1 {
  margin: 20px 0 0;
  font-size: clamp(36px, 4.4vw, 62px);
  line-height: 1.08;
  font-weight: 800;
  letter-spacing: -0.035em;
  -webkit-text-stroke: 0.45px currentColor;
}

.sh-hl {
  display: inline-block;
  background: var(--sh-lime);
  color: var(--sh-ink);
  padding: 0.01em 0.1em 0.05em;
  margin-left: -0.03em;
  box-shadow: 0 0 0 0.06em var(--sh-lime);
  transform: rotate(-0.5deg);
}

.sh-hero__desc {
  margin-top: 22px;
  max-width: 470px;
  font-size: 15px;
  line-height: 1.8;
  color: var(--sh-body);
}

.sh-hero__desc b {
  font-weight: 800;
  color: var(--sh-ink);
}

.sh-hero__actions {
  display: flex;
  gap: 12px;
  margin-top: 26px;
  flex-wrap: wrap;
}

.sh-hero__facts {
  display: flex;
  gap: 22px;
  margin-top: 26px;
  flex-wrap: wrap;
}

.sh-hero__fact {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--sh-body);
}

.sh-hero__fact svg {
  width: 16px;
  height: 16px;
  flex: none;
  color: var(--sh-purple);
}

/* ---------- 票券 ---------- */
.sh-tickets {
  position: relative;
  height: 502px;
  width: 100%;
}

.sh-ticket {
  position: absolute;
}

.sh-ticket--1 {
  top: 2px;
  left: 26px;
  transform: rotate(-7deg);
  z-index: 2;
}

.sh-ticket--2 {
  top: 252px;
  left: 146px;
  transform: rotate(4deg);
  z-index: 1;
}

.sh-ticket__body {
  position: absolute;
  inset: 0;
  overflow: hidden;
  border-radius: 18px;
}

.sh-ticket__body::after {
  content: '';
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image: radial-gradient(rgba(23, 19, 31, 0.55) 0.9px, transparent 1px);
  background-size: 5px 5px;
  opacity: 0.16;
  -webkit-mask-image: radial-gradient(120% 90% at 0% 0%, #000 0%, transparent 46%);
  mask-image: radial-gradient(120% 90% at 0% 0%, #000 0%, transparent 46%);
}

.sh-ticket__kicker {
  position: absolute;
  left: 36px;
  top: 26px;
  font-family: var(--sh-display);
  font-size: 15px;
  font-weight: 800;
  letter-spacing: 0.22em;
  color: rgba(23, 19, 31, 0.62);
}

.sh-ticket__num {
  position: absolute;
  left: 30px;
  top: 44px;
  font-family: var(--sh-display);
  font-size: 104px;
  line-height: 0.88;
  letter-spacing: -0.06em;
  color: var(--sh-ink);
}

.sh-ticket__unit {
  position: absolute;
  left: 40px;
  bottom: 118px;
  font-size: 13px;
  font-weight: 800;
  letter-spacing: 0.18em;
  color: rgba(23, 19, 31, 0.66);
}

.sh-ticket--2 .sh-ticket__kicker {
  display: none;
}

.sh-ticket--2 .sh-ticket__num {
  font-size: 88px;
  top: 40px;
}

.sh-ticket--2 .sh-ticket__unit {
  bottom: 104px;
}

.sh-ticket__price {
  position: absolute;
  left: 40px;
  bottom: 46px;
  display: inline-flex;
  align-items: baseline;
  gap: 2px;
  background: var(--sh-ink);
  color: var(--sh-white);
  border-radius: 12px;
  padding: 8px 16px 10px;
  transform: rotate(-2.4deg);
  box-shadow: 3px 3px 0 rgba(255, 255, 255, 0.28);
}

.sh-ticket__price b {
  font-family: var(--sh-display);
  font-size: 32px;
  font-weight: 800;
  letter-spacing: -0.03em;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.sh-ticket__price i {
  font-style: normal;
  font-size: 13px;
  font-weight: 700;
  opacity: 0.72;
  margin-left: 3px;
}

.sh-ticket__barcode {
  position: absolute;
  right: 22px;
  top: 26px;
  bottom: 26px;
  width: 46px;
  background: var(--sh-white);
  border: 2.5px solid var(--sh-ink);
  border-radius: 6px;
  padding: 7px 6px;
  transform: rotate(1.2deg);
}

.sh-ticket__barcode i {
  display: block;
  height: 100%;
  width: 100%;
  background-image: repeating-linear-gradient(90deg, var(--sh-ink) 0 2px, transparent 2px 5px),
    repeating-linear-gradient(90deg, var(--sh-ink) 0 1px, transparent 1px 9px),
    repeating-linear-gradient(90deg, var(--sh-ink) 0 4px, transparent 4px 11px);
  background-blend-mode: multiply;
}

.sh-ticket__seal {
  position: absolute;
  right: -22px;
  top: 46px;
  width: 132px;
  height: 132px;
  z-index: 4;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  text-align: center;
  background: var(--sh-lime);
  color: var(--sh-ink);
  font-size: 9.5px;
  font-weight: 700;
  line-height: 1.45;
  padding: 24px;
  transform: rotate(11deg);
  clip-path: polygon(50% 0%, 58% 18%, 72% 5%, 73% 24%, 90% 16%, 82% 32%, 100% 34%, 86% 45%, 98% 58%, 80% 55%, 84% 74%, 68% 63%, 64% 82%, 52% 67%, 42% 86%, 36% 66%, 20% 76%, 24% 57%, 6% 58%, 18% 45%, 4% 32%, 22% 30%, 14% 15%, 30% 24%, 32% 5%, 44% 20%);
}

.sh-ticket__seal b {
  display: block;
  font-size: 11px;
  font-weight: 800;
  margin: 1px 0;
}

.sh-ticket__seal--coral {
  background: var(--sh-coral);
}

.sh-ticket__spark {
  position: absolute;
  left: 26px;
  bottom: 26px;
  width: 26px;
  height: 26px;
}

.sh-ticket__sticker {
  position: absolute;
  z-index: 3;
  left: -26px;
  top: -24px;
  background: var(--sh-white);
  color: var(--sh-ink);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  padding: 7px 14px;
  font-size: 12px;
  font-weight: 800;
  box-shadow: var(--sh-s1);
  transform: rotate(-4deg);
}

.sh-ticket__sticker b {
  color: var(--sh-purple);
}

/* ---------- 胶带跑马灯 ---------- */
.sh-tape {
  position: relative;
  z-index: 2;
  height: 56px;
  display: flex;
  align-items: center;
  background: var(--sh-lime);
  border-block: var(--sh-bd) solid var(--sh-ink);
  transform: rotate(-1deg) scale(1.03);
  overflow: hidden;
  margin: 6px 0 14px;
}

.sh-tape__track {
  display: flex;
  flex: none;
  animation: sh-tape 34s linear infinite;
}

.sh-tape__grp {
  display: flex;
  align-items: center;
  flex: none;
}

.sh-tape__grp span {
  font-size: 13px;
  font-weight: 800;
  letter-spacing: 0.06em;
  padding: 0 20px;
  white-space: nowrap;
}

.sh-tape__grp i {
  width: 9px;
  height: 9px;
  border-radius: 999px;
  background: var(--sh-ink);
  flex: none;
}

@keyframes sh-tape {
  to {
    transform: translateX(-50%);
  }
}

@media (prefers-reduced-motion: reduce) {
  .sh-tape__track {
    animation: none;
  }
}

/* ---------- 深色三步条 ---------- */
.sh-steps {
  background: var(--sh-ink);
  color: var(--sh-paper);
  border-block: var(--sh-bd) solid var(--sh-ink);
}

.sh-steps__in {
  width: min(100% - 64px, var(--sh-max));
  margin-inline: auto;
  display: grid;
  grid-template-columns: repeat(3, 1fr) auto;
  align-items: center;
}

.sh-steps__item {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 32px 26px;
  border-right: 1px solid rgba(255, 255, 255, 0.14);
}

.sh-steps__item:first-child {
  padding-left: 0;
}

.sh-steps__num {
  flex: none;
  width: 44px;
  height: 44px;
  border-radius: 999px;
  background: var(--sh-lime);
  color: #17131f;
  display: grid;
  place-items: center;
  font-family: var(--sh-display);
  font-size: 15px;
  font-weight: 800;
}

.sh-steps__item h3 {
  font-size: 16px;
  font-weight: 800;
  letter-spacing: 0.01em;
}

.sh-steps__item p {
  font-size: 12px;
  color: rgba(251, 250, 245, 0.58);
  margin-top: 2px;
}

.sh-steps__cta {
  padding-left: 26px;
}

/* ---------- 活动横幅 ---------- */
.sh-banners {
  padding: 40px 0 0;
}

.sh-banner {
  display: flex;
  align-items: center;
  gap: 18px;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: var(--sh-r-md);
  background: var(--sh-white);
  padding: 14px 18px;
  box-shadow: var(--sh-s1);
  margin-bottom: 12px;
}

.sh-banner__media {
  width: 64px;
  height: 64px;
  flex: none;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: var(--sh-r-sm);
  overflow: hidden;
  background: var(--sh-pale);
}

.sh-banner__media img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.sh-banner__body {
  flex: 1 1 auto;
  min-width: 0;
}

.sh-banner__body h3 {
  font-size: 15px;
  font-weight: 800;
}

.sh-banner__body p {
  font-size: 12.5px;
  color: var(--sh-muted);
  margin-top: 2px;
}

/* ---------- 章节 ---------- */
.sh-sec {
  padding: 88px 0;
}

.sh-sec--pale {
  background: var(--sh-pale);
  border-block: var(--sh-bd) solid var(--sh-ink);
}

.sh-sec > .sh-wrap {
  border-top: var(--sh-bd) solid var(--sh-ink);
  padding-top: 30px;
}

.sh-sec__head {
  display: flex;
  align-items: flex-end;
  gap: 34px;
  margin-bottom: 36px;
}

.sh-sec__idx {
  font-family: var(--sh-display);
  font-size: 104px;
  line-height: 0.78;
  letter-spacing: -0.06em;
  color: transparent;
  -webkit-text-stroke: 2px var(--sh-ink);
  transform: translateY(6px);
  flex: none;
}

.sh-sec__head-l {
  display: flex;
  flex-direction: column;
  gap: 14px;
  align-items: flex-start;
}

.sh-sec__head-r {
  max-width: 330px;
  text-align: right;
  flex: none;
  margin-left: auto;
}

/* ---------- 套餐 ---------- */
.sh-upgrade {
  display: flex;
  align-items: center;
  gap: 16px;
  justify-content: space-between;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: var(--sh-r-md);
  background: var(--sh-white);
  padding: 14px 18px;
  margin-bottom: 26px;
  box-shadow: var(--sh-s1);
}

.sh-upgrade p {
  font-size: 13.5px;
  color: var(--sh-body);
}

.sh-upgrade b {
  font-weight: 800;
  color: var(--sh-ink);
}

.sh-tabs {
  display: flex;
  gap: 9px;
  flex-wrap: wrap;
  margin-bottom: 26px;
}

.sh-tab {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 15px;
  background: var(--sh-white);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  font-family: inherit;
  font-size: 13px;
  font-weight: 800;
  color: var(--sh-ink);
  cursor: pointer;
  box-shadow: 2px 2px 0 var(--sh-ink);
  transition: transform 0.12s ease-out, box-shadow 0.12s ease-out;
}

.sh-tab:hover {
  transform: translate(-1px, -1px);
  box-shadow: 3px 3px 0 var(--sh-ink);
}

.sh-tab[aria-selected='true'] {
  background: var(--sh-ink);
  color: var(--sh-lime);
  box-shadow: 2px 2px 0 var(--sh-purple);
}

.sh-tab__n {
  min-width: 19px;
  height: 19px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--sh-pale);
  color: var(--sh-ink);
  font-size: 11px;
  font-weight: 800;
  display: grid;
  place-items: center;
}

.sh-tab[aria-selected='true'] .sh-tab__n {
  background: var(--sh-lime);
  color: #17131f;
}

.sh-grid {
  display: grid;
  grid-template-columns: repeat(var(--cols, 4), minmax(0, 1fr));
  gap: 18px;
  align-items: stretch;
}

.sh-grid--4 {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.sh-skeleton {
  height: 420px;
  border: var(--sh-bd) solid var(--sh-line);
  border-radius: var(--sh-r-lg);
  background: linear-gradient(100deg, var(--sh-white) 30%, var(--sh-pale) 50%, var(--sh-white) 70%);
  background-size: 300% 100%;
  animation: sh-skeleton 1.4s ease-in-out infinite;
}

@keyframes sh-skeleton {
  to {
    background-position: -150% 0;
  }
}

/* 折叠按钮：桌面不显示，手机才出现 */
.sh-more {
  display: none;
  margin-top: 14px;
  width: 100%;
  height: 46px;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 12px;
  background: var(--sh-white);
  color: var(--sh-ink);
  font-family: inherit;
  font-size: 13.5px;
  font-weight: 800;
  cursor: pointer;
  box-shadow: var(--sh-s1);
}

.sh-empty {
  border: var(--sh-bd) dashed var(--sh-ink);
  border-radius: var(--sh-r-md);
  padding: 48px 20px;
  text-align: center;
}

.sh-empty__title {
  font-size: 17px;
  font-weight: 800;
}

.sh-empty__desc {
  font-size: 13px;
  color: var(--sh-muted);
  margin-top: 6px;
}

/* 信任条 */
.sh-trust {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: var(--sh-r-md);
  background: var(--sh-white);
  overflow: hidden;
  margin-top: 26px;
}

.sh-trust__item {
  padding: 20px;
  border-right: var(--sh-bd) solid var(--sh-ink);
}

.sh-trust__item:last-child {
  border-right: 0;
}

.sh-trust__item svg {
  width: 22px;
  height: 22px;
  color: var(--sh-purple);
  margin-bottom: 10px;
}

.sh-trust__item h4 {
  font-size: 13.5px;
  font-weight: 800;
  margin-bottom: 3px;
}

.sh-trust__item p {
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--sh-muted);
}

/* ---------- 流程 ---------- */
.sh-flow {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 18px;
  margin-top: 8px;
}

.sh-flow__card {
  background: var(--sh-white);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 16px;
  padding: 22px 20px;
  box-shadow: var(--sh-s2);
}

.sh-flow__n {
  font-family: var(--sh-display);
  font-size: 66px;
  line-height: 1;
  letter-spacing: -0.055em;
  color: var(--sh-purple);
  margin-bottom: 14px;
  display: block;
}

.sh-flow__n--check {
  width: 48px;
  height: 48px;
  border-radius: 999px;
  background: var(--sh-purple);
  display: grid;
  place-items: center;
  margin-bottom: 20px;
}

.sh-flow__n--check svg {
  width: 22px;
  height: 22px;
  color: #fff;
}

.sh-flow__card h3 {
  font-size: 16.5px;
  font-weight: 800;
  letter-spacing: -0.01em;
}

.sh-flow__card p {
  font-size: 12.5px;
  line-height: 1.7;
  color: var(--sh-muted);
  margin-top: 7px;
}

.sh-flow__card b {
  font-weight: 800;
  color: var(--sh-ink);
}

.sh-guide {
  margin-top: 26px;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: var(--sh-r-md);
  background: var(--sh-white);
  padding: 24px;
  box-shadow: var(--sh-s1);
}

.sh-guide__head {
  margin-bottom: 16px;
}

.sh-guide__head h3 {
  font-size: 17px;
  font-weight: 800;
}

.sh-guide__head p {
  font-size: 12.5px;
  color: var(--sh-muted);
  margin-top: 3px;
}

/* ---------- 对比 ---------- */
.sh-compare {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 18px;
}

.sh-compare__card {
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 16px;
  background: var(--sh-white);
  box-shadow: var(--sh-s2);
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.sh-compare__card--hot {
  background: var(--sh-lime);
}

.sh-compare__head {
  padding: 20px 20px 16px;
  border-bottom: var(--sh-bd) solid var(--sh-ink);
}

.sh-compare__head h3 {
  font-size: 19px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.sh-compare__head p {
  font-size: 12px;
  color: rgba(23, 19, 31, 0.65);
  margin-top: 4px;
  font-weight: 600;
}

.sh-compare__rows {
  display: flex;
  flex-direction: column;
  flex: 1;
}

.sh-compare__row {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  padding: 11px 20px;
  border-bottom: 1px dashed rgba(23, 19, 31, 0.2);
}

.sh-compare__row:last-child {
  border-bottom: 0;
}

.sh-compare__row dt {
  font-size: 12px;
  font-weight: 700;
  color: rgba(23, 19, 31, 0.55);
  flex: none;
}

.sh-compare__row dd {
  font-size: 12.5px;
  font-weight: 700;
  text-align: right;
  color: var(--sh-ink);
}

/* ---------- FAQ ---------- */
.sh-faq {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 26px;
}

.sh-faq__group h3 {
  font-size: 17px;
  font-weight: 800;
  letter-spacing: -0.01em;
  margin: 10px 0 14px;
}

.sh-faq__item {
  background: var(--sh-white);
  color: var(--sh-ink);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 12px;
  box-shadow: var(--sh-s1);
  margin-bottom: 9px;
  overflow: hidden;
}

.sh-faq__q {
  width: 100%;
  background: transparent;
  border: 0;
  cursor: pointer;
  padding: 13px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  font-family: inherit;
  font-size: 13.5px;
  font-weight: 800;
  line-height: 1.5;
  color: var(--sh-ink);
  text-align: left;
}

.sh-faq__sign {
  flex: none;
  width: 20px;
  height: 20px;
  border-radius: 999px;
  border: 1.5px solid var(--sh-ink);
  display: grid;
  place-items: center;
  transition: transform 0.16s ease-out, background 0.16s ease-out;
}

.sh-faq__sign svg {
  width: 10px;
  height: 10px;
}

.sh-faq__item--open .sh-faq__sign {
  background: var(--sh-lime);
  transform: rotate(45deg);
}

.sh-faq__a {
  padding: 0 16px 15px;
  font-size: 12.5px;
  line-height: 1.8;
  color: var(--sh-body);
}

/* ---------- 收尾 ---------- */
.sh-closing {
  position: relative;
  overflow: hidden;
  background: var(--sh-lime);
  border-block: var(--sh-bd) solid var(--sh-ink);
  padding: 76px 0;
  color: var(--sh-ink);
}

.sh-closing__in {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 32px;
  flex-wrap: wrap;
}

.sh-closing h2 {
  font-size: clamp(30px, 4.4vw, 58px);
  font-weight: 800;
  letter-spacing: -0.035em;
  line-height: 1.06;
  -webkit-text-stroke: 0.4px currentColor;
}

.sh-closing p {
  font-size: 13.5px;
  font-weight: 600;
  margin-top: 8px;
  color: rgba(23, 19, 31, 0.72);
}

.sh-closing__side {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}

.sh-closing__stamp {
  font-family: inherit;
  background: transparent;
  color: inherit;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0.06em;
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  padding: 9px 14px;
  cursor: pointer;
  transition: background 0.14s ease-out;
}

.sh-closing__stamp:hover {
  background: var(--sh-ink);
  color: var(--sh-lime);
}

.sh-closing__stamp:first-child {
  transform: rotate(-2deg);
}

.sh-closing__stamp:nth-child(2) {
  transform: rotate(1.5deg);
}

/* ---------- 页脚 ---------- */
.sh-footer {
  background: var(--sh-ink);
  color: var(--sh-paper);
  padding: 44px 0 26px;
  overflow: hidden;
}

.sh-footer__wm {
  display: block;
  font-family: var(--sh-display);
  font-size: clamp(88px, 15vw, 200px);
  line-height: 0.78;
  letter-spacing: -0.05em;
  color: transparent;
  -webkit-text-stroke: 2px rgba(251, 250, 245, 0.17);
  margin: 0 0 0.18em;
  user-select: none;
  pointer-events: none;
}

.sh-footer__top {
  display: flex;
  gap: 60px;
  justify-content: space-between;
  flex-wrap: wrap;
}

.sh-footer__brand .sh-brand__mark {
  background: var(--sh-lime);
  color: var(--sh-ink);
  border-color: var(--sh-ink);
}

.sh-footer__brand .sh-brand__name {
  color: var(--sh-paper);
}

.sh-footer__brand p {
  font-size: 12px;
  color: rgba(251, 250, 245, 0.5);
  margin-top: 10px;
  max-width: 240px;
}

.sh-footer__cols {
  display: flex;
  gap: 56px;
  flex-wrap: wrap;
}

.sh-footer__cols h4 {
  font-size: 11.5px;
  font-weight: 800;
  letter-spacing: 0.1em;
  color: rgba(251, 250, 245, 0.45);
  margin-bottom: 12px;
}

.sh-footer__cols a {
  display: block;
  font-size: 12.5px;
  font-weight: 600;
  padding: 4px 0;
  color: rgba(251, 250, 245, 0.82);
}

.sh-footer__cols a:hover {
  color: var(--sh-lime);
}

.sh-footer__legal {
  margin-top: 40px;
  padding-top: 20px;
  border-top: 1px solid rgba(251, 250, 245, 0.14);
  font-size: 11px;
  line-height: 1.8;
  color: rgba(251, 250, 245, 0.42);
}

.sh-footer__legal-links {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 10px;
  font-size: 11px;
  color: rgba(251, 250, 245, 0.55);
}

.sh-footer__legal-links a {
  color: rgba(251, 250, 245, 0.55);
}

/* ---------- 悬浮客服 / 移动 CTA ---------- */
.sh-fab {
  position: fixed;
  right: 22px;
  bottom: 22px;
  z-index: 60;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  background: var(--sh-lime);
  color: var(--sh-ink);
  border: var(--sh-bd) solid var(--sh-ink);
  border-radius: 999px;
  padding: 11px 17px;
  font-family: inherit;
  font-size: 13px;
  font-weight: 800;
  box-shadow: var(--sh-s2);
  cursor: pointer;
}

.sh-fab svg {
  width: 17px;
  height: 17px;
}

.sh-mobile-cta {
  display: none;
}

/* ---------- 响应式 ---------- */
@media (max-width: 1080px) {
  .sh-nav__links {
    gap: 18px;
  }

  .sh-nav__menu {
    display: grid;
  }

  .sh-nav__drawer {
    display: flex;
  }

  .sh-sec__idx {
    font-size: 84px;
  }
}

@media (max-width: 900px) {
  .sh-wrap,
  .sh-topbar__in,
  .sh-nav__in,
  .sh-hero__in,
  .sh-steps__in {
    width: calc(100% - 40px);
  }

  .sh-nav__links,
  .sh-brand__tag {
    display: none;
  }

  .sh-hero {
    padding: 34px 0 28px;
  }

  .sh-hero__in {
    grid-template-columns: 1fr;
    gap: 8px;
  }

  .sh-hero__desc {
    max-width: none;
  }

  .sh-steps__in {
    grid-template-columns: 1fr;
  }

  .sh-steps__item {
    border-right: 0;
    border-bottom: 1px solid rgba(255, 255, 255, 0.14);
    padding: 16px 0;
  }

  .sh-steps__cta {
    padding: 16px 0 20px;
  }

  .sh-sec {
    padding: 58px 0;
  }

  .sh-sec__head {
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    margin-bottom: 24px;
  }

  .sh-sec__idx {
    display: none;
  }

  .sh-sec__head-r {
    text-align: left;
    max-width: none;
    margin-left: 0;
  }

  .sh-grid,
  .sh-grid--4 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px;
  }

  .sh-trust {
    grid-template-columns: 1fr 1fr;
  }

  .sh-trust__item:nth-child(2) {
    border-right: 0;
  }

  .sh-trust__item:nth-child(-n + 2) {
    border-bottom: var(--sh-bd) solid var(--sh-ink);
  }

  .sh-flow {
    grid-template-columns: 1fr 1fr;
    gap: 14px;
  }

  .sh-compare {
    grid-template-columns: 1fr;
  }

  .sh-faq {
    grid-template-columns: 1fr;
  }

  .sh-closing__in {
    flex-direction: column;
    align-items: flex-start;
  }

  .sh-upgrade {
    flex-direction: column;
    align-items: flex-start;
    gap: 12px;
  }

  .sh-footer__top {
    gap: 32px;
  }

  .sh-footer__cols {
    gap: 32px;
  }

  .sh-fab {
    display: none;
  }

  .sh-mobile-cta {
    display: block;
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 60;
    padding: 10px 16px calc(10px + env(safe-area-inset-bottom));
    background: var(--sh-paper);
    border-top: var(--sh-bd) solid var(--sh-ink);
  }

  .sh-mobile-cta a {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 48px;
    background: var(--sh-ink);
    color: var(--sh-paper);
    border-radius: 12px;
    font-size: 15px;
    font-weight: 800;
  }

  .sales-home {
    padding-bottom: 76px;
  }
}

@media (max-width: 560px) {
  .sh-grid,
  .sh-grid--4,
  .sh-flow {
    grid-template-columns: 1fr;
  }

  .sh-hero h1 {
    font-size: 33px;
  }

  .sh-tickets {
    height: 502px;
    transform: scale(0.65);
    transform-origin: top left;
    margin-bottom: -176px;
    margin-top: 6px;
  }

  /* 手机上把第二张票券左移，否则右侧条码与火漆会被视口切掉 */
  .sh-ticket--2 {
    left: 96px;
  }

  /* 折叠：未展开时只留前 3 张 */
  .sh-grid:not(.is-expanded) :deep(.tier-card:nth-child(n + 4)) {
    display: none;
  }

  .sh-more {
    display: flex;
  }

  .sh-nav__actions .sh-btn {
    height: 42px;
    padding: 0 15px;
    font-size: 13px;
  }

  .sh-topbar__txt {
    font-size: 11px;
  }

  .sh-closing {
    padding: 48px 0;
  }

  .sh-footer__cols {
    gap: 24px;
  }
}

/* 下单抽屉：只在首页实例上换成描边 + 硬阴影（组件本身不动，商城页不受影响）。
   注意不能用 :global(html:not(.dark)) 前缀——Vue 的 scoped 编译器会吞掉后缀。
   深色下的边框色在文件末尾的非 scoped 块里覆盖。 */
.sales-home :deep(.sheet-root) {
  background: rgba(23, 19, 31, 0.55);
}

.sales-home :deep(.sheet) {
  border: 3px solid #17131f;
  border-radius: 0;
  box-shadow: -8px 0 0 #17131f;
  background: var(--sh-paper);
}

.sales-home :deep(.sheet__summary) {
  border: 3px solid #17131f;
  border-radius: 12px;
  box-shadow: 4px 4px 0 #17131f;
}

.sales-home :deep(.sheet__input),
.sales-home :deep(.sheet__wallet) {
  border: 2px solid #17131f;
  border-radius: 10px;
}

.sales-home :deep(.sheet__submit) {
  border: 3px solid #17131f;
  border-radius: 12px;
  background: var(--sh-lime);
  color: #17131f;
  font-weight: 800;
  box-shadow: 4px 4px 0 #17131f;
}

.sales-home :deep(.sheet__submit:hover:not(:disabled)) {
  background: #17131f;
  color: var(--sh-lime);
}

.sales-home :deep(.sheet__close) {
  border: 2px solid #17131f;
  border-radius: 8px;
}

/* SessionGuide 内嵌到描边盒子里，收敛它自己的圆角与阴影 */
.sh-guide :deep(.guide) {
  background: transparent;
  border: 0;
  padding: 0;
  box-shadow: none;
}

.sh-guide :deep(.guide__steps) {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.sh-guide :deep(.guide__index) {
  width: 24px;
  height: 24px;
  border: 2px solid var(--sh-ink);
  border-radius: 6px;
  background: var(--sh-white);
  color: var(--sh-ink);
  font-weight: 800;
  font-size: 12px;
}

.sh-guide :deep(.guide__title) {
  font-weight: 800;
  color: var(--sh-ink);
}

.sh-guide :deep(.guide__desc) {
  color: var(--sh-muted);
}

.sh-guide :deep(.guide__url) {
  border: 2px solid var(--sh-ink);
  border-radius: 8px;
  background: var(--sh-white);
  box-shadow: 2px 2px 0 var(--sh-ink);
}

.sh-guide :deep(.guide__copy) {
  border: 2px solid var(--sh-ink);
  border-radius: 6px;
  background: var(--sh-lime);
  color: var(--sh-ink);
  font-weight: 800;
}

.sh-guide :deep(.guide__safety) {
  margin-top: 16px;
  padding-top: 14px;
  border-top: 2px dashed rgba(23, 19, 31, 0.24);
  color: var(--sh-body);
}
</style>

<style>
/* 深色覆盖：必须写在非 scoped 块里，scoped 会把 .dark 前缀编译掉（项目既有坑） */
.dark .sales-home {
  --sh-paper: #131017;
  --sh-ink: #f2ecdd;
  --sh-pale: #1a1622;
  --sh-line: #3a3346;
  --sh-muted: #a49db4;
  --sh-body: #cfc8d8;
}

/* 深色下浅色卡片保持浅底深字，避免反色后对比度崩掉 */
.dark .sales-home .sh-card,
.dark .sales-home .sh-compare__card,
.dark .sales-home .sh-flow__card,
.dark .sales-home .sh-faq__item,
.dark .sales-home .sh-trust,
.dark .sales-home .sh-banner,
.dark .sales-home .sh-guide,
.dark .sales-home .sh-upgrade {
  background: #ffffff;
  color: #17131f;
}

.dark .sales-home .sh-compare__card,
.dark .sales-home .sh-flow__card,
.dark .sales-home .sh-faq__item,
.dark .sales-home .sh-trust,
.dark .sales-home .sh-trust__item,
.dark .sales-home .sh-banner,
.dark .sales-home .sh-guide,
.dark .sales-home .sh-upgrade,
.dark .sales-home .sh-compare__head {
  border-color: #17131f;
}

.dark .sales-home .sh-eyebrow,
.dark .sales-home .sh-section-tag,
.dark .sales-home .sh-tab,
.dark .sales-home .sh-ticket__sticker,
.dark .sales-home .sh-banner__body h3,
.dark .sales-home .sh-compare__head h3,
.dark .sales-home .sh-compare__head p,
.dark .sales-home .sh-flow__card h3,
.dark .sales-home .sh-faq__q,
.dark .sales-home .sh-guide__head h3,
.dark .sales-home .sh-upgrade p,
.dark .sales-home .sh-upgrade b,
.dark .sales-home .sh-trust__item h4 {
  color: #17131f;
}

.dark .sales-home .sh-flow__card p,
.dark .sales-home .sh-faq__a,
.dark .sales-home .sh-trust__item p,
.dark .sales-home .sh-guide__head p,
.dark .sales-home .sh-banner__body p {
  color: #5b5568;
}

.dark .sales-home .sh-lead {
  color: var(--sh-muted);
}

.dark .sales-home .sh-lead b {
  color: var(--sh-ink);
}

.dark .sales-home .sh-ticket__name,
.dark .sales-home .sh-ticket__num,
.dark .sales-home .sh-ticket__kicker,
.dark .sales-home .sh-ticket__unit,
.dark .sales-home .sh-ticket__price,
.dark .sales-home .sh-ticket__seal,
.dark .sales-home .sh-topbar,
.dark .sales-home .sh-topbar__txt,
.dark .sales-home .sh-hl,
.dark .sales-home .sh-steps__num,
.dark .sales-home .sh-fab,
.dark .sales-home .sh-closing,
.dark .sales-home .sh-btn--lime,
.dark .sales-home .sh-btn--paper {
  color: #17131f;
}

.dark .sales-home .sh-ticket__barcode {
  --sh-ink: #17131f;
  border-color: #17131f;
}

.dark .sales-home .sh-steps,
.dark .sales-home .sh-footer {
  background: #0b090f;
  color: #f2ecdd;
  border-color: #f2ecdd;
}

.dark .sales-home .sh-footer__brand .sh-brand__name {
  color: #f2ecdd;
}

.dark .sales-home .sh-brand__mark {
  background: #c7ff00;
  color: #17131f;
  border-color: #17131f;
}

.dark .sales-home .sh-tab[aria-selected='true'] {
  background: #c7ff00;
  color: #17131f;
  box-shadow: 2px 2px 0 #f2ecdd;
}

.dark .sales-home .sh-nav {
  background: rgba(19, 16, 23, 0.94);
}

.dark .sales-home .sh-nav__drawer,
.dark .sales-home .sh-mobile-cta {
  background: #131017;
}

.dark .sales-home .sh-mobile-cta a {
  background: #c7ff00;
  color: #17131f;
}

.dark .sales-home .sh-closing .sh-btn--ink {
  background: #17131f;
  color: #c7ff00;
}

.dark .sales-home .sheet {
  border-color: #f2ecdd;
  box-shadow: -8px 0 0 #f2ecdd;
}

.dark .sales-home .sheet__summary,
.dark .sales-home .sheet__input,
.dark .sales-home .sheet__wallet,
.dark .sales-home .sheet__submit {
  border-color: #f2ecdd;
  box-shadow: 4px 4px 0 #f2ecdd;
}

.dark .sales-home .sheet {
  border-color: #f2ecdd;
  box-shadow: -8px 0 0 #f2ecdd;
}

.dark .sales-home .sheet__summary,
.dark .sales-home .sheet__input,
.dark .sales-home .sheet__wallet,
.dark .sales-home .sheet__submit {
  border-color: #f2ecdd;
  box-shadow: 4px 4px 0 #f2ecdd;
}
.dark .sales-home .sh-compare__row dd,
.dark .sales-home .sh-flow__card b,
.dark .sales-home .sh-guide .guide__title {
  color: #17131f;
}

.dark .sales-home .sh-guide .guide__index,
.dark .sales-home .sh-guide .guide__copy {
  color: #17131f;
  border-color: #17131f;
}

.dark .sales-home .sh-guide .guide__index,
.dark .sales-home .sh-guide .guide__copy {
  color: #17131f;
  border-color: #17131f;
}

.dark .sales-home .sh-guide .guide__desc,
.dark .sales-home .sh-guide .guide__safety {
  color: #5b5568;
}

/* 引导组件自带 --sg-* 令牌，深色下会翻成浅色；盒子在这里是白底，必须按回浅色 */
.dark .sales-home .sh-guide .guide {
  --sg-title: #17131f;
  --sg-desc: #5b5568;
  --sg-line: rgba(23, 19, 31, 0.16);
  --sg-soft: rgba(23, 19, 31, 0.04);
  --sg-accent-text: #17131f;
  --sg-accent-soft: rgba(199, 255, 0, 0.35);
  --sg-accent-line: rgba(23, 19, 31, 0.3);
}

</style>
