import { defineConfig, loadEnv, Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import checker from 'vite-plugin-checker'
import { resolve, dirname } from 'path'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { execSync } from 'node:child_process'
import seoPages from './src/content/seo-pages.json'
import homeFaq from './src/content/home-faq.json'

/**
 * 以下商品目录逻辑刻意内联在此处，不从 ./src/* 导入。
 * 原因：vite.config.ts 属于 tsconfig.node.json 的编译范围（include 只有它自己），
 * 一旦 import 任何 src 下的模块，就会把源码拉进该 project 而触发 TS6307/TS2307，
 * 使 CI 的 `vue-tsc -b` 直接失败。内联可保持两个编译边界完全隔离。
 */
type PublicProduct = {
  id: number
  name: string
  description: string
  price_cny_minor: number
  price_a9_available?: boolean
  original_price_cny_minor: number
  sold_count: number
  fulfillment_mode: string
  spec_label: string
  category: string
  sort_order: number
}

type PublicCategory = {
  slug: string
  label: string
  blurb: string
  sort_order: number
  enabled: boolean
}

const FULFILLMENT_LABELS: Record<string, { label: string; hint: string }> = {
  session_topup: { label: '账号代充', hint: '需要你提供登录状态凭证，不涉及密码' },
  account_delivery: { label: '成品号交付', hint: '交付独享账号，账号归你' },
  rental: { label: '租号', hint: '按租期交付，到期账号不保留' },
  manual: { label: '人工交付', hint: '下单后由客服人工处理' },
}

function fulfillmentLabel(mode: string): string {
  return FULFILLMENT_LABELS[mode]?.label ?? FULFILLMENT_LABELS.manual.label
}

function fulfillmentHint(mode: string): string {
  return FULFILLMENT_LABELS[mode]?.hint ?? FULFILLMENT_LABELS.manual.hint
}

function formatPrice(priceCnyMinor: number): string {
  const yuan = priceCnyMinor / 100
  return Number.isInteger(yuan) ? `¥${yuan}` : `¥${yuan.toFixed(2)}`
}

function productSlug(categorySlug: string, productId: number): string {
  return `p/${categorySlug}-${productId}`
}

async function fetchPublicJson<T>(path: string): Promise<T | null> {
  const base = process.env.VITE_DEV_PROXY_TARGET || 'https://api.3api.shop'
  try {
    const response = await fetch(`${base}${path}`, {
      signal: AbortSignal.timeout(8000),
      headers: { accept: 'application/json' },
    })
    if (!response.ok) return null
    // 静态资源缺失会命中 SPA 回落拿到 200 + text/html，必须校验 content-type。
    if (!(response.headers.get('content-type') || '').includes('application/json')) return null
    const payload = (await response.json()) as { code?: number; data?: T }
    if (payload.code !== 0 || !Array.isArray(payload.data)) return null
    return payload.data
  } catch {
    return null
  }
}

/** 拉取线上商品与类目；任一失败即降级（只生成落地页，不阻塞前端构建）。 */
async function loadCatalog(): Promise<{
  categories: (PublicCategory & { products: PublicProduct[] })[]
  degraded: boolean
}> {
  const [categories, products] = await Promise.all([
    fetchPublicJson<PublicCategory[]>('/api/v1/public/shop/categories'),
    fetchPublicJson<PublicProduct[]>('/api/v1/public/shop/products'),
  ])
  if (!categories || !products) return { categories: [], degraded: true }

  const buckets = new Map<string, PublicProduct[]>()
  for (const product of products) {
    const slug = product.category || 'other'
    const bucket = buckets.get(slug)
    if (bucket) bucket.push(product)
    else buckets.set(slug, [product])
  }
  const enabled = categories.filter((category) => category.enabled !== false)
  return {
    categories: enabled.map((category) => ({
      ...category,
      products: (buckets.get(category.slug) || []).slice().sort((a, b) => a.sort_order - b.sort_order),
    })),
    degraded: false,
  }
}

const siteUrl = 'https://3api.shop'

/**
 * 取内容最后一次真实提交日期（YYYY-MM-DD），供 sitemap 的 lastmod 使用。
 * 拿不到 git 历史（浅克隆 / CI 容器无 .git）时回退到构建当天。
 */
function resolveLastCommitDate(): string {
  try {
    const committed = execSync('git log -1 --format=%cs', {
      cwd: resolve(__dirname, '..'),
      stdio: ['ignore', 'pipe', 'ignore'],
    })
      .toString()
      .trim()
    if (/^\d{4}-\d{2}-\d{2}$/.test(committed)) return committed
  } catch {
    // 无 git 环境，继续走回退分支
  }
  return new Date().toISOString().slice(0, 10)
}

type SeoPage = (typeof seoPages)[keyof typeof seoPages]

/** 类目页额外携带在售商品清单，用于渲染内链区块（JSON 定义的页面没有这个字段）。 */
type CatalogItem = { path: string; label: string; price: string }
type SeoPageWithCatalog = SeoPage & { catalogItems?: CatalogItem[] }

// 顶部导航按产品线分组：API 开发者线 + ChatGPT 会员线（双线并行方案 A）。
// 两类人群搜索意图不同，分组比平铺更容易让两类用户都找到入口。
const publicSeoNav = [
  { path: '/chatgpt-recharge', label: 'GPT 充值' },
  { path: '/chatgpt-for-students', label: '学生党' },
  { path: '/chatgpt-tutorial', label: '使用教程' },
  { path: '/api-relay', label: 'API 中转站' },
  { path: '/claude-code-api', label: 'Claude Code' },
  { path: '/openai-api', label: 'OpenAI API' },
  { path: '/token-guide', label: 'Token 指南' },
]

const publicSeoRelatedLinks = [
  { path: '/chatgpt-recharge', label: 'ChatGPT 充值代充', text: '1-3 分钟到账，不索要账号密码' },
  { path: '/chatgpt-account', label: 'ChatGPT 成品号', text: '独享账号交付，拿到手就能用' },
  { path: '/chatgpt-for-students', label: '大学生使用 ChatGPT', text: '论文辅助边界与预算选择' },
  { path: '/chatgpt-tutorial', label: 'ChatGPT 使用教程', text: '注册、界面与提示词写法' },
  { path: '/gpt-in-china', label: '中国大陆如何用 ChatGPT', text: '地区可用性说明与合规方案' },
  { path: '/api-relay', label: 'AI API 中转站', text: '多模型统一接入与按量计费' },
  { path: '/claude-code-api', label: 'Claude Code 国内使用', text: 'API Key、Base URL 与模型配置要点' },
  { path: '/codex-api', label: 'Codex API 配置', text: 'AI 编程客户端接入与用量追踪' },
  { path: '/cursor-api-key', label: 'Cursor API Key', text: 'Cursor 接入 Claude 和 OpenAI 兼容模型' },
  { path: '/api-base-url', label: 'Base URL 怎么填', text: '接口地址、密钥和模型名称的区别' },
  { path: '/token-guide', label: 'Token 计费指南', text: '输入、输出和缓存 Token 成本控制' },
]

function replaceTag(html: string, pattern: RegExp, replacement: string): string {
  return pattern.test(html) ? html.replace(pattern, replacement) : html.replace('</head>', `  ${replacement}\n</head>`)
}

function renderSeoBody(page: SeoPageWithCatalog): string {
  const highlights = page.highlights.map((item) => `<article><h2>${escapeHtml(item.title)}</h2><p>${escapeHtml(item.text)}</p></article>`).join('')
  const sections = page.sections.map((section) => `<section><h2>${escapeHtml(section.title)}</h2><p>${escapeHtml(section.body)}</p></section>`).join('')
  const faqs = page.faqs.map((faq) => `<details><summary>${escapeHtml(faq.question)}</summary><p>${escapeHtml(faq.answer)}</p></details>`).join('')
  const nav = publicSeoNav.map((item) => `<a href="${item.path}">${escapeHtml(item.label)}</a>`).join('')
  const related = publicSeoRelatedLinks
    .filter((item) => item.path !== page.path)
    .slice(0, 6)
    .map((item) => `<a href="${item.path}"><strong>${escapeHtml(item.label)}</strong><span>${escapeHtml(item.text)}</span></a>`)
    .join('')
  // 类目页专用：内链到该类目下的在售商品页，把类目权重分给商品页。
  const items = page.catalogItems?.length
    ? `<section class="items"><h2>在售商品</h2><ul>${page.catalogItems.map((item) => `<li><a href="${item.path}">${escapeHtml(item.label)}</a><span>${escapeHtml(item.price)}</span></li>`).join('')}</ul></section>`
    : ''
  // 消费者线页面的主CTA 指向首页套餐锚点；API 线指向注册页。
  const primaryHref = page.primaryPath || '/register'
  // 底部CTA 与页脚按产品线切换，避免会员页出现"用一个密钥开始调用"这类错配文案。
  const finalTitle = page.audience === 'consumer' ? '选一个方式，把会员开通' : '用一个密钥开始调用'
  const finalBody = page.audience === 'consumer'
    ? '代充、成品号与租号三种方式，支付宝或 A9 钱包支付，按商品说明交付。'
    : '注册后查看实时可用模型、分组价格和完整接入参数。'
  const finalCta = page.audience === 'consumer' ? '查看套餐' : '注册 3API'
  const finalHref = page.audience === 'consumer' ? primaryHref : '/register'
  const footerNote = page.audience === 'consumer'
    ? '独立第三方 ChatGPT 会员与 AI API 服务平台'
    : '独立第三方 AI API 接入平台'
  return `<div id="seo-snapshot"><header><a href="/">3API</a><nav>${nav}</nav></header><main><p class="eyebrow">${escapeHtml(page.eyebrow)}</p><h1>${escapeHtml(page.heading)}</h1><p class="summary">${escapeHtml(page.summary)}</p><a class="cta" href="${primaryHref}">${escapeHtml(page.primaryCta)}</a><div class="highlights">${highlights}</div>${items}<div class="content">${sections}</div><section class="faq"><h2>常见问题</h2>${faqs}</section><section class="final"><h2>${escapeHtml(finalTitle)}</h2><p>${escapeHtml(finalBody)}</p><a class="cta" href="${finalHref}">${escapeHtml(finalCta)}</a></section><section class="related"><h2>相关指南</h2>${related}</section></main><footer>3API · ${escapeHtml(footerNote)}</footer></div>`
}

const snapshotStyle = `<style id="seo-snapshot-style">#seo-snapshot{font-family:system-ui,-apple-system,"PingFang SC",sans-serif;max-width:1120px;margin:auto;padding:24px;color:#19191b}#seo-snapshot header{display:flex;justify-content:space-between;gap:24px;padding:12px 0;border-bottom:1px solid #ddd}#seo-snapshot nav{display:flex;gap:18px;flex-wrap:wrap}#seo-snapshot a{color:#b33209}#seo-snapshot main{padding:72px 0}#seo-snapshot .eyebrow{font-size:12px;color:#b33209}#seo-snapshot h1{font-size:clamp(40px,7vw,72px);line-height:1.1;max-width:900px}#seo-snapshot .summary{font-size:19px;line-height:1.7;max-width:780px}#seo-snapshot .cta{display:inline-block;margin:20px 0 50px;padding:13px 20px;border-radius:11px;background:#c7390a;color:white;text-decoration:none}.highlights{display:grid;grid-template-columns:repeat(3,1fr);gap:1px;background:#ccc}.highlights article{padding:24px;background:#fff}.content{margin-top:70px}.content section,.faq details{padding:24px 0;border-top:1px solid #ddd}.content p,.faq p,.related span,.final p{line-height:1.7;color:#555}.related{margin-top:70px;padding-top:24px;border-top:1px solid #ddd}.related a{display:block;margin:14px 0}.related strong{display:block;color:#19191b}.related span{display:block}.items{margin-top:56px;padding:28px;background:#fff;border:1px solid #ddd}.items h2{margin:0 0 20px;font-size:26px}.items ul{list-style:none;margin:0;padding:0}.items li{display:flex;justify-content:space-between;gap:20px;padding:14px 0;border-top:1px solid #eee}.items li:first-child{border-top:0}.items span{color:#555;white-space:nowrap}.final{margin-top:70px;padding:40px;background:#fff0e7;border:1px solid #19191b}.final h2{font-size:32px;line-height:1.2;margin:0 0 12px}.final .cta{margin-bottom:0}@media(max-width:700px){#seo-snapshot header{display:block}#seo-snapshot nav{margin-top:16px}.highlights{grid-template-columns:1fr}.final{padding:24px}}</style>`

function renderStructuredData(page: SeoPageWithCatalog | null): string {
  const organization = {
    '@context': 'https://schema.org',
    '@type': 'Organization',
    name: '3API',
    url: siteUrl,
    logo: OG_IMAGE,
    description: '3API 提供 AI API 网关，一个 API Key 统一接入主流模型，支持 OpenAI / Claude 兼容客户端；同时提供 ChatGPT Plus / Pro 会员代充、成品号与租号服务，支付宝或 A9 钱包支付，人工质保。',
  }
  const website = {
    '@context': 'https://schema.org',
    '@type': 'WebSite',
    name: '3API',
    url: siteUrl,
  }
  const data: object[] = page ? [
    organization,
    {
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      itemListElement: [
        { '@type': 'ListItem', position: 1, name: '3API', item: siteUrl },
        { '@type': 'ListItem', position: 2, name: page.heading, item: new URL(page.path, siteUrl).toString() },
      ],
    },
    {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      mainEntity: page.faqs.map((faq) => ({
        '@type': 'Question',
        name: faq.question,
        acceptedAnswer: { '@type': 'Answer', text: faq.answer },
      })),
    },
  ] : [
    organization,
    website,
    {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      // 数据源与首页 FAQ 展示区块共用 home-faq.json，保证结构化数据与页面内容一致
      mainEntity: homeFaq.map((item) => ({
        '@type': 'Question',
        name: item.q,
        acceptedAnswer: { '@type': 'Answer', text: item.a },
      })),
    },
  ]

  return data.map((item) => `<script type="application/ld+json" data-seo-structured-data="true">${JSON.stringify(item).replace(/</g, '\\u003c')}</script>`).join('')
}

const OG_IMAGE = new URL('/og-home.png', siteUrl).toString()

function withSeoMetadata(html: string, page: SeoPageWithCatalog | null): string {
  // 首页（page 为 null）不再用硬编码默认值覆盖 meta：title / description / canonical
  // 以 index.html 源文件为准（API 接入 + 会员商城双线），改源文件即生效。
  // 专题落地页（page 非空）仍由 seo-pages.json 提供独立 meta。
  const title = page?.title
  const description = page?.description
  const path = page?.path || '/'
  const canonical = new URL(path, siteUrl).toString()

  let output = html
  if (title) {
    output = replaceTag(output, /<title>[^<]*<\/title>/i, `<title>${escapeHtml(title)}</title>`)
    output = replaceTag(output, /<meta\s+property=["']og:title["'][^>]*>/i, `<meta property="og:title" content="${escapeHtml(title)}" />`)
  }
  if (description) {
    output = replaceTag(output, /<meta\s+name=["']description["'][^>]*>/i, `<meta name="description" content="${escapeHtml(description)}" />`)
    output = replaceTag(output, /<meta\s+property=["']og:description["'][^>]*>/i, `<meta property="og:description" content="${escapeHtml(description)}" />`)
  }
  output = replaceTag(output, /<link\s+rel=["']canonical["'][^>]*>/i, `<link rel="canonical" href="${canonical}" />`)
  output = replaceTag(output, /<meta\s+property=["']og:url["'][^>]*>/i, `<meta property="og:url" content="${canonical}" />`)
  // 社交分享卡片：og:image 1200x630 + twitter 大图
  output = replaceTag(output, /<meta\s+property=["']og:image["'][^>]*>/i, `<meta property="og:image" content="${OG_IMAGE}" />`)
  output = replaceTag(output, /<meta\s+name=["']twitter:card["'][^>]*>/i, `<meta name="twitter:card" content="summary_large_image" />`)
  output = replaceTag(
    output,
    /<\/head>/i,
    [
      `<meta property="og:image:width" content="1200" />`,
      `<meta property="og:image:height" content="630" />`,
      `<meta name="twitter:title" content="${escapeHtml(title || '3API')}" />`,
      `<meta name="twitter:image" content="${OG_IMAGE}" />`,
      `\n</head>`,
    ].join(''),
  )
  output = output.replace('</head>', `${renderStructuredData(page)}</head>`)
  return output
}

function withSeoSnapshot(html: string, page: SeoPageWithCatalog): string {
  let output = withSeoMetadata(html, page)
  output = output.replace('</head>', `${snapshotStyle}</head>`)
  return output.replace('<div id="app"></div>', `<div id="app">${renderSeoBody(page)}</div>`)
}

/** 类目页与商品详情页复用同一套 SEO 页结构，因此直接产出 SeoPage 形状的对象。 */
function catalogSeoPage(input: {
  path: string
  title: string
  description: string
  keywords: string[]
  eyebrow: string
  heading: string
  summary: string
  primaryCta: string
  primaryPath: string
  secondaryCta: string
  secondaryPath: string
  highlights: { title: string; text: string }[]
  sections: { title: string; body: string }[]
  faqs: { question: string; answer: string }[]
  /** 类目页用：内链到在售商品页 */
  catalogItems?: CatalogItem[]
}): SeoPageWithCatalog {
  return {
    ...input,
    audience: 'consumer',
    secondaryPath: input.secondaryPath,
  }
}

/** 类目页：把该类目下全部在售 SKU 列出，价格实时来自公开接口。 */
function buildCategoryPage(category: PublicCategory & { products: PublicProduct[] }, categoryPath: string): SeoPageWithCatalog {
  const products = category.products
  const priceMin = Math.min(...products.map((p) => p.price_cny_minor))
  const priceMax = Math.max(...products.map((p) => p.price_cny_minor))
  const priceText = priceMin === priceMax ? formatPrice(priceMin) : `${formatPrice(priceMin)} - ${formatPrice(priceMax)}`

  const sections = [
    {
      title: `${category.label}在售商品一览`,
      body: `本页列出当前在售的 ${products.length} 款${category.label}，价格区间 ${priceText}。价格与库存以下单时页面显示为准，标注为「已售」的历史数据仅供参考，不构成报价。`,
    },
    ...(category.blurb
      ? [{ title: '这个类目适合谁', body: category.blurb }]
      : []),
    {
      title: '怎么选',
      body: `同样是${category.label}，价格差异通常来自额度大小、交付方式与质保期。下单前先确认三件事：需要多少额度、是否需要质保、希望多久到账。短周期试用选低价位，长期使用不必为短期优惠多付钱。`,
    },
    {
      title: '下单流程',
      body: '选商品 → 选择支付宝或可用的 A9 钱包支付 → 按提示提交资料 → 查订单。全程不需要把账号密码交给他人；代充类只需一段登录状态凭证，充值完成后可一键登出所有设备让凭证失效。',
    },
  ]

  const faqs = [
    {
      question: `${category.label}的价格怎么算？`,
      answer: `本页在售价区间为 ${priceText}。实际价格以下单页面显示为准，不同额度与质保组合会直接影响最终金额。`,
    },
    {
      question: '下单后多久能到账？',
      answer: '代充类正常 1-3 分钟，从你提交登录状态凭证时开始计时；成品号与租号由客服人工交付，下单后会主动联系说明进度。',
    },
    {
      question: '需要提供账号密码吗？',
      answer: '不需要。代充只需一段登录状态凭证，成品号与租号只需接收邮箱。我们不会索要密码。',
    },
    {
      question: '质保包含什么？',
      answer: '非用户原因导致的服务中断，一个月内按服务条款处理。转售、共享或用于违反上游条款的场景不在质保范围内。',
    },
    {
      question: '你们是 OpenAI 官方吗？',
      answer: '不是。本站是独立第三方服务平台，与 OpenAI 不存在授权、代理或合作关系。',
    },
  ]

  return catalogSeoPage({
    path: categoryPath,
    title: `${category.label} - 价格一览与下单说明 | 3API`,
    description: `${category.label}在售商品一览：${priceText}，${products.length} 款可选。支付宝或 A9 钱包支付，按商品说明交付，全程不索要账号密码，30 天质保。`,
    keywords: [category.label, `${category.label}价格`, `${category.label}购买`, `${category.label}多少钱`, 'chatgpt 会员'],
    eyebrow: category.label.toUpperCase(),
    heading: `${category.label}：在售商品与下单说明`,
    summary: `${category.blurb || category.label}。本页共 ${products.length} 款在售，价格区间 ${priceText}，支付宝或 A9 钱包支付，按商品说明交付。`,
    primaryCta: '查看套餐',
    primaryPath: '#/plans',
    secondaryCta: '了解代充流程',
    secondaryPath: '/chatgpt-recharge',
    highlights: [
      { title: `${products.length} 款在售`, text: `额度与质保组合可选，价格区间 ${priceText}。` },
      { title: '查看交付进度', text: '游客可用支付宝，A9 请先用 TON 钱包登录。' },
      { title: '不索要密码', text: '代充只需登录状态凭证，充值后可一键登出让凭证失效。' },
    ],
    catalogItems: products.map((product) => ({
      path: `/${productSlug(category.slug, product.id)}`,
      label: product.name,
      price: formatPrice(product.price_cny_minor),
    })),
    sections,
    faqs,
  })
}

/** 商品详情页：价格、交付方式与质保说明结构化，落地「购买 X」类长尾词。 */
function buildProductPage(
  category: PublicCategory & { products: PublicProduct[] },
  product: PublicProduct,
  productPath: string,
): SeoPageWithCatalog {
  const price = formatPrice(product.price_cny_minor)
  const original = product.original_price_cny_minor > product.price_cny_minor
    ? formatPrice(product.original_price_cny_minor)
    : ''
  const siblings = category.products.filter((p) => p.id !== product.id).slice(0, 4)

  const highlights = [
    { title: '当前售价', text: `${price}${original ? `（原价 ${original}）` : ''}，以下单页面显示为准。` },
    { title: '交付方式', text: `${fulfillmentLabel(product.fulfillment_mode)}：${fulfillmentHint(product.fulfillment_mode)}。` },
    { title: '支付与质保', text: '支付宝在线支付；非用户原因导致的服务中断，一个月内按服务条款处理。' },
  ]

  const sections = [
    {
      title: `${product.name} 是什么`,
      body: `${product.description || product.name}。属于${category.label}类目，${fulfillmentHint(product.fulfillment_mode)}。价格为 ${price}${original ? `，原价 ${original}` : ''}。`,
    },
    {
      title: '怎么下单',
      body: '选商品 → 选择支付宝或可用的 A9 钱包支付 → 按提示提交资料 → 查订单。代充类需要你在登录状态下复制一段凭证，不涉及密码；成品号与租号只需提供接收邮箱，下单后由客服人工处理。',
    },
    {
      title: '到账时间与售后',
      body: '代充类正常 1-3 分钟，从提交凭证时开始计时；人工交付类由客服按顺序处理。遇官方风控或账号异常，客服会主动联系说明，不需要反复催问。售后通过 QQ 客服对接。',
    },
    {
      title: '购买前须知',
      body: '本站为独立第三方服务平台，不是 OpenAI 官方。账号不要借给他人使用，也不要用于违反上游服务条款的场景——这既可能导致服务中断，也会让质保失效。本站的会员服务面向具备合规支付与使用条件的场景，不承诺规避地区限制。',
    },
    ...(siblings.length
      ? [
          {
            title: '同类其他选择',
            body: `如果你想对比其他规格，${category.label}类目下还有：${siblings.map((p) => `${p.name}（${formatPrice(p.price_cny_minor)}）`).join('、')}。额度与质保不同会直接影响价格，按实际需求选即可。`,
          },
        ]
      : []),
  ]

  const faqs = [
    { question: `${product.name} 多少钱？`, answer: `当前售价 ${price}${original ? `，原价 ${original}` : ''}。价格以下单页面显示为准。` },
    { question: `买 ${product.name} 需要提供账号密码吗？`, answer: `不需要。${fulfillmentHint(product.fulfillment_mode)}，我们不会索要密码。` },
    { question: `${product.name} 多久能到账？`, answer: `代充类正常 1-3 分钟（从提交凭证时计时）；${fulfillmentLabel(product.fulfillment_mode)}由客服人工处理，下单后主动联系说明进度。` },
    { question: '有质保吗？', answer: '非用户原因导致的服务中断，一个月内按服务条款处理。转售、共享或用于违规场景不在质保范围内。' },
    { question: '可以开发票吗？', answer: '可以。按实际支付金额开票，个人与企业均可，联系客服并提供订单号即可。' },
  ]

  return catalogSeoPage({
    path: productPath,
    title: `${product.name} - ${price} | 3API`,
    description: `${product.name}：${price}，${fulfillmentLabel(product.fulfillment_mode)}。${product.price_a9_available ? '支付宝或 A9 钱包支付' : '支付宝支付'}，按商品说明交付。${category.label}。`,
    keywords: [product.name, `${category.label}价格`, `买 ${product.name}`, `${category.label}多少钱`, 'chatgpt 会员'],
    eyebrow: category.label.toUpperCase(),
    heading: product.name,
    summary: `${product.description || product.name}。${fulfillmentHint(product.fulfillment_mode)}，当前售价 ${price}，${product.price_a9_available ? '支付宝或 A9 钱包支付' : '支付宝支付'}。`,
    primaryCta: '查看套餐',
    primaryPath: '#/plans',
    secondaryCta: '了解代充流程',
    secondaryPath: '/chatgpt-recharge',
    highlights,
    sections,
    faqs,
  })
}

function generateSeoFiles(): Plugin {
  return {
    name: 'generate-seo-files',
    apply: 'build',
    // 商品类目页/详情页需要拉取线上 SKU，故必须异步；closeBundle 本身支持 async。
    async closeBundle() {
      const outDir = resolve(__dirname, '../backend/internal/web/dist')
      const indexPath = resolve(outDir, 'index.html')
      const baseHtml = readFileSync(indexPath, 'utf8')
      // Keep the public homepage as a clean Vue shell. Cloudflare Pages serves
      // index.html directly, so embedding a visible SEO snapshot here causes a
      // flash before hydration for real users. Dedicated SEO landing pages
      // still receive static snapshots below.
      writeFileSync(indexPath, withSeoMetadata(baseHtml, null))
      Object.values(seoPages).forEach((page) => {
        writeFileSync(resolve(outDir, `${page.path.slice(1)}.html`), withSeoSnapshot(baseHtml, page))
      })

      // 程序化 SEO 商城页：把在售 SKU 变成搜索引擎可见的静态页。
      // /shop 本身仍需登录且被 robots 禁抓，所以另开 /c/<类目> 与 /p/<类目>-<id>。
      // 拉数失败时降级（只保留原有落地页），绝不阻塞前端构建。
      const catalog = await loadCatalog()
      const catalogUrls: string[] = []
      if (!catalog.degraded) {
        for (const category of catalog.categories) {
          if (category.products.length === 0) continue
          const categoryPath = `/c/${category.slug}`
          const categoryFile = resolve(outDir, `${categoryPath.slice(1)}.html`)
          mkdirSync(dirname(categoryFile), { recursive: true })
          writeFileSync(categoryFile, withSeoSnapshot(baseHtml, buildCategoryPage(category, categoryPath)))
          catalogUrls.push(categoryPath)

          for (const product of category.products) {
            const productPath = `/${productSlug(category.slug, product.id)}`
            const productFile = resolve(outDir, `${productPath.slice(1)}.html`)
            mkdirSync(dirname(productFile), { recursive: true })
            writeFileSync(productFile, withSeoSnapshot(baseHtml, buildProductPage(category, product, productPath)))
            catalogUrls.push(productPath)
          }
        }
      } else {
        this.warn('[seo] 商品目录拉取失败，跳过程序化商城页生成（不阻塞构建）')
      }

      // lastmod 反映内容真实更新时间，而非每次构建的当天日期。
      // 全部页面共用 build 当天作为 lastmod 会让 Google 认为全站在持续变动，
      // 反而降低对 lastmod 的信任度（Google 会交叉验证内容是否真的变了）。
      // 查不到提交历史时回退到构建日期。
      const lastCommitDate = resolveLastCommitDate()
      const urls = ['/', ...Object.values(seoPages).map((page) => page.path), ...catalogUrls]
      const sitemap = `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.map((path) => `  <url><loc>${new URL(path, siteUrl)}</loc><lastmod>${lastCommitDate}</lastmod><changefreq>${catalogUrls.includes(path) ? 'daily' : 'weekly'}</changefreq><priority>${path === '/' ? '1.0' : (path.startsWith('/chatgpt-') || path === '/gpt-in-china' ? '0.9' : (catalogUrls.includes(path) ? '0.8' : '0.7'))}</priority></url>`).join('\n')}\n</urlset>\n`
      writeFileSync(resolve(outDir, 'sitemap.xml'), sitemap)
      // /shop 与 /orders 等仍需登录，保持禁抓；新增的 /c 与 /p 是公开静态页，明确 Allow。
      writeFileSync(resolve(outDir, 'robots.txt'), `User-agent: *\nAllow: /\nAllow: /c/\nAllow: /p/\nDisallow: /admin/\nDisallow: /console\nDisallow: /dashboard\nDisallow: /keys\nDisallow: /usage\nDisallow: /profile\nDisallow: /login\nDisallow: /register\nDisallow: /purchase\nDisallow: /orders\nDisallow: /payment\nSitemap: ${siteUrl}/sitemap.xml\n`)
    },
  }
}

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, (character) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  })[character] || character)
}

function isSafeImageUrl(value: string): boolean {
  const trimmed = value.trim()
  if ((trimmed.startsWith('/') && !trimmed.startsWith('//')) || /^data:image\//i.test(trimmed)) {
    return true
  }
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

function injectBranding(html: string, config: { site_name?: string; site_logo?: string }): string {
  let brandedHtml = html
  const siteName = config.site_name?.trim()
  // The Vite plugin is compiled separately from the application. Keep its first
  // paint consistent with the public mark, without importing client modules.
  const primaryBrand = !siteName || /^(?:3api(?:\.shop)?|sub2api)$/i.test(siteName)
  if (siteName) {
    brandedHtml = brandedHtml.replace(
      /<title>[^<]*<\/title>/i,
      `<title>${escapeHtml(primaryBrand ? '3API' : siteName)} - AI API Gateway</title>`,
    )
  }

  const siteLogo = primaryBrand ? '/logo.svg' : config.site_logo?.trim()
  if (siteLogo && isSafeImageUrl(siteLogo)) {
    brandedHtml = brandedHtml.replace(
      /<link\s+rel=["']icon["'][^>]*>/i,
      `<link rel="icon" href="${escapeHtml(siteLogo)}" />`,
    )
  }
  return brandedHtml
}

/**
 * Vite 插件：开发模式下注入公开配置到 index.html
 * 与生产模式的后端注入行为保持一致，消除闪烁
 */
function injectPublicSettings(backendUrl: string): Plugin {
  return {
    name: 'inject-public-settings',
    apply: 'serve',
    transformIndexHtml: {
      order: 'pre',
      async handler(html) {
        try {
          const response = await fetch(`${backendUrl}/api/v1/settings/public`, {
            signal: AbortSignal.timeout(2000)
          })
          if (response.ok) {
            const data = await response.json()
            if (data.code === 0 && data.data) {
              const script = `<script>window.__APP_CONFIG__=${JSON.stringify(data.data)};</script>`
              return injectBranding(html, data.data).replace('</head>', `${script}\n</head>`)
            }
          }
        } catch (e) {
          console.warn('[vite] 无法获取公开配置，将回退到 API 调用:', (e as Error).message)
        }
        return html
      }
    }
  }
}

export default defineConfig(({ mode }) => {
  // 加载环境变量
  const env = loadEnv(mode, process.cwd(), '')
  const backendUrl = env.VITE_DEV_PROXY_TARGET || 'http://localhost:8080'
  const devPort = Number(env.VITE_DEV_PORT || 3000)

  return {
    plugins: [
      vue(),
      checker({
        vueTsc: true
      }),
      injectPublicSettings(backendUrl),
      generateSeoFiles()
    ],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
      // 使用 vue-i18n 运行时版本，避免 CSP unsafe-eval 问题
      'vue-i18n': 'vue-i18n/dist/vue-i18n.runtime.esm-bundler.js'
    }
  },
  define: {
    // 启用 vue-i18n JIT 编译，在 CSP 环境下处理消息插值
    // JIT 编译器生成 AST 对象而非 JS 代码，无需 unsafe-eval
    __INTLIFY_JIT_COMPILATION__: true
  },
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        /**
         * 手动分包配置
         * 分离第三方库并按功能合并应用代码，避免循环依赖
         */
        manualChunks(id: string) {
          if (id.includes('node_modules')) {
            // Vue 核心库
            if (
              id.includes('/vue/') ||
              id.includes('/vue-router/') ||
              id.includes('/pinia/') ||
              id.includes('/@vue/')
            ) {
              return 'vendor-vue'
            }

            // UI 工具库（较大，单独分离）
            if (id.includes('/@vueuse/')) {
              return 'vendor-ui'
            }

            // 图表库
            if (id.includes('/chart.js/') || id.includes('/vue-chartjs/')) {
              return 'vendor-chart'
            }

            // 国际化
            if (id.includes('/vue-i18n/') || id.includes('/@intlify/')) {
              return 'vendor-i18n'
            }

            // @ton/core evaluates Buffer.alloc at module initialization. It is
            // only used by lazy wallet routes, so keep it out of the eagerly
            // loaded vendor-misc chunk where it would run before entry
            // polyfills establish globalThis.Buffer in production builds.
            if (id.includes('/node_modules/@ton/') || id.includes('/node_modules/@tonconnect/')) {
              return 'vendor-ton'
            }

            // Stripe 仅在支付流程中按需加载，避免进入首页公共依赖。
            if (id.includes('/@stripe/stripe-js/')) {
              return 'vendor-stripe'
            }

            // 其他小型第三方库合并
            return 'vendor-misc'
          }

          // 应用代码：按入口点自动分包，不手动干预
          // 这样可以避免循环依赖，同时保持合理的 chunk 数量
        }
      }
    }
  },
    server: {
      host: '0.0.0.0',
      port: devPort,
      proxy: {
        // Match the API root and nested API paths without capturing public
        // SEO routes such as /api-relay.
        '^/api(?:/|$)': {
          target: backendUrl,
          changeOrigin: true
        },
        '/v1': {
          target: backendUrl,
          changeOrigin: true
        },
        '/setup': {
          target: backendUrl,
          changeOrigin: true
        }
      }
    }
  }
})
