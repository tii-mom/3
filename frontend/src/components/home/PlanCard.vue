<script setup lang="ts">
import { computed } from 'vue'
import BrandLogo from './BrandLogo.vue'
import { formatCNY, type PublicProduct } from '@/api/publicShop'
import { deliveryMethod } from '@/components/shop/delivery'
import UsdReference from '@/components/shop/UsdReference.vue'
import { formatA9Raw } from '@/api/a9'
import { shopCategoryLabel, shopCategoryBenefits } from '@/constants/shop'

const props = defineProps<{
  product: PublicProduct
  /** 在所属分组里的序号，决定色块（四色循环） */
  index?: number
  active?: boolean
  /** 登录后展示推广奖励 */
  showCommission?: boolean
  /** 仅独立商城展示销量，首页不区分登录状态。 */
  showSoldCount?: boolean
  /** Show converted A9 pricing when the product has A9 available. */
  showA9Price?: boolean
  affCode?: string
}>()

defineEmits<{ select: [product: PublicProduct] }>()

const featured = computed(() => props.product.highlight)
const soldOut = computed(
  () =>
    props.product.stock_quantity !== null &&
    props.product.stock_quantity !== undefined &&
    props.product.stock_quantity <= 0
)
const hasSales = computed(() => props.showSoldCount && props.product.sold_count > 0)
const hasDiscount = computed(() => props.product.original_price_cny_minor > props.product.price_cny_minor)
const saveAmount = computed(() =>
  Math.round((props.product.original_price_cny_minor - props.product.price_cny_minor) / 100)
)

const categoryLabel = computed(() => shopCategoryLabel(props.product.category))
const benefits = computed(() => shopCategoryBenefits(props.product.category))

/** 四色循环：一屏四张刚好是一个完整的色阶 */
const colorClass = computed(() => `tier-card--c${(((props.index ?? 0) % 4) + 4) % 4 + 1}`)

/** 价格右侧单位：从名称/规格里识别 月/季/年/周/天/次，识别不到就不显示 */
const priceUnit = computed(() => {
  const hay = `${props.product.spec_label} ${props.product.name}`.toLowerCase()
  if (hay.includes('月')) return '/月'
  if (hay.includes('季')) return '/季'
  if (hay.includes('年')) return '/年'
  if (hay.includes('周')) return '/周'
  if (hay.includes('天')) return '/天'
  if (hay.includes('次')) return '/次'
  return ''
})

/** 推广奖励：沿用仓库既有口径，只展示比例（佣金金额的「分 → 元」取整由后台结算口径决定，
 *  抽到 utils/promotion 的那版还没并入 main，这里不重复实现同一套换算，避免两处漂移） */
const commissionPercent = computed(() => Math.round((props.product.commission_bps || 0) / 100))
const showCommission = computed(() => !!props.showCommission && (props.product.commission_bps || 0) > 0)

/** 角标优先级：有折扣显示「立省 ¥X」（按金额，不按百分比，避免误导），否则显示后台填的角标文字 */
const badgeText = computed(() => {
  if (hasDiscount.value) return `立省 ¥${saveAmount.value}`
  return props.product.badge_text || ''
})

const tagText = computed(() => badgeText.value || categoryLabel.value)
</script>

<template>
  <article class="tier-card" :class="[colorClass, { 'tier-card--soldout': soldOut, 'tier-card--featured': featured }]">
    <div class="tier-card__head">
      <img v-if="!product.image_url && product.category === 'claude'" src="/logos/claude.svg" alt="" width="29" height="29" />
      <BrandLogo v-else :product="product" :size="32" />
      <h3 class="tier-card__name">{{ product.name }}</h3>
      <span v-if="featured" class="tier-card__star">最受欢迎</span>
    </div>
    <p v-if="product.description" class="tier-card__desc">{{ product.description }}</p>

    <div class="tier-card__rule" />

    <div class="tier-card__price">
      <span class="tier-card__currency">¥</span>
      <b>{{ formatCNY(product.price_cny_minor) }}</b>
      <i v-if="priceUnit">{{ priceUnit }}</i>
      <span class="tier-card__tag">{{ tagText }}</span>
    </div>

    <p v-if="showA9Price && product.price_a9_available && (product.price_a9_raw || 0) > 0" class="tier-card__a9" data-testid="a9-product-price">
      <span>A9 定价</span>
      <b>{{ formatA9Raw(product.price_a9_raw) }} A9</b>
      <UsdReference :minor="product.price_cny_minor" />
      <em v-if="product.price_a9_source === 'override'">专属价</em>
    </p>

    <p class="mt-2 text-xs font-medium">{{ deliveryMethod(product.product_type, product.fulfillment_mode) }}</p>
    <ul class="tier-card__list">
      <li v-for="(benefit, i) in benefits" :key="i">
        <span class="tier-card__tick">
          <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 6.4l2.6 2.6L10 3.4" /></svg>
        </span>
        {{ benefit }}
      </li>
    </ul>

    <button type="button" class="tier-card__cta" :aria-label="`${soldOut ? '暂时缺货' : '立即下单'} · ${product.name}`" :disabled="soldOut" @click="$emit('select', product)">
      {{ soldOut ? '暂时缺货' : '立即下单' }}
      <svg v-if="!soldOut" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
    </button>

    <p v-if="hasSales || hasDiscount" class="tier-card__meta">
      <span v-if="hasSales">已售 {{ product.sold_count }} 份</span>
      <s v-if="hasDiscount">原价 ¥{{ formatCNY(product.original_price_cny_minor) }}</s>
    </p>

    <div v-if="showCommission" class="tier-card__commission">
      <span>分享赚</span>
      <span class="tier-card__commission-amt">{{ commissionPercent }}%</span>
    </div>
  </article>
</template>

<style scoped>
.tier-card {
  display: flex;
  min-width: 0;
  flex-direction: column;
  container-type: inline-size;
  padding: clamp(20px, 2vw, 28px);
  border-radius: 14px;
  border: 1px solid var(--ui-line);
  background: var(--ui-surface);
  box-shadow: var(--ui-shadow);
  overflow-wrap: anywhere;
  transition: border-color .2s, box-shadow .2s;
}
.tier-card--featured { border-color: var(--ui-signal); }
.tier-card:hover { border-color: var(--ui-muted); box-shadow: 0 10px 30px #1717170d; }
.tier-card--featured:hover { border-color: var(--ui-signal); }
.tier-card__head, .tier-card__price, .tier-card__list li,
.tier-card__cta, .tier-card__meta, .tier-card__commission { display: flex; align-items: center; gap: 8px; }
.tier-card__head { flex-wrap: wrap; gap: 10px; }
.tier-card__tag, .tier-card__star { font-size: 12px; font-weight: 600; border-radius: 7px; padding: 4px 9px; }
.tier-card__star { color: var(--ui-link); background: var(--ui-brand-soft); }
.tier-card__tag { color: var(--ui-muted); background: var(--ui-surface-muted); margin-left: auto; align-self: center; }
.tier-card__name { color: var(--ui-ink); flex: 1 1 130px; font-size: 18px; font-weight: 700; line-height: 1.4; }
.tier-card__desc { color: var(--ui-muted); font-size: 14px; margin-top: 12px; white-space: pre-line; }
.tier-card__rule { margin: 12px 0; }
.tier-card__price { align-items: baseline; line-height: 1; gap: 4px; flex-wrap: wrap; }
.tier-card__price b { font-size: 36px; font-weight: 700; letter-spacing: -.03em; }
.tier-card__price i { font-size: 14px; font-style: normal; color: var(--ui-muted); }
.tier-card__currency { font-weight: 700; font-size: 21px; }
.tier-card__list { margin: 22px 0 26px; font-size: 14px; color: var(--ui-muted); display: grid; gap: 9px; }
.tier-card__tick { width: 17px; background: var(--ui-surface-muted); color: var(--ui-ink); border-radius: 50%; flex: none; padding: 3px; }
.tier-card__cta {
  justify-content: center;
  margin-top: auto;
  border-radius: 11px;
  min-height: 45px;
  background: var(--ui-surface-muted);
  border: 1px solid var(--ui-line);
  color: var(--ui-ink);
  font-weight: 650;
  font-size: 14px;
}
.tier-card--featured .tier-card__cta, .tier-card__cta:hover { background: var(--ui-ink); color: var(--ui-surface); border-color: transparent; }
.tier-card__cta:disabled { color: var(--ui-muted); background: var(--ui-surface-muted); cursor: not-allowed; }
.tier-card__meta, .tier-card__commission { justify-content: space-between; margin-top: 12px; color: var(--ui-muted); font-size: 12px; }
.tier-card__commission-amt { font-size: 14px; font-weight: 650; color: var(--ui-link); }
.tier-card__a9 { display: flex; align-items: baseline; flex-wrap: wrap; gap: 7px; margin-top: 9px; color: var(--ui-muted); font-size: 12px; }
.tier-card__a9 b { color: var(--ui-ink); font-size: 14px; font-weight: 700; }
.tier-card__a9 em { font-style: normal; border-radius: 5px; padding: 1px 6px; background: var(--ui-surface-muted); color: var(--ui-link); font-weight: 600; }
@container (max-width: 300px) {
  .tier-card__head { align-items: start; }
  .tier-card__star { order: -1; margin-right: 55%; }
  .tier-card__name { flex-basis: calc(100% - 44px); font-size: 16px; }
}
@media (max-width: 600px) {
  .tier-card { padding: 18px; }
  .tier-card__name { font-size: 16px; }
  .tier-card__price b { font-size: 30px; }
  .tier-card__list { margin: 15px 0 18px; font-size: 13px; gap: 5px; }
  .tier-card__desc { font-size: 13px; }
  .tier-card__rule { margin: 8px 0; }
}
.tier-card__desc { line-height: 1.7; }
.tier-card__rule { border-top: 1px dashed var(--ui-line); margin-block: 18px; }
.tier-card__price, .tier-card__a9, .tier-card__meta { font-variant-numeric: tabular-nums; }
.tier-card__a9 { align-items: center; gap: 6px; }
.tier-card__a9 b { padding: 3px 7px; background: var(--ui-brand-soft); color: var(--ui-link); border-radius: 5px; }
.tier-card__tick { color: var(--ui-link); background: var(--ui-brand-soft); }
.tier-card__cta { min-height: 46px; transition: color .16s, background .16s; }
.tier-card:focus-within { border-color: var(--ui-link); }
.tier-card--featured { background: linear-gradient(160deg, var(--ui-brand-soft), transparent 35%), var(--ui-surface); }
.tier-card--featured .tier-card__star { color: white; background: var(--ui-brand); }
.tier-card--soldout .tier-card__name { color: var(--ui-muted); }
@media (prefers-reduced-motion: no-preference) {
  .tier-card__cta svg { transition: transform .18s; }
  .tier-card__cta:hover svg { transform: translateX(3px); }
}
</style>
