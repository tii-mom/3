import assert from 'node:assert/strict'
import worker from '../public/_worker.js'
import { test } from 'node:test'

async function simulate(method, path, ...responses) {
  const calls = []
  const request = new Request('https://shop.example' + path, { method })
  const response = await worker.fetch(request, { ASSETS: {
    async fetch(req) {
      calls.push(req)
      return responses.shift()
    }
  } })
  return { calls, response }
}

test('one retry of a static asset miss, including an HTML fallback', async () => {
  for (const miss of [new Response('', { status: 404 }), new Response('', { headers: { 'Content-Type': 'text/html' } })]) {
    const asset = new Response('export default 1', { headers: { 'Content-Type': 'text/javascript' } })
    const { calls, response } = await simulate('GET', '/assets/PaymentView-example.js', miss, asset)
    assert.equal(response, asset)
    assert.equal(calls.length, 2)
    assert.equal(new URL(calls[1].url).searchParams.get('__asset_retry'), '1')
  }
})
test('persistent asset misses never become immutable HTML or cached errors', async () => {
  const miss = new Response('', { status: 404 })
  const { calls, response } = await simulate('GET', '/assets/x.css', miss, miss)
  assert.equal(calls.length, 2)
  assert.equal(response.status, 404)
  assert.equal(response.headers.get('cache-control'), 'no-store')
})
test('normal routes and non-GET requests are never retried', async () => {
  for (const [verb, path] of [['POST', '/assets/x.js'], ['POST', '/orders'], ['GET', '/shop']]) {
    const { calls } = await simulate(verb, path, new Response('', { status: 404 }))
    assert.equal(calls.length, 1)
  }
})
