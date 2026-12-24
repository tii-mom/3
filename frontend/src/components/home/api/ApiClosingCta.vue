<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useAuthStore } from '@/stores'
import { usePointerSpotlight } from '@/composables/usePointerSpotlight'
import ApiCopyButton from './ApiCopyButton.vue'

const props = defineProps<{ apiOrigin: string }>()
const auth = useAuthStore()
const { updateSpotlight, resetSpotlight } = usePointerSpotlight()
const controlTarget = computed<RouteLocationRaw>(() => auth.isAuthenticated
  ? '/dashboard'
  : { path: '/login', query: { redirect: '/dashboard' } })
</script>

<template>
  <section
    id="api-start"
    class="api-cta"
    aria-labelledby="api-cta-title"
    @pointermove="updateSpotlight"
    @pointerleave="resetSpotlight"
  >
    <div class="api-cta__backdrop" aria-hidden="true">
      <span class="api-cta__ring api-cta__ring--outer" />
      <span class="api-cta__ring api-cta__ring--middle" />
      <span class="api-cta__ring api-cta__ring--inner" />
      <span class="api-cta__spotlight" />
    </div>
    <div class="api-wrap api-cta__in">
      <p class="api-cta__kicker"><i class="api-cta__pulse" aria-hidden="true" />3API · API ACCESS</p>
      <h2 id="api-cta-title">准备好让 AI 接入更简单了吗？</h2>
      <p class="api-cta__desc">创建一个 API Key，把模型接入你的开发工具、工作流或应用。</p>
      <div class="api-cta__actions">
        <RouterLink :to="controlTarget" class="api-btn api-btn--accent">
          进入控制台
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
        </RouterLink>
        <RouterLink to="/docs" class="api-btn api-btn--outline-dark">查看接入文档</RouterLink>
      </div>
      <div class="api-cta__base">
        <span>API Base URL</span>
        <code>{{ props.apiOrigin }}</code>
        <ApiCopyButton :text="props.apiOrigin" label="复制 API Base URL" variant="dark" />
      </div>
    </div>
  </section>
</template>
