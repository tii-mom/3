<template>
  <div>
    <div class="mb-2 block text-sm font-medium text-gray-700 dark:text-gray-300">
      {{ t('payment.paymentMethod') }}
    </div>
    <div role="group" :aria-label="t('payment.paymentMethod')" class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,144px),1fr))] gap-2">
      <button
        v-for="method in sortedMethods"
        :key="method.type"
        type="button"
        :data-method="method.type"
        :disabled="locked || !method.available"
        :aria-pressed="selected === method.type"
        :class="[
          'flex min-h-14 min-w-0 items-center gap-2 rounded-xl border px-3 py-2 text-left transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-500',
          !method.available
            ? 'cursor-not-allowed border-gray-200 bg-gray-50 opacity-50 dark:border-dark-700 dark:bg-dark-800/50'
            : selected === method.type
              ? methodSelectedClass(method.type)
              : 'border-gray-300 bg-white text-gray-700 hover:border-gray-400 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200 dark:hover:border-dark-500',
        ]"
        @click="method.available && emit('select', method.type)"
      >
        <PaymentMethodMark :type="method.type" class="h-6 w-6" />
        <span class="min-w-0 flex-1 [overflow-wrap:anywhere]">
          <span class="block text-sm font-semibold leading-5">{{ methodLabel(method) }}</span>
          <span v-if="method.type === 'a9'" class="block text-xs text-gray-600 dark:text-gray-300">{{ t('payment.tonWallet') }}</span>
          <span v-if="method.fee_rate > 0" class="block text-xs tabular-nums text-gray-600 dark:text-gray-300">
            {{ t('payment.fee') }} {{ method.fee_rate }}%
          </span>
        </span>
        <span aria-hidden="true" class="grid h-4 w-4 shrink-0 place-items-center rounded-full border"
          :class="selected === method.type ? 'border-transparent bg-gray-900 text-white dark:bg-white dark:text-gray-900' : 'border-gray-300 dark:border-gray-500'">
          <svg v-if="selected === method.type" class="h-3 w-3" viewBox="0 0 16 16" fill="none">
            <path d="m3 8 3 3 7-7" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { METHOD_ORDER, isBuiltInAlipayMethod, isBuiltInWxpayMethod } from './providerConfig'
import PaymentMethodMark from './PaymentMethodMark.vue'

export interface PaymentMethodOption {
  type: string
  display_name?: string
  fee_rate: number
  available: boolean
}

const props = defineProps<{
  methods: PaymentMethodOption[]
  selected: string
  locked?: boolean
}>()

const emit = defineEmits<{
  select: [type: string]
}>()

const { t } = useI18n()

const sortedMethods = computed(() => {
  const order: readonly string[] = METHOD_ORDER
  return [...props.methods].sort((a, b) => {
    const ai = order.indexOf(a.type)
    const bi = order.indexOf(b.type)
    return (ai === -1 ? 999 : ai) - (bi === -1 ? 999 : bi)
  })
})

function methodLabel(method: PaymentMethodOption): string {
  if (method.type === 'a9') return method.display_name || t('payment.a9Token')
  return method.display_name || t(`payment.methods.${method.type}`, method.type)
}

function methodSelectedClass(type: string): string {
  if (isBuiltInAlipayMethod(type)) return 'border-[#02A9F1] bg-blue-50 text-gray-900 shadow-sm dark:bg-blue-950 dark:text-gray-100'
  if (isBuiltInWxpayMethod(type)) return 'border-[#09BB07] bg-green-50 text-gray-900 shadow-sm dark:bg-green-950 dark:text-gray-100'
  if (type === 'a9') return 'border-[#D85A28] bg-orange-50 text-gray-900 shadow-sm dark:border-[#FF8E3C] dark:bg-orange-950 dark:text-gray-100'
  if (type === 'stripe') return 'border-[#676BE5] bg-indigo-50 text-gray-900 shadow-sm dark:bg-indigo-950 dark:text-gray-100'
  if (type === 'airwallex') return 'border-[#FF6B3D] bg-orange-50 text-gray-900 shadow-sm dark:border-[#FF8E3C] dark:bg-orange-950 dark:text-gray-100'
  return 'border-primary-500 bg-primary-50 text-gray-900 shadow-sm dark:bg-primary-950 dark:text-gray-100'
}
</script>
