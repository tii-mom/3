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
          :data-step="step.num"
          :aria-label="`${step.num} ${step.title}：${step.description}`"
        >
          <div class="api-step__top">
            <span class="api-step__num">{{ step.num }}</span>
            <span class="api-step__icon" aria-hidden="true">
              <svg v-if="step.icon === 'key'" width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <circle cx="8" cy="15" r="3.2" />
                <path d="M10.5 12.8 19 4.5M15.5 8l2.2 2.2M12.8 10.7l1.8 1.8" />
              </svg>
              <svg v-else-if="step.icon === 'code'" width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M8 7l-4 5 4 5M16 7l4 5-4 5M13.5 5l-3 14" />
              </svg>
              <svg v-else width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M3 12h4l2.2-6 4 12 2.4-6H21" />
              </svg>
            </span>
            <span class="api-step__arrow" aria-hidden="true">
              <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h13M12 5l7 7-7 7" /></svg>
            </span>
          </div>
          <h3>{{ step.title }}</h3>
          <p>{{ step.description }}</p>
          <span class="api-step__watermark" aria-hidden="true">{{ step.num }}</span>
        </RouterLink>
      </div>
    </div>
  </section>
</template>
