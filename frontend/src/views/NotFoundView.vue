<template>
  <div class="missing-page">
    <div class="relative z-10 w-full max-w-md text-center">
      <div class="missing-signal" aria-hidden="true">4<img src="/logo.svg" alt="" />4</div>

      <!-- Text Content -->
      <div class="mb-8">
        <h1 class="mb-3 text-2xl font-bold text-gray-900 dark:text-white">
          {{ t('errors.pageNotFound') }}
        </h1>
        <p class="text-gray-500 dark:text-dark-400">
          {{ t('common.missingCopy') }}
        </p>
      </div>

      <!-- Action Buttons -->
      <div class="flex flex-col justify-center gap-3 sm:flex-row">
        <button @click="goBack" class="btn btn-secondary">
          <Icon name="arrowLeft" size="md" class="mr-2" />
          {{ t('common.missingBack') }}
        </button>
        <router-link to="/" class="btn btn-primary">
          <Icon name="home" size="md" class="mr-2" />
          {{ t('common.missingHome') }}
        </router-link>
      </div>

      <!-- Help Link -->
      <p class="mt-8 text-sm text-gray-400 dark:text-dark-500">
        {{ t('common.missingHelp') }}
        <RouterLink
          to="/#faq"
          class="text-primary-600 transition-colors hover:text-primary-500 dark:text-primary-400 dark:hover:text-primary-300"
        >
          {{ t('common.missingFAQ') }}
        </RouterLink>
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const router = useRouter()

function goBack(): void {
  router.back()
}
</script>

<style scoped>
.missing-page {
  min-height: 100dvh; display: grid; place-items: center; padding: 24px;
  background: radial-gradient(circle, var(--ui-line) .85px, transparent 1px) center / 19px 19px, var(--ui-paper);
}
.missing-signal {
  display: flex; align-items: center; justify-content: center; gap: .045em;
  margin-bottom: 24px; font-size: clamp(88px, 24vw, 148px); font-weight: 750; line-height: 1;
  color: var(--ui-ink); font-variant-numeric: tabular-nums;
}
.missing-signal img { width: .64em; }
.missing-page p { color: var(--ui-muted); }
</style>
