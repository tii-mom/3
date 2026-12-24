<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useAuthStore } from '@/stores'
import type { ApiClientGuide } from '@/content/api-docs'
import ApiCodeBlock from './ApiCodeBlock.vue'
import ApiCopyButton from './ApiCopyButton.vue'

const props = defineProps<{ guide: ApiClientGuide }>()
const auth = useAuthStore()
const keyTarget = computed<RouteLocationRaw>(() => auth.isAuthenticated
  ? '/keys'
  : { path: '/login', query: { redirect: '/keys' } })
</script>

<template>
  <article :id="`client-${props.guide.id}`" class="docs-guide">
    <header class="docs-guide__head">
      <span class="docs-guide__mark" aria-hidden="true">{{ props.guide.monogram }}</span>
      <div>
        <p class="docs-kicker">CLIENT GUIDE</p>
        <h3>{{ props.guide.name }}</h3>
      </div>
      <span class="docs-protocol">{{ props.guide.protocol }}</span>
    </header>

    <p class="docs-guide__summary">{{ props.guide.summary }}</p>

    <div class="docs-guide__endpoint">
      <span>{{ props.guide.baseLabel }}</span>
      <code>{{ props.guide.baseUrl }}</code>
      <ApiCopyButton
        v-if="props.guide.baseCopyable"
        :text="props.guide.baseUrl"
        :label="`复制 ${props.guide.baseLabel}`"
        hide-label
      />
    </div>

    <p class="docs-guide__model"><strong>模型</strong>{{ props.guide.modelHint }}</p>

    <ol class="docs-guide__steps">
      <li v-for="(step, index) in props.guide.steps" :key="index">{{ step }}</li>
    </ol>

    <div v-if="props.guide.snippets.length" class="docs-guide__snippets">
      <ApiCodeBlock
        v-for="snippet in props.guide.snippets"
        :key="snippet.id"
        :label="snippet.label"
        :language="snippet.language"
        :code="snippet.code"
        :copy-label="`复制 ${snippet.label}`"
      />
    </div>

    <footer class="docs-guide__footer">
      <RouterLink :to="keyTarget" class="api-btn api-btn--primary docs-guide__key">
        {{ auth.isAuthenticated ? '管理 API 密钥' : '登录并创建 API Key' }}
      </RouterLink>
      <RouterLink to="/#clients" class="api-link">
        返回客户端总览
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
      </RouterLink>
    </footer>
  </article>
</template>
