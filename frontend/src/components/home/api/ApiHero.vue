<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useAuthStore } from '@/stores'
import type { ApiClientGuide } from '@/content/api-docs'
import { usePointerSpotlight } from '@/composables/usePointerSpotlight'
import ApiCodeCard from './ApiCodeCard.vue'

const props = defineProps<{
  apiOrigin: string
  guides: ApiClientGuide[]
}>()

const auth = useAuthStore()
const { updateSpotlight, resetSpotlight } = usePointerSpotlight()
const controlTarget = computed(() => auth.isAuthenticated
  ? '/dashboard'
  : { path: '/login', query: { redirect: '/dashboard' } })
</script>

<template>
  <section class="api-hero" @pointermove="updateSpotlight" @pointerleave="resetSpotlight">
    <div class="api-hero__ambient" aria-hidden="true">
      <span class="api-hero__glow api-hero__glow--warm" />
      <span class="api-hero__glow api-hero__glow--ember" />
      <span class="api-hero__spotlight" />
    </div>
    <div class="api-wrap api-hero__grid">
      <div class="api-hero__copy">
        <div class="api-hero__badges">
          <span class="api-live-pill"><i aria-hidden="true" />API GATEWAY</span>
          <p class="api-kicker api-hero__eyebrow">3API · AI API 接入与会员服务</p>
        </div>
        <h1>
          一个 Key，<br />接入主流
          <span class="api-hero__accent">
            AI 模型
            <svg class="api-hero__scribble" viewBox="0 0 280 24" preserveAspectRatio="none" aria-hidden="true" focusable="false">
              <path pathLength="1" d="M5 15 C 62 5, 125 6, 196 12 C 225 15, 250 12, 275 7" />
            </svg>
          </span>
        </h1>
        <p class="api-hero__desc">
          统一 API 入口，按量使用；ChatGPT / Claude 会员代充、成品号与 API 服务，也能在 3API 一站完成。
        </p>
        <div class="api-hero__actions">
          <RouterLink class="api-btn api-btn--primary" :to="controlTarget">
            进入控制台
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
          </RouterLink>
          <RouterLink class="api-btn api-btn--secondary" to="/docs">
            查看接入文档
            <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 4h10a4 4 0 0 1 4 4v12H9a4 4 0 0 1-4-4V4zM9 20a4 4 0 0 1 4-4h6" /></svg>
          </RouterLink>
        </div>

        <div class="api-apps">
          <p class="api-apps__label">常用客户端与 SDK</p>
          <ul class="api-apps__grid" aria-label="可接入的常用客户端与 SDK">
            <li
              v-for="(guide, index) in props.guides"
              :key="guide.id"
              class="api-app"
              :style="{ '--api-delay': `${360 + index * 45}ms` }"
            >
              <span class="api-app__mark" aria-hidden="true">{{ guide.monogram }}</span>
              <span>{{ guide.name }}</span>
            </li>
          </ul>
        </div>
      </div>

      <div class="api-hero__demo">
        <div class="api-hero__demo-tag api-hero__demo-tag--top" aria-hidden="true">
          <span>UNIFIED API</span><b>01</b>
        </div>
        <div class="api-hero__demo-tag api-hero__demo-tag--bottom" aria-hidden="true">
          <span>BASE URL</span><code>{{ apiOrigin }}</code>
        </div>
        <ApiCodeCard :api-origin="apiOrigin" />
      </div>
    </div>
  </section>
</template>
