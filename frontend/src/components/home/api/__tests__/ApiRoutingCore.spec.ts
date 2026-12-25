import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ApiRoutingCore from '../ApiRoutingCore.vue'

describe('ApiRoutingCore', () => {
  it('starts on Chat Completions and shows the matching documented endpoint', () => {
    const wrapper = mount(ApiRoutingCore)
    expect(wrapper.find('#api-router-output code').text()).toBe('/v1/chat/completions')
    expect(wrapper.find('#api-route-tab-chat').attributes('aria-selected')).toBe('true')
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(4)
    expect(wrapper.find('.api-router-ui__note').text()).toContain('以当前控制台分组为准')
  })

  it('switches routes by click and keyboard and never invents unsupported endpoints', async () => {
    const wrapper = mount(ApiRoutingCore)
    await wrapper.find('#api-route-tab-responses').trigger('click')
    expect(wrapper.find('#api-router-output code').text()).toBe('/v1/responses')
    expect(wrapper.find('#api-route-tab-responses').attributes('aria-selected')).toBe('true')
    expect(wrapper.find('#api-route-tab-chat').attributes('aria-selected')).toBe('false')

    await wrapper.find('#api-route-tab-responses').trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.find('#api-router-output code').text()).toBe('/v1/messages')
    expect(wrapper.find('#api-route-tab-claude').attributes('aria-selected')).toBe('true')

    await wrapper.find('#api-route-tab-claude').trigger('keydown', { key: 'End' })
    expect(wrapper.find('#api-router-output code').text()).toBe('/v1/images/generations')
  })
})
