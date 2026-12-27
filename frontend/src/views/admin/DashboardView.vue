<template>
  <AppLayout>
    <div class="admin-dashboard space-y-4">
      <!-- Loading State -->
      <div v-if="loading" class="dashboard-metrics" role="status" :aria-label="t('common.loading')">
        <div v-for="item in 8" :key="item" class="min-h-24 bg-white p-4 motion-safe:animate-pulse dark:bg-dark-900">
          <div class="h-3 w-20 bg-gray-200 dark:bg-dark-700"></div>
          <div class="mt-4 h-7 w-24 bg-gray-200 dark:bg-dark-700"></div>
          <div class="mt-3 h-3 w-16 bg-gray-100 dark:bg-dark-800"></div>
        </div>
      </div>

      <template v-else-if="stats">
        <!-- Row 1: Core Stats -->
        <section class="dashboard-metrics operations-overview">
          <!-- Total API Keys -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="key" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.apiKeys') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  {{ stats.total_api_keys }}
                </p>
                <p class="text-xs text-green-600 dark:text-green-400">
                  {{ stats.active_api_keys }} {{ t('common.active') }}
                </p>
              </div>
            </div>
          </article>

          <!-- Service Accounts -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="server" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.accounts') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  {{ stats.total_accounts }}
                </p>
                <p class="text-xs">
                  <span class="text-green-600 dark:text-green-400"
                    >{{ stats.normal_accounts }} {{ t('common.active') }}</span
                  >
                  <span v-if="stats.error_accounts > 0" class="ml-1 text-red-500"
                    >{{ stats.error_accounts }} {{ t('common.error') }}</span
                  >
                </p>
              </div>
            </div>
          </article>

          <!-- Today Requests -->
          <article class="request-lead relative isolate overflow-hidden">
            <svg viewBox="0 0 240 120" class="request-etching" fill="none" aria-hidden="true">
              <path v-for="i in 25" :key="i"
                :d="`M60 ${164-i*2.35} C145 ${-35+i*5},165 ${236-i*5},260 ${45-i*3.2}`"
                stroke="#ff865d" stroke-width=".7" />
            </svg>
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="chart" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.todayRequests') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  {{ stats.today_requests }}
                </p>
                <p class="text-xs text-gray-500 dark:text-gray-400">
                  {{ t('common.total') }}: {{ formatNumber(stats.total_requests) }}
                </p>
              </div>
            </div>
          </article>

          <!-- New Users Today -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="userPlus" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.users') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  +{{ stats.today_new_users }}
                </p>
                <p class="text-xs text-gray-500 dark:text-gray-400">
                  {{ t('common.total') }}: {{ formatNumber(stats.total_users) }}
                </p>
              </div>
            </div>
          </article>
        </section>

        <!-- Row 2: Token Stats -->
        <section class="dashboard-metrics">
          <!-- Today Tokens -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="cube" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.todayTokens') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  {{ formatTokens(stats.today_tokens) }}
                </p>
                <p class="text-xs">
                  <span
                    class="text-green-600 dark:text-green-400"
                    :title="t('admin.dashboard.actual')"
                    >${{ formatCost(stats.today_actual_cost) }}</span
                  >
                  <span class="text-gray-400 dark:text-gray-500"> / </span>
                  <span
                    class="text-orange-500 dark:text-orange-400"
                    :title="t('admin.dashboard.accountCost')"
                    >${{ formatCost(stats.today_account_cost) }}</span
                  >
                  <span class="text-gray-400 dark:text-gray-500"> / </span>
                  <span
                    class="text-gray-400 dark:text-gray-500"
                    :title="t('admin.dashboard.standard')"
                    >${{ formatCost(stats.today_cost) }}</span
                  >
                </p>
              </div>
            </div>
          </article>

          <!-- Total Tokens -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="database" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.totalTokens') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  {{ formatTokens(stats.total_tokens) }}
                </p>
                <p class="text-xs">
                  <span
                    class="text-green-600 dark:text-green-400"
                    :title="t('admin.dashboard.actual')"
                    >${{ formatCost(stats.total_actual_cost) }}</span
                  >
                  <span class="text-gray-400 dark:text-gray-500"> / </span>
                  <span
                    class="text-orange-500 dark:text-orange-400"
                    :title="t('admin.dashboard.accountCost')"
                    >${{ formatCost(stats.total_account_cost) }}</span
                  >
                  <span class="text-gray-400 dark:text-gray-500"> / </span>
                  <span
                    class="text-gray-400 dark:text-gray-500"
                    :title="t('admin.dashboard.standard')"
                    >${{ formatCost(stats.total_cost) }}</span
                  >
                </p>
              </div>
            </div>
          </article>

          <!-- Performance (RPM/TPM) -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="bolt" size="md" :stroke-width="2" />
              </div>
              <div class="flex-1">
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.performance') }}
                </p>
                <div class="flex items-baseline gap-2">
                  <p class="text-xl font-bold text-gray-900 dark:text-white">
                    {{ formatTokens(stats.rpm) }}
                  </p>
                  <span class="text-xs text-gray-500 dark:text-gray-400">RPM</span>
                </div>
                <div class="flex items-baseline gap-2">
                  <p class="text-sm font-semibold text-primary-600 dark:text-primary-400">
                    {{ formatTokens(stats.tpm) }}
                  </p>
                  <span class="text-xs text-gray-500 dark:text-gray-400">TPM</span>
                </div>
              </div>
            </div>
          </article>

          <!-- Avg Response Time -->
          <article class="bg-white p-4 dark:bg-dark-900">
            <div class="flex items-center gap-3">
              <div class="border border-gray-200 bg-gray-50 p-2 text-primary-600 dark:border-dark-700 dark:bg-dark-800 dark:text-primary-400">
                <Icon name="clock" size="md" :stroke-width="2" />
              </div>
              <div>
                <p class="text-xs font-medium text-gray-500 dark:text-gray-400">
                  {{ t('admin.dashboard.avgResponse') }}
                </p>
                <p class="text-xl font-bold text-gray-900 dark:text-white">
                  {{ formatDuration(stats.average_duration_ms) }}
                </p>
                <p class="text-xs text-gray-500 dark:text-gray-400">
                  {{ stats.active_users }} {{ t('admin.dashboard.activeUsers') }}
                </p>
              </div>
            </div>
          </article>
        </section>

        <!-- Charts Section -->
        <div class="space-y-4">
          <!-- Date Range Filter -->
          <div class="control-row">
            <div class="flex flex-wrap items-center gap-3">
              <div class="flex items-center gap-2">
                <span class="text-sm font-medium text-gray-700 dark:text-gray-300"
                  >{{ t('admin.dashboard.timeRange') }}:</span
                >
                <DateRangePicker
                  v-model:start-date="startDate"
                  v-model:end-date="endDate"
                  @change="onDateRangeChange"
                />
              </div>
              <button @click="loadDashboardStats" :disabled="chartsLoading" class="btn btn-secondary btn-sm">
                <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': chartsLoading }" />
                {{ t('common.refresh') }}
              </button>
              <div class="ml-auto flex items-center gap-2">
                <span class="text-sm font-medium text-gray-700 dark:text-gray-300"
                  >{{ t('admin.dashboard.granularity') }}:</span
                >
                <div class="w-28">
                  <Select
                    v-model="granularity"
                    :options="granularityOptions"
                    @change="loadChartData"
                  />
                </div>
              </div>
            </div>
          </div>

          <!-- Charts Grid -->
          <div class="grid grid-cols-1 gap-4 xl:grid-cols-2">
            <ModelDistributionChart
              :model-stats="modelStats"
              :enable-ranking-view="true"
              :ranking-items="rankingItems"
              :ranking-total-actual-cost="rankingTotalActualCost"
              :ranking-total-requests="rankingTotalRequests"
              :ranking-total-tokens="rankingTotalTokens"
              :loading="chartsLoading"
              :ranking-loading="rankingLoading"
              :ranking-error="rankingError"
              :start-date="startDate"
              :end-date="endDate"
              @ranking-click="goToUserUsage"
            />
            <TokenUsageTrend :trend-data="trendData" :loading="chartsLoading" />
          </div>

          <!-- Quick Actions -->
          <div class="card p-4">
            <div class="mb-3 flex items-center justify-between">
              <h2 class="text-sm font-semibold text-gray-900 dark:text-white">
                {{ t('admin.dashboard.quickActions') }}
              </h2>
            </div>
            <div class="quick-actions grid gap-3">
              <button
                type="button"
                class="group flex items-center gap-3 rounded-xl border border-gray-200 bg-gray-50 p-3 text-left transition-colors hover:border-primary-300 hover:bg-primary-50 dark:border-dark-700 dark:bg-dark-800/50 dark:hover:border-primary-800 dark:hover:bg-primary-950/20"
                @click="router.push('/admin/users')"
              >
                <span class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-lg border border-gray-200 bg-white text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-primary-400">
                  <Icon name="users" size="md" :stroke-width="2" />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block text-sm font-medium text-gray-900 dark:text-white">
                    {{ t('admin.dashboard.manageUsers') }}
                  </span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">
                    {{ t('admin.dashboard.viewUserAccounts') }}
                  </span>
                </span>
                <Icon name="chevronRight" size="sm" class="text-gray-400 group-hover:text-primary-600" />
              </button>
              <button
                type="button"
                class="group flex items-center gap-3 rounded-xl border border-gray-200 bg-gray-50 p-3 text-left transition-colors hover:border-primary-300 hover:bg-primary-50 dark:border-dark-700 dark:bg-dark-800/50 dark:hover:border-primary-800 dark:hover:bg-primary-950/20"
                @click="router.push('/admin/accounts')"
              >
                <span class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-lg border border-gray-200 bg-white text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-primary-400">
                  <Icon name="server" size="md" :stroke-width="2" />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block text-sm font-medium text-gray-900 dark:text-white">
                    {{ t('admin.dashboard.manageAccounts') }}
                  </span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">
                    {{ t('admin.dashboard.configureAiAccounts') }}
                  </span>
                </span>
                <Icon name="chevronRight" size="sm" class="text-gray-400 group-hover:text-primary-600" />
              </button>
              <button
                v-if="canUseBatchImage"
                type="button"
                class="group flex items-center gap-3 rounded-xl border border-gray-200 bg-gray-50 p-3 text-left transition-colors hover:border-primary-300 hover:bg-primary-50 dark:border-dark-700 dark:bg-dark-800/50 dark:hover:border-primary-800 dark:hover:bg-primary-950/20"
                @click="router.push('/batch-image')"
              >
                <span class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-lg border border-gray-200 bg-white text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-primary-400">
                  <Icon name="sparkles" size="md" :stroke-width="2" />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block text-sm font-medium text-gray-900 dark:text-white">
                    {{ t('admin.dashboard.batchImage') }}
                  </span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">
                    {{ t('admin.dashboard.batchImageDesc') }}
                  </span>
                </span>
                <Icon name="chevronRight" size="sm" class="text-gray-400 group-hover:text-primary-600" />
              </button>
              <button
                type="button"
                class="group flex items-center gap-3 rounded-xl border border-gray-200 bg-gray-50 p-3 text-left transition-colors hover:border-primary-300 hover:bg-primary-50 dark:border-dark-700 dark:bg-dark-800/50 dark:hover:border-primary-800 dark:hover:bg-primary-950/20"
                @click="router.push('/admin/settings')"
              >
                <span class="flex h-10 w-10 flex-shrink-0 items-center justify-center rounded-lg border border-gray-200 bg-white text-primary-600 dark:border-dark-700 dark:bg-dark-900 dark:text-primary-400">
                  <Icon name="cog" size="md" :stroke-width="2" />
                </span>
                <span class="min-w-0 flex-1">
                  <span class="block text-sm font-medium text-gray-900 dark:text-white">
                    {{ t('admin.dashboard.systemSettings') }}
                  </span>
                  <span class="block text-xs text-gray-500 dark:text-gray-400">
                    {{ t('admin.dashboard.configureSystem') }}
                  </span>
                </span>
                <Icon name="chevronRight" size="sm" class="text-gray-400 group-hover:text-primary-600" />
              </button>
            </div>
          </div>

          <!-- User Usage Trend (Full Width) -->
          <div class="card p-4">
            <h3 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('admin.dashboard.recentUsage') }} (Top 12)
            </h3>
            <div class="h-64">
              <div v-if="userTrendLoading" class="flex h-full items-center justify-center">
                <LoadingSpinner size="md" />
              </div>
              <Line v-else-if="userTrendChartData" :data="userTrendChartData" :options="lineOptions" />
              <div
                v-else
                class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-gray-400"
              >
                {{ t('admin.dashboard.noDataAvailable') }}
              </div>
            </div>
          </div>
        </div>
      </template>
      <div v-else class="card flex flex-wrap items-center justify-between gap-3 p-5" role="alert">
        <p>{{ t('admin.dashboard.failedToLoad') }}</p>
        <button type="button" class="btn btn-secondary btn-sm" @click="loadDashboardStats">
          <Icon name="refresh" size="sm" />
          {{ t('common.refresh') }}
        </button>
      </div>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMutationObserver } from '@vueuse/core'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores/app'

const { t } = useI18n()
import { adminAPI } from '@/api/admin'
import type {
  DashboardStats,
  TrendDataPoint,
  ModelStat,
  UserUsageTrendPoint,
  UserSpendingRankingItem
} from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import { useBatchImageAccess } from '@/composables/useBatchImageAccess'

import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
} from 'chart.js'
import { Line } from 'vue-chartjs'

// Register Chart.js components
ChartJS.register(
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Tooltip,
  Legend,
  Filler
)

const appStore = useAppStore()
const router = useRouter()
const { canUseBatchImage, refreshBatchImageAccess } = useBatchImageAccess()
const stats = ref<DashboardStats | null>(null)
const loading = ref(false)
const chartsLoading = ref(false)
const userTrendLoading = ref(false)
const rankingLoading = ref(false)
const rankingError = ref(false)

// Chart data
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const userTrend = ref<UserUsageTrendPoint[]>([])
const rankingItems = ref<UserSpendingRankingItem[]>([])
const rankingTotalActualCost = ref(0)
const rankingTotalRequests = ref(0)
const rankingTotalTokens = ref(0)
let chartLoadSeq = 0
let usersTrendLoadSeq = 0
let rankingLoadSeq = 0
const rankingLimit = 12

// Helper function to format date in local timezone
const formatLocalDate = (date: Date): string => {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

const getLast24HoursRangeDates = (): { start: string; end: string } => {
  const end = new Date()
  const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
  return {
    start: formatLocalDate(start),
    end: formatLocalDate(end)
  }
}

// Date range
const granularity = ref<'day' | 'hour'>('hour')
const defaultRange = getLast24HoursRangeDates()
const startDate = ref(defaultRange.start)
const endDate = ref(defaultRange.end)

// Granularity options for Select component
const granularityOptions = computed(() => [
  { value: 'day', label: t('admin.dashboard.day') },
  { value: 'hour', label: t('admin.dashboard.hour') }
])

// Dark mode detection
const isDarkMode = ref(document.documentElement.classList.contains('dark'))
useMutationObserver(document.documentElement, () => {
  isDarkMode.value = document.documentElement.classList.contains('dark')
}, { attributes: true, attributeFilter: ['class'] })

// Chart colors
const chartColors = computed(() => ({
  text: isDarkMode.value ? '#e5e7eb' : '#374151',
  grid: isDarkMode.value ? '#374151' : '#e5e7eb'
}))

// Line chart options (for user trend chart)
const lineOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  interaction: {
    intersect: false,
    mode: 'index' as const
  },
  plugins: {
    legend: {
      position: 'top' as const,
      labels: {
        color: chartColors.value.text,
        usePointStyle: true,
        pointStyle: 'circle',
        padding: 15,
        font: {
          size: 11
        }
      }
    },
    tooltip: {
      itemSort: (a: any, b: any) => {
        const aValue = typeof a?.raw === 'number' ? a.raw : Number(a?.parsed?.y ?? 0)
        const bValue = typeof b?.raw === 'number' ? b.raw : Number(b?.parsed?.y ?? 0)
        return bValue - aValue
      },
      callbacks: {
        label: (context: any) => {
          return `${context.dataset.label}: ${formatTokens(context.raw)}`
        }
      }
    }
  },
  scales: {
    x: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 10
        }
      }
    },
    y: {
      grid: {
        color: chartColors.value.grid
      },
      ticks: {
        color: chartColors.value.text,
        font: {
          size: 10
        },
        callback: (value: string | number) => formatTokens(Number(value))
      }
    }
  }
}))

// User trend chart data
const userTrendChartData = computed(() => {
  if (!userTrend.value?.length) return null

  const getDisplayName = (point: UserUsageTrendPoint): string => {
    const username = point.username?.trim()
    if (username) {
      return username
    }

    const email = point.email?.trim()
    if (email) {
      return email
    }

    return t('admin.redeem.userPrefix', { id: point.user_id })
  }

  // Group by user_id to avoid merging different users with the same display name
  const userGroups = new Map<number, { name: string; data: Map<string, number> }>()
  const allDates = new Set<string>()

  userTrend.value.forEach((point) => {
    allDates.add(point.date)
    const key = point.user_id
    if (!userGroups.has(key)) {
      userGroups.set(key, { name: getDisplayName(point), data: new Map() })
    }
    userGroups.get(key)!.data.set(point.date, point.tokens)
  })

  const sortedDates = Array.from(allDates).sort()
  const colors = [
    '#3b82f6',
    '#10b981',
    '#f59e0b',
    '#ef4444',
    '#8b5cf6',
    '#ec4899',
    '#14b8a6',
    '#f97316',
    '#6366f1',
    '#84cc16',
    '#06b6d4',
    '#a855f7'
  ]

  const datasets = Array.from(userGroups.values()).map((group, idx) => ({
    label: group.name,
    data: sortedDates.map((date) => group.data.get(date) || 0),
    borderColor: colors[idx % colors.length],
    backgroundColor: `${colors[idx % colors.length]}20`,
    fill: false,
    tension: 0.3
  }))

  return {
    labels: sortedDates,
    datasets
  }
})

// Format helpers
const formatTokens = (value: number | undefined): string => {
  if (value === undefined || value === null) return '0'
  if (value >= 1_000_000_000) {
    return `${(value / 1_000_000_000).toFixed(2)}B`
  } else if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`
  } else if (value >= 1_000) {
    return `${(value / 1_000).toFixed(2)}K`
  }
  return value.toLocaleString()
}

const toFiniteNumber = (value: unknown): number => {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : 0
}

const formatNumber = (value: number | null | undefined): string => {
  return toFiniteNumber(value).toLocaleString()
}

const formatCost = (value: number | null | undefined): string => {
  const safeValue = toFiniteNumber(value)
  if (safeValue >= 1000) {
    return (safeValue / 1000).toFixed(2) + 'K'
  } else if (safeValue >= 1) {
    return safeValue.toFixed(2)
  } else if (safeValue >= 0.01) {
    return safeValue.toFixed(3)
  }
  return safeValue.toFixed(4)
}

const formatDuration = (ms: number): string => {
  if (ms >= 1000) {
    return `${(ms / 1000).toFixed(2)}s`
  }
  return `${Math.round(ms)}ms`
}

const goToUserUsage = (item: UserSpendingRankingItem) => {
  void router.push({
    path: '/admin/usage',
    query: {
      user_id: String(item.user_id),
      start_date: startDate.value,
      end_date: endDate.value
    }
  })
}

// Date range change handler
const onDateRangeChange = (range: {
  startDate: string
  endDate: string
  preset: string | null
}) => {
  // Auto-select granularity based on date range
  const start = new Date(range.startDate)
  const end = new Date(range.endDate)
  const daysDiff = Math.ceil((end.getTime() - start.getTime()) / (1000 * 60 * 60 * 24))

  // If range is 1 day, use hourly granularity
  if (daysDiff <= 1) {
    granularity.value = 'hour'
  } else {
    granularity.value = 'day'
  }

  loadChartData()
}

// Load data
const loadDashboardSnapshot = async (includeStats: boolean) => {
  const currentSeq = ++chartLoadSeq
  if (includeStats && !stats.value) {
    loading.value = true
  }
  chartsLoading.value = true
  try {
    const response = await adminAPI.dashboard.getSnapshotV2({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      include_stats: includeStats,
      include_trend: true,
      include_model_stats: true,
      include_group_stats: false,
      include_users_trend: false
    })
    if (currentSeq !== chartLoadSeq) return
    if (includeStats && response.stats) {
      stats.value = response.stats
    }
    trendData.value = response.trend || []
    modelStats.value = response.models || []
  } catch (error) {
    if (currentSeq !== chartLoadSeq) return
    appStore.showError(t('admin.dashboard.failedToLoad'))
    console.error('Error loading dashboard snapshot:', error)
  } finally {
    if (currentSeq === chartLoadSeq) {
      loading.value = false
      chartsLoading.value = false
    }
  }
}

const loadUsersTrend = async () => {
  const currentSeq = ++usersTrendLoadSeq
  userTrendLoading.value = true
  try {
    const response = await adminAPI.dashboard.getUserUsageTrend({
      start_date: startDate.value,
      end_date: endDate.value,
      granularity: granularity.value,
      limit: 12
    })
    if (currentSeq !== usersTrendLoadSeq) return
    userTrend.value = response.trend || []
  } catch (error) {
    if (currentSeq !== usersTrendLoadSeq) return
    console.error('Error loading users trend:', error)
    userTrend.value = []
  } finally {
    if (currentSeq === usersTrendLoadSeq) {
      userTrendLoading.value = false
    }
  }
}

const loadUserSpendingRanking = async () => {
  const currentSeq = ++rankingLoadSeq
  rankingLoading.value = true
  rankingError.value = false
  try {
    const response = await adminAPI.dashboard.getUserSpendingRanking({
      start_date: startDate.value,
      end_date: endDate.value,
      limit: rankingLimit
    })
    if (currentSeq !== rankingLoadSeq) return
    rankingItems.value = response.ranking || []
    rankingTotalActualCost.value = response.total_actual_cost || 0
    rankingTotalRequests.value = response.total_requests || 0
    rankingTotalTokens.value = response.total_tokens || 0
  } catch (error) {
    if (currentSeq !== rankingLoadSeq) return
    console.error('Error loading user spending ranking:', error)
    rankingItems.value = []
    rankingTotalActualCost.value = 0
    rankingTotalRequests.value = 0
    rankingTotalTokens.value = 0
    rankingError.value = true
  } finally {
    if (currentSeq === rankingLoadSeq) {
      rankingLoading.value = false
    }
  }
}

const loadDashboardStats = async () => {
  await Promise.all([
    loadDashboardSnapshot(true),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

const loadChartData = async () => {
  await Promise.all([
    loadDashboardSnapshot(false),
    loadUsersTrend(),
    loadUserSpendingRanking()
  ])
}

onMounted(() => {
  void refreshBatchImageAccess()
  loadDashboardStats()
})
</script>

<style scoped>
.quick-actions {
  grid-template-columns: repeat(auto-fit, minmax(min(215px, 100%), 1fr));
}

.admin-dashboard .operations-overview {
  gap: .85rem;
  border: 0;
  border-radius: 0;
  background: transparent;
  box-shadow: none;
  overflow: visible;
}
.operations-overview article {
  border: 1px solid var(--ui-line);
  border-radius: 14px;
  box-shadow: var(--ui-shadow);
}
.operations-overview article > .flex { position: relative; min-height: 6rem; }
.operations-overview article > .flex > .p-2 { position: absolute; right: 0; top: 0; }
.operations-overview article > .flex > div:last-child { display: flex; flex-direction: column; gap: .2rem; width: 100%; }
.operations-overview article p:first-child { padding-right: 1.6rem; color: var(--ui-muted); }
.operations-overview article p.text-xl { font-weight: 630; margin-top: auto; font-size: clamp(1.55rem,2vw,2rem); }
.operations-overview .request-lead {
  order: -1;
  color: white;
  background: linear-gradient(120deg,#161617,#262628 80%,#3e241c);
  border-color: #272729;
}
.operations-overview .request-lead p.text-xs { color: #d5d5da; }
.operations-overview .request-lead p.text-xl { color: #fff; }
.operations-overview .request-lead .p-2 svg { color: #ff7040; }
.request-etching {
  position: absolute;
  z-index: -1;
  opacity: .7;
  right: -1.3rem;
  bottom: -.75rem;
  width: min(100%, 20rem);
  mask-image: linear-gradient(90deg, transparent 35%, #000 100%);
}
.control-row {
  padding: .75rem 1rem;
  border: 1px solid var(--ui-line);
  border-radius: .85rem;
  background: var(--ui-surface);
}
.quick-actions button {
  min-height: 4.65rem;
  border-color: var(--ui-line);
  background: var(--ui-surface-muted);
}
.quick-actions button:hover, .quick-actions button:focus-visible {
  background: var(--ui-brand-soft);
  border-color: color-mix(in srgb,var(--ui-brand),transparent 55%);
}
@media (min-width: 900px) {
  .admin-dashboard .dashboard-metrics { grid-template-columns: repeat(4,minmax(0,1fr)); }
}
@media (max-width: 639px) {
  .admin-dashboard .operations-overview { gap: .55rem; }
  .admin-dashboard .operations-overview article { padding: .9rem; border-radius: .75rem; }
  .control-row > div > div:first-child { flex: 1 0 100%; flex-wrap: wrap; }
  .control-row :deep(.date-picker-dropdown) { max-width: calc(100vw - 4rem); }
}
.operations-overview article > .flex > div:nth-child(2) { align-self: stretch; }
.operations-overview article > .flex > div:nth-child(2) p.text-xl { margin-top: auto; margin-bottom: 0; }
.admin-dashboard :deep(.card .h-44.w-44) {
  width: clamp(7.25rem, 9vw, 10rem);
  height: clamp(7.25rem, 9vw, 10rem);
  margin-inline: auto;
}
.admin-dashboard :deep(.card .gap-x-6.gap-y-4) { column-gap: 1rem; }
@media (max-width: 639px) {
  .operations-overview article > .flex > div:nth-child(2) { flex: 1; }
}
</style>
