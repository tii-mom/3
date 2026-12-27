<template>
  <AppLayout>
    <div class="dashboard-page-redesign mx-auto max-w-7xl space-y-5">
      <header class="dashboard-heading">
        <div class="min-w-0">
          <h2>{{ greeting }}</h2>
          <time v-if="lastUpdated" :datetime="lastUpdated.toISOString()">{{ updateLabel }}</time>
        </div>
        <button type="button" class="btn btn-secondary btn-sm shrink-0" :disabled="isRefreshing" @click="refreshAll">
          <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': isRefreshing }" />
          {{ $t('common.refresh') }}
        </button>
      </header>
      <p v-if="loadFailed" role="alert" class="rounded-xl border border-amber-400/40 bg-amber-500/10 px-4 py-3 text-sm">
        {{ $t('admin.dashboard.failedToLoad') }}
      </p>

      <div v-if="loading && !stats" class="dashboard-metrics" role="status" :aria-label="$t('common.loading')" aria-busy="true">
        <div v-for="item in 8" :key="item" class="h-28 motion-safe:animate-pulse bg-white p-4 dark:bg-dark-900">
          <div class="h-3 w-20 bg-gray-100 dark:bg-dark-700" />
          <div class="mt-4 h-7 w-28 bg-gray-100 dark:bg-dark-700" />
        </div>
      </div>
      <template v-else-if="stats">
        <UserDashboardStats :stats="stats" :balance="user?.balance || 0" :is-simple="authStore.isSimpleMode" :platform-quotas="platformQuotas" />
        <UserDashboardCharts v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity" :loading="loadingCharts" :trend="trendData" :models="modelStats" @dateRangeChange="loadCharts" @granularityChange="loadCharts" />
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
          <div class="min-w-0 lg:col-span-2"><UserDashboardRecentUsage :range="recentRange" :data="recentUsage" :loading="loadingUsage" /></div>
          <div class="lg:col-span-1"><UserDashboardQuickActions /></div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'
import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'
import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

const { locale } = useI18n()
const authStore = useAuthStore()
const user = computed(() => authStore.user)
const stats = ref<UserStatsType | null>(null)
const loading = ref(false)
const loadingUsage = ref(false)
const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)

const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000)))
const endDate = ref(formatDateLocalInput(new Date()))
const granularity = ref<'day' | 'hour'>('day')

const lastUpdated = ref<Date | null>(null)
const loadFailed = ref(false)
const isRefreshing = computed(() => loading.value || loadingCharts.value || loadingUsage.value)
const isZh = computed(() => locale.value?.startsWith('zh'))
const greeting = computed(() => {
  const name = user.value?.username?.trim()
  if (isZh.value) return name ? '欢迎回来，' + name : '账户概览'
  return name ? 'Welcome back, ' + name : 'Account overview'
})
const updateLabel = computed(() => {
  const stamp = lastUpdated.value?.toLocaleString(isZh.value ? 'zh-CN' : 'en-US', {
    month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false
  })
  return (isZh.value ? '概览更新于 ' : 'Overview updated ') + stamp
})
const recentRange = ref('')
const loadStats = async () => {
  loading.value = true
  loadFailed.value = false
  try {
    await authStore.refreshUser()
    stats.value = await usageAPI.getDashboardStats()
    lastUpdated.value = new Date()
  } catch (error) {
    loadFailed.value = true
    console.error('Failed to load dashboard stats:', error)
  } finally {
    loading.value = false
  }
}
const loadCharts = async () => {
  loadingCharts.value = true
  try {
    const range = { start_date: startDate.value, end_date: endDate.value }
    const [trend, models] = await Promise.all([
      usageAPI.getDashboardTrend({ ...range, granularity: granularity.value }),
      usageAPI.getDashboardModels(range)
    ])
    trendData.value = trend.trend || []
    modelStats.value = models.models || []
  } catch (error) {
    console.error('Failed to load charts:', error)
  } finally {
    loadingCharts.value = false
  }
}

const loadRecent = async () => {
  loadingUsage.value = true
  try {
    const from = startDate.value
    const to = endDate.value
    const res = await usageAPI.getByDateRange(from, to)
    recentUsage.value = res.items.slice(0, 5)
    recentRange.value = from === to ? from : from + ' – ' + to
  } catch (error) {
    console.error('Failed to load recent usage:', error)
  } finally {
    loadingUsage.value = false
  }
}

const loadPlatformQuotas = async () => {
  try {
    const data = await getMyPlatformQuotas()
    platformQuotas.value = data.platform_quotas ?? []
  } catch (error) {
    console.warn('Failed to load platform quotas:', error)
    platformQuotas.value = []
  }
}

const refreshAll = () => {
  void loadStats()
  void loadCharts()
  void loadRecent()
  void loadPlatformQuotas()
}

onMounted(refreshAll)
</script>

<style scoped>
.dashboard-heading { display: flex; gap: 1rem; min-height: 3.6rem; }
.dashboard-heading h2 {
  color: var(--ui-ink);
  font-size: clamp(1.3rem, 2vw, 1.85rem);
  line-height: 1.3;
  font-weight: 650;
  letter-spacing: -.035em;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dashboard-heading time {
  display: block;
  color: var(--ui-muted);
  font-size: .77rem;
  margin-top: .3rem;
  font-variant-numeric: tabular-nums;
}
.dashboard-heading button { font-size: .8rem; }
@media (max-width: 639px) {
  .dashboard-heading { min-height: 3.1rem; gap: .5rem; }
  .dashboard-heading time { font-size: .72rem; }
}
</style>
