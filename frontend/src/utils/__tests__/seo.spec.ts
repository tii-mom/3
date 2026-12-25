import { beforeEach, describe, expect, it } from 'vitest'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { getSeoPage, updateRouteSeo } from '@/utils/seo'

function route(path: string, meta: Record<string, unknown>): RouteLocationNormalizedLoaded {
  return { path, fullPath: path, hash: '', query: {}, params: {}, matched: [], name: undefined, redirectedFrom: undefined, meta } as RouteLocationNormalizedLoaded
}

describe('SEO metadata', () => {
  beforeEach(() => {
    document.head.innerHTML = ''
  })

  it('provides complete content for every public SEO page', () => {
    const page = getSeoPage('openai-api')

    expect(page?.path).toBe('/openai-api')
    expect(page?.title).toContain('OpenAI API')
    expect(page?.faqs.length).toBeGreaterThanOrEqual(3)
  })

  it('sets canonical and index directives for public pages', () => {
    updateRouteSeo(route('/openai-api', { title: 'OpenAI API', seoKey: 'openai-api' }))

    expect(document.title).toContain('OpenAI API')
    expect(document.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe('https://3api.shop/openai-api')
    expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toContain('index,follow')
    expect(document.querySelectorAll('script[data-seo-structured-data]')).toHaveLength(3)
  })

  it('keeps authenticated application routes out of search indexes', () => {
    updateRouteSeo(route('/dashboard', { title: 'Dashboard', requiresAuth: true }))

    expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('noindex,nofollow')
  })

  it('uses the API-first homepage metadata while keeping membership services in the description', () => {
    updateRouteSeo(route('/', {}))

    expect(document.title).toBe('3API - AI API 接入与会员充值、成品号服务')
    expect(document.querySelector('meta[name="description"]')?.getAttribute('content')).toContain('AI API 网关')
    expect(document.querySelector('meta[name="description"]')?.getAttribute('content')).toContain('会员代充')
    expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toContain('index,follow')
  })

  it('indexes the in-site API docs with its own canonical and title', () => {
    updateRouteSeo(route('/docs', { title: 'API 接入文档' }))

    expect(document.title).toBe('3API - API 接入文档：Base URL、API Key 与客户端配置')
    expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toBe('index,follow,max-image-preview:large')
    expect(document.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe('https://3api.shop/docs')
    expect(document.querySelector('meta[name="description"]')?.getAttribute('content')).toContain('Claude Code')
    expect(document.querySelectorAll('script[data-seo-structured-data]')).toHaveLength(1)
  })
})
