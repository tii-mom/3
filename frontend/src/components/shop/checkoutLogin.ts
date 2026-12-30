// A URL may preselect the product, but only a recent explicit click in
// this tab may start proof-of-ownership. This carries no payment consent.
let intent: { target: string; expires: number } | undefined

export function isShopReturn(target: unknown): target is string {
  return typeof target === 'string' && /^\/shop\?product=[1-9]\d*&method=a9&buy=1$/.test(target)
}

export function beginShopLogin(target: string) {
  if (!isShopReturn(target)) return
  const click = { target, expires: Date.now() + 30000 }
  intent = click
  return () => { if (intent === click) intent = undefined }
}

export function takeShopLogin(target: unknown) {
  const click = intent
  intent = undefined
  return !!click && click.target === target && Date.now() < click.expires
}
