import { sanitizeUrl } from '@/utils/url'

export function updateFavicon(logoUrl: string): void {
  const sanitizedLogoUrl = sanitizeUrl(logoUrl, {
    allowRelative: true,
    allowDataUrl: true,
  })
  if (!sanitizedLogoUrl) {
    return
  }

  const [first, ...alternates] = document.querySelectorAll<HTMLLinkElement>('link[rel="icon"]')
  // Embedded HTML may contain multiple copies of a stale server icon.
  if (sanitizedLogoUrl === '/logo.svg') {
    for (const alternate of alternates) {
      if (alternate.getAttribute('href') !== '/favicon.ico') alternate.remove()
    }
  }
  let link = first
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }

  link.type = sanitizedLogoUrl.endsWith('.svg') ? 'image/svg+xml' : 'image/x-icon'
  link.href = sanitizedLogoUrl
}
