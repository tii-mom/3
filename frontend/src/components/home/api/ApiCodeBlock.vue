<script setup lang="ts">
import { computed } from 'vue'
import ApiCopyButton from './ApiCopyButton.vue'

const props = withDefaults(defineProps<{
  code: string
  label: string
  language?: 'bash' | 'json' | 'toml' | 'python'
  copyLabel?: string
}>(), {
  language: 'bash',
  copyLabel: '复制代码',
})

const languageLabel = computed(() => ({
  bash: 'bash',
  json: 'json',
  toml: 'toml',
  python: 'python',
})[props.language])
</script>

<template>
  <div class="api-codeblock">
    <div class="api-codeblock__head">
      <span class="api-codeblock__label">{{ label }}</span>
      <span class="api-codeblock__lang">{{ languageLabel }}</span>
      <ApiCopyButton :text="code" :label="copyLabel" variant="dark" hide-label />
    </div>
    <pre class="api-codeblock__pre" tabindex="0" :aria-label="`${label}代码示例`"><code>{{ code }}</code></pre>
  </div>
</template>
