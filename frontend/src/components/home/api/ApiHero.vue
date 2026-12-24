<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useAuthStore } from '@/stores'
import type { ApiClientGuide } from '@/content/api-docs'
import ApiCodeCard from './ApiCodeCard.vue'

const props = defineProps<{
  apiOrigin: string
  guides: ApiClientGuide[]
}>()

const auth = useAuthStore()
const controlTarget = computed(() => auth.isAuthenticated
  ? '/dashboard'
  : { path: '/login', query: { redirect: '/dashboard' } })
</script>

<template>
  <section class="api-hero">
    <div class="api-wrap api-hero__grid">
      <div class="api-hero__copy">
        <p class="api-eyebrow">
          <span class="api-eyebrow__dot" aria-hidden="true" />
          3API · AI API 接入与会员服务
        </p>
        <h1>一个 Key，<br />接入主流 AI 模型<span class="api-title-mark" aria-hidden="true" /></h1>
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
            <li v-for="guide in props.guides" :key="guide.id" class="api-app">
              <span class="api-app__mark" aria-hidden="true">{{ guide.monogram }}</span>
              <span>{{ guide.name }}</span>
            </li>
          </ul>
        </div>
      </div>

      <div class="api-hero__demo">
        <ApiCodeCard :api-origin="apiOrigin" />
      </div>
    </div>
  </section>
</template>
