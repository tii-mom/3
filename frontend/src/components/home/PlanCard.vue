<script setup lang="ts">
import { computed } from 'vue'
import { formatCNY, type PublicProduct } from '@/api/publicShop'
import { shopCategoryLabel, shopCategoryBenefits } from '@/constants/shop'

const props = defineProps<{
  product: PublicProduct
  /** 在所属分组里的序号，决定色块（四色循环） */
  index?: number
  active?: boolean
  /** 登录后展示推广奖励 */
  showCommission?: boolean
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
  <article class="tier-card" :class="[colorClass, { 'tier-card--soldout': soldOut }]">
    <span v-if="featured" class="tier-card__star">最受欢迎</span>
    <span class="tier-card__tag">{{ tagText }}</span>

    <h3 class="tier-card__name">{{ product.name }}</h3>
    <p v-if="product.description" class="tier-card__desc">{{ product.description }}</p>

    <div class="tier-card__rule" />

    <div class="tier-card__price">
      <span class="tier-card__currency">¥</span>
      <b>{{ formatCNY(product.price_cny_minor) }}</b>
      <i v-if="priceUnit">{{ priceUnit }}</i>
    </div>

    <ul class="tier-card__list">
      <li v-for="(benefit, i) in benefits" :key="i">
        <span class="tier-card__tick">
          <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 6.4l2.6 2.6L10 3.4" /></svg>
        </span>
        {{ benefit }}
      </li>
    </ul>

    <button type="button" class="tier-card__cta" :disabled="soldOut" @click="$emit('select', product)">
      {{ soldOut ? '暂时缺货' : '立即下单' }}
      <svg v-if="!soldOut" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
    </button>

    <p v-if="product.sold_count > 0 || hasDiscount" class="tier-card__meta">
      <span v-if="product.sold_count > 0">已售 {{ product.sold_count }} 份</span>
      <span v-if="hasDiscount">立省 ¥{{ saveAmount }}</span>
    </p>

    <div v-if="showCommission" class="tier-card__commission">
      <span>分享赚</span>
      <span class="tier-card__commission-amt">{{ commissionPercent }}%</span>
    </div>
  </article>
</template>

<style scoped>
/* 色块卡：四色循环，深浅主题下都保持浅底深字（深色页面上就是一张张「贴纸」） */
.tier-card {
  --tc-ink: #17131f;
  --tc-shadow: #17131f;
  --tc-fill: #dcbcff;

  position: relative;
  display: flex;
  flex-direction: column;
  padding: 20px 18px 18px;
  background: var(--tc-fill);
  color: var(--tc-ink);
  border: 3px solid var(--tc-ink);
  border-radius: 18px;
  box-shadow: 6px 6px 0 var(--tc-shadow);
  transition: transform 0.16s ease-out, box-shadow 0.16s ease-out;
}

.tier-card:hover {
  transform: translate(-3px, -3px);
  box-shadow: 12px 12px 0 var(--tc-shadow);
}

.tier-card--c1 {
  --tc-fill: #dcbcff;
}

.tier-card--c2 {
  --tc-fill: #9399ff;
}

.tier-card--c3 {
  --tc-fill: #ff8b7f;
}

.tier-card--c4 {
  --tc-fill: #c7ff00;
}

.tier-card--soldout {
  opacity: 0.62;
}

/* 推荐位角贴：压住右上角，像贴上去的标签 */
.tier-card__star {
  position: absolute;
  top: -17px;
  right: -13px;
  z-index: 3;
  background: var(--tc-ink);
  color: #c7ff00;
  border: 3px solid var(--tc-ink);
  border-radius: 999px;
  padding: 7px 15px;
  font-size: 11.5px;
  font-weight: 800;
  letter-spacing: 0.08em;
  transform: rotate(7deg);
  box-shadow: 4px 4px 0 rgba(23, 19, 31, 0.35);
  white-space: nowrap;
}

.tier-card__tag {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  background: #fff;
  color: #17131f;
  border: 2px solid #17131f;
  border-radius: 999px;
  padding: 3px 10px;
  font-size: 10.5px;
  font-weight: 800;
  letter-spacing: 0.06em;
  box-shadow: 2px 2px 0 #17131f;
  margin-bottom: 14px;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tier-card__name {
  margin: 0;
  font-size: 21px;
  font-weight: 800;
  letter-spacing: -0.02em;
  line-height: 1.25;
  -webkit-text-stroke: 0.25px currentColor;
}

.tier-card__desc {
  margin-top: 6px;
  font-size: 12.5px;
  line-height: 1.7;
  color: rgba(23, 19, 31, 0.7);
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  min-height: 42px;
}

.tier-card__rule {
  border-top: 2px dashed rgba(23, 19, 31, 0.28);
  margin: 14px 0 14px;
}

.tier-card__price {
  display: flex;
  align-items: baseline;
  gap: 2px;
  margin-bottom: 16px;
}

.tier-card__currency {
  font-size: 19px;
  font-weight: 800;
  align-self: flex-start;
  margin-top: 6px;
}

.tier-card__price b {
  font-size: 46px;
  font-weight: 800;
  letter-spacing: -0.045em;
  line-height: 0.94;
  font-variant-numeric: tabular-nums;
}

.tier-card__price i {
  font-style: normal;
  font-size: 12.5px;
  font-weight: 700;
  opacity: 0.6;
  margin-left: 2px;
}

.tier-card__list {
  display: flex;
  flex-direction: column;
  gap: 9px;
  margin-bottom: 18px;
}

.tier-card__list li {
  display: flex;
  gap: 8px;
  font-size: 12.5px;
  line-height: 1.5;
  font-weight: 600;
  color: #17131f;
}

.tier-card__tick {
  flex: none;
  width: 16px;
  height: 16px;
  border-radius: 999px;
  background: #17131f;
  color: #fff;
  display: grid;
  place-items: center;
  margin-top: 1px;
}

.tier-card__tick svg {
  width: 9px;
  height: 9px;
}

.tier-card__cta {
  margin-top: auto;
  height: 44px;
  border-radius: 11px;
  border: 2px solid #17131f;
  background: #17131f;
  color: #fff;
  font-family: inherit;
  font-size: 13.5px;
  font-weight: 800;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  transition: background 0.14s ease-out, color 0.14s ease-out;
}

.tier-card__cta:hover:not(:disabled) {
  background: #fff;
  color: #17131f;
}

.tier-card__cta:disabled {
  cursor: not-allowed;
  background: rgba(23, 19, 31, 0.12);
  border-color: rgba(23, 19, 31, 0.24);
  color: rgba(23, 19, 31, 0.5);
}

.tier-card__meta {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin-top: 9px;
  font-size: 11px;
  font-weight: 700;
  color: rgba(23, 19, 31, 0.6);
}

.tier-card__commission {
  margin-top: 10px;
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  border: 1.5px dashed rgba(23, 19, 31, 0.4);
  border-radius: 9px;
  padding: 9px 11px;
  font-size: 11px;
  color: rgba(23, 19, 31, 0.7);
}

.tier-card__commission-amt {
  font-size: 15px;
  font-weight: 800;
  color: #0f6e56;
}

.tier-card__commission-amt i {
  margin-left: 5px;
  font-style: normal;
  font-size: 11px;
  font-weight: 400;
  color: rgba(23, 19, 31, 0.5);
}
</style>

<style>
/* 深色页上卡片仍是浅底，只有投影换成米白，保持「贴在纸上」的观感。
   深色覆盖必须写在非 scoped 块（scoped 会把 .dark 前缀编译掉）。 */
.dark .tier-card {
  --tc-shadow: #f2ecdd;
}

.dark .tier-card__star {
  box-shadow: 4px 4px 0 rgba(0, 0, 0, 0.45);
}
</style>
