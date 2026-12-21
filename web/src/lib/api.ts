const ACCESS_TOKEN_KEY = 'brainiac.access_token'
const REFRESH_TOKEN_KEY = 'brainiac.refresh_token'

export interface SessionUser {
  guid: string
  username: string
}

export type LoginResult =
  | { kind: 'session'; user: SessionUser }
  | { kind: 'totp'; tempToken: string; username: string }

interface ApiErrorBody {
  error?: {
    code?: string
    message?: string
  }
}

interface LoginResponse {
  guid?: string
  username?: string
  access_token?: string
  refresh_token?: string
  temp_totp_token?: string
  totp_required?: boolean
}

interface ConfirmTOTPResponse {
  guid?: string
  username?: string
  access_token?: string
  refresh_token?: string
}

interface SessionResponse {
  user_guid?: string
  username?: string
}

export class ApiError extends Error {
  status: number
  code: string

  constructor(message: string, status: number, code = 'request_failed') {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export function describeError(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message
  }
  if (error instanceof TypeError) {
    return 'Network error. Please try again.'
  }
  if (error instanceof Error && error.message) {
    return error.message
  }
  return 'Something went wrong. Please try again.'
}

function readStorage(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

function writeStorage(key: string, value: string | null) {
  try {
    if (value === null) {
      window.localStorage.removeItem(key)
    } else {
      window.localStorage.setItem(key, value)
    }
  } catch {
    // Storage can be unavailable in private browsing modes.
  }
}

function getAccessToken(): string | null {
  return readStorage(ACCESS_TOKEN_KEY)
}

function getRefreshToken(): string | null {
  return readStorage(REFRESH_TOKEN_KEY)
}

function storeTokens(accessToken: string, refreshToken: string) {
  writeStorage(ACCESS_TOKEN_KEY, accessToken)
  writeStorage(REFRESH_TOKEN_KEY, refreshToken)
}

export function clearTokens() {
  writeStorage(ACCESS_TOKEN_KEY, null)
  writeStorage(REFRESH_TOKEN_KEY, null)
}

export function hasStoredTokens(): boolean {
  return Boolean(getAccessToken() || getRefreshToken())
}

async function toApiError(response: Response): Promise<ApiError> {
  let body: ApiErrorBody | null = null
  try {
    body = (await response.json()) as ApiErrorBody
  } catch {
    body = null
  }
  const code = body?.error?.code ?? 'request_failed'
  const message = body?.error?.message ?? `Request failed (${response.status})`
  return new ApiError(message, response.status, code)
}

let refreshInFlight: Promise<boolean> | null = null

async function refreshAccessToken(): Promise<boolean> {
  if (refreshInFlight) {
    return refreshInFlight
  }

  refreshInFlight = (async () => {
    const refreshToken = getRefreshToken()
    if (!refreshToken) {
      return false
    }
    try {
      const response = await fetch('/api/v1/auth/refresh', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refreshToken }),
      })
      if (!response.ok) {
        clearTokens()
        return false
      }
      const data = (await response.json()) as { access_token?: string }
      if (!data.access_token) {
        clearTokens()
        return false
      }
      writeStorage(ACCESS_TOKEN_KEY, data.access_token)
      return true
    } catch {
      return false
    } finally {
      refreshInFlight = null
    }
  })()

  return refreshInFlight
}

async function apiRequest<T>(
  path: string,
  init: RequestInit = {},
  options: { auth?: boolean; retry?: boolean } = {},
): Promise<T> {
  const auth = options.auth ?? false
  const retry = options.retry ?? true
  const headers = new Headers(init.headers)

  if (init.body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (auth) {
    let accessToken = getAccessToken()
    if (!accessToken && getRefreshToken()) {
      await refreshAccessToken()
      accessToken = getAccessToken()
    }
    if (accessToken) {
      headers.set('Authorization', `Bearer ${accessToken}`)
    }
  }

  const response = await fetch(path, { ...init, headers })

  if (response.status === 401 && auth) {
    if (retry && (await refreshAccessToken())) {
      return apiRequest<T>(path, init, { auth, retry: false })
    }
    clearTokens()
  }

  if (!response.ok) {
    throw await toApiError(response)
  }
  if (response.status === 204) {
    return undefined as T
  }

  const text = await response.text()
  if (!text) {
    return undefined as T
  }
  return JSON.parse(text) as T
}

function sessionUser(guid: string | undefined, username: string | undefined, fallbackUsername: string): SessionUser {
  if (!guid || !username) {
    throw new ApiError('Unexpected response from server.', 500, 'invalid_response')
  }
  return { guid, username: username || fallbackUsername }
}

export async function login(username: string, password: string): Promise<LoginResult> {
  const data = await apiRequest<LoginResponse>('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  })

  if (data.totp_required) {
    if (!data.temp_totp_token) {
      throw new ApiError('Unexpected response from server.', 500, 'invalid_response')
    }
    return { kind: 'totp', tempToken: data.temp_totp_token, username: data.username ?? username }
  }

  if (!data.access_token || !data.refresh_token) {
    throw new ApiError('Unexpected response from server.', 500, 'invalid_response')
  }
  storeTokens(data.access_token, data.refresh_token)
  return { kind: 'session', user: sessionUser(data.guid, data.username, username) }
}

export async function confirmTOTP(tempToken: string, code: string): Promise<SessionUser> {
  const data = await apiRequest<ConfirmTOTPResponse>('/api/v1/auth/totp/confirm', {
    method: 'POST',
    body: JSON.stringify({ temp_totp_token: tempToken, totp_code: code }),
  })
  if (!data.access_token || !data.refresh_token) {
    throw new ApiError('Unexpected response from server.', 500, 'invalid_response')
  }
  storeTokens(data.access_token, data.refresh_token)
  return sessionUser(data.guid, data.username, '')
}

export async function registrationBegin(username: string, email: string, password: string): Promise<void> {
  await apiRequest<void>('/api/v1/auth/registration/begin', {
    method: 'POST',
    body: JSON.stringify({ username, email, password }),
  })
}

export async function registrationFinish(username: string, code: string): Promise<void> {
  await apiRequest<void>('/api/v1/auth/registration/finish', {
    method: 'POST',
    body: JSON.stringify({ username, confirmation_code: code }),
  })
}

export async function loadSession(): Promise<SessionUser> {
  const data = await apiRequest<SessionResponse>('/api/v1/auth/session', { method: 'GET' }, { auth: true })
  return sessionUser(data.user_guid, data.username, '')
}

export async function logout(): Promise<void> {
  try {
    await apiRequest<void>('/api/v1/auth/logout', { method: 'POST' }, { auth: true })
  } finally {
    clearTokens()
  }
}
