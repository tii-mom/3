<template>
  <section class="dashboard-metrics summary-strip" :class="{ compact: isSimple }">
    <article v-if="!isSimple" class="credit-card relative isolate overflow-hidden p-4 sm:p-5">
      <svg class="security-print" viewBox="0 0 280 150" aria-hidden="true" focusable="false" fill="none">
        <g v-for="i in 36" :key="i" :transform="`translate(210,101) rotate(${i * 3.7})`">
          <ellipse :cx="13 + i / 4" cy="2" rx="84" :ry="29 + i / 2"
            :stroke="i % 6 === 0 ? '#ff6739' : '#ffb495'" :opacity=".34 + i / 105" stroke-width=".65" />
        </g>
      </svg>
      <div class="flex items-center justify-between gap-3">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.balance') }}</p>
        <img src="/logo.svg" width="21" height="21" alt="" />
      </div>
      <p class="mt-3 font-mono text-2xl font-semibold tabular-nums text-gray-950 dark:text-white">${{ formatBalance(balance) }}</p>
      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('common.available') }}</p>
    </article>

    <article class="bg-white p-4 sm:p-5 dark:bg-dark-900">
      <div class="flex items-center justify-between gap-3">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.todayCost') }}</p>
        <Icon name="dollar" size="sm" class="text-primary-600 dark:text-primary-400" />
      </div>
      <p class="mt-3 font-mono text-2xl font-semibold tabular-nums text-gray-950 dark:text-white" :title="t('dashboard.actual')">${{ formatCost(stats?.today_actual_cost || 0) }}</p>
      <p class="mt-1 truncate text-xs text-gray-500 dark:text-gray-400" :title="`${t('dashboard.standard')}: $${formatCost(stats?.today_cost || 0)}`">{{ t('common.total') }}: ${{ formatCost(stats?.total_actual_cost || 0) }}</p>
    </article>

    <article class="bg-white p-4 sm:p-5 dark:bg-dark-900">
      <div class="flex items-center justify-between gap-3">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.todayRequests') }}</p>
        <Icon name="chart" size="sm" class="text-primary-600 dark:text-primary-400" />
      </div>
      <p class="mt-3 font-mono text-2xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ formatNumber(stats?.today_requests || 0) }}</p>
      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('common.total') }}: {{ formatNumber(stats?.total_requests || 0) }}</p>
    </article>

    <article class="bg-white p-4 sm:p-5 dark:bg-dark-900">
      <div class="flex items-center justify-between gap-3">
        <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.apiKeys') }}</p>
        <Icon name="key" size="sm" class="text-primary-600 dark:text-primary-400" />
      </div>
      <p class="mt-3 font-mono text-2xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ stats?.total_api_keys || 0 }}</p>
      <p class="mt-1 text-xs text-emerald-600 dark:text-emerald-400">{{ stats?.active_api_keys || 0 }} {{ t('common.active') }}</p>
    </article>
  </section>

  <section class="dashboard-metrics throughput-strip">
    <article class="min-w-0 bg-white p-4 dark:bg-dark-900">
      <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.todayTokens') }}</p>
      <p class="mt-2 font-mono text-xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ formatTokens(stats?.today_tokens || 0) }}</p>
      <p class="mt-1 truncate text-xs text-gray-500 dark:text-gray-400" :title="`${t('dashboard.input')}: ${formatTokens(stats?.today_input_tokens || 0)} / ${t('dashboard.output')}: ${formatTokens(stats?.today_output_tokens || 0)}`">{{ t('dashboard.input') }} {{ formatTokens(stats?.today_input_tokens || 0) }} · {{ t('dashboard.output') }} {{ formatTokens(stats?.today_output_tokens || 0) }}</p>
    </article>
    <article class="min-w-0 bg-white p-4 dark:bg-dark-900">
      <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.totalTokens') }}</p>
      <p class="mt-2 font-mono text-xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ formatTokens(stats?.total_tokens || 0) }}</p>
      <p class="mt-1 truncate text-xs text-gray-500 dark:text-gray-400" :title="`${t('dashboard.input')}: ${formatTokens(stats?.total_input_tokens || 0)} / ${t('dashboard.output')}: ${formatTokens(stats?.total_output_tokens || 0)}`">{{ t('dashboard.input') }} {{ formatTokens(stats?.total_input_tokens || 0) }} · {{ t('dashboard.output') }} {{ formatTokens(stats?.total_output_tokens || 0) }}</p>
    </article>
    <article class="min-w-0 bg-white p-4 dark:bg-dark-900">
      <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.performance') }}</p>
      <div class="flex items-baseline gap-2"><p class="font-mono text-xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ formatTokens(stats?.rpm || 0) }}</p><span class="text-xs text-gray-500">RPM</span></div>
      <p class="mt-1 font-mono text-xs tabular-nums text-gray-500 dark:text-gray-400">{{ formatTokens(stats?.tpm || 0) }} TPM</p>
    </article>
    <article class="min-w-0 bg-white p-4 dark:bg-dark-900">
      <p class="text-xs font-medium text-gray-500 dark:text-gray-400">{{ t('dashboard.avgResponse') }}</p>
      <p class="mt-2 font-mono text-xl font-semibold tabular-nums text-gray-950 dark:text-white">{{ formatDuration(stats?.average_duration_ms || 0) }}</p>
      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('dashboard.averageTime') }}</p>
    </article>
  </section>

  <!-- Row 3: Per-platform breakdown -->
  <div v-if="!isSimple && platformCards.length > 0" class="card p-4">
    <div class="mb-3 flex items-center justify-between">
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('dashboard.platformBreakdown') }}</h3>
      <span class="text-xs text-gray-500 dark:text-gray-400">
        {{ sortedPlatforms.length ? t('dashboard.platformCount', { count: sortedPlatforms.length }) : '' }}
      </span>
    </div>
    <div class="platform-grid">
      <div
        v-for="item in platformCards"
        :key="item.platform"
        :class="[
          'rounded-lg border p-3 platform-breakdown',
          item.isOther
            ? 'border-dashed border-gray-300 bg-gray-50 dark:border-dark-500 dark:bg-dark-700/30'
            : 'border-gray-200 dark:border-dark-600'
        ]"
      >
        <div class="flex items-center justify-between">
          <span class="text-sm font-semibold text-gray-900 dark:text-white">
            {{ item.isOther ? t('dashboard.platformOther') : platformLabel(item.platform) }}
          </span>
          <span class="font-mono text-sm text-primary-700 dark:text-primary-300" :title="t('dashboard.actual')">
            ${{ formatCost(item.total_actual_cost) }}
          </span>
        </div>
        <div class="mt-2 space-y-1 text-xs">
          <div class="flex items-center justify-between">
            <span class="text-gray-500 dark:text-gray-400">{{ t('dashboard.todayCost') }}</span>
            <span class="font-mono text-gray-900 dark:text-white">${{ formatCost(item.today_actual_cost) }}</span>
          </div>
          <div class="flex items-center justify-between">
            <span class="text-gray-500 dark:text-gray-400">{{ t('dashboard.requests') }}</span>
            <span class="font-mono text-gray-700 dark:text-gray-300">
              {{ item.total_requests > 0 ? formatNumber(item.total_requests) : '-' }}
            </span>
          </div>
          <div class="flex items-center justify-between">
            <span class="text-gray-500 dark:text-gray-400">{{ t('dashboard.tokens') }}</span>
            <span class="font-mono text-gray-700 dark:text-gray-300">
              {{ item.total_tokens > 0 ? formatTokens(item.total_tokens) : '-' }}
            </span>
          </div>
        </div>

        <!-- Quota 区：仅当 quota 配置存在、非 __other__ 且至少有一个窗口配了 limit 时显示 -->
        <div v-if="hasAnyLimit(item.quota) && !item.isOther" class="mt-3 space-y-1.5 border-t border-gray-200 pt-2 dark:border-dark-700">
          <p class="text-[10px] uppercase tracking-wide text-gray-400">
            {{ t('dashboard.platformQuota.title') }}
          </p>
          <template v-for="w in (['daily', 'weekly', 'monthly'] as const)" :key="w">
            <div v-if="quotaVal(item.quota, `${w}_limit_usd`) != null" class="space-y-0.5">
              <!-- limit=0：完全禁用 -->
              <template v-if="(quotaVal(item.quota, `${w}_limit_usd`) as number) === 0">
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-600 dark:text-gray-300">{{ t(`dashboard.platformQuota.${w}`) }}</span>
                  <span class="font-mono text-red-500">{{ t('dashboard.platformQuota.disabled') }}</span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                  <div class="h-full w-full rounded-full bg-red-500" />
                </div>
              </template>
              <!-- limit>0：正常用量进度条 -->
              <template v-else>
                <div class="flex items-center justify-between text-xs">
                  <span class="text-gray-600 dark:text-gray-300">{{ t(`dashboard.platformQuota.${w}`) }}</span>
                  <span class="font-mono text-gray-700 dark:text-gray-200">
                    ${{ formatUsd((quotaVal(item.quota, `${w}_usage_usd`) as number) ?? 0) }} / ${{ formatUsd(quotaVal(item.quota, `${w}_limit_usd`) as number) }}
                  </span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
                  <div
                    class="h-full rounded-full transition-all"
                    :class="quotaBarClass(calcPercent((quotaVal(item.quota, `${w}_usage_usd`) as number) ?? 0, quotaVal(item.quota, `${w}_limit_usd`) as number))"
                    :style="{ width: calcPercent((quotaVal(item.quota, `${w}_usage_usd`) as number) ?? 0, quotaVal(item.quota, `${w}_limit_usd`) as number) + '%' }"
                  />
                </div>
                <p v-if="quotaVal(item.quota, `${w}_window_resets_at`)" class="text-[10px] text-gray-400">
                  {{ t('dashboard.platformQuota.resetsAt', { time: formatResetTime(quotaVal(item.quota, `${w}_window_resets_at`) as string) }) }}
                </p>
              </template>
            </div>
          </template>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UserDashboardStats as UserStatsType } from '@/api/usage'
import type { PlatformQuotaItem } from '@/types'

interface FusedPlatformCard {
  platform: string
  total_actual_cost: number
  today_actual_cost: number
  total_requests: number
  total_tokens: number
  isOther?: boolean
  quota?: PlatformQuotaItem
}

const props = defineProps<{
  stats: UserStatsType
  balance: number
  isSimple: boolean
  platformQuotas?: PlatformQuotaItem[] | null
}>()
const { t } = useI18n()

const PLATFORM_LABELS: Record<string, string> = {
  anthropic: 'Claude',
  openai: 'OpenAI',
  gemini: 'Gemini',
  antigravity: 'Antigravity'
}

const platformLabel = (p: string) => PLATFORM_LABELS[p] ?? p

const sortedPlatforms = computed(() => {
  const list = props.stats?.by_platform ?? []
  return [...list].sort((a, b) => b.total_actual_cost - a.total_actual_cost)
})

// 处理"各平台之和 < 总值"的差值：后端按平台聚合时过滤了无法归属平台的行
// （group 与 account 都缺 platform）。这里把差值作为"其他"卡片显式展示，
// 避免 Row 1 总值与 Row 3 平台拆分加总对不上、用户困惑。
const OTHER_THRESHOLD = 0.0001
const platformCards = computed<FusedPlatformCard[]>(() => {
  // 建立 by_platform Map
  const byPlat = new Map<string, (typeof sortedPlatforms.value)[number]>()
  for (const item of props.stats?.by_platform ?? []) byPlat.set(item.platform, item)

  // 建立 quota Map
  const byQuota = new Map<string, PlatformQuotaItem>()
  for (const q of props.platformQuotas ?? []) byQuota.set(q.platform, q)

  // union 平台集合。后端 by_platform / quota 接口均不会返回 platform='__other__'，
  // 无需显式排除；__other__ 由下方差值补差逻辑单独追加。
  const platforms = new Set<string>([...byPlat.keys(), ...byQuota.keys()])

  const PLATFORM_ORDER = ['anthropic', 'openai', 'gemini', 'antigravity', 'grok']
  const cards: FusedPlatformCard[] = []

  for (const p of platforms) {
    const stat = byPlat.get(p)
    cards.push({
      platform: p,
      total_actual_cost: stat?.total_actual_cost ?? 0,
      today_actual_cost: stat?.today_actual_cost ?? 0,
      total_requests: stat?.total_requests ?? 0,
      total_tokens: stat?.total_tokens ?? 0,
      quota: byQuota.get(p),
    })
  }

  // 排序：按 PLATFORM_ORDER，未知平台按名称排序
  cards.sort((a, b) => {
    const ai = PLATFORM_ORDER.indexOf(a.platform)
    const bi = PLATFORM_ORDER.indexOf(b.platform)
    if (ai === -1 && bi === -1) return a.platform.localeCompare(b.platform)
    if (ai === -1) return 1
    if (bi === -1) return -1
    return ai - bi
  })

  // __other__ 补差逻辑：只对 by_platform 有 usage 数据的总和计算
  const total = props.stats?.total_actual_cost ?? 0
  const today = props.stats?.today_actual_cost ?? 0
  const sumTotal = cards.reduce((s, c) => s + c.total_actual_cost, 0)
  const sumToday = cards.reduce((s, c) => s + c.today_actual_cost, 0)
  const diffTotal = Math.max(0, total - sumTotal)
  const diffToday = Math.max(0, today - sumToday)

  if (diffTotal > OTHER_THRESHOLD || diffToday > OTHER_THRESHOLD) {
    cards.push({
      platform: '__other__',
      total_actual_cost: diffTotal,
      today_actual_cost: diffToday,
      total_requests: 0,
      total_tokens: 0,
      isOther: true,
    })
  }

  return cards
})

// Quota helpers

type QuotaWindow = 'daily' | 'weekly' | 'monthly'
type QuotaField = `${QuotaWindow}_limit_usd` | `${QuotaWindow}_usage_usd` | `${QuotaWindow}_window_resets_at`

function quotaVal(q: PlatformQuotaItem | undefined, key: QuotaField): PlatformQuotaItem[QuotaField] {
  return q?.[key]
}

function hasAnyLimit(q: PlatformQuotaItem | undefined): boolean {
  if (!q) return false
  return q.daily_limit_usd != null || q.weekly_limit_usd != null || q.monthly_limit_usd != null
}

function calcPercent(usage: number, limit: number): number {
  if (!limit || limit <= 0) return 0
  return Math.min(100, Math.max(0, Math.round((usage / limit) * 100)))
}

function quotaBarClass(p: number): string {
  if (p >= 95) return 'bg-red-500'
  if (p >= 75) return 'bg-amber-500'
  return 'bg-green-500'
}

// 与 formatBalance 一致使用 Intl.NumberFormat 做半偶舍入，避免 toFixed 在不同 JS 引擎
// 下偶发截断而非四舍五入（与后端展示精度不一致）。
const usdFormatter = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})
function formatUsd(n: number): string {
  if (!Number.isFinite(n)) return '0.00'
  return usdFormatter.format(n)
}

function formatResetTime(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(undefined, {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
}

const formatBalance = (b: number) =>
  new Intl.NumberFormat('en-US', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  }).format(b)

const formatNumber = (n: number) => n.toLocaleString()
const formatCost = (c: number) => c.toFixed(4)
const formatTokens = (t: number) => {
  if (t >= 1_000_000) return `${(t / 1_000_000).toFixed(1)}M`
  if (t >= 1000) return `${(t / 1000).toFixed(1)}K`
  return t.toString()
}
const formatDuration = (ms: number) => ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms.toFixed(0)}ms`
</script>


<style scoped>
.dashboard-metrics.summary-strip {
  display: grid;
  grid-template-columns: repeat(2, minmax(0,1fr));
  gap: .85rem;
  border: 0;
  border-radius: 0;
  background: none;
  box-shadow: none;
  overflow: visible;
}
.summary-strip > article {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: .4rem;
  min-height: 8.8rem;
  border-radius: 14px;
  border: 1px solid var(--ui-line);
  box-shadow: var(--ui-shadow);
}
.summary-strip > article:not(.credit-card):first-child {
  background: var(--ui-surface);
}
.summary-strip > article:not(.credit-card):first-child p {
  color: var(--ui-ink) !important;
}
.summary-strip > article:not(.credit-card):first-child p.text-xs {
  color: var(--ui-muted) !important;
}
.summary-strip > article > p.text-2xl {
  margin-top: auto;
  font-size: clamp(1.4rem, 2.3vw, 2rem);
  font-weight: 620;
  line-height: 1.12;
  letter-spacing: -.045em;
}
.summary-strip > article > p:last-child { margin: 0; }
.summary-strip .credit-card {
  background: linear-gradient(115deg,#171717 10%,#242326 77%,#412319) !important;
  border-color: #29292b;
}
.security-print {
  position: absolute;
  inset: auto -1.75rem -1.5rem auto;
  width: min(110%, 22rem);
  height: auto;
  mask-image: linear-gradient(to right, transparent 40%, #000 95%);
  z-index: -1;
}
.credit-card > p { text-shadow: 0 1px 7px #000b; }
.throughput-strip article > p:first-child, .summary-strip article > div:first-child p { color: var(--ui-muted); }
.throughput-strip article > p:last-child { overflow: visible; white-space: normal; }
.throughput-strip article .text-xl { font-size: 1.25rem; }
.throughput-strip article { padding: 1rem 1.25rem; }
.platform-grid { display: grid; gap: .7rem; grid-template-columns: repeat(auto-fit, minmax(min(100%,14.5rem),1fr)); }
.platform-breakdown { background: var(--ui-surface-muted); border-color: var(--ui-line); }
.platform-breakdown > div:first-child { gap: .45rem; flex-wrap: wrap; overflow-wrap: anywhere; }
@media (min-width: 880px) {
  .dashboard-metrics.summary-strip, .dashboard-metrics.throughput-strip { grid-template-columns: repeat(4, minmax(0,1fr)); }
  .dashboard-metrics.summary-strip.compact { grid-template-columns: repeat(3, minmax(0,1fr)); }
}
@media (max-width: 879px) {
  .summary-strip.compact article:first-child { grid-column: 1 / -1; }
}
@media (max-width: 639px) {
  .dashboard-metrics.summary-strip { gap: .55rem; }
  .summary-strip > article { min-height: 7.5rem; gap: .3rem; border-radius: 12px; }
  .throughput-strip article { padding: .85rem; }
  .summary-strip > article > p.text-2xl { font-size: clamp(1.25rem, 5.5vw, 1.55rem); }
  .summary-strip > article > p:last-child { white-space: normal; }
}
@media (max-width: 359px) {
  .dashboard-metrics.summary-strip { grid-template-columns: minmax(0,1fr); }
  .summary-strip > article { min-height: 6rem; }
}
</style>
