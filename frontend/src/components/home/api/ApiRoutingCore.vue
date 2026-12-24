<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { API_ROUTING_PROTOCOLS } from '@/content/api-docs'

type ProtocolId = (typeof API_ROUTING_PROTOCOLS)[number]['id']

const protocols = API_ROUTING_PROTOCOLS
const activeId = ref<ProtocolId>('chat')
const activeProtocol = computed(() => protocols.find((item) => item.id === activeId.value) || protocols[0])
const activeTabId = computed(() => `api-route-tab-${activeProtocol.value.id}`)

const wirePaths: Record<ProtocolId, string> = {
  chat: 'M 122 38 C 180 38, 204 95, 236 95',
  responses: 'M 438 38 C 380 38, 356 95, 324 95',
  claude: 'M 122 152 C 180 152, 204 95, 236 95',
  image: 'M 438 152 C 380 152, 356 95, 324 95',
}

function selectProtocol(id: ProtocolId) {
  activeId.value = id
}

function onTabKeydown(event: KeyboardEvent, index: number) {
  let next = index
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (index + 1) % protocols.length
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (index - 1 + protocols.length) % protocols.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = protocols.length - 1
  else return
  event.preventDefault()
  const protocol = protocols[next]
  activeId.value = protocol.id
  nextTick(() => document.getElementById(`api-route-tab-${protocol.id}`)?.focus())
}
</script>

<template>
  <div class="api-router-ui">
    <div class="api-router-ui__top">
      <span class="api-router-ui__live"><i aria-hidden="true" />ROUTING MAP</span>
      <span>选择协议查看端点</span>
    </div>

    <div class="api-router-ui__graph">
      <svg class="api-router-ui__wires" viewBox="0 0 560 190" preserveAspectRatio="none" aria-hidden="true" focusable="false">
        <template v-for="protocol in protocols" :key="protocol.id">
          <path
            class="api-router-wire"
            :class="{ 'is-active': activeId === protocol.id }"
            :d="wirePaths[protocol.id]"
          />
          <path
            class="api-router-pulse"
            :class="[`api-router-pulse--${protocol.id}`, { 'is-active': activeId === protocol.id }]"
            :d="wirePaths[protocol.id]"
            pathLength="100"
          />
        </template>
      </svg>

      <div class="api-router-hub" aria-hidden="true">
        <span class="api-router-hub__ring" />
        <span class="api-router-hub__mark">
          <img src="/logo.svg" width="24" height="24" alt="" />
        </span>
        <strong>3API</strong>
        <small>GATEWAY</small>
      </div>

      <div class="api-router-nodes" role="tablist" aria-label="API 协议路由">
        <button
          v-for="(protocol, index) in protocols"
          :id="`api-route-tab-${protocol.id}`"
          :key="protocol.id"
          type="button"
          role="tab"
          class="api-router-node"
          :class="[`api-router-node--${protocol.id}`, { 'is-active': activeId === protocol.id }]"
          :aria-selected="activeId === protocol.id"
          aria-controls="api-router-output"
          :tabindex="activeId === protocol.id ? 0 : -1"
          @click="selectProtocol(protocol.id)"
          @keydown="onTabKeydown($event, index)"
        >
          <span class="api-router-node__idx" aria-hidden="true">{{ String(index + 1).padStart(2, '0') }}</span>
          <span class="api-router-node__text">
            <b>{{ protocol.label }}</b>
            <small>{{ protocol.caption }}</small>
          </span>
        </button>
      </div>
    </div>

    <div
      id="api-router-output"
      class="api-router-ui__output"
      role="tabpanel"
      :aria-labelledby="activeTabId"
      aria-live="polite"
    >
      <span class="api-method">POST</span>
      <code>{{ activeProtocol.endpoint }}</code>
      <span class="api-router-ui__hint">按分组开放</span>
    </div>
    <p class="api-router-ui__note">路由示意；具体协议与能力以当前控制台分组为准。</p>
  </div>
</template>
