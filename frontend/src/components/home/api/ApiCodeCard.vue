<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { openAiBaseUrl, PLACEHOLDER_API_KEY, PLACEHOLDER_MODEL } from '@/content/api-docs'
import ApiCodeBlock from './ApiCodeBlock.vue'
import ApiCopyButton from './ApiCopyButton.vue'

const props = defineProps<{ apiOrigin: string }>()

const tabs = [
  { id: 'chat', label: 'Chat Completions', path: '/v1/chat/completions' },
  { id: 'responses', label: 'Responses', path: '/v1/responses' },
] as const
type SampleMode = (typeof tabs)[number]['id']

const active = ref<SampleMode>('chat')
const openAiBase = computed(() => openAiBaseUrl(props.apiOrigin))
const currentTab = computed(() => tabs.find((tab) => tab.id === active.value) || tabs[0])
const endpoint = computed(() => `${openAiBase.value}${currentTab.value.path.replace(/^\/v1/, '')}`)

const request = computed(() => {
  if (active.value === 'responses') {
    return [
      `curl -X POST "${openAiBase.value}/responses" \\`,
      `  -H "Authorization: Bearer ${PLACEHOLDER_API_KEY}" \\`,
      '  -H "Content-Type: application/json" \\',
      '  -d \'{',
      `    "model": "${PLACEHOLDER_MODEL}",`,
      '    "input": "Hello!"',
      '  }\'',
    ].join('\n')
  }
  return [
    `curl -X POST "${openAiBase.value}/chat/completions" \\`,
    `  -H "Authorization: Bearer ${PLACEHOLDER_API_KEY}" \\`,
    '  -H "Content-Type: application/json" \\',
    '  -d \'{',
    `    "model": "${PLACEHOLDER_MODEL}",`,
    '    "messages": [{ "role": "user", "content": "Hello!" }]',
    '  }\'',
  ].join('\n')
})

const response = computed(() => {
  if (active.value === 'responses') {
    return [
      '{',
      '  "object": "response",',
      '  "status": "completed"',
      '}',
    ].join('\n')
  }
  return [
    '{',
    '  "choices": [{',
    '    "message": { "role": "assistant", "content": "Hello!" }',
    '  }]',
    '}',
  ].join('\n')
})

function onTabKeydown(event: KeyboardEvent) {
  let nextIndex: number | null = null
  const index = tabs.findIndex((tab) => tab.id === active.value)
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') nextIndex = (index + 1) % tabs.length
  if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') nextIndex = (index - 1 + tabs.length) % tabs.length
  if (event.key === 'Home') nextIndex = 0
  if (event.key === 'End') nextIndex = tabs.length - 1
  if (nextIndex === null) return
  event.preventDefault()
  active.value = tabs[nextIndex].id
  nextTick(() => document.getElementById(`api-sample-tab-${tabs[nextIndex].id}`)?.focus())
}
</script>

<template>
  <div class="api-code-card" role="region" aria-label="3API API 调用示例">
    <div class="api-code-card__top">
      <span class="api-code-card__brand"><img src="/logo.svg" alt="" width="21" height="21" />3API</span>
      <span class="api-code-card__status"><i aria-hidden="true" /> 兼容 OpenAI / Claude</span>
    </div>

    <div class="api-code-card__tabs" role="tablist" aria-label="选择 API 调用方式">
      <button
        v-for="tab in tabs"
        :id="`api-sample-tab-${tab.id}`"
        :key="tab.id"
        type="button"
        role="tab"
        class="api-code-card__tab"
        :class="{ 'is-active': active === tab.id }"
        :aria-selected="active === tab.id"
        aria-controls="api-sample-panel"
        :tabindex="active === tab.id ? 0 : -1"
        @click="active = tab.id"
        @keydown="onTabKeydown"
      >
        {{ tab.label }}
      </button>
    </div>

    <div id="api-sample-panel" role="tabpanel" :aria-labelledby="`api-sample-tab-${active}`">
      <div :key="active" class="api-code-card__content">
        <div class="api-code-card__endpoint">
          <span class="api-method">POST</span>
          <code>{{ currentTab.path }}</code>
          <ApiCopyButton :text="endpoint" label="复制完整端点" hide-label />
        </div>
        <div class="api-code-card__body">
          <ApiCodeBlock :label="`POST ${currentTab.path}`" :code="request" language="bash" copy-label="复制请求示例" />
          <ApiCodeBlock label="响应示例" :code="response" language="json" copy-label="复制响应示例" />
        </div>
      </div>
    </div>

    <p class="api-code-card__note">
      占位符 <code>YOUR_API_KEY</code> / <code>YOUR_MODEL_ID</code> 需替换；模型以你的控制台可用列表为准。
    </p>
  </div>
</template>
