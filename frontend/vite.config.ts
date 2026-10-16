import { defineConfig, loadEnv, Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import checker from 'vite-plugin-checker'
import { resolve } from 'path'
import { readFileSync, writeFileSync } from 'node:fs'
import { execSync } from 'node:child_process'
import seoPages from './src/content/seo-pages.json'
import homeFaq from './src/content/home-faq.json'

const siteUrl = 'https://3api.shop'

/**
 * 取内容最后一次真实提交日期（YYYY-MM-DD），供 sitemap 的 lastmod 使用。
 * 拿不到 git 历史（浅克隆 / CI 容器无 .git）时回退到构建当天。
 */
function resolveLastCommitDate(): string {
  try {
    const committed = execSync('git log -1 --format=%cs', {
      cwd: resolve(__dirname, '..'),
      stdio: ['ignore', 'pipe', 'ignore'],
    })
      .toString()
      .trim()
    if (/^\d{4}-\d{2}-\d{2}$/.test(committed)) return committed
  } catch {
    // 无 git 环境，继续走回退分支
  }
  return new Date().toISOString().slice(0, 10)
}

type SeoPage = (typeof seoPages)[keyof typeof seoPages]

// 顶部导航按产品线分组：API 开发者线 + ChatGPT 会员线（双线并行方案 A）。
// 两类人群搜索意图不同，分组比平铺更容易让两类用户都找到入口。
const publicSeoNav = [
  { path: '/chatgpt-recharge', label: 'GPT 充值' },
  { path: '/chatgpt-for-students', label: '学生党' },
  { path: '/chatgpt-tutorial', label: '使用教程' },
  { path: '/api-relay', label: 'API 中转站' },
  { path: '/claude-code-api', label: 'Claude Code' },
  { path: '/openai-api', label: 'OpenAI API' },
  { path: '/token-guide', label: 'Token 指南' },
]

const publicSeoRelatedLinks = [
  { path: '/chatgpt-recharge', label: 'ChatGPT 充值代充', text: '1-3 分钟到账，不索要账号密码' },
  { path: '/chatgpt-account', label: 'ChatGPT 成品号', text: '独享账号交付，拿到手就能用' },
  { path: '/chatgpt-for-students', label: '大学生使用 ChatGPT', text: '论文辅助边界与预算选择' },
  { path: '/chatgpt-tutorial', label: 'ChatGPT 使用教程', text: '注册、界面与提示词写法' },
  { path: '/gpt-in-china', label: '中国大陆如何用 ChatGPT', text: '地区可用性说明与合规方案' },
  { path: '/api-relay', label: 'AI API 中转站', text: '多模型统一接入与按量计费' },
  { path: '/claude-code-api', label: 'Claude Code 国内使用', text: 'API Key、Base URL 与模型配置要点' },
  { path: '/codex-api', label: 'Codex API 配置', text: 'AI 编程客户端接入与用量追踪' },
  { path: '/cursor-api-key', label: 'Cursor API Key', text: 'Cursor 接入 Claude 和 OpenAI 兼容模型' },
  { path: '/api-base-url', label: 'Base URL 怎么填', text: '接口地址、密钥和模型名称的区别' },
  { path: '/token-guide', label: 'Token 计费指南', text: '输入、输出和缓存 Token 成本控制' },
]

function replaceTag(html: string, pattern: RegExp, replacement: string): string {
  return pattern.test(html) ? html.replace(pattern, replacement) : html.replace('</head>', `  ${replacement}\n</head>`)
}

function renderSeoBody(page: SeoPage): string {
  const highlights = page.highlights.map((item) => `<article><h2>${escapeHtml(item.title)}</h2><p>${escapeHtml(item.text)}</p></article>`).join('')
  const sections = page.sections.map((section) => `<section><h2>${escapeHtml(section.title)}</h2><p>${escapeHtml(section.body)}</p></section>`).join('')
  const faqs = page.faqs.map((faq) => `<details><summary>${escapeHtml(faq.question)}</summary><p>${escapeHtml(faq.answer)}</p></details>`).join('')
  const nav = publicSeoNav.map((item) => `<a href="${item.path}">${escapeHtml(item.label)}</a>`).join('')
  const related = publicSeoRelatedLinks
    .filter((item) => item.path !== page.path)
    .slice(0, 6)
    .map((item) => `<a href="${item.path}"><strong>${escapeHtml(item.label)}</strong><span>${escapeHtml(item.text)}</span></a>`)
    .join('')
  // 消费者线页面的主CTA 指向首页套餐锚点；API 线指向注册页。
  const primaryHref = page.primaryPath || '/register'
  // 底部CTA 与页脚按产品线切换，避免会员页出现"用一个密钥开始调用"这类错配文案。
  const finalTitle = page.audience === 'consumer' ? '选一个方式，把会员开通' : '用一个密钥开始调用'
  const finalBody = page.audience === 'consumer'
    ? '代充、成品号与租号三种方式，支付宝支付，支付后 1-3 分钟到账。'
    : '注册后查看实时可用模型、分组价格和完整接入参数。'
  const finalCta = page.audience === 'consumer' ? '查看套餐' : '注册 3API'
  const finalHref = page.audience === 'consumer' ? primaryHref : '/register'
  const footerNote = page.audience === 'consumer'
    ? '独立第三方 ChatGPT 会员与 AI API 服务平台'
    : '独立第三方 AI API 接入平台'
  return `<div id="seo-snapshot"><header><a href="/">3API</a><nav>${nav}</nav></header><main><p class="eyebrow">${escapeHtml(page.eyebrow)}</p><h1>${escapeHtml(page.heading)}</h1><p class="summary">${escapeHtml(page.summary)}</p><a class="cta" href="${primaryHref}">${escapeHtml(page.primaryCta)}</a><div class="highlights">${highlights}</div><div class="content">${sections}</div><section class="faq"><h2>常见问题</h2>${faqs}</section><section class="final"><h2>${escapeHtml(finalTitle)}</h2><p>${escapeHtml(finalBody)}</p><a class="cta" href="${finalHref}">${escapeHtml(finalCta)}</a></section><section class="related"><h2>相关指南</h2>${related}</section></main><footer>3API · ${escapeHtml(footerNote)}</footer></div>`
}

const snapshotStyle = `<style id="seo-snapshot-style">#seo-snapshot{font-family:system-ui,-apple-system,"PingFang SC",sans-serif;max-width:1120px;margin:auto;padding:24px;color:#171717}#seo-snapshot header{display:flex;justify-content:space-between;gap:24px;padding:12px 0;border-bottom:1px solid #ddd}#seo-snapshot nav{display:flex;gap:18px;flex-wrap:wrap}#seo-snapshot a{color:#b94300}#seo-snapshot main{padding:72px 0}#seo-snapshot .eyebrow{font-size:12px;color:#c84d0b}#seo-snapshot h1{font-size:clamp(40px,7vw,72px);line-height:1.1;max-width:900px}#seo-snapshot .summary{font-size:19px;line-height:1.7;max-width:780px}#seo-snapshot .cta{display:inline-block;margin:20px 0 50px;padding:13px 20px;background:#e85d11;color:white;text-decoration:none}.highlights{display:grid;grid-template-columns:repeat(3,1fr);gap:1px;background:#ccc}.highlights article{padding:24px;background:#fff}.content{margin-top:70px}.content section,.faq details{padding:24px 0;border-top:1px solid #ddd}.content p,.faq p,.related span,.final p{line-height:1.7;color:#555}.related{margin-top:70px;padding-top:24px;border-top:1px solid #ddd}.related a{display:block;margin:14px 0}.related strong{display:block;color:#171717}.related span{display:block}.final{margin-top:70px;padding:40px;background:#e7ff64;border:1px solid #171717}.final h2{font-size:32px;line-height:1.2;margin:0 0 12px}.final .cta{margin-bottom:0}@media(max-width:700px){#seo-snapshot header{display:block}#seo-snapshot nav{margin-top:16px}.highlights{grid-template-columns:1fr}.final{padding:24px}}</style>`

function renderStructuredData(page: SeoPage | null): string {
  const organization = {
    '@context': 'https://schema.org',
    '@type': 'Organization',
    name: '3API',
    url: siteUrl,
    logo: OG_IMAGE,
    description: '3API 提供 ChatGPT Plus / Pro 官方直充、独享成品号与租号服务，支付宝支付，支付后提交 Session 即可到账，全程人工质保。',
  }
  const website = {
    '@context': 'https://schema.org',
    '@type': 'WebSite',
    name: '3API',
    url: siteUrl,
  }
  const data: object[] = page ? [
    organization,
    {
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      itemListElement: [
        { '@type': 'ListItem', position: 1, name: '3API', item: siteUrl },
        { '@type': 'ListItem', position: 2, name: page.heading, item: new URL(page.path, siteUrl).toString() },
      ],
    },
    {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      mainEntity: page.faqs.map((faq) => ({
        '@type': 'Question',
        name: faq.question,
        acceptedAnswer: { '@type': 'Answer', text: faq.answer },
      })),
    },
  ] : [
    organization,
    website,
    {
      '@context': 'https://schema.org',
      '@type': 'FAQPage',
      // 数据源与首页 FAQ 展示区块共用 home-faq.json，保证结构化数据与页面内容一致
      mainEntity: homeFaq.map((item) => ({
        '@type': 'Question',
        name: item.q,
        acceptedAnswer: { '@type': 'Answer', text: item.a },
      })),
    },
  ]

  return data.map((item) => `<script type="application/ld+json" data-seo-structured-data="true">${JSON.stringify(item).replace(/</g, '\\u003c')}</script>`).join('')
}

const OG_IMAGE = new URL('/og-home.png', siteUrl).toString()

function withSeoMetadata(html: string, page: SeoPage | null): string {
  // 首页（page 为 null）不再用硬编码默认值覆盖 meta：title / description / canonical
  // 以 index.html 源文件为准（跟随销售业务），改源文件即生效，避免「改了不生效」。
  // 专题落地页（page 非空）仍由 seo-pages.json 提供独立 meta。
  const title = page?.title
  const description = page?.description
  const path = page?.path || '/'
  const canonical = new URL(path, siteUrl).toString()

  let output = html
  if (title) {
    output = replaceTag(output, /<title>[^<]*<\/title>/i, `<title>${escapeHtml(title)}</title>`)
    output = replaceTag(output, /<meta\s+property=["']og:title["'][^>]*>/i, `<meta property="og:title" content="${escapeHtml(title)}" />`)
  }
  if (description) {
    output = replaceTag(output, /<meta\s+name=["']description["'][^>]*>/i, `<meta name="description" content="${escapeHtml(description)}" />`)
    output = replaceTag(output, /<meta\s+property=["']og:description["'][^>]*>/i, `<meta property="og:description" content="${escapeHtml(description)}" />`)
  }
  output = replaceTag(output, /<link\s+rel=["']canonical["'][^>]*>/i, `<link rel="canonical" href="${canonical}" />`)
  output = replaceTag(output, /<meta\s+property=["']og:url["'][^>]*>/i, `<meta property="og:url" content="${canonical}" />`)
  // 社交分享卡片：og:image 1200x630 + twitter 大图
  output = replaceTag(output, /<meta\s+property=["']og:image["'][^>]*>/i, `<meta property="og:image" content="${OG_IMAGE}" />`)
  output = replaceTag(output, /<meta\s+name=["']twitter:card["'][^>]*>/i, `<meta name="twitter:card" content="summary_large_image" />`)
  output = replaceTag(
    output,
    /<\/head>/i,
    [
      `<meta property="og:image:width" content="1200" />`,
      `<meta property="og:image:height" content="630" />`,
      `<meta name="twitter:title" content="${escapeHtml(title || '3API')}" />`,
      `<meta name="twitter:image" content="${OG_IMAGE}" />`,
      `\n</head>`,
    ].join(''),
  )
  output = output.replace('</head>', `${renderStructuredData(page)}</head>`)
  return output
}

function withSeoSnapshot(html: string, page: SeoPage): string {
  let output = withSeoMetadata(html, page)
  output = output.replace('</head>', `${snapshotStyle}</head>`)
  return output.replace('<div id="app"></div>', `<div id="app">${renderSeoBody(page)}</div>`)
}

function generateSeoFiles(): Plugin {
  return {
    name: 'generate-seo-files',
    apply: 'build',
    closeBundle() {
      const outDir = resolve(__dirname, '../backend/internal/web/dist')
      const indexPath = resolve(outDir, 'index.html')
      const baseHtml = readFileSync(indexPath, 'utf8')
      // Keep the public homepage as a clean Vue shell. Cloudflare Pages serves
      // index.html directly, so embedding a visible SEO snapshot here causes a
      // flash before hydration for real users. Dedicated SEO landing pages
      // still receive static snapshots below.
      writeFileSync(indexPath, withSeoMetadata(baseHtml, null))
      Object.values(seoPages).forEach((page) => {
        writeFileSync(resolve(outDir, `${page.path.slice(1)}.html`), withSeoSnapshot(baseHtml, page))
      })
      // lastmod 反映内容真实更新时间，而非每次构建的当天日期。
      // 全部页面共用 build 当天作为 lastmod 会让 Google 认为全站在持续变动，
      // 反而降低对 lastmod 的信任度（Google 会交叉验证内容是否真的变了）。
      // 消费者线落地页是本轮新增内容，用 git 最后提交时间更接近真实；
      // 查不到提交历史时回退到构建日期。
      const lastCommitDate = resolveLastCommitDate()
      const urls = ['/', ...Object.values(seoPages).map((page) => page.path)]
      const sitemap = `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.map((path) => `  <url><loc>${new URL(path, siteUrl)}</loc><lastmod>${lastCommitDate}</lastmod><changefreq>weekly</changefreq><priority>${path === '/' ? '1.0' : (path.startsWith('/chatgpt-') || path === '/gpt-in-china' ? '0.9' : '0.8')}</priority></url>`).join('\n')}\n</urlset>\n`
      writeFileSync(resolve(outDir, 'sitemap.xml'), sitemap)
      writeFileSync(resolve(outDir, 'robots.txt'), `User-agent: *\nAllow: /\nDisallow: /admin/\nDisallow: /console\nDisallow: /dashboard\nDisallow: /keys\nDisallow: /usage\nDisallow: /profile\nDisallow: /login\nDisallow: /register\nDisallow: /purchase\nDisallow: /shop\nDisallow: /orders\nDisallow: /payment\nSitemap: ${siteUrl}/sitemap.xml\n`)
    },
  }
}

function escapeHtml(value: string): string {
  return value.replace(/[&<>"']/g, (character) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    '"': '&quot;',
    "'": '&#39;',
  })[character] || character)
}

function isSafeImageUrl(value: string): boolean {
  const trimmed = value.trim()
  if ((trimmed.startsWith('/') && !trimmed.startsWith('//')) || /^data:image\//i.test(trimmed)) {
    return true
  }
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

function injectBranding(html: string, config: { site_name?: string; site_logo?: string }): string {
  let brandedHtml = html
  const siteName = config.site_name?.trim()
  if (siteName) {
    brandedHtml = brandedHtml.replace(
      /<title>[^<]*<\/title>/i,
      `<title>${escapeHtml(siteName)} - AI API Gateway</title>`,
    )
  }

  const siteLogo = config.site_logo?.trim()
  if (siteLogo && isSafeImageUrl(siteLogo)) {
    brandedHtml = brandedHtml.replace(
      /<link\s+rel=["']icon["'][^>]*>/i,
      `<link rel="icon" href="${escapeHtml(siteLogo)}" />`,
    )
  }
  return brandedHtml
}

/**
 * Vite 插件：开发模式下注入公开配置到 index.html
 * 与生产模式的后端注入行为保持一致，消除闪烁
 */
function injectPublicSettings(backendUrl: string): Plugin {
  return {
    name: 'inject-public-settings',
    apply: 'serve',
    transformIndexHtml: {
      order: 'pre',
      async handler(html) {
        try {
          const response = await fetch(`${backendUrl}/api/v1/settings/public`, {
            signal: AbortSignal.timeout(2000)
          })
          if (response.ok) {
            const data = await response.json()
            if (data.code === 0 && data.data) {
              const script = `<script>window.__APP_CONFIG__=${JSON.stringify(data.data)};</script>`
              return injectBranding(html, data.data).replace('</head>', `${script}\n</head>`)
            }
          }
        } catch (e) {
          console.warn('[vite] 无法获取公开配置，将回退到 API 调用:', (e as Error).message)
        }
        return html
      }
    }
  }
}

export default defineConfig(({ mode }) => {
  // 加载环境变量
  const env = loadEnv(mode, process.cwd(), '')
  const backendUrl = env.VITE_DEV_PROXY_TARGET || 'http://localhost:8080'
  const devPort = Number(env.VITE_DEV_PORT || 3000)

  return {
    plugins: [
      vue(),
      checker({
        vueTsc: true
      }),
      injectPublicSettings(backendUrl),
      generateSeoFiles()
    ],
  resolve: {
    alias: {
      '@': resolve(__dirname, 'src'),
      // 使用 vue-i18n 运行时版本，避免 CSP unsafe-eval 问题
      'vue-i18n': 'vue-i18n/dist/vue-i18n.runtime.esm-bundler.js'
    }
  },
  define: {
    // 启用 vue-i18n JIT 编译，在 CSP 环境下处理消息插值
    // JIT 编译器生成 AST 对象而非 JS 代码，无需 unsafe-eval
    __INTLIFY_JIT_COMPILATION__: true
  },
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
    rollupOptions: {
      output: {
        /**
         * 手动分包配置
         * 分离第三方库并按功能合并应用代码，避免循环依赖
         */
        manualChunks(id: string) {
          if (id.includes('node_modules')) {
            // Vue 核心库
            if (
              id.includes('/vue/') ||
              id.includes('/vue-router/') ||
              id.includes('/pinia/') ||
              id.includes('/@vue/')
            ) {
              return 'vendor-vue'
            }

            // UI 工具库（较大，单独分离）
            if (id.includes('/@vueuse/')) {
              return 'vendor-ui'
            }

            // 图表库
            if (id.includes('/chart.js/') || id.includes('/vue-chartjs/')) {
              return 'vendor-chart'
            }

            // 国际化
            if (id.includes('/vue-i18n/') || id.includes('/@intlify/')) {
              return 'vendor-i18n'
            }

            // Stripe 仅在支付流程中按需加载，避免进入首页公共依赖。
            if (id.includes('/@stripe/stripe-js/')) {
              return 'vendor-stripe'
            }

            // 其他小型第三方库合并
            return 'vendor-misc'
          }

          // 应用代码：按入口点自动分包，不手动干预
          // 这样可以避免循环依赖，同时保持合理的 chunk 数量
        }
      }
    }
  },
    server: {
      host: '0.0.0.0',
      port: devPort,
      proxy: {
        // Match the API root and nested API paths without capturing public
        // SEO routes such as /api-relay.
        '^/api(?:/|$)': {
          target: backendUrl,
          changeOrigin: true
        },
        '/v1': {
          target: backendUrl,
          changeOrigin: true
        },
        '/setup': {
          target: backendUrl,
          changeOrigin: true
        }
      }
    }
  }
})
