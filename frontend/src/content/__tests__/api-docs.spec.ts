import { describe, expect, it } from 'vitest'
import {
  API_DOC_FAQ,
  API_ENDPOINTS,
  API_QUICKSTART,
  DEFAULT_API_ORIGIN,
  PLACEHOLDER_API_KEY,
  buildApiClientGuides,
  normalizeApiOrigin,
  openAiBaseUrl,
} from '../api-docs'

describe('API landing and docs content', () => {
  it('normalizes the configured public API URL for SDK and Claude clients', () => {
    expect(normalizeApiOrigin('https://api.3api.shop/')).toBe('https://api.3api.shop')
    expect(normalizeApiOrigin('https://api.3api.shop/v1/')).toBe('https://api.3api.shop')
    expect(normalizeApiOrigin('')).toBe(DEFAULT_API_ORIGIN)
    expect(normalizeApiOrigin('not a url')).toBe(DEFAULT_API_ORIGIN)
    expect(openAiBaseUrl('https://api.3api.shop/v1')).toBe('https://api.3api.shop/v1')
  })

  it('only exposes clients backed by repository material and never references the benchmark domain', () => {
    const guides = buildApiClientGuides('https://api.3api.shop')
    expect(guides.map((guide) => guide.id)).toEqual([
      'claude-code',
      'codex',
      'opencode',
      'cursor',
      'chatbox',
      'cc-switch',
      'openai-sdk',
      'compatible-client',
    ])
    const serialized = JSON.stringify(guides)
    expect(serialized).not.toContain('66opc.com')
    for (const unsupported of ['Cherry Studio', 'WorkBuddy', '豆包工作', 'TRAE', 'OpenClaw', 'Hermes Agent']) {
      expect(serialized).not.toContain(unsupported)
    }
  })

  it('resolves every client endpoint and code sample from the configured origin', () => {
    const guides = buildApiClientGuides('https://gateway.example.com/v1/')
    const claude = guides.find((guide) => guide.id === 'claude-code')
    const codex = guides.find((guide) => guide.id === 'codex')
    const sdk = guides.find((guide) => guide.id === 'openai-sdk')
    const ccSwitch = guides.find((guide) => guide.id === 'cc-switch')

    expect(claude?.baseUrl).toBe('https://gateway.example.com')
    expect(claude?.snippets[0]?.code).toContain('ANTHROPIC_BASE_URL="https://gateway.example.com"')
    expect(codex?.baseUrl).toBe('https://gateway.example.com/v1')
    expect(sdk?.snippets[0]?.code).toContain('base_url="https://gateway.example.com/v1"')
    expect(ccSwitch?.baseCopyable).toBe(false)

    const allCode = guides.flatMap((guide) => guide.snippets.map((snippet) => snippet.code)).join('\n')
    expect(allCode).toContain(PLACEHOLDER_API_KEY)
    expect(allCode).not.toContain('66opc.com')
    expect(allCode).not.toMatch(/sk-[A-Za-z0-9]{16,}/)
  })

  it('keeps endpoint paths versioned and quick-start actions reachable', () => {
    expect(API_ENDPOINTS.length).toBeGreaterThanOrEqual(4)
    for (const endpoint of API_ENDPOINTS) {
      expect(endpoint.path.startsWith('/v1/')).toBe(true)
      expect(['GET', 'POST']).toContain(endpoint.method)
    }
    expect(API_QUICKSTART.map((step) => step.to)).toContain('/docs#quickstart')
    expect(API_DOC_FAQ.every((item) => item.question && item.answer)).toBe(true)
  })
})
