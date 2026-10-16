import type { FulfillmentMode, PublicCategory, PublicProduct } from '@/api/publicShop'

/**
 * 程序化SEO 商城页的数据源。
 *
 * 背景：`/shop` 路由 requiresAuth 且被 robots.txt 禁抓，搜索引擎完全看不到在售SKU——
 * 而这是离转化最近的一页。这里改为在**构建期**读取与首页相同的公开商品接口，
 * 静态生成类目页与商品详情页；下单仍走原有登录态/游客链路，不改任何交易流程。
 *
 * 构建期取数失败时降级为「只生成类目页」，不阻塞前端构建。
 */

const API_BASE = process.env.VITE_DEV_PROXY_TARGET || 'https://api.3api.shop'

/** 履约方式 → 用户视角的交付说明（同时用于结构化数据与页面文案）。 */
const FULFILLMENT_LABELS: Record<FulfillmentMode, { label: string; hint: string }> = {
  session_topup: { label: '账号代充', hint: '需要你提供登录状态凭证，不涉及密码' },
  account_delivery: { label: '成品号交付', hint: '交付独享账号，账号归你' },
  rental: { label: '租号', hint: '按租期交付，到期账号不保留' },
  manual: { label: '人工交付', hint: '下单后由客服人工处理' },
}

export function fulfillmentLabel(mode: FulfillmentMode): string {
  return FULFILLMENT_LABELS[mode]?.label ?? FULFILLMENT_LABELS.manual.label
}

export function fulfillmentHint(mode: FulfillmentMode): string {
  return FULFILLMENT_LABELS[mode]?.hint ?? FULFILLMENT_LABELS.manual.hint
}

export interface CatalogCategory extends PublicCategory {
  products: PublicProduct[]
}

export interface Catalog {
  categories: CatalogCategory[]
  products: PublicProduct[]
  /** 取数失败时为 true，此时不生成商品详情页（只有类目页骨架）。 */
  degraded: boolean
}

async function fetchJson<T>(path: string): Promise<T | null> {
  try {
    const response = await fetch(`${API_BASE}${path}`, {
      signal: AbortSignal.timeout(8000),
      headers: { accept: 'application/json' },
    })
    if (!response.ok) return null
    const contentType = response.headers.get('content-type') || ''
    // 前端与 API 不同域时，缺失静态文件会命中 SPA 回落拿到 200 + text/html，
    // 必须校验 content-type，否则会把 index.html 当成接口数据。
    if (!contentType.includes('application/json')) return null
    const payload = (await response.json()) as { code?: number; data?: T }
    if (payload.code !== 0 || !Array.isArray(payload.data)) return null
    return payload.data
  } catch {
    return null
  }
}

/** 把商品按类目分组，保留后台配置的排序与启用状态。 */
export function groupByCategory(
  categories: PublicCategory[],
  products: PublicProduct[],
): CatalogCategory[] {
  const buckets = new Map<string, PublicProduct[]>()
  for (const product of products) {
    const slug = product.category || 'other'
    const bucket = buckets.get(slug)
    if (bucket) bucket.push(product)
    else buckets.set(slug, [product])
  }
  return categories
    .filter((category) => category.enabled !== false)
    .map((category) => ({
      ...category,
      products: (buckets.get(category.slug) || []).slice().sort((a, b) => a.sort_order - b.sort_order),
    }))
}

/** 拉取线上商品与类目；任一失败即视为降级（构建不阻塞）。 */
export async function loadCatalog(): Promise<Catalog> {
  const [categories, products] = await Promise.all([
    fetchJson<PublicCategory[]>('/api/v1/public/shop/categories'),
    fetchJson<PublicProduct[]>('/api/v1/public/shop/products'),
  ])
  if (!categories || !products) {
    return { categories: [], products: [], degraded: true }
  }
  const enabled = categories.filter((category) => category.enabled !== false)
  return { categories: groupByCategory(enabled, products), products, degraded: false }
}

export function formatPrice(priceCnyMinor: number): string {
  const yuan = priceCnyMinor / 100
  return Number.isInteger(yuan) ? `¥${yuan}` : `¥${yuan.toFixed(2)}`
}

/** 商品详情页的 URL slug：类目 + 商品 id，保证唯一且可读。 */
export function productSlug(categorySlug: string, productId: number): string {
  return `p/${categorySlug}-${productId}`
}