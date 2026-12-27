<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useAuthStore } from '@/stores'
import type { ApiClientGuide } from '@/content/api-docs'
import ApiCopyButton from './ApiCopyButton.vue'

const props = defineProps<{ guides: ApiClientGuide[] }>()
const auth = useAuthStore()
const activeId = ref(props.guides[0]?.id || '')
const activeGuide = computed(() => props.guides.find((guide) => guide.id === activeId.value) || props.guides[0])
const activeIndex = computed(() => Math.max(0, props.guides.findIndex((guide) => guide.id === activeId.value)))
const counterLabel = computed(() => `${String(activeIndex.value + 1).padStart(2, '0')} / ${String(props.guides.length).padStart(2, '0')}`)
const previousGuide = computed(() => props.guides[(activeIndex.value - 1 + props.guides.length) % props.guides.length])
const nextGuide = computed(() => props.guides[(activeIndex.value + 1) % props.guides.length])
const keyTarget = computed<RouteLocationRaw>(() => auth.isAuthenticated
  ? '/keys'
  : { path: '/login', query: { redirect: '/keys' } })

function onTabKeydown(event: KeyboardEvent, index: number) {
  let next = index
  if (event.key === 'ArrowRight' || event.key === 'ArrowDown') next = (index + 1) % props.guides.length
  else if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') next = (index - 1 + props.guides.length) % props.guides.length
  else if (event.key === 'Home') next = 0
  else if (event.key === 'End') next = props.guides.length - 1
  else return
  event.preventDefault()
  const selectedGuide = props.guides[next]
  activeId.value = selectedGuide.id
  nextTick(() => document.getElementById(`api-client-tab-${selectedGuide.id}`)?.focus())
}

function openGuide(id: string) {
  if (!props.guides.some((guide) => guide.id === id)) return
  activeId.value = id
  void nextTick(() => {
    const tab = document.getElementById(`api-client-tab-${id}`)
    tab?.focus({ preventScroll: true })
    tab?.scrollIntoView({ block: 'center', inline: 'nearest' })
  })
}
defineExpose({ openGuide })

function stepGuide(delta: number) {
  if (!props.guides.length) return
  const next = (activeIndex.value + delta + props.guides.length) % props.guides.length
  activeId.value = props.guides[next].id
}
</script>

<template>
  <section id="clients" class="api-clients" aria-labelledby="api-clients-title">
    <div class="api-wrap">
      <header class="api-section-head">
        <div>
          <p class="api-kicker">CLIENT SETUP</p>
          <h2 id="api-clients-title">客户端接入</h2>
        </div>
        <p class="api-section-head__note">选择你正在使用的工具，查看对应配置要点</p>
      </header>

      <div v-if="activeGuide" class="api-clients__layout">
        <div class="api-client-list" role="tablist" aria-label="客户端列表" aria-orientation="vertical">
          <button
            v-for="(guide, index) in props.guides"
            :id="`api-client-tab-${guide.id}`"
            :key="guide.id"
            type="button"
            role="tab"
            class="api-client-tab"
            :class="{ 'is-active': activeId === guide.id }"
            :aria-selected="activeId === guide.id"
            aria-controls="api-client-panel"
            :tabindex="activeId === guide.id ? 0 : -1"
            @click="activeId = guide.id"
            @keydown="onTabKeydown($event, index)"
          >
            <span class="api-client-tab__mark" aria-hidden="true">{{ guide.monogram }}</span>
            <span>{{ guide.name }}</span>
          </button>
        </div>

        <article
          id="api-client-panel"
          class="api-client-panel"
          role="tabpanel"
          :aria-labelledby="`api-client-tab-${activeGuide.id}`"
          tabindex="0"
        >
          <div :key="activeGuide.id" class="api-client-panel__content">
            <header class="api-client-panel__head">
              <div>
                <p class="api-kicker">CLIENT GUIDE</p>
                <h3>{{ activeGuide.name }}</h3>
              </div>
              <div class="api-client-panel__tools">
                <span class="api-protocol-badge">{{ activeGuide.protocol }}</span>
                <span class="api-client-counter" aria-hidden="true">{{ counterLabel }}</span>
                <span class="api-client-pager">
                  <button
                    id="api-client-prev"
                    type="button"
                    class="api-client-pager__btn"
                    :aria-label="`上一个客户端：${previousGuide?.name || ''}`"
                    @click="stepGuide(-1)"
                  >
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M15 5l-7 7 7 7" /></svg>
                  </button>
                  <button
                    id="api-client-next"
                    type="button"
                    class="api-client-pager__btn"
                    :aria-label="`下一个客户端：${nextGuide?.name || ''}`"
                    @click="stepGuide(1)"
                  >
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 5l7 7-7 7" /></svg>
                  </button>
                </span>
              </div>
            </header>
            <p class="api-client-panel__summary">{{ activeGuide.summary }}</p>
            <dl class="api-client-meta">
              <div class="api-client-meta__row">
                <dt>{{ activeGuide.baseLabel }}</dt>
                <dd>
                  <code>{{ activeGuide.baseUrl }}</code>
                  <ApiCopyButton
                    v-if="activeGuide.baseCopyable"
                    :text="activeGuide.baseUrl"
                    :label="`复制 ${activeGuide.baseLabel}`"
                    hide-label
                  />
                </dd>
              </div>
              <div class="api-client-meta__row">
                <dt>模型</dt>
                <dd><code>YOUR_MODEL_ID</code><span class="api-client-meta__hint">{{ activeGuide.modelHint }}</span></dd>
              </div>
            </dl>
            <ol class="api-client-steps">
              <li v-for="(step, index) in activeGuide.steps" :key="index">{{ step }}</li>
            </ol>
            <footer class="api-client-panel__foot">
              <RouterLink :to="`/docs#client-${activeGuide.id}`" class="api-link">
                查看完整接入文档
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
              </RouterLink>
              <RouterLink :to="keyTarget" class="api-link api-link--accent">
                获取 API Key
              </RouterLink>
            </footer>
          </div>
        </article>
      </div>
    </div>
  </section>
</template>
