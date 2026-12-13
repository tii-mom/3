/**
 * 推广（返佣）相关的纯函数。
 *
 * 单独抽出来的原因：佣金金额与推广链接会同时出现在首页商品卡和商城页，
 * 两处各写一遍迟早会漂移；而且「分 → 元」的取整规则必须可单测，
 * 不能让展示层随手 Math.round 出一个和后台结算不一致的数字。
 */

export interface PromotableProduct {
  id: number
  category?: string | null
  price_cny_minor: number
  commission_bps: number
}

/** 后台约定：bps = 万分之一，1000 bps = 10%。 */
const BPS_DENOMINATOR = 10000

/**
 * 一单能拿到的佣金，单位「分」。
 *
 * 取整口径必须与后台结算完全一致：`shop_service.issueCommissionTx` 用的是
 * `math.Floor(base * bps / 10000 + 0.5)`，即**四舍五入到分**。前端如果改成
 * 向下取整，商品卡显示的「赚 ¥X」就会比实际到账少 1 分，属于口径漂移。
 *
 * 非法输入一律返回 0，避免 UI 出现 NaN / 负数。
 */
export function commissionAmountMinor(priceCnyMinor: number, commissionBps: number): number {
  if (!Number.isFinite(priceCnyMinor) || !Number.isFinite(commissionBps)) return 0
  if (priceCnyMinor <= 0 || commissionBps <= 0) return 0
  const bps = Math.min(Math.max(Math.trunc(commissionBps), 0), BPS_DENOMINATOR)
  return Math.floor((priceCnyMinor * bps) / BPS_DENOMINATOR + 0.5)
}

/**
 * 佣金金额的展示文本（不含 ¥ 符号）。
 * 整数不带小数位；非整数保留两位并去掉末尾的 0。
 */
export function formatCommissionAmount(priceCnyMinor: number, commissionBps: number): string {
  const yuan = commissionAmountMinor(priceCnyMinor, commissionBps) / 100
  if (Number.isInteger(yuan)) return String(yuan)
  return yuan
    .toFixed(2)
    .replace(/0+$/, '')
    .replace(/\.$/, '')
}

/**
 * 商品推广链接。
 *
 * 指向**免登录**的公开商品页 `/p/<category>-<id>`，而不是登录后才能看的 `/shop`：
 * 被邀请人点开先看到商品和价格，注册只发生在下单时。`aff` 由全局路由守卫捕获，
 * 注册时落绑定。
 *
 * 缺推广码或缺 origin 时返回空串，由调用方决定提示文案。
 */
export function buildProductPromotionLink(
  product: PromotableProduct,
  affCode: string | null | undefined,
  origin: string
): string {
  const code = (affCode ?? '').trim()
  if (!code || !origin) return ''
  const category = (product.category ?? '').trim() || 'other'
  const url = new URL(`/p/${category}-${product.id}`, origin)
  url.searchParams.set('aff', code)
  return url.toString()
}
