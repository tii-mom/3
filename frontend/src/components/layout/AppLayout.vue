<template>
  <div class="app-shell-redesign min-h-screen bg-gray-50 dark:bg-dark-950">
    <a href="#main-content" class="jump-to-content">{{ skipLabel }}</a>
    <!-- Sidebar -->
    <AppSidebar />

    <!-- Main Content Area -->
    <div
      class="app-main-redesign relative min-h-screen min-w-0 transition-[margin] duration-200"
      :class="[sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64']"
    >
      <!-- Header -->
      <AppHeader />

      <!-- Main Content -->
      <main id="main-content" tabindex="-1" class="outline-none">
        <!-- 后台页面统一套用 style.css 中既有的 admin-page-redesign 令牌体系
             （卡片圆角、表头样式、hairline 边框、90rem 内容宽度）。
             多包一层是为了让各页根节点成为 .admin-page-redesign 的直接子元素，
             使 `> section` / `> .space-y-6` 这类直系选择器也能命中。 -->
        <div :class="isAdminRoute ? 'admin-page-redesign' : ''">
          <slot />
        </div>
      </main>
    </div>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const { locale } = useI18n()
const skipLabel = computed(() => locale.value?.startsWith('zh') ? '跳至主要内容' : 'Skip to content')
const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')
const isAdminRoute = computed(() => route.path.startsWith('/admin'))

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>

<style scoped>
.jump-to-content {
  position: fixed;
  top: .5rem;
  left: .5rem;
  z-index: 50;
  padding: .7rem 1rem;
  color: var(--ui-ink);
  background: var(--ui-surface);
  border-radius: .55rem;
  transform: translateY(-160%);
}
.jump-to-content:focus-visible { transform: translateY(0); outline: 2px solid var(--ui-link); }
#main-content { scroll-margin-block-start: 4.5rem; }
#main-content :deep(:is(a,button,input,select,textarea,[tabindex]):focus-visible) {
  scroll-margin-block: 5rem 1.5rem;
}
</style>
