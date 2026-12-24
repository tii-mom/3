<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useAuthStore } from '@/stores'
import { API_QUICKSTART } from '@/content/api-docs'

const auth = useAuthStore()

function stepTarget(step: (typeof API_QUICKSTART)[number]): RouteLocationRaw {
  if (step.requiresAuth && !auth.isAuthenticated) {
    return { path: '/login', query: { redirect: step.to } }
  }
  const [path, hash] = step.to.split('#')
  return hash ? { path, hash: `#${hash}` } : path
}

const totalSteps = computed(() => API_QUICKSTART.length)
</script>

<template>
  <section id="quickstart" class="api-quickstart" aria-labelledby="api-quickstart-title">
    <div class="api-wrap">
      <header class="api-section-head">
        <div>
          <p class="api-kicker">QUICKSTART</p>
          <h2 id="api-quickstart-title">三步快速上手</h2>
        </div>
        <p class="api-section-head__note">{{ totalSteps }} 步完成从密钥到可用的接入</p>
      </header>
      <div class="api-steps">
        <RouterLink
          v-for="step in API_QUICKSTART"
          :key="step.num"
          :to="stepTarget(step)"
          class="api-step"
          :aria-label="`${step.num} ${step.title}：${step.description}`"
        >
          <div class="api-step__top">
            <span class="api-step__num">{{ step.num }}</span>
            <span class="api-step__arrow" aria-hidden="true">
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
            </span>
          </div>
          <h3>{{ step.title }}</h3>
          <p>{{ step.description }}</p>
        </RouterLink>
      </div>
    </div>
  </section>
</template>
