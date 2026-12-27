<template>
  <div class="auth-layout">
    <aside class="auth-studio" aria-hidden="true">
      <svg class="engraving" viewBox="0 0 640 640" fill="none">
        <ellipse v-for="i in 44" :key="i" :transform="'rotate(' + (i * 1.35 - 57) + ' 320 320)'"
          cx="320" cy="320" :rx="365 - i * 1.6" :ry="153 + i * 2.8" stroke="currentColor" stroke-width=".72" />
      </svg>
      <picture>
        <source media="(min-width:901px)" srcset="/membership.webp" />
        <img class="membership" alt="" src="/logo.svg" />
      </picture>
      <div v-if="isProduct" class="studio-caption">
        <p>{{ t('auth.gatewayTitle') }}<span>.</span></p>
        <small>{{ t('auth.gatewayCopy') }}</small>
      </div>
    </aside>
    <main class="auth-body">
      <header class="auth-tools">
        <a href="/" class="auth-brand" :aria-label="siteName">
          <img :src="siteLogo || '/logo.svg'" alt="" width="30" height="30" />
          <span>{{ siteName }}</span>
        </a>
        <div class="auth-prefs">
          <LocaleSwitcher />
          <button type="button" :aria-label="themeLabel" :title="themeLabel" @click="toggleTheme">
            <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
              <g v-if="isDark"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/></g>
              <path v-else d="M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z"/>
            </svg>
          </button>
        </div>
      </header>
      <div class="auth-content">
        <p v-if="showSiteSubtitle" class="mb-5 text-sm">{{ siteSubtitle }}</p>
        <div class="auth-card"><slot /></div>
        <div class="auth-footer"><slot name="footer" /></div>
      </div>
      <footer>&copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}</footer>
    </main>
  </div>
</template>

<script setup lang="ts">
import { useTheme } from '@/composables/useTheme'
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import { DEFAULT_SITE_SUBTITLE, isProductSite, PRODUCT_NAME } from '@/constants/brand'

const appStore = useAppStore()
const { t } = useI18n()
const siteName = computed(() => appStore.siteName || PRODUCT_NAME)
const isProduct = computed(() => isProductSite(siteName.value))
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || DEFAULT_SITE_SUBTITLE)
const showSiteSubtitle = computed(() => siteSubtitle.value.trim() !== DEFAULT_SITE_SUBTITLE)
const currentYear = new Date().getFullYear()
const { isDark, toggleTheme, syncThemeFromDOM } = useTheme()
syncThemeFromDOM()
const themeLabel = computed(() => t(isDark.value ? 'nav.lightMode' : 'nav.darkMode'))
onMounted(() => { appStore.fetchPublicSettings() })
</script>

<style scoped>
.auth-layout { min-height: 100dvh; display: grid; grid-template-columns: minmax(0, 1fr) minmax(510px, 47%); background: var(--ui-surface); color: var(--ui-muted); }
.auth-studio {
  position: sticky; top: 0; height: 100dvh; overflow: hidden; isolation: isolate;
  background: radial-gradient(ellipse at 51% 42%, #393a3b, transparent 62%), #141416;
  color: #fff;
}
.auth-studio::before { content:""; position:absolute; inset:0; background: radial-gradient(#fffc 0.7px, transparent 1px) center / 23px 23px; opacity:.21; mask-image:linear-gradient(#000, #0009 65%, transparent 96%); }
.engraving, .membership { position:absolute; top:43%; left:50%; transform:translate(-50%,-50%); }
.engraving { width:min(138%,99vh); color:#ffffff26; mask-image:linear-gradient(black 66%,transparent 88%); }
.membership { width:min(97%, 79vh, 880px); filter:drop-shadow(0 26px 25px #0808083d); }
.studio-caption { position:absolute; bottom:8.5%; left:9%; right:5%; }
.studio-caption p { font-size:clamp(24px,2.5vw,46px); font-weight:650; letter-spacing:-.04em; line-height:1.25; margin-bottom:12px; }
.studio-caption span { color:var(--ui-signal); }
.studio-caption small { color:#c5c5c9; font-size:clamp(14px,1.1vw,17px); }
.auth-body { display:flex; flex-direction:column; min-width:0; padding:clamp(24px,4vh,46px) clamp(28px,4vw,76px); gap:32px; }
.auth-tools, .auth-prefs, .auth-brand { display:flex; align-items:center; }
.auth-tools { justify-content:space-between; gap:1rem; }
.auth-brand { gap:9px; color:var(--ui-ink); letter-spacing:-.055em; font-size:25px; font-weight:750; min-width:0; line-height:1.1; overflow-wrap:anywhere; }
.auth-brand img { width:28px; height:28px; object-fit:contain; }
.auth-prefs { gap:6px; }
.auth-prefs > button { height:40px; width:40px; border-radius:50%; display:grid; place-items:center; }
.auth-prefs > button:hover { background:var(--ui-paper); color:var(--ui-ink); }
.auth-content { width:100%; max-width:410px; margin:auto; }
.auth-footer { margin-block-start:24px; text-align:center; font-size:.875rem; }
.auth-body footer { font-size:.75rem; text-align:center; }
.auth-card { color:var(--ui-ink); }
.auth-card :deep(.input) { min-height:48px; border-radius:11px; font-size:15px; color:var(--ui-ink); background:var(--ui-surface); }
.auth-card :deep(.input:not(.input-error):not(:focus)) { border-color:color-mix(in srgb,var(--ui-ink) 18%,var(--ui-surface)); }
.auth-card :deep(.input:focus) { box-shadow:0 0 0 3px var(--ui-brand-soft); border-color:var(--ui-brand); }
.auth-card :deep(.btn-primary) { min-height:48px; border-radius:11px; background:var(--ui-ink); color:var(--ui-surface); border:none; }
.auth-card :deep(.btn-primary:hover:not(:disabled)) { background:var(--ui-brand-strong); color:white; }
.auth-body :deep(a:hover) { text-decoration:underline; text-underline-offset:4px; }
.auth-tools .auth-brand:hover { text-decoration:none; }
@media (min-width: 901px) and (max-height:640px) { .studio-caption small { display:none; } }
@media (max-width:900px) {
  .auth-layout { display:block; }
  .auth-body { min-height:100dvh; padding:max(18px,env(safe-area-inset-top)) clamp(22px,6vw,56px) max(22px,env(safe-area-inset-bottom)); gap:clamp(24px,5vh,52px); }
  .auth-studio { display:none; }
  .auth-card :deep(.input) { font-size:16px; }
  .auth-brand { font-size:23px; }
  .auth-prefs :deep(button) { min-height:42px; }
}
</style>
