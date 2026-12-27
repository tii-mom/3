<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { getSeoPage } from '@/utils/seo'

const route = useRoute()
const page = computed(() => getSeoPage(route.meta.seoKey))

// 双线并行（方案 A）：API 开发者线 + ChatGPT 会员线。
// 两类人群搜索意图不同，导航与内链都必须同时覆盖，否则新页面之间无法互导权重。
const primaryNav = [
  { to: '/chatgpt-recharge', label: 'GPT 充值' },
  { to: '/chatgpt-account', label: '成品号' },
  { to: '/chatgpt-for-students', label: '学生党' },
  { to: '/chatgpt-tutorial', label: '使用教程' },
  { to: '/api-relay', label: 'API 中转站' },
  { to: '/claude-code-api', label: 'Claude Code' },
  { to: '/openai-api', label: 'OpenAI API' },
  { to: '/token-guide', label: 'Token 指南' },
]

const relatedLinks = computed(() => [
  { to: '/chatgpt-recharge', label: 'ChatGPT 充值代充', text: '1-3 分钟到账，不索要账号密码' },
  { to: '/chatgpt-account', label: 'ChatGPT 成品号', text: '独享账号交付，拿到手就能用' },
  { to: '/chatgpt-rental', label: 'ChatGPT 租号', text: '短期使用，按租期付费' },
  { to: '/chatgpt-for-students', label: '大学生使用 ChatGPT', text: '论文辅助边界与预算选择' },
  { to: '/chatgpt-tutorial', label: 'ChatGPT 使用教程', text: '注册、界面与提示词写法' },
  { to: '/gpt-in-china', label: '中国大陆如何用 ChatGPT', text: '地区可用性说明与合规方案' },
  { to: '/api-relay', label: 'AI API 中转站', text: '多模型统一接入与按量计费' },
  { to: '/claude-code-api', label: 'Claude Code 国内使用', text: 'API Key、Base URL 与模型配置要点' },
  { to: '/codex-api', label: 'Codex API 配置', text: 'AI 编程客户端接入与用量追踪' },
  { to: '/cursor-api-key', label: 'Cursor API Key', text: 'Cursor 接入兼容模型' },
  { to: '/api-base-url', label: 'Base URL 怎么填', text: '接口地址、密钥和模型名称的区别' },
  { to: '/token-guide', label: 'Token 计费指南', text: '输入、输出和缓存 Token 成本控制' },
].filter((link) => link.to !== route.path).slice(0, 6))

// 会员线页面的主 CTA 指向首页套餐区，API 线指向注册页。
const primaryHref = computed(() => page.value?.primaryPath || '/register')
const isConsumer = computed(() => page.value?.audience === 'consumer')
const finalTitle = computed(() => (isConsumer.value ? '选一个方式，把会员开通' : '用一个密钥开始调用'))
const finalBody = computed(() => (isConsumer.value
  ? '代充、成品号与租号三种方式，支付宝支付，支付后 1-3 分钟到账。'
  : '注册后查看实时可用模型、分组价格和完整接入参数。'))
const finalHref = computed(() => (isConsumer.value ? primaryHref.value : '/register'))
</script>

<template>
  <div v-if="page" class="seo-page">
    <header class="seo-header">
      <router-link to="/" class="seo-brand" aria-label="3API 首页">
        <img src="/logo.svg" width="34" height="34" alt="" />
        <span>3API</span>
      </router-link>
      <nav class="seo-nav" aria-label="主要导航">
        <router-link v-for="item in primaryNav" :key="item.to" :to="item.to">{{ item.label }}</router-link>
      </nav>
      <router-link to="/login" class="seo-login">登录</router-link>
    </header>

    <main>
      <section class="seo-hero">
        <div class="seo-hero-copy">
          <p class="seo-eyebrow">{{ page.eyebrow }}</p>
          <h1>{{ page.heading }}</h1>
          <p class="seo-summary">{{ page.summary }}</p>
          <div class="seo-actions">
            <router-link :to="primaryHref" class="seo-primary">{{ page.primaryCta }}</router-link>
            <router-link :to="page.secondaryPath" class="seo-secondary">{{ page.secondaryCta }}</router-link>
          </div>
        </div>
        <div class="seo-console" :aria-label="isConsumer ? '3API 会员交付方式' : '3API API 路由示意'">
          <template v-if="isConsumer">
            <div class="seo-console-head"><img src="/logo.svg" width="20" height="20" alt="" /><span>3API MEMBERSHIP</span><strong>交付方式</strong></div>
            <div class="seo-console-row"><span>代充值</span><code>1-3 分钟</code></div>
            <div class="seo-console-row"><span>成品号</span><code>独享交付</code></div>
            <div class="seo-console-row"><span>租号</span><code>按租期</code></div>
            <div class="seo-console-foot"><span>支付方式</span><strong>以结算页为准</strong></div>
          </template>
          <template v-else>
            <div class="seo-console-head"><img src="/logo.svg" width="20" height="20" alt="" /><span>3API ROUTING</span><strong>接入示意</strong></div>
            <div class="seo-console-row"><span>OpenAI</span><code>按分组开放</code></div>
            <div class="seo-console-row"><span>Claude</span><code>按分组开放</code></div>
            <div class="seo-console-row"><span>Gemini</span><code>按分组开放</code></div>
            <div class="seo-console-foot"><span>计量</span><strong>Token 明细</strong></div>
          </template>
        </div>
      </section>

      <section class="seo-highlights" aria-label="核心能力">
        <article v-for="item in page.highlights" :key="item.title">
          <h2>{{ item.title }}</h2>
          <p>{{ item.text }}</p>
        </article>
      </section>

      <section class="seo-content">
        <div class="seo-content-heading">
          <p class="seo-eyebrow">3API KNOWLEDGE BASE</p>
          <h2>做决定前，你需要了解这些</h2>
        </div>
        <article v-for="(section, index) in page.sections" :key="section.title" class="seo-section">
          <span>{{ String(index + 1).padStart(2, '0') }}</span>
          <div>
            <h3>{{ section.title }}</h3>
            <p>{{ section.body }}</p>
          </div>
        </article>
      </section>

      <section class="seo-faq">
        <p class="seo-eyebrow">FAQ</p>
        <h2>常见问题</h2>
        <details v-for="faq in page.faqs" :key="faq.question">
          <summary>{{ faq.question }}</summary>
          <p>{{ faq.answer }}</p>
        </details>
      </section>

      <section class="seo-related">
        <div>
          <p class="seo-eyebrow">RELATED GUIDES</p>
          <h2>相关指南</h2>
        </div>
        <div class="seo-related-grid">
          <router-link v-for="link in relatedLinks" :key="link.to" :to="link.to">
            <strong>{{ link.label }}</strong>
            <span>{{ link.text }}</span>
          </router-link>
        </div>
      </section>

      <section class="seo-final">
        <div>
          <p class="seo-eyebrow">{{ isConsumer ? 'GET STARTED' : 'START BUILDING' }}</p>
          <h2>{{ finalTitle }}</h2>
          <p>{{ finalBody }}</p>
        </div>
        <router-link :to="finalHref" class="seo-primary">{{ isConsumer ? '查看套餐' : '注册 3API' }}</router-link>
      </section>
    </main>

    <footer class="seo-footer">
      <span>© 2026 3API</span>
      <span>{{ isConsumer ? '独立第三方 ChatGPT 会员与 AI API 服务平台' : '独立第三方 AI API 接入平台' }}</span>
      <router-link to="/chatgpt-recharge">ChatGPT 充值</router-link>
      <router-link to="/chatgpt-for-students">大学生使用 ChatGPT</router-link>
      <router-link to="/api-relay">API 中转站</router-link>
    </footer>
  </div>
</template>

<style scoped>
.seo-page { min-height: 100vh; background: var(--ui-paper); color: var(--ui-ink); font-family: Outfit, "PingFang SC", sans-serif; }
.seo-header { height: 68px; max-width: 1180px; margin: 0 auto; padding: 0 24px; display: flex; align-items: center; gap: 36px; border-bottom: 1px solid var(--ui-line); }
.seo-brand { display: flex; align-items: center; gap: 10px; color: var(--ui-ink); font-size: 20px; font-weight: 800; text-decoration: none; }
.seo-nav { display: flex; gap: 24px; margin-left: auto; }
.seo-nav a, .seo-login { color: var(--ui-muted); font-size: 14px; font-weight: 600; text-decoration: none; }
.seo-nav a:hover, .seo-login:hover { color: var(--ui-link); }
.seo-login { padding: 8px 14px; border: 1px solid var(--ui-line); border-radius: 11px; }
.seo-hero { max-width: 1180px; margin: 0 auto; padding: 88px 24px 72px; display: grid; grid-template-columns: minmax(0, 1.35fr) minmax(310px, .65fr); gap: 72px; align-items: center; }
.seo-eyebrow { margin: 0 0 18px; color: var(--ui-link); font: 700 12px/1.2 "JetBrains Mono", monospace; }
.seo-hero h1 { max-width: 760px; margin: 0; font-size: clamp(42px, 6vw, 72px); line-height: 1.08; font-weight: 800; letter-spacing: 0; }
.seo-summary { max-width: 720px; margin: 28px 0 0; color: var(--ui-muted); font-size: 19px; line-height: 1.8; }
.seo-actions { display: flex; flex-wrap: wrap; gap: 12px; margin-top: 34px; }
.seo-primary, .seo-secondary { min-height: 46px; display: inline-flex; align-items: center; justify-content: center; padding: 0 20px; border-radius: 11px; font-weight: 700; text-decoration: none; }
.seo-primary { background: var(--ui-brand); color: white; }
.seo-primary:hover { background: var(--ui-brand-strong); }
.seo-secondary { border: 1px solid var(--ui-line); color: var(--ui-ink); }
.seo-console { border: 1px solid #39393b; background: #1c1c1d; color: #e9e9e4; border-radius: 18px; box-shadow: 0 18px 42px #1b1b1b16; }
.seo-console-head, .seo-console-row, .seo-console-foot { display: flex; justify-content: space-between; padding: 15px 17px; border-bottom: 1px solid #343435; font: 12px/1.4 "JetBrains Mono", monospace; }
.seo-console-head strong { color: #69d996; font-weight: 600; }
.seo-console-row code { color: #ffa383; }
.seo-console-foot { border-bottom: 0; color: #bcbcbf; }
.seo-console-foot strong { color: white; }
.seo-highlights { max-width: 1180px; margin: 0 auto; padding: 0 24px 88px; display: grid; grid-template-columns: repeat(3, 1fr); }
.seo-highlights article { min-height: 168px; padding: 28px; border: 1px solid var(--ui-line); border-right: 0; background: var(--ui-surface); }
.seo-highlights article:last-child { border-right: 1px solid var(--ui-line); }
.seo-highlights h2 { margin: 0 0 15px; font-size: 19px; }
.seo-highlights p, .seo-section p, .seo-faq p, .seo-final p { color: var(--ui-muted); line-height: 1.75; }
.seo-content { padding: 88px max(24px, calc((100vw - 1132px) / 2)); background: #1b1b1d; color: #f8f8f4; }
.seo-content-heading { display: grid; grid-template-columns: 1fr 2fr; margin-bottom: 46px; }
.seo-content-heading h2 { margin: 0; max-width: 650px; font-size: 40px; line-height: 1.2; }
.seo-section { display: grid; grid-template-columns: 1fr 2fr; gap: 30px; padding: 34px 0; border-top: 1px solid #343435; }
.seo-section > span { color: #ff855a; font: 500 14px/1.4 "JetBrains Mono", monospace; }
.seo-section h3 { margin: 0 0 10px; font-size: 22px; }
.seo-section p { margin: 0; color: #d7d7d8; }
.seo-faq { max-width: 860px; margin: 0 auto; padding: 96px 24px; }
.seo-faq h2 { margin: 0 0 34px; font-size: 40px; }
.seo-faq details { border-top: 1px solid var(--ui-line); padding: 20px 0; }
.seo-faq details:last-child { border-bottom: 1px solid var(--ui-line); }
.seo-faq summary { cursor: pointer; font-size: 18px; font-weight: 700; }
.seo-faq p { padding-right: 40px; }
.seo-related { max-width: 1132px; margin: 0 auto 88px; padding: 0 24px; display: grid; grid-template-columns: .75fr 1.25fr; gap: 34px; }
.seo-related h2 { margin: 0; font-size: 34px; line-height: 1.2; }
.seo-related-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); border: 1px solid var(--ui-line); background: var(--ui-line); border-radius: 16px; overflow: hidden; gap: 1px; }
.seo-related-grid a { min-height: 126px; padding: 22px; display: flex; flex-direction: column; justify-content: space-between; gap: 16px; background: var(--ui-surface); color: var(--ui-ink); text-decoration: none; }
.seo-related-grid a:hover { background: var(--ui-brand-soft); }
.seo-related-grid strong { font-size: 17px; }
.seo-related-grid span { color: var(--ui-muted); font-size: 14px; line-height: 1.6; }
.seo-final { max-width: 1132px; margin: 0 auto 80px; padding: 46px; display: flex; align-items: center; justify-content: space-between; gap: 32px; background: var(--ui-brand-soft); border-radius: 18px; border: 1px solid var(--ui-line); }
.seo-final h2 { margin: 0; font-size: 36px; }
.seo-final p:not(.seo-eyebrow) { margin-bottom: 0; color: var(--ui-muted); }
.seo-footer { max-width: 1180px; margin: 0 auto; padding: 28px 24px 44px; display: flex; gap: 24px; border-top: 1px solid var(--ui-line); color: var(--ui-muted); font-size: 13px; }
.seo-footer a { color: var(--ui-ink); }
.seo-footer a:first-of-type { margin-left: auto; }
@media (max-width: 820px) {
  .seo-header { height: auto; padding-top: 16px; padding-bottom: 16px; flex-wrap: wrap; }
  .seo-nav { order: 3; width: 100%; overflow-x: auto; gap: 18px; }
  .seo-nav { flex-wrap: wrap; overflow-x: visible; row-gap: 10px; }
  .seo-login { margin-left: auto; }
  .seo-hero { padding-top: 58px; grid-template-columns: 1fr; gap: 44px; }
  .seo-hero h1 { font-size: 44px; }
  .seo-highlights { grid-template-columns: 1fr; }
  .seo-highlights article { border-right: 1px solid var(--ui-line); border-bottom: 0; }
  .seo-highlights article:last-child { border-bottom: 1px solid var(--ui-line); }
  .seo-content-heading, .seo-section { grid-template-columns: 1fr; }
  .seo-related { grid-template-columns: 1fr; }
  .seo-related-grid { grid-template-columns: 1fr; }
  .seo-final { margin: 0 24px 60px; padding: 34px 26px; align-items: flex-start; flex-direction: column; }
  .seo-footer { flex-wrap: wrap; }
  .seo-footer a { width: 100%; margin-left: 0; }
  .seo-footer a:first-of-type { margin-left: 0; }
}
.seo-brand { font-size: 26px; letter-spacing: -.05em; gap: 6px; }
.seo-page { overflow-wrap: anywhere; }
.seo-hero h1 { font-size: clamp(36px, 4.8vw, 62px); letter-spacing: -.04em; line-height: 1.2; text-wrap: balance; }
.seo-summary { font-size: 16px; margin-top: 22px; }
.seo-console { position: relative; isolation: isolate; box-shadow: 0 6px 0 -1px #ff501f, 0 13px 0 -2px #282825, 0 33px 36px -22px #17171961; }
.seo-console-head { gap: 8px; align-items: center; }
.seo-console-head strong { color: #eeeae6; margin-left: auto; }
.seo-highlights article { counter-increment: point; }
.seo-highlights { counter-reset: point; }
.seo-highlights article::before { content: counter(point,decimal-leading-zero); display: block; color: var(--ui-link); font: 600 12px/1.5 ui-monospace,monospace; margin-bottom: 18px; }
.seo-content .seo-eyebrow { color: #ff8c66; }
.seo-faq details[open] summary { color: var(--ui-link); }
.seo-faq p { margin-top: 14px; }
@media (max-width: 820px) {
  .seo-header { gap: 14px; }
  .seo-nav { flex-wrap: nowrap; overflow-x: auto; }
  .seo-nav a { white-space: nowrap; padding-block: 7px; }
  .seo-hero { padding: 32px 18px 52px; gap: 26px; grid-template-columns: minmax(0, 1fr); }
  .seo-hero h1 { font-size: clamp(29px, 8.2vw, 42px); }
  .seo-actions { margin-top: 22px; }
  .seo-primary, .seo-secondary { font-size: 14px; padding-inline: 14px; }
  .seo-highlights { padding: 0 18px 42px; }
  .seo-content, .seo-faq { padding: 44px 18px; }
  .seo-content-heading h2, .seo-faq h2, .seo-related h2, .seo-final h2 { font-size: 28px; line-height: 1.3; }
  .seo-section { gap: 10px; }
  .seo-footer, .seo-related { gap: 12px; }
  .seo-faq p { padding-right: 0; }
}
</style>
