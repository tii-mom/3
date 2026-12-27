import axios from 'axios'
import type { ApiResponse } from '@/types'
import { getAPIBaseURL } from './url'

const CSRF_TOKEN_KEY = 'auth_csrf_token'
const LEGACY_REFRESH_TOKEN_KEY = 'refresh_token'
const TOKEN_EXPIRES_AT_KEY = 'token_expires_at'
const REFRESH_LOCK_NAME = 'sub2api-auth-refresh'

export interface BrowserSessionRefreshResponse {
  access_token: string
  refresh_token?: string
  csrf_token?: string
  expires_in: number
  token_type: string
}

let accessToken: string | null = null
let refreshPromise: Promise<BrowserSessionRefreshResponse> | null = null

export function getSessionAccessToken(): string | null {
  return accessToken
}

// This marker carries no account or credential. A new login (even of the same
// account) or logout in any tab invalidates a pending wallet handoff.
const SESSION_REVISION = 'a9_session_revision'
let revision: string | null | undefined

function readRevision() {
  try { return localStorage.getItem(SESSION_REVISION) } catch { return undefined }
}

export function setSessionAccessToken(token: string | null, refresh = false): void {
  accessToken = token?.trim() || null
  if (!refresh) {
    try {
      localStorage.setItem(SESSION_REVISION, crypto.randomUUID())
    } catch {
      revision = undefined
      return
    }
  }
  revision = readRevision()
}

export function capturePaymentSession() {
  const original = accessToken
  const stamp = revision
  return () => !!original && original === accessToken && stamp !== undefined &&
    stamp === revision && stamp === readRevision()
}

// Only compare the server's refresh-family marker for read-only UI responses.
// The backend authenticates every request. Orders and wallet handoffs still
// require the exact access token via capturePaymentSession().
function checkoutSessionID(token: string | null, userID: number | undefined): string | null {
  if (!token || !Number.isSafeInteger(userID)) return null
  try {
    const parts = token.split('.')
    if (parts.length !== 3) return null
    const payload = parts[1].replace(/-/g, '+').replace(/_/g, '/')
    const { user_id, sid } = JSON.parse(atob(payload))
    return user_id === userID && typeof sid === 'string' && sid.trim() ? sid : null
  } catch {
    return null
  }
}

export function captureCheckoutReadSession(userID: number | undefined) {
  const sameToken = capturePaymentSession()
  const stamp = revision
  const sessionID = checkoutSessionID(accessToken, userID)
  return () => sameToken() || (sessionID !== null && stamp !== undefined &&
    stamp === revision && stamp === readRevision() &&
    sessionID === checkoutSessionID(accessToken, userID))
}

export function getSessionCSRFToken(): string | null {
  return sessionStorage.getItem(CSRF_TOKEN_KEY)
}

export function setSessionCSRFToken(token: string | null): void {
  if (token?.trim()) {
    sessionStorage.setItem(CSRF_TOKEN_KEY, token.trim())
    return
  }
  sessionStorage.removeItem(CSRF_TOKEN_KEY)
}

export function clearSessionAuth(): void {
  setSessionAccessToken(null)
  sessionStorage.removeItem(CSRF_TOKEN_KEY)
}

function unwrapAuthResponse<T>(response: unknown): T {
  const payload = response as ApiResponse<T> | T
  if (payload && typeof payload === 'object' && 'code' in payload) {
    const envelope = payload as ApiResponse<T>
    if (envelope.code !== 0 || !envelope.data) {
      throw Object.assign(new Error(envelope.message || 'Authentication request failed'), {
        code: envelope.code
      })
    }
    return envelope.data
  }
  return payload as T
}

export async function fetchBrowserCSRFToken(): Promise<string> {
  const response = await axios.get(`${getAPIBaseURL()}/auth/csrf`, {
    withCredentials: true,
    headers: { 'X-Auth-Transport': 'cookie' },
    timeout: 30000
  })
  const data = unwrapAuthResponse<{ csrf_token: string }>(response.data)
  const csrfToken = data.csrf_token?.trim()
  if (!csrfToken) {
    throw new Error('Browser session did not return a CSRF token')
  }
  setSessionCSRFToken(csrfToken)
  return csrfToken
}

async function performBrowserSessionRefresh(): Promise<BrowserSessionRefreshResponse> {
  const legacyRefreshToken =
    sessionStorage.getItem(LEGACY_REFRESH_TOKEN_KEY) ||
    localStorage.getItem(LEGACY_REFRESH_TOKEN_KEY)

  let csrfToken: string | null = null
  try {
    // Fetching the cookie-paired value on every refresh also repairs stale
    // per-tab CSRF state after another tab rotates the shared refresh cookie.
    csrfToken = await fetchBrowserCSRFToken()
  } catch (error) {
    if (!legacyRefreshToken) {
      throw error
    }
  }

  const response = await axios.post(
    `${getAPIBaseURL()}/auth/refresh`,
    legacyRefreshToken ? { refresh_token: legacyRefreshToken } : {},
    {
      withCredentials: true,
      headers: {
        'Content-Type': 'application/json',
        'X-Auth-Transport': 'cookie',
        ...(csrfToken ? { 'X-CSRF-Token': csrfToken } : {})
      },
      timeout: 30000
    }
  )
  const data = unwrapAuthResponse<BrowserSessionRefreshResponse>(response.data)

  setSessionAccessToken(data.access_token, true)
  setSessionCSRFToken(data.csrf_token || null)
  localStorage.removeItem('auth_token')
  localStorage.removeItem(LEGACY_REFRESH_TOKEN_KEY)
  localStorage.removeItem(TOKEN_EXPIRES_AT_KEY)
  sessionStorage.removeItem(LEGACY_REFRESH_TOKEN_KEY)
  sessionStorage.setItem(
    TOKEN_EXPIRES_AT_KEY,
    String(Date.now() + data.expires_in * 1000)
  )

  return data
}

async function withCrossTabRefreshLock<T>(callback: () => Promise<T>): Promise<T> {
  if (typeof navigator !== 'undefined' && navigator.locks) {
    return navigator.locks.request(REFRESH_LOCK_NAME, callback)
  }
  return callback()
}

export function refreshBrowserSession(): Promise<BrowserSessionRefreshResponse> {
  if (!refreshPromise) {
    refreshPromise = withCrossTabRefreshLock(performBrowserSessionRefresh).finally(() => {
      refreshPromise = null
    })
  }
  return refreshPromise
}
