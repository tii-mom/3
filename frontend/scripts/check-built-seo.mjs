import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const frontendRoot = fileURLToPath(new URL('..', import.meta.url))
const distRoot = join(frontendRoot, '..', 'backend', 'internal', 'web', 'dist')
const seoPagesConfig = JSON.parse(await readFile(join(frontendRoot, 'src', 'content', 'seo-pages.json'), 'utf8'))
const seoPageSlugs = Object.values(seoPagesConfig).map((page) => page.path.replace(/^\//, ''))

function assert(condition, message) {
  if (!condition) {
    throw new Error(message)
  }
}

async function readDistFile(name) {
  return readFile(join(distRoot, name), 'utf8')
}

const indexHtml = await readDistFile('index.html')
const sitemapXml = await readDistFile('sitemap.xml')
const robotsTxt = await readDistFile('robots.txt')
assert(!indexHtml.includes('id="seo-snapshot"'), 'Homepage index.html must not embed a visible SEO snapshot.')
assert(!indexHtml.includes('id="seo-snapshot-style"'), 'Homepage index.html must not include SEO snapshot styles.')
assert(indexHtml.includes('<div id="app"></div>'), 'Homepage index.html must remain a clean Vue app shell.')

// API 为主、会员充值与成品号并行的首页：title/description 以源文件为准。
assert(indexHtml.includes('<title>3API - AI API 接入与会员充值、成品号服务</title>'), 'Homepage title must reflect API access plus membership services.')
assert(/<meta\s+name="description"\s+content="3API 提供 AI API 网关/.test(indexHtml), 'Homepage description must lead with API access and retain membership services.')
assert(!/AI API 中转站与多模型统一接入/.test(indexHtml), 'Homepage must not use the legacy API-relay title.')
assert(!/Sub2API|Subscription to API Conversion Platform/i.test(indexHtml), 'Homepage must not expose legacy Sub2API branding.')

// 社交分享与结构化数据
assert(indexHtml.includes('og-home.png'), 'Homepage must include an OG share image.')
assert(/<meta\s+name="twitter:card"\s+content="summary_large_image"/.test(indexHtml), 'Homepage must declare a large Twitter card.')
assert(indexHtml.includes('"FAQPage"'), 'Homepage must include FAQPage structured data.')
assert(indexHtml.includes('"Question"') && indexHtml.includes('"acceptedAnswer"'), 'FAQPage must contain Question/Answer entries.')

assert(robotsTxt.includes('Disallow: /console'), 'robots.txt must disallow console routes.')
assert(robotsTxt.includes('Disallow: /payment'), 'robots.txt must disallow payment routes.')
assert(sitemapXml.includes('https://3api.shop/'), 'sitemap.xml must list the homepage.')
assert(sitemapXml.includes('<priority>1.0</priority>'), 'Homepage must have priority 1.0.')
assert(sitemapXml.includes('<changefreq>weekly</changefreq>'), 'Sitemap entries must declare changefreq.')

for (const page of seoPageSlugs) {
  const html = await readDistFile(`${page}.html`)
  assert(html.includes('id="seo-snapshot"'), `${page}.html must include a crawlable SEO snapshot.`)
  assert(html.includes('3API'), `${page}.html must include 3API branding.`)
  assert(!/Sub2API|Subscription to API Conversion Platform/i.test(html), `${page}.html must not expose legacy Sub2API branding.`)
  assert(html.includes('application/ld+json'), `${page}.html must include structured data.`)
  assert(sitemapXml.includes(`https://3api.shop/${page}`), `sitemap.xml must include ${page}.`)
}

// 目标词必须落在标题里，否则该页拿不到这个词的搜索权重。
const TARGET_KEYWORDS = {
  '/chatgpt-recharge': ['gpt充值', 'chatgpt代充'],
  '/chatgpt-for-students': ['大学生使用gpt'],
  '/chatgpt-tutorial': ['如何使用gpt'],
  '/gpt-in-china': ['中国大陆如何使用gpt'],
}

// 用户实际会在「GPT」和「ChatGPT」之间切换书写，标题含其一即视为覆盖该词。
const normalize = (value) => value.toLowerCase().replace(/\s+/g, '')

for (const [path, keywords] of Object.entries(TARGET_KEYWORDS)) {
  const page = Object.values(seoPagesConfig).find((item) => item.path === path)
  assert(page, `Target keyword page ${path} must exist in seo-pages.json.`)
  const html = await readDistFile(`${path.slice(1)}.html`)
  const title = html.match(/<title>([^<]*)<\/title>/)?.[1] ?? ''
  for (const keyword of keywords) {
    const variants = [keyword, keyword.replace(/chatgpt/g, 'gpt')]
    const hit = variants.some((variant) => normalize(title).includes(normalize(variant)))
    assert(
      hit,
      `${path} title must contain target keyword "${keyword}" (current title: ${title}).`
    )
  }
}

// 每页都要声明关键词，用于内容组织与内链锚文本（不进 meta，Google 已弃用该字段）。
for (const [key, page] of Object.entries(seoPagesConfig)) {
  assert(Array.isArray(page.keywords) && page.keywords.length >= 4, `${key} must declare at least 4 keywords.`)
  assert(typeof page.audience === 'string', `${key} must declare an audience ("api" or "consumer").`)
}

// 叙事一致性：全站同时做ChatGPT 会员线与 API 开发者线，任何页面都不得再声称
// 「不销售或不代购 ChatGPT Plus」——那与首页的代充业务直接矛盾，且属虚假陈述。
for (const [key, page] of Object.entries(seoPagesConfig)) {
  const blob = JSON.stringify(page)
  assert(
    !/不销售或代购\s*ChatGPT\s*Plus/i.test(blob),
    `${key} must not claim "不销售或代购 ChatGPT Plus" — the site does sell memberships via the consumer line.`
  )
}

console.log('Built SEO files check passed: clean homepage shell, crawlable topic snapshots, 3API public brand.');
