<template>
  <div class="space-y-5">
    <!-- Date Range Filter -->
    <div class="chart-bar">
      <div class="flex flex-col gap-3 sm:flex-row sm:flex-wrap sm:items-center">
        <div class="flex min-w-0 flex-col gap-2 sm:flex-row sm:items-center">
          <span class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('dashboard.timeRange') }}:</span>
          <DateRangePicker :start-date="startDate" :end-date="endDate" @update:startDate="$emit('update:startDate', $event)" @update:endDate="$emit('update:endDate', $event)" @change="$emit('dateRangeChange', $event)" />
        </div>
        <div class="flex items-center gap-2 sm:ml-auto">
          <span class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('dashboard.granularity') }}:</span>
          <div class="w-28">
            <Select :model-value="granularity" :options="[{value:'day', label:t('dashboard.day')}, {value:'hour', label:t('dashboard.hour')}]" @update:model-value="$emit('update:granularity', $event)" @change="$emit('granularityChange')" />
          </div>
        </div>
      </div>
    </div>

    <!-- Charts Grid -->
    <div class="grid grid-cols-1 gap-5 xl:grid-cols-2">
      <!-- Model Distribution Chart -->
      <div class="card model-card relative min-w-0 overflow-hidden p-4 sm:p-5">
        <div v-if="loading" class="absolute inset-0 z-10 flex items-center justify-center bg-white/50 backdrop-blur-sm dark:bg-dark-800/50">
          <LoadingSpinner size="md" />
        </div>
        <h3 class="mb-4 text-sm font-semibold text-gray-900 dark:text-white">{{ t('dashboard.modelDistribution') }}</h3>
        <div class="model-chart">
          <div class="model-ring">
            <template v-if="modelData">
              <Doughnut :data="modelData" :options="doughnutOptions" :aria-label="t('dashboard.modelDistribution')" />
              <div class="model-total">
                <strong>{{ formatTokens(modelTokens) }}</strong>
                <span>{{ t('dashboard.tokens') }}</span>
              </div>
            </template>
            <div v-else class="flex h-full items-center justify-center text-sm text-gray-500 dark:text-gray-400">{{ t('dashboard.noDataAvailable') }}</div>
          </div>
          <div class="model-table max-h-48 min-w-0 flex-1 overflow-auto" tabindex="0" role="region" :aria-label="t('dashboard.modelDistribution')">
            <table class="w-full text-xs">
              <thead>
                <tr class="text-gray-500 dark:text-gray-400">
                  <th class="pb-2 text-left">{{ t('dashboard.model') }}</th>
                  <th class="pb-2 text-right">{{ t('dashboard.requests') }}</th>
                  <th class="pb-2 text-right">{{ t('dashboard.tokens') }}</th>
                  <th class="pb-2 text-right">{{ t('dashboard.actual') }}</th>
                  <th class="pb-2 text-right">{{ t('dashboard.standard') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(model, index) in models" :key="model.model" class="border-t border-gray-100 dark:border-gray-700">
                  <td class="max-w-[100px] truncate py-1.5 font-medium text-gray-900 dark:text-white" :title="model.model"><i class="swatch" :style="{ backgroundColor: palette[index % palette.length] }" aria-hidden="true" />{{ model.model }}</td>
                  <td class="py-1.5 text-right text-gray-600 dark:text-gray-400">{{ formatNumber(model.requests) }}</td>
                  <td class="py-1.5 text-right text-gray-600 dark:text-gray-400">{{ formatTokens(model.total_tokens) }}</td>
                  <td class="py-1.5 text-right text-green-600 dark:text-green-400">${{ formatCost(model.actual_cost) }}</td>
                  <td class="py-1.5 text-right text-gray-400 dark:text-gray-500">${{ formatCost(model.cost) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- Token Usage Trend Chart -->
      <TokenUsageTrend :trend-data="trend" :loading="loading" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import Select from '@/components/common/Select.vue'
import { Doughnut } from 'vue-chartjs'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import type { TrendDataPoint, ModelStat } from '@/types'
import { formatCostFixed as formatCost, formatNumberLocaleString as formatNumber, formatTokensK as formatTokens } from '@/utils/format'
import { Chart as ChartJS, CategoryScale, LinearScale, PointElement, LineElement, ArcElement, Title, Tooltip, Legend, Filler } from 'chart.js'
ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, ArcElement, Title, Tooltip, Legend, Filler)

const props = defineProps<{ loading: boolean, startDate: string, endDate: string, granularity: string, trend: TrendDataPoint[], models: ModelStat[] }>()
defineEmits(['update:startDate', 'update:endDate', 'update:granularity', 'dateRangeChange', 'granularityChange'])
const { t } = useI18n()

const palette = ['#f75c2c', '#20817b', '#8799d1', '#e4ad45', '#9c7eba', '#58a179', '#df7796', '#6075a8']
const modelTokens = computed(() => props.models.reduce((sum, m) => sum + m.total_tokens, 0))
const modelData = computed(() => !modelTokens.value ? null : {
  labels: props.models.map((m: ModelStat) => m.model),
  datasets: [{
    data: props.models.map((m: ModelStat) => m.total_tokens),
    backgroundColor: palette,
    borderWidth: 0,
    spacing: 2,
    borderRadius: 3
  }]
})

const doughnutOptions = {
  responsive: true,
  cutout: '76%',
  maintainAspectRatio: false,
  plugins: {
    legend: { display: false },
    tooltip: {
      callbacks: {
        label: (context: any) => `${context.label}: ${formatTokens(context.parsed)} tokens`
      }
    }
  }
}
</script>

<style scoped>
.chart-bar {
  padding: .8rem 1rem;
  background: var(--ui-surface);
  border: 1px solid var(--ui-line);
  border-radius: .85rem;
}
.model-card { container-type: inline-size; }
.model-chart { display: flex; align-items: center; gap: 1.15rem; }
.model-ring { position: relative; width: clamp(8.25rem, 27cqw, 11rem); height: clamp(8.25rem, 27cqw, 11rem); flex: none; }
.model-total { position: absolute; inset: 0; display: grid; align-content: center; text-align: center; pointer-events: none; }
.model-total strong { color: var(--ui-ink); font-size: 1rem; font-weight: 650; letter-spacing: -.03em; }
.model-total span { color: var(--ui-muted); font-size: .7rem; }
.model-table { width: 100%; }
.model-table :is(th,td) { padding: .55rem .35rem; white-space: nowrap; }
.model-table :is(th,td:last-child) { color: var(--ui-muted); }
.model-table th { position: sticky; top: 0; z-index: 1; background: var(--ui-surface); font-weight: 500; }
.model-table tr:hover td { background: var(--ui-surface-muted); }
.model-table:focus-visible { outline: 2px solid var(--ui-link); outline-offset: -2px; }
.swatch { display: inline-block; width: .5rem; height: .5rem; border-radius: 2px; margin-inline-end: .4rem; }
@container (max-width: 510px) {
  .model-chart { flex-direction: column; }
  .model-table { flex: none; }
}
@media (max-width: 639px) {
  .chart-bar :deep(.date-picker-dropdown) { max-width: calc(100vw - 4rem); }
}
</style>
