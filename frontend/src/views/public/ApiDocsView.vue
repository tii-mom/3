<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink, type RouteLocationRaw } from 'vue-router'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores'
import {
  API_DOC_FAQ,
  API_ENDPOINTS,
  PLACEHOLDER_API_KEY,
  PLACEHOLDER_MODEL,
  buildApiClientGuides,
  normalizeApiOrigin,
  openAiBaseUrl,
} from '@/content/api-docs'
import ApiCodeBlock from '@/components/home/api/ApiCodeBlock.vue'
import ApiCopyButton from '@/components/home/api/ApiCopyButton.vue'
import ApiGuideArticle from '@/components/home/api/ApiGuideArticle.vue'
import ApiRoutingCore from '@/components/home/api/ApiRoutingCore.vue'
import ApiScrollProgress from '@/components/home/api/ApiScrollProgress.vue'
import { useScrollSpy } from '@/composables/useScrollSpy'
import '@/styles/api-landing.css'
import '@/styles/api-docs.css'
import '@/styles/api-motion.css'

const appStore = useAppStore()
const auth = useAuthStore()
const navOpen = ref(false)
const endpointQuery = ref('')
const filteredEndpoints = computed(() => {
  const terms = endpointQuery.value.trim().toLowerCase().split(/\s+/)
  return API_ENDPOINTS.filter(({ method, path, title, description }) => {
    const text = [method, path, title, description].join(' ').toLowerCase()
    return terms.every((term) => text.includes(term))
  })
})
const tocItems = [
  { id: 'quickstart', label: '快速开始' },
  { id: 'auth', label: '认证与 Base URL' },
  { id: 'endpoints', label: 'API 端点' },
  { id: 'clients', label: '客户端指南' },
  { id: 'faq', label: '常见问题' },
  { id: 'related', label: '相关页面' },
] as const
const { activeId: activeSection } = useScrollSpy(tocItems.map((item) => item.id))

const apiOrigin = computed(() => normalizeApiOrigin(appStore.apiBaseUrl))
const apiV1 = computed(() => openAiBaseUrl(apiOrigin.value))
const guides = computed(() => buildApiClientGuides(apiOrigin.value))
const keyTarget = computed<RouteLocationRaw>(() => auth.isAuthenticated
  ? '/keys'
  : { path: '/login', query: { redirect: '/keys' } })
const consoleTarget = computed<RouteLocationRaw>(() => auth.isAuthenticated
  ? '/dashboard'
  : { path: '/login', query: { redirect: '/dashboard' } })

const modelsCurl = computed(() => [
  `curl "${apiV1.value}/models" \\`,
  `  -H "Authorization: Bearer ${PLACEHOLDER_API_KEY}"`,
].join('\n'))
const chatCurl = computed(() => [
  `curl "${apiV1.value}/chat/completions" \\`,
  `  -H "Authorization: Bearer ${PLACEHOLDER_API_KEY}" \\`,
  '  -H "Content-Type: application/json" \\',
  `  -d '{"model":"${PLACEHOLDER_MODEL}","messages":[{"role":"user","content":"Hello!"}]}'`,
].join('\n'))
const chatResponse = [
  '{',
  '  "choices": [{',
  '    "message": { "role": "assistant", "content": "Hello!" }',
  '  }]',
  '}',
].join('\n')

const relatedLinks = [
  { to: '/api-relay', title: 'API 中转站', text: '了解 3API 的 API 接入服务与适用场景' },
  { to: '/api-base-url', title: 'Base URL 配置说明', text: '区分根地址、OpenAI /v1 地址与 Claude 入口' },
  { to: '/api-workbench', title: 'API 工作台', text: '登录后在工作台调试接口与请求' },
  { to: '/#shop', title: '会员充值与成品号', text: '需要 ChatGPT / Claude 会员权益时前往商城' },
]

</script>

<template>
  <div class="docs-page">
    <ApiScrollProgress />
    <header class="docs-header" @keydown.esc="navOpen = false">
      <div class="docs-header__in">
        <RouterLink to="/" class="docs-brand" aria-label="3API 首页">
          <img src="/logo.svg" width="31" height="31" alt="" />
          <span>3API</span>
          <small>DOCS</small>
        </RouterLink>

        <nav class="docs-nav" aria-label="主要导航">
          <RouterLink to="/api-relay">API 接入</RouterLink>
          <RouterLink to="/docs">接入文档</RouterLink>
          <RouterLink to="/#clients">客户端</RouterLink>
          <RouterLink to="/#shop">会员商城</RouterLink>
          <RouterLink to="/order">查订单</RouterLink>
        </nav>

        <div class="docs-actions">
          <RouterLink class="docs-login" :to="consoleTarget">{{ auth.isAuthenticated ? '控制台' : '登录' }}</RouterLink>
          <RouterLink class="api-btn api-btn--primary docs-header__cta" :to="keyTarget">
            {{ auth.isAuthenticated ? '管理 API Key' : '创建 API Key' }}
          </RouterLink>
          <button
            type="button"
            class="docs-menu"
            aria-label="展开或收起文档导航"
            :aria-expanded="navOpen"
            @click="navOpen = !navOpen"
          >
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
          </button>
        </div>
      </div>

      <nav v-if="navOpen" class="docs-drawer" aria-label="移动端文档导航">
        <RouterLink to="/api-relay" @click="navOpen = false">API 接入</RouterLink>
        <a href="#quickstart" @click="navOpen = false">快速开始</a>
        <a href="#clients" @click="navOpen = false">客户端指南</a>
        <RouterLink to="/#shop" @click="navOpen = false">会员商城</RouterLink>
        <RouterLink to="/order" @click="navOpen = false">查订单</RouterLink>
      </nav>
    </header>

    <main>
      <section id="overview" class="docs-hero">
        <div class="docs-hero__in">
          <div class="docs-hero__copy">
            <span class="api-live-pill"><i aria-hidden="true" />3API DOCS</span>
            <h1>API 接入文档</h1>
            <p class="docs-hero__desc">
              从创建 API Key 到连接 Claude Code、Codex、OpenCode 等客户端，按 3API 实际支持的接口与配置说明进行接入。
            </p>
            <div class="docs-hero__meta">
              <span>OpenAI 兼容 Base URL</span>
              <code>{{ apiV1 }}</code>
              <ApiCopyButton :text="apiV1" label="复制 OpenAI Base URL" />
            </div>
          </div>
          <div class="docs-hero__route">
            <ApiRoutingCore />
          </div>
        </div>
      </section>

      <div class="docs-layout">
        <aside class="docs-aside">
          <nav class="docs-toc" aria-label="本页目录">
            <p>本页目录</p>
            <a
              v-for="item in tocItems"
              :key="item.id"
              :href="`#${item.id}`"
              :class="{ 'is-active': activeSection === item.id }"
              :aria-current="activeSection === item.id ? 'location' : undefined"
            >{{ item.label }}</a>
          </nav>
          <RouterLink to="/" class="docs-back">
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12H6M12 5l-7 7 7 7" /></svg>
            返回 3API 首页
          </RouterLink>
        </aside>

        <div class="docs-content">
          <section id="quickstart" class="docs-section">
            <p class="docs-kicker">QUICKSTART</p>
            <h2>快速开始</h2>
            <p class="docs-lead">先用一个最小请求确认密钥和模型可用，再接入具体客户端。</p>
            <ol class="docs-steps">
              <li>
                <span>01</span>
                <div>
                  <h3>创建 API Key</h3>
                  <p>登录 3API 控制台，在 <RouterLink :to="keyTarget" class="docs-inline-link">API 密钥</RouterLink> 创建独立密钥，并确认所属分组有可用模型。</p>
                </div>
              </li>
              <li>
                <span>02</span>
                <div>
                  <h3>查询模型</h3>
                  <p>用你的 API Key 请求模型列表，获得该密钥实际可用的模型 ID。</p>
                </div>
              </li>
              <li>
                <span>03</span>
                <div>
                  <h3>验证调用</h3>
                  <p>使用真实模型 ID 发送最小对话请求，确认返回正常且用量可查。</p>
                </div>
              </li>
            </ol>

            <div class="docs-code-group">
              <ApiCodeBlock label="步骤 02 · 查询当前密钥的可用模型" language="bash" :code="modelsCurl" copy-label="复制模型列表命令" />
              <ApiCodeBlock label="步骤 03 · 发送最小对话请求" language="bash" :code="chatCurl" copy-label="复制对话请求命令" />
              <ApiCodeBlock label="响应示例" language="json" :code="chatResponse" copy-label="复制响应示例" />
            </div>

            <div class="docs-callout">
              <strong>先看实际可用范围</strong>
              <p>模型、协议和端点取决于当前 API Key 所属分组、平台及上游支持。示例中的 <code>YOUR_MODEL_ID</code> 必须替换为实际模型 ID；控制台和 <code>GET /v1/models</code> 返回结果才是判断依据。</p>
            </div>
          </section>

          <section id="auth" class="docs-section">
            <p class="docs-kicker">AUTHENTICATION</p>
            <h2>认证与 Base URL</h2>
            <p class="docs-lead">API 请求通过 Bearer Token 鉴权。把下表的 Base URL 与客户端已有配置对齐，不要混填根地址与带 <code>/v1</code> 的地址。</p>

            <div class="docs-auth-grid">
              <div class="docs-auth-card">
                <span>请求头</span>
                <code>Authorization: Bearer {{ PLACEHOLDER_API_KEY }}</code>
              </div>
              <div class="docs-auth-card">
                <span>API 根地址</span>
                <code>{{ apiOrigin }}</code>
                <ApiCopyButton :text="apiOrigin" label="复制 API 根地址" hide-label />
              </div>
              <div class="docs-auth-card">
                <span>OpenAI 兼容 Base URL</span>
                <code>{{ apiV1 }}</code>
                <ApiCopyButton :text="apiV1" label="复制 OpenAI Base URL" hide-label />
              </div>
              <div class="docs-auth-card">
                <span>Claude Code / Anthropic Base URL</span>
                <code>{{ apiOrigin }}</code>
                <ApiCopyButton :text="apiOrigin" label="复制 Claude Base URL" hide-label />
              </div>
            </div>

            <h3 class="docs-subhead">密钥使用原则</h3>
            <ul class="docs-bullets">
              <li>API Key 只放在服务端环境变量、受保护的本机配置或密钥管理工具中，不写进前端代码、公开仓库或截图。</li>
              <li>为不同客户端、项目或环境创建独立密钥；异常用量更容易定位，也能单独停用而不影响其他调用。</li>
              <li>如果客户端会自动在 Base URL 后追加 <code>/v1</code>，只填 API 根地址；否则按客户端要求填写 <code>{{ apiV1 }}</code>。</li>
            </ul>
          </section>

          <section id="endpoints" class="docs-section">
            <p class="docs-kicker">ENDPOINTS</p>
            <h2>API 端点</h2>
            <p class="docs-lead">以下是项目网关支持的核心兼容端点。具体模型、协议与功能是否对当前分组开放，以控制台和实际响应为准。</p>
            <div class="docs-search">
              <label>
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><circle cx="10.5" cy="10.5" r="7" /><path d="M16 16l5 5"/></svg>
                <input v-model="endpointQuery" type="search" placeholder="搜索路径、方法或用途" autocomplete="off" aria-label="搜索 API 端点" />
              </label>
              <span role="status">{{ filteredEndpoints.length }} / {{ API_ENDPOINTS.length }} 个端点</span>
            </div>
            <div v-if="filteredEndpoints.length" class="docs-table-wrap">
              <table class="docs-table" aria-label="可用 API 端点说明">
                <thead>
                  <tr><th scope="col">方法</th><th scope="col">路径</th><th scope="col">用途</th><th scope="col">说明</th></tr>
                </thead>
                <tbody>
                  <tr v-for="endpoint in filteredEndpoints" :key="endpoint.path">
                    <td><span class="docs-method" :class="{ 'docs-method--get': endpoint.method === 'GET' }">{{ endpoint.method }}</span></td>
                    <td>
                      <div class="docs-path-row">
                        <code class="docs-path">{{ endpoint.path }}</code>
                        <ApiCopyButton :text="apiOrigin + endpoint.path" :label="`复制 ${endpoint.title} 完整地址`" hide-label />
                      </div>
                    </td>
                    <td>{{ endpoint.title }}</td>
                    <td>{{ endpoint.description }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="docs-no-results">
              <span>没有匹配的端点</span>
              <button type="button" @click="endpointQuery = ''">显示全部</button>
            </div>
            <p class="docs-note">路径中的 <code>/v1</code> 是必填前缀。示例：<code>{{ apiV1 }}/chat/completions</code>。</p>
          </section>

          <section id="clients" class="docs-section">
            <p class="docs-kicker">CLIENT GUIDES</p>
            <h2>客户端指南</h2>
            <p class="docs-lead">下列接入说明只覆盖 3API 项目现有资料已确认的客户端与通用 SDK。若你使用的工具不在列表中，先按「兼容客户端」核对自定义 Base URL 与密钥字段，不要直接套用其他平台配置。</p>
            <div class="docs-guides">
              <ApiGuideArticle v-for="guide in guides" :key="guide.id" :guide="guide" />
            </div>
          </section>

          <section id="faq" class="docs-section">
            <p class="docs-kicker">FAQ</p>
            <h2>常见问题</h2>
            <div class="docs-faq-list">
              <details v-for="item in API_DOC_FAQ" :key="item.question" class="docs-faq">
                <summary>{{ item.question }}</summary>
                <p>{{ item.answer }}</p>
              </details>
            </div>
          </section>

          <section id="related" class="docs-section docs-section--related">
            <p class="docs-kicker">EXPLORE</p>
            <h2>相关页面</h2>
            <div class="docs-related-grid">
              <RouterLink v-for="link in relatedLinks" :key="link.to" :to="link.to" class="docs-related-card">
                <strong>{{ link.title }}</strong>
                <span>{{ link.text }}</span>
              </RouterLink>
            </div>
          </section>
        </div>
      </div>
    </main>

    <footer class="docs-footer">
      <div class="docs-footer__in">
        <RouterLink to="/" class="docs-brand">
          <img src="/logo.svg" width="27" height="27" alt="" />
          <span>3API</span>
        </RouterLink>
        <p>3API 是独立第三方 AI API 接入与会员服务平台，与模型厂商无隶属关系。</p>
        <div class="docs-footer__links">
          <RouterLink to="/docs">接入文档</RouterLink>
          <RouterLink to="/order">查订单</RouterLink>
          <RouterLink to="/legal/terms">服务条款</RouterLink>
        </div>
      </div>
    </footer>
  </div>
</template>
