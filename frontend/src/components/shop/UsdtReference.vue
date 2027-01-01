<script lang="ts">
import { computed, ref } from 'vue'
import { createSharedComposable, useEventListener, useIntervalFn } from '@vueuse/core'
import { readUsdtRate, usdtLabel } from './usdtReference'

// One refresh for all visible prices, disposed when the last price unmounts.
const useStorefrontRate = createSharedComposable(() => {
  const rate = ref('')
  let pending = false
  async function refresh() {
    if (pending || document.hidden) return
    pending = true
    try {
      rate.value = await readUsdtRate()
    } catch {
      rate.value = ''
    } finally {
      pending = false
    }
  }
  useIntervalFn(refresh, 60000, { immediateCallback: true })
  useEventListener(document, 'visibilitychange', refresh)
  return rate
})
</script>

<script setup lang="ts">
const props = defineProps<{ raw?: number; detail?: boolean }>()
const rate = useStorefrontRate()
const amount = computed(() => usdtLabel(props.raw, rate.value))
</script>

<template>
  <span v-if="amount" class="usdt-note" :title="'商家参考价 · 1 A9 = ' + rate + ' USDT · 实际支付 A9'" data-testid="usdt-reference">
    {{ amount }}<small v-if="detail"> · 仅供参考</small>
  </span>
</template>
<style scoped>
.usdt-note { font-variant-numeric: tabular-nums; font-size: 13px; font-weight: 500; line-height: 1.5; overflow-wrap: anywhere; }
.usdt-note small { font-size: 12px; }
</style>
