<script setup lang="ts">
import { computed, ref } from 'vue'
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

const clients = ref<InstanceType<typeof ApiClientTabs> | null>(null)
const appStore = useAppStore()
const apiOrigin = computed(() => normalizeApiOrigin(appStore.apiBaseUrl))
const guides = computed(() => buildApiClientGuides(apiOrigin.value))
</script>

<template>
  <div id="api" class="api-landing">
    <ApiScrollProgress />
    <ApiHero :api-origin="apiOrigin" :guides="guides" @guide="clients?.openGuide($event)" />
    <ApiAdvantageBand />
    <ApiQuickStart />
    <ApiClientTabs ref="clients" :guides="guides" />
    <ApiClosingCta :api-origin="apiOrigin" />
  </div>
</template>
