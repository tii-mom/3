<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { API_CAPABILITY_STRIP, API_PROTOCOL_TAGS } from '@/content/api-docs'
</script>

<template>
  <section class="api-advantage" aria-labelledby="api-advantage-title">
    <div class="api-wrap api-advantage__band">
      <div class="api-advantage__main">
        <div class="api-advantage__cell api-advantage__cell--accent">
          <p class="api-kicker">统一接入</p>
          <h2 id="api-advantage-title">一个 Key，<br class="api-desktop-only" />按任务选择合适模型</h2>
          <p>不改变现有 OpenAI / Claude 兼容工作流，按实际调用量计量；模型、协议和能力由你的控制台分组决定。</p>
          <RouterLink to="/docs#quickstart" class="api-link api-link--accent">
            查看接入文档
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
          </RouterLink>
        </div>
        <div class="api-advantage__cell">
          <p class="api-kicker">多协议与多能力</p>
          <h2>按你的工具选择接入方式</h2>
          <p>从对话、Responses 到 Claude Messages，同一份密钥体系，按需选用。</p>
          <ul class="api-tag-list" aria-label="接入协议与能力">
            <li v-for="tag in API_PROTOCOL_TAGS" :key="tag">{{ tag }}</li>
          </ul>
        </div>
      </div>

      <ul class="api-advantage__strip" aria-label="3API 接口能力">
        <li v-for="(capability, index) in API_CAPABILITY_STRIP" :key="capability.label" class="api-capability">
          <span class="api-capability__num" aria-hidden="true">{{ String(index + 1).padStart(2, '0') }}</span>
          <span>
            <strong>{{ capability.label }}</strong>
            <small>{{ capability.detail }}</small>
          </span>
        </li>
      </ul>
    </div>
  </section>
</template>
