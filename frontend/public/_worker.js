/**
 * Cloudflare Pages Advanced Mode worker.
 *
 * 静态资源兼容处理：修复「缺失的静态资源被 SPA 回落成 index.html」。
 *
 * 背景（2026-11-04 线上白屏故障）：Pages 找不到 /assets/*.js 时不返回 404，
 * 而是回落返回 index.html（200 + text/html）。浏览器把这段 HTML 当 JS 解析，
 * 抛 SyntaxError（Unexpected token '<'），整个应用崩溃白屏；该错误不匹配前端
 * chunk 恢复逻辑所识别的 ChunkLoadError / Failed to fetch dynamically imported
 * module，于是恢复机制失效，用户只能手工清缓存。叠加 _headers 里 /assets/*
 * 的 immutable 强缓存，这份错误 HTML 还会被缓存一年。
 *
 * 处理逻辑：
 *   - /assets/* 且拿到 200 + text/html  → 说明是回落产物，改写为真 404，
 *     浏览器随即按常规资源加载失败处理，前端恢复逻辑可正常接管并自动重载。
 *   - 其余一切请求（含 SPA 深路由）→ 原样透传，保持 Pages 既有行为不变。
 *
 * 之所以只做这一件事，是因为 worker 会接管全站请求：功能越少，出错面越小。
 */

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    let response = await env.ASSETS.fetch(request);
    // Only retry a same-site static GET, once, without forwarding any client
    // credentials. A stale edge miss must never become a year-long cache hit.
    const isMiss = r => r.status === 404 ||
      (r.status === 200 && /text\/html/i.test(r.headers.get('content-type') || ''));
    if (request.method === 'GET' && /^\/assets\/[^/]+\.(js|css)$/.test(url.pathname) && isMiss(response)) {
      url.searchParams.set('__asset_retry', '1');
      try {
        const retry = await env.ASSETS.fetch(new Request(url, { headers: { 'Cache-Control': 'no-cache' } }));
        if (retry.status === 200 && !isMiss(retry)) return retry;
      } catch {
        // Fall through to a non-cacheable 404.
      }
      return new Response('Asset not found', { status: 404, headers: { 'Cache-Control': 'no-store' } });
    }

    const contentType = (response.headers.get('content-type') || '').toLowerCase();

    if (url.pathname.startsWith('/assets/')) {
      if (response.status === 200 && contentType.includes('text/html')) {
        return new Response('Asset not found', {
          status: 404,
          headers: {
            'content-type': 'text/plain; charset=utf-8',
            'cache-control': 'no-store',
          },
        });
      }
      return response;
    }

    // HTML 文档禁止缓存：确保浏览器每次都拿到引用最新 chunk 的 index.html，
    // 否则旧页面会去请求已随部署下线的 chunk。
    //
    // 这一步放在 worker 而不是 _headers，是因为 Pages 的 header 规则是「叠加」
    // 而非「覆盖」：在 /* 上写 no-store 会连带把 /assets/* 的 immutable 一起
    // 废成 no-store, public, max-age=31536000, immutable，使所有 chunk
    // 退化为不可缓存、每次访问重新下载。按 content-type 精确判定可避免该副作用。
    if (response.status === 200 && contentType.includes('text/html')) {
      const headers = new Headers(response.headers);
      headers.set('cache-control', 'no-store');
      return new Response(response.body, {
        status: response.status,
        statusText: response.statusText,
        headers,
      });
    }

    return response;
  },
};
