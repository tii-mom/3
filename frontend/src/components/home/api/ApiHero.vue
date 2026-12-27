<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useAuthStore } from '@/stores'
import type { ApiClientGuide } from '@/content/api-docs'
import { usePointerSpotlight } from '@/composables/usePointerSpotlight'
import ApiGatewayModel from './ApiGatewayModel.vue'
import ApiCopyButton from './ApiCopyButton.vue'
import ApiCodeCard from './ApiCodeCard.vue'

const props = defineProps<{
  apiOrigin: string
  guides: ApiClientGuide[]
}>()

const emit = defineEmits<{ guide: [id: string] }>()
const showCode = ref(false)
const auth = useAuthStore()
const { updateSpotlight, resetSpotlight } = usePointerSpotlight()
const controlTarget = computed(() => auth.isAuthenticated
  ? '/dashboard'
  : { path: '/login', query: { redirect: '/dashboard' } })
</script>

<template>
  <section class="api-hero" @pointermove="updateSpotlight" @pointerleave="resetSpotlight">
    <div class="api-hero__ambient" aria-hidden="true">
      <span class="api-hero__spotlight" />
    </div>
    <div class="api-wrap api-hero__grid">
      <div class="api-hero__copy">
        <div class="api-hero__badges">
          <span class="api-hero__edition">API GATEWAY</span>
          <p class="api-kicker api-hero__eyebrow">AI 接入与会员服务</p>
        </div>
        <h1>一个 Key，<br />接入主流 <span class="api-hero__accent">AI 模型</span></h1>
        <p class="api-hero__desc">
          通过统一的 API 调用模型，按量计费。需要 ChatGPT 或 Claude 会员？<a href="#shop">浏览会员套餐</a>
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

        <div class="api-origin">
          <span>Base URL</span>
          <code>{{ apiOrigin }}</code>
          <ApiCopyButton :text="apiOrigin" label="复制 Base URL" hide-label />
        </div>
      </div>
      <div class="api-hero__demo">
        <div class="api-demo-select" role="group" aria-label="选择展示内容">
          <button type="button" :aria-pressed="!showCode" @click="showCode = false">
            <svg viewBox="0 0 20 20" aria-hidden="true"><path d="m2 6 8-4 8 4-8 4zM2 10l8 4 8-4M2 14l8 4 8-4"/></svg>
            网关示意
          </button>
          <button type="button" :aria-pressed="showCode" @click="showCode = true">
            <svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 5-4 5 4 5m10-10 4 5-4 5M12 3 8 17"/></svg>
            调用示例
          </button>
        </div>
        <ApiGatewayModel v-if="!showCode" />
        <ApiCodeCard v-else :api-origin="apiOrigin" />
      </div>
      <div class="api-apps">
        <p class="api-apps__label">选择客户端，查看接入步骤</p>
        <ul class="api-apps__grid" aria-label="常用客户端与 SDK">
          <li
            v-for="(guide, index) in props.guides"
            :key="guide.id"
            class="api-app"
            :style="{ '--api-delay': `${360 + index * 45}ms` }"
          >
            <button type="button" :aria-label="`查看 ${guide.name} 接入步骤`" @click="emit('guide', guide.id)">
              <span class="api-app__mark" aria-hidden="true">{{ guide.monogram }}</span>
              <span>{{ guide.name }}</span>
            </button>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>
