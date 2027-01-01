<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { adminShopAPI } from '@/api/shop'
import { readUsdtRate, validUsdtRate } from '@/components/shop/usdtReference'

const emit = defineEmits<{ loaded: [value: string] }>()
const saved = ref<string | null>(null)
const draft = ref('')
const pending = ref(false)
const message = ref('')
const error = ref('')
const invalid = computed(() => draft.value !== '' && !validUsdtRate(draft.value))

function apply(value: string) {
  saved.value = draft.value = value
  emit('loaded', value)
}

async function load() {
  pending.value = true
  error.value = ''
  try {
    apply(await readUsdtRate())
  } catch {
    error.value = '未能读取参考价，请重试。'
  } finally {
    pending.value = false
  }
}

async function save() {
  if (pending.value || saved.value === null || saved.value === draft.value || invalid.value) return
  pending.value = true
  error.value = message.value = ''
  try {
    const { data } = await adminShopAPI.setA9Reference(draft.value)
    if (data.usdt_per_a9 !== '' && !validUsdtRate(data.usdt_per_a9)) throw new Error()
    apply(data.usdt_per_a9)
    message.value = data.usdt_per_a9 ? '已保存 · 1 A9 = ' + data.usdt_per_a9 + ' USDT' : '已隐藏 USDT 参考价'
  } catch {
    error.value = '未确认保存结果，请刷新核对。'
  } finally {
    pending.value = false
  }
}
onMounted(load)
</script>

<template>
  <form class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between" @submit.prevent="save">
    <div>
      <label for="a9-usdt-rate" class="text-sm font-semibold text-gray-900 dark:text-gray-100">USDT 参考单价</label>
      <p id="a9-usdt-note" class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
        按商品实际应付的 A9 数量折算。留空并保存可隐藏参考价，不影响扣款和历史订单。
      </p>
    </div>
    <div class="min-w-0 lg:w-[22rem] lg:shrink-0">
      <div class="flex flex-wrap items-center gap-2">
        <div class="flex h-11 min-w-0 flex-1 items-center gap-2 rounded-lg border border-gray-300 px-3 text-sm font-semibold tabular-nums focus-within:border-primary-500 focus-within:ring-2 focus-within:ring-primary-500/20 dark:border-dark-600">
          <span class="shrink-0">1 A9 =</span>
          <input id="a9-usdt-rate" v-model.trim="draft" type="text" inputmode="decimal" autocomplete="off"
            :placeholder="saved === null ? '待读取' : '未设置'" :disabled="saved === null || pending"
            aria-describedby="a9-usdt-note a9-usdt-status" :aria-invalid="invalid"
            class="min-w-0 flex-1 border-0 bg-transparent p-0 text-right text-base focus:ring-0"
            @input="error = message = ''">
          <span class="text-xs text-gray-500 dark:text-gray-400">USDT</span>
        </div>
        <button v-if="saved === null" class="btn-secondary h-11 rounded-lg px-3 text-sm" type="button" :disabled="pending" @click="load">重试</button>
        <button v-else type="submit" class="btn-primary h-11 rounded-lg px-3 text-sm"
          :disabled="pending || invalid || saved === draft">{{ pending ? '保存中' : saved && !draft ? '清空参考价' : '保存参考价' }}</button>
      </div>
      <p id="a9-usdt-status" class="mt-1 text-xs leading-5" aria-live="polite">
        <span v-if="invalid || error" class="text-red-600 dark:text-red-300">{{ invalid ? '请输入正数，最多 7 位整数和 12 位小数。' : error }}</span>
        <span v-else-if="message" class="text-emerald-700 dark:text-emerald-300">{{ message }}</span>
        <span v-else-if="saved !== null" class="text-gray-500 dark:text-gray-400">{{ saved ? '当前 1 A9 = ' + saved + ' USDT' : '当前仅显示 A9 数量' }}</span>
      </p>
    </div>
  </form>
</template>
