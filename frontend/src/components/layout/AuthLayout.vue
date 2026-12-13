<template>
  <div class="auth-layout">
    <div class="auth-studio" aria-hidden="true" />
    <div class="auth-body">
      <div class="auth-content">
        <header v-if="settingsLoaded" class="auth-brand">
          <div class="flex items-center justify-center gap-3">
            <img :src="siteLogo || '/logo.svg'" alt="Logo" class="h-11 w-11 rounded-xl object-contain" />
            <h1 class="text-3xl font-bold">{{ siteName }}</h1>
          </div>
          <p v-if="showSiteSubtitle" class="mt-3 text-sm">{{ siteSubtitle }}</p>
        </header>
        <div class="auth-card">
          <slot />
        </div>
        <div class="mt-6 text-center text-sm">
          <slot name="footer" />
        </div>
        <div class="mt-8 text-center text-xs">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'
import { DEFAULT_SITE_SUBTITLE, PRODUCT_NAME } from '@/constants/brand'

const appStore = useAppStore()
const { locale, t } = useI18n()

const siteName = computed(() => appStore.siteName || PRODUCT_NAME)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || DEFAULT_SITE_SUBTITLE)
const showSiteSubtitle = computed(() => {
  if (!String(locale.value).toLowerCase().startsWith('zh')) return true
  return !/^AI API gateway for unified model access$/i.test(siteSubtitle.value.trim())
})
const settingsLoaded = computed(() => appStore.publicSettingsLoaded)

const currentYear = computed(() => new Date().getFullYear())

onMounted(() => {
  appStore.fetchPublicSettings()
})
</script>

<style scoped>
.auth-layout {
  min-height: 100dvh;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(550px, 46%);
  background: var(--ui-surface);
  color: var(--ui-muted);
}
.auth-studio {
  position: sticky;
  top: 0;
  height: 100dvh;
  background:
    url('/membership.webp') center / min(94%, 880px) auto no-repeat,
    radial-gradient(circle, #8884 .8px, transparent 1px) center / 19px 19px,
    var(--ui-paper);
  border-right: 1px solid var(--ui-line);
}
.auth-body { align-self: center; min-width: 0; padding: 48px 24px; }
.auth-content { max-width: 444px; margin-inline: auto; }
.auth-brand { margin-bottom: 28px; text-align: center; overflow-wrap: anywhere; }
.auth-brand h1 { color: var(--ui-ink); letter-spacing: -.04em; }
.auth-card {
  padding: 0 14px;
  color: var(--ui-ink);
}
.auth-card :deep(.input) { min-height: 46px; border-radius: 10px; }
.auth-card :deep(.btn-primary) { border-radius: 10px; background: var(--ui-ink); color: var(--ui-surface); border: none; }
@media (max-width: 960px) {
  .auth-layout { display: block; }
  .auth-studio { position: relative; height: clamp(162px, 38vw, 250px); background-size: auto 92%, 16px 16px, cover; background-position: 50% 12%, center, center; border: 0; }
  .auth-body { position: relative; margin-top: -32px; padding: 32px 16px; }
  .auth-brand { margin-bottom: 20px; }
  .auth-brand > div { width: fit-content; margin: -32px auto 0; background: var(--ui-surface); padding: 12px 20px; border-radius: 20px; }
  .auth-card { padding: 0 8px; }
}
</style>
