import { afterEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import ApiClientTabs from '../ApiClientTabs.vue'
import { buildApiClientGuides } from '@/content/api-docs'

const guides = buildApiClientGuides('https://api.3api.shop')

function mountTabs() {
  const pinia = createPinia()
  setActivePinia(pinia)
  return mount(ApiClientTabs, {
    props: { guides },
    global: {
      plugins: [pinia],
      stubs: {
        RouterLink: { template: '<a><slot /></a>' },
      },
    },
  })
}

describe('ApiClientTabs', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('shows the selected client guide with endpoint and model hint', async () => {
    const wrapper = mountTabs()
    expect(wrapper.find('#api-client-panel h3').text()).toBe('Claude Code')
    expect(wrapper.find('#api-client-panel').text()).toContain('ANTHROPIC_BASE_URL')
    expect(wrapper.find('#api-client-panel').text()).toContain('https://api.3api.shop')
    expect(wrapper.find('#api-client-panel').text()).toContain('YOUR_MODEL_ID')

    await wrapper.find('#api-client-tab-codex').trigger('click')
    expect(wrapper.find('#api-client-panel h3').text()).toBe('Codex')
    expect(wrapper.find('#api-client-tab-codex').attributes('aria-selected')).toBe('true')
    expect(wrapper.find('#api-client-tab-claude-code').attributes('aria-selected')).toBe('false')
    expect(wrapper.find('#api-client-panel').text()).toContain('https://api.3api.shop/v1')
    expect(wrapper.find('#api-client-panel').text()).toContain('OpenAI Responses')
  })

  it('supports arrow-key navigation across the client tabs', async () => {
    const wrapper = mountTabs()
    const first = wrapper.find('#api-client-tab-claude-code')
    await first.trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(wrapper.find('#api-client-tab-codex').attributes('aria-selected')).toBe('true')
    expect(wrapper.find('#api-client-panel h3').text()).toBe('Codex')

    await wrapper.find('#api-client-tab-openai-sdk').trigger('keydown', { key: 'End' })
    await flushPromises()
    expect(wrapper.find('#api-client-tab-compatible-client').attributes('aria-selected')).toBe('true')
  })

  it('steps to the next and previous client with the pager controls', async () => {
    const wrapper = mountTabs()
    expect(wrapper.find('#api-client-panel h3').text()).toBe('Claude Code')
    expect(wrapper.find('.api-client-counter').text()).toBe('01 / 08')

    await wrapper.find('#api-client-next').trigger('click')
    expect(wrapper.find('#api-client-panel h3').text()).toBe('Codex')
    expect(wrapper.find('.api-client-counter').text()).toBe('02 / 08')
    expect(wrapper.find('#api-client-tab-codex').attributes('aria-selected')).toBe('true')

    await wrapper.find('#api-client-prev').trigger('click')
    expect(wrapper.find('#api-client-panel h3').text()).toBe('Claude Code')
    expect(wrapper.find('.api-client-counter').text()).toBe('01 / 08')
  })
})
