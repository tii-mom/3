// Only supply the two public catalog reads needed by the CI build.
import { createServer } from 'node:http'

const routes = new Map([
  ['/api/v1/public/shop/categories', [
    { slug: 'fixture', label: 'Demo', blurb: 'Offline fixture', sort_order: 1, enabled: true },
  ]],
  ['/api/v1/public/shop/products', [
    { id: 42, name: 'Fixture', description: 'Offline item', category: 'fixture',
      price_cny_minor: 100, original_price_cny_minor: 100, sold_count: 0,
      fulfillment_mode: 'manual', spec_label: 'Example', sort_order: 1 },
  ]],
])
createServer((req, res) => {
  const data = routes.get(req.url)
  if (!data || req.method !== 'GET') {
    res.writeHead(404).end()
    return
  }
  res.writeHead(200, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify({ code: 0, data }))
}).listen(18979, '127.0.0.1')
