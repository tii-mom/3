<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { getReference, usdLabel } from './usdReference'

const props = defineProps<{ minor: number; detail?: boolean }>()
const quote = ref<Awaited<ReturnType<typeof getReference>>>(null)
const now = ref(Date.now())
const amount = computed(() => usdLabel(props.minor, quote.value, now.value))
const source = computed(() => '按商品报价折算 · ECB ' + quote.value?.date + ' · 不参与结算')
let timer: ReturnType<typeof setInterval> | undefined
async function update() {
  now.value = Date.now()
  quote.value = await getReference().catch(() => null)
}
onMounted(() => {
  void update()
  timer = setInterval(update, 60000)
})
onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <span v-if="amount" class="usd-note" :title="source" data-testid="usd-reference">
    {{ amount }}<small v-if="detail"> · 商品参考价 · ECB {{ quote?.date }}</small>
  </span>
</template>
<style scoped>
.usd-note { font-variant-numeric: tabular-nums; font-size: 13px; font-weight: 500; line-height: 1.5; overflow-wrap: anywhere; }
.usd-note small { font-size: 11px; }
</style>
