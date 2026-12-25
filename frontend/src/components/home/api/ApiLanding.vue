<script setup lang="ts">
import { computed } from 'vue'
import { useAppStore } from '@/stores/app'
import { buildApiClientGuides, normalizeApiOrigin } from '@/content/api-docs'
import '@/styles/api-landing.css'
import '@/styles/api-motion.css'
import ApiHero from './ApiHero.vue'
import ApiAdvantageBand from './ApiAdvantageBand.vue'
import ApiQuickStart from './ApiQuickStart.vue'
import ApiClientTabs from './ApiClientTabs.vue'
import ApiClosingCta from './ApiClosingCta.vue'
import ApiScrollProgress from './ApiScrollProgress.vue'

const appStore = useAppStore()
const apiOrigin = computed(() => normalizeApiOrigin(appStore.apiBaseUrl))
const guides = computed(() => buildApiClientGuides(apiOrigin.value))
</script>

<template>
  <div id="api" class="api-landing">
    <ApiScrollProgress />
    <ApiHero :api-origin="apiOrigin" :guides="guides" />
    <ApiAdvantageBand />
    <ApiQuickStart />
    <ApiClientTabs :guides="guides" />
    <ApiClosingCta :api-origin="apiOrigin" />
  </div>
</template>
