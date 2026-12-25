<script setup lang="ts">
import { useClipboard } from '@/composables/useClipboard'

const props = withDefaults(defineProps<{
  text: string
  label?: string
  variant?: 'light' | 'dark'
  hideLabel?: boolean
}>(), {
  label: '复制',
  variant: 'light',
  hideLabel: false,
})

const { copied, copyToClipboard } = useClipboard()
</script>

<template>
  <button
    type="button"
    class="api-copy"
    :class="[`api-copy--${variant}`, { 'api-copy--icon': hideLabel, 'is-copied': copied }]"
    :aria-label="copied ? `${label}：已复制` : label"
    :title="copied ? '已复制' : label"
    @click="copyToClipboard(props.text, `${props.label}已复制`)"
  >
    <svg v-if="!copied" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <rect x="8" y="8" width="12" height="12" rx="2" />
      <path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" />
    </svg>
    <svg v-else width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <path d="M5 12.5l4.2 4.2L19 7" />
    </svg>
    <span v-if="!hideLabel">{{ copied ? '已复制' : label }}</span>
  </button>
</template>
